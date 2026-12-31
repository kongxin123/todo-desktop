package exportimg

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestEncodePNGRoundTrip(t *testing.T) {
	width, height := 3, 2
	pixels := []byte{
		255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 128,
		10, 20, 30, 0, 40, 50, 60, 255, 70, 80, 90, 200,
	}
	data, err := EncodePNG(width, height, pixels)
	if err != nil {
		t.Fatalf("EncodePNG: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("output does not start with PNG signature")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != width || b.Dy() != height {
		t.Fatalf("decoded dimensions = %dx%d, want %dx%d", b.Dx(), b.Dy(), width, height)
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("decoded image type = %T, want *image.NRGBA", img)
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			off := y*width*4 + x*4
			got := nrgba.Pix[y*nrgba.Stride+x*4 : y*nrgba.Stride+x*4+4]
			want := pixels[off : off+4]
			if !bytes.Equal(got, want) {
				t.Errorf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestEncodePNGInvalidInputs(t *testing.T) {
	cases := []struct {
		name          string
		width, height int
		pixels        []byte
	}{
		{"zero width", 0, 1, make([]byte, 4)},
		{"zero height", 1, 0, make([]byte, 4)},
		{"negative width", -1, 1, nil},
		{"short buffer", 2, 2, make([]byte, 15)},
		{"long buffer", 2, 2, make([]byte, 17)},
		{"nil buffer", 1, 1, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if data, err := EncodePNG(tc.width, tc.height, tc.pixels); err == nil {
				t.Fatalf("EncodePNG(%d, %d, len %d) succeeded with %d bytes, want error",
					tc.width, tc.height, len(tc.pixels), len(data))
			}
		})
	}
}

// parsedPDF holds the objects extracted from an encoded PDF.
type parsedPDF struct {
	raw     []byte
	objects map[int]string // object number -> full object body (between "N 0 obj\n" and "endobj")
	streams map[int][]byte // object number -> decoded stream bytes (FlateDecode only)
}

// parsePDF checks the PDF skeleton (header, xref table, offsets, trailer) and
// extracts every object body and FlateDecode stream.
func parsePDF(t *testing.T, data []byte) parsedPDF {
	t.Helper()
	const header = "%PDF-1.4\n%\xe2\xe3\xcf\xd3\n"
	if !bytes.HasPrefix(data, []byte(header)) {
		t.Fatalf("missing PDF header; first bytes = %q", data[:min(len(data), 16)])
	}
	if !bytes.HasSuffix(data, []byte("%%EOF\n")) {
		t.Fatalf("missing trailing %%%%EOF")
	}

	idx := bytes.LastIndex(data, []byte("startxref\n"))
	if idx < 0 {
		t.Fatalf("missing startxref")
	}
	rest := string(data[idx+len("startxref\n"):])
	nl := strings.IndexByte(rest, '\n')
	if nl < 0 {
		t.Fatalf("malformed startxref")
	}
	xrefOff, err := strconv.Atoi(rest[:nl])
	if err != nil {
		t.Fatalf("startxref value %q: %v", rest[:nl], err)
	}
	if xrefOff < 0 || xrefOff >= len(data) {
		t.Fatalf("startxref offset %d out of range", xrefOff)
	}
	if !bytes.HasPrefix(data[xrefOff:], []byte("xref\n")) {
		t.Fatalf("startxref offset %d does not point at xref table: %q", xrefOff, data[xrefOff:min(len(data), xrefOff+16)])
	}

	// Parse the xref subsection: "xref\n0 N\n" followed by N 20-byte entries.
	xref := string(data[xrefOff:idx])
	lines := strings.SplitN(xref, "\n", 3)
	if len(lines) < 3 {
		t.Fatalf("malformed xref table: %q", xref)
	}
	var first, count int
	if _, err := fmt.Sscanf(lines[1], "%d %d", &first, &count); err != nil {
		t.Fatalf("malformed xref subsection header %q: %v", lines[1], err)
	}
	if first != 0 {
		t.Fatalf("xref first object = %d, want 0", first)
	}
	entries := lines[2]
	if len(entries) < count*20 {
		t.Fatalf("xref entries truncated: %d bytes for %d entries", len(entries), count)
	}
	entries = entries[:count*20]

	parsed := parsedPDF{
		raw:     data,
		objects: make(map[int]string),
		streams: make(map[int][]byte),
	}
	for n := 0; n < count; n++ {
		entry := entries[n*20 : (n+1)*20]
		if len(entry) != 20 || entry[18:20] != " \n" {
			t.Fatalf("xref entry %d has wrong shape: %q", n, entry)
		}
		if n == 0 {
			if string(entry) != "0000000000 65535 f \n" {
				t.Fatalf("free entry = %q", entry)
			}
			continue
		}
		if entry[17] != 'n' {
			t.Fatalf("xref entry %d is not in use: %q", n, entry)
		}
		off, err := strconv.Atoi(strings.TrimSpace(entry[:10]))
		if err != nil {
			t.Fatalf("xref entry %d offset: %v", n, err)
		}
		prefix := fmt.Sprintf("%d 0 obj\n", n)
		if off < 0 || off+len(prefix) > len(data) || string(data[off:off+len(prefix)]) != prefix {
			t.Fatalf("xref offset %d for object %d does not point at %q", off, n, prefix)
		}
		end := bytes.Index(data[off+len(prefix):], []byte("\nendobj"))
		if end < 0 {
			t.Fatalf("object %d has no endobj", n)
		}
		body := data[off+len(prefix) : off+len(prefix)+end]
		parsed.objects[n] = string(body)

		if sIdx := bytes.Index(body, []byte("stream\n")); sIdx >= 0 {
			dict := string(body[:sIdx])
			m := regexp.MustCompile(`/Length (\d+)`).FindStringSubmatch(dict)
			if m == nil {
				t.Fatalf("object %d stream has no /Length: %q", n, dict)
			}
			length, err := strconv.Atoi(m[1])
			if err != nil {
				t.Fatalf("object %d /Length: %v", n, err)
			}
			start := sIdx + len("stream\n")
			if start+length > len(body) {
				t.Fatalf("object %d /Length %d exceeds object body", n, length)
			}
			raw := body[start : start+length]
			if !bytes.HasPrefix(body[start+length:], []byte("\nendstream")) {
				t.Fatalf("object %d stream does not end with endstream after /Length bytes", n)
			}
			if strings.Contains(dict, "/FlateDecode") {
				zr, err := zlib.NewReader(bytes.NewReader(raw))
				if err != nil {
					t.Fatalf("object %d zlib.NewReader: %v", n, err)
				}
				dec, err := io.ReadAll(zr)
				if err != nil {
					t.Fatalf("object %d zlib read: %v", n, err)
				}
				if err := zr.Close(); err != nil {
					t.Fatalf("object %d zlib close: %v", n, err)
				}
				parsed.streams[n] = dec
			}
		}
	}

	// Trailer must carry /Size and /Root.
	trailerIdx := bytes.Index(data[xrefOff:], []byte("trailer\n"))
	if trailerIdx < 0 {
		t.Fatalf("missing trailer")
	}
	trailer := string(data[xrefOff+trailerIdx:])
	if !strings.Contains(trailer, fmt.Sprintf("/Size %d", count)) {
		t.Fatalf("trailer missing /Size %d: %q", count, trailer)
	}
	if !strings.Contains(trailer, "/Root 1 0 R") {
		t.Fatalf("trailer missing /Root: %q", trailer)
	}
	return parsed
}

func TestEncodePDFTwoPages(t *testing.T) {
	page1 := []byte{
		255, 0, 0, 255, // opaque red
		0, 255, 0, 255, // opaque green
		0, 0, 255, 128, // semi-transparent blue -> composited over white
		0, 0, 0, 0, // fully transparent -> white
	}
	page2 := []byte{
		10, 20, 30, 255, // opaque dark
		200, 100, 50, 255, // opaque orange-ish
	}
	data, err := EncodePDF([]Page{
		{Width: 2, Height: 2, Pixels: page1, WidthPt: 100, HeightPt: 200.5},
		{Width: 1, Height: 2, Pixels: page2, WidthPt: 300.25, HeightPt: 150},
	})
	if err != nil {
		t.Fatalf("EncodePDF: %v", err)
	}

	pdf := parsePDF(t, data)
	if got := len(pdf.objects); got != 8 {
		t.Fatalf("object count = %d, want 8 (catalog, pages, 2x(page, content, image))", got)
	}

	// Catalog and page tree.
	if !strings.Contains(pdf.objects[1], "/Type /Catalog") || !strings.Contains(pdf.objects[1], "/Pages 2 0 R") {
		t.Errorf("catalog object = %q", pdf.objects[1])
	}
	if !strings.Contains(pdf.objects[2], "/Type /Pages") ||
		!strings.Contains(pdf.objects[2], "/Kids [3 0 R 6 0 R]") ||
		!strings.Contains(pdf.objects[2], "/Count 2") {
		t.Errorf("pages object = %q", pdf.objects[2])
	}

	// Page 1: 2x2 image, MediaBox 100 x 200.5 pt.
	if !strings.Contains(pdf.objects[3], "/Type /Page") || !strings.Contains(pdf.objects[3], "/Parent 2 0 R") ||
		!strings.Contains(pdf.objects[3], "/MediaBox [0 0 100 200.5]") ||
		!strings.Contains(pdf.objects[3], "/XObject << /Im0 5 0 R >>") ||
		!strings.Contains(pdf.objects[3], "/Contents 4 0 R") {
		t.Errorf("page 1 object = %q", pdf.objects[3])
	}
	if !strings.Contains(pdf.objects[4], "q 100 0 0 200.5 0 0 cm /Im0 Do Q") {
		t.Errorf("page 1 content = %q", pdf.objects[4])
	}
	img1Dict := pdf.objects[5]
	for _, want := range []string{
		"/Type /XObject", "/Subtype /Image", "/Width 2", "/Height 2",
		"/ColorSpace /DeviceRGB", "/BitsPerComponent 8", "/Filter /FlateDecode",
	} {
		if !strings.Contains(img1Dict, want) {
			t.Errorf("image 1 dict missing %q: %q", want, img1Dict)
		}
	}
	wantRGB1 := []byte{
		255, 0, 0, // opaque red
		0, 255, 0, // opaque green
		127, 127, 255, // (0,0,255,128) over white
		255, 255, 255, // transparent over white
	}
	if got := pdf.streams[5]; !bytes.Equal(got, wantRGB1) {
		t.Errorf("image 1 RGB = %v, want %v", got, wantRGB1)
	}

	// Page 2: 1x2 image, MediaBox 300.25 x 150 pt.
	if !strings.Contains(pdf.objects[6], "/MediaBox [0 0 300.25 150]") ||
		!strings.Contains(pdf.objects[6], "/XObject << /Im1 8 0 R >>") ||
		!strings.Contains(pdf.objects[6], "/Contents 7 0 R") {
		t.Errorf("page 2 object = %q", pdf.objects[6])
	}
	if !strings.Contains(pdf.objects[7], "q 300.25 0 0 150 0 0 cm /Im1 Do Q") {
		t.Errorf("page 2 content = %q", pdf.objects[7])
	}
	if !strings.Contains(pdf.objects[8], "/Width 1 /Height 2") {
		t.Errorf("image 2 dict = %q", pdf.objects[8])
	}
	wantRGB2 := []byte{10, 20, 30, 200, 100, 50}
	if got := pdf.streams[8]; !bytes.Equal(got, wantRGB2) {
		t.Errorf("image 2 RGB = %v, want %v", got, wantRGB2)
	}
}

func TestEncodePDFSinglePage(t *testing.T) {
	pixels := []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255} // 3x1
	data, err := EncodePDF([]Page{{Width: 3, Height: 1, Pixels: pixels, WidthPt: 72, HeightPt: 36}})
	if err != nil {
		t.Fatalf("EncodePDF: %v", err)
	}
	pdf := parsePDF(t, data)
	if got := len(pdf.objects); got != 5 {
		t.Fatalf("object count = %d, want 5", got)
	}
	if !strings.Contains(pdf.objects[2], "/Count 1") || !strings.Contains(pdf.objects[2], "/Kids [3 0 R]") {
		t.Errorf("pages object = %q", pdf.objects[2])
	}
	if !strings.Contains(pdf.objects[3], "/MediaBox [0 0 72 36]") {
		t.Errorf("page object = %q", pdf.objects[3])
	}
	if !strings.Contains(pdf.objects[4], "q 72 0 0 36 0 0 cm /Im0 Do Q") {
		t.Errorf("content = %q", pdf.objects[4])
	}
	want := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9}
	if got := pdf.streams[5]; !bytes.Equal(got, want) {
		t.Errorf("RGB = %v, want %v", got, want)
	}
}

func TestEncodePDFInvalidInputs(t *testing.T) {
	valid := Page{Width: 1, Height: 1, Pixels: []byte{1, 2, 3, 255}, WidthPt: 10, HeightPt: 10}
	with := func(mut func(p *Page)) []Page {
		p := valid
		p.Pixels = append([]byte(nil), valid.Pixels...)
		mut(&p)
		return []Page{p}
	}
	cases := []struct {
		name  string
		pages []Page
	}{
		{"no pages", nil},
		{"empty slice", []Page{}},
		{"zero width", with(func(p *Page) { p.Width = 0 })},
		{"negative height", with(func(p *Page) { p.Height = -1 })},
		{"short pixels", with(func(p *Page) { p.Pixels = []byte{1, 2, 3} })},
		{"nil pixels", with(func(p *Page) { p.Pixels = nil })},
		{"zero width pt", with(func(p *Page) { p.WidthPt = 0 })},
		{"negative height pt", with(func(p *Page) { p.HeightPt = -5 })},
		{"NaN width pt", with(func(p *Page) { p.WidthPt = math.NaN() })},
		{"Inf height pt", with(func(p *Page) { p.HeightPt = math.Inf(1) })},
		{"second page invalid", []Page{valid, {Width: 1, Height: 1, Pixels: []byte{1}, WidthPt: 10, HeightPt: 10}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if data, err := EncodePDF(tc.pages); err == nil {
				t.Fatalf("EncodePDF succeeded with %d bytes, want error", len(data))
			}
		})
	}
}

func TestFormatPt(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{72, "72"},
		{200.5, "200.5"},
		{300.25, "300.25"},
		{595.276, "595.28"},
		{841.8898, "841.89"},
		{0.001, "0.01"},
	}
	for _, tc := range cases {
		if got := formatPt(tc.in); got != tc.want {
			t.Errorf("formatPt(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPDFWriterStreamsSameDocumentAsEncodePDF(t *testing.T) {
	page1 := []byte{255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 255, 255, 255, 255, 255}
	page2 := []byte{10, 20, 30, 255}
	var buf bytes.Buffer
	w, err := NewPDF(&buf, 100, 200.5)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.AddPage(2, 2, page1); err != nil {
		t.Fatal(err)
	}
	if err := w.AddPage(1, 1, page2); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	direct, err := EncodePDF([]Page{
		{Width: 2, Height: 2, Pixels: page1, WidthPt: 100, HeightPt: 200.5},
		{Width: 1, Height: 1, Pixels: page2, WidthPt: 100, HeightPt: 200.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), direct) {
		t.Fatal("streamed PDF differs from EncodePDF output")
	}
	pdf := parsePDF(t, buf.Bytes())
	if len(pdf.objects) != 8 || !strings.Contains(pdf.objects[2], "/Count 2") {
		t.Fatalf("streamed PDF objects = %d", len(pdf.objects))
	}
	if err := w.AddPage(1, 1, page2); err == nil {
		t.Fatal("AddPage after Close succeeded")
	}
	if _, err := NewPDF(&buf, 0, 10); err == nil {
		t.Fatal("NewPDF accepted zero page size")
	}
}
