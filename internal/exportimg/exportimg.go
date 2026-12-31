// Package exportimg encodes tightly packed RGBA raster images as PNG and PDF.
package exportimg

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"
)

// EncodePNG encodes tightly packed, top-down RGBA pixels (len == width*height*4) as PNG.
func EncodePNG(width, height int, rgba []byte) ([]byte, error) {
	if err := validateRGBA(width, height, rgba); err != nil {
		return nil, err
	}
	img := &image.NRGBA{
		Pix:    rgba,
		Stride: width * 4,
		Rect:   image.Rect(0, 0, width, height),
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("exportimg: encode png: %w", err)
	}
	return buf.Bytes(), nil
}

// Page is one PDF page whose raster image fills the page.
type Page struct {
	Width, Height     int     // image pixel dimensions (positive)
	Pixels            []byte  // tightly packed top-down RGBA, len == Width*Height*4
	WidthPt, HeightPt float64 // PDF page size in points (positive)
}

// EncodePDF writes a valid PDF document with one image per page (pages must be non-empty).
func EncodePDF(pages []Page) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New("exportimg: pdf needs at least one page")
	}
	first := pages[0]
	for i, p := range pages {
		if err := validatePage(p); err != nil {
			return nil, fmt.Errorf("exportimg: page %d: %w", i+1, err)
		}
	}
	var buf bytes.Buffer
	pdf, err := NewPDF(&buf, first.WidthPt, first.HeightPt)
	if err != nil {
		return nil, err
	}
	for i, p := range pages {
		if err := pdf.addPage(p.Width, p.Height, p.Pixels, p.WidthPt, p.HeightPt); err != nil {
			return nil, fmt.Errorf("exportimg: page %d: %w", i+1, err)
		}
	}
	if err := pdf.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// PDFWriter streams a PDF document whose pages are full-page raster images.
// Only compressed image data is buffered, so long documents do not need every
// page's pixels in memory at once. Object numbering: 1 is the catalog, 2 is
// the page tree, and for page i (0-based) the page is 3+3i, its content
// stream is 4+3i and its image XObject is 5+3i.
type PDFWriter struct {
	w        io.Writer
	n        int64
	widthPt  float64
	heightPt float64
	offsets  []int64
	pages    int
	err      error
	closed   bool
}

// NewPDF starts a PDF document with the given page size in points.
func NewPDF(w io.Writer, widthPt, heightPt float64) (*PDFWriter, error) {
	if w == nil {
		return nil, errors.New("exportimg: pdf writer is nil")
	}
	if !isPositiveFinite(widthPt) || !isPositiveFinite(heightPt) {
		return nil, fmt.Errorf("exportimg: page size must be positive and finite, got %v x %v pt", widthPt, heightPt)
	}
	p := &PDFWriter{w: w, widthPt: widthPt, heightPt: heightPt, offsets: make([]int64, 3)}
	p.writeString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	p.beginObj(1)
	p.writeString("<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	return p, p.err
}

func (p *PDFWriter) writeString(s string) { p.write([]byte(s)) }

func (p *PDFWriter) write(data []byte) {
	if p.err != nil {
		return
	}
	n, err := p.w.Write(data)
	p.n += int64(n)
	if err != nil {
		p.err = err
	}
}

func (p *PDFWriter) setOffset(id int) {
	for len(p.offsets) <= id {
		p.offsets = append(p.offsets, -1)
	}
	p.offsets[id] = p.n
}

func (p *PDFWriter) beginObj(id int) {
	p.setOffset(id)
	p.writeString(fmt.Sprintf("%d 0 obj\n", id))
}

// AddPage appends one page whose image fills the whole page.
func (p *PDFWriter) AddPage(width, height int, rgba []byte) error {
	return p.addPage(width, height, rgba, p.widthPt, p.heightPt)
}

func (p *PDFWriter) addPage(width, height int, rgba []byte, widthPt, heightPt float64) error {
	if p.closed {
		return errors.New("exportimg: pdf already closed")
	}
	if p.err != nil {
		return p.err
	}
	if err := validateRGBA(width, height, rgba); err != nil {
		return err
	}
	if !isPositiveFinite(widthPt) || !isPositiveFinite(heightPt) {
		return fmt.Errorf("page size must be positive and finite, got %v x %v pt", widthPt, heightPt)
	}
	i := p.pages
	name := "Im" + strconv.Itoa(i)
	w, h := formatPt(widthPt), formatPt(heightPt)
	pageObj, contentObj, imageObj := 3+3*i, 4+3*i, 5+3*i

	p.beginObj(pageObj)
	p.writeString(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] "+
		"/Resources << /XObject << /%s %d 0 R >> >> /Contents %d 0 R >>\nendobj\n",
		w, h, name, imageObj, contentObj))

	// Content stream: scale the unit square to the full page and paint the image.
	content := fmt.Sprintf("q %s 0 0 %s 0 0 cm /%s Do Q", w, h, name)
	p.beginObj(contentObj)
	p.writeString(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content))

	compressed, err := deflate(toRGB(rgba))
	if err != nil {
		p.err = err
		return err
	}
	p.beginObj(imageObj)
	p.writeString(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d "+
		"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n",
		width, height, len(compressed)))
	p.write(compressed)
	p.writeString("\nendstream\nendobj\n")
	p.pages++
	return p.err
}

// Close writes the page tree, cross-reference table and trailer.
func (p *PDFWriter) Close() error {
	if p.closed {
		return p.err
	}
	p.closed = true
	if p.err != nil {
		return p.err
	}
	if p.pages == 0 {
		p.err = errors.New("exportimg: pdf needs at least one page")
		return p.err
	}
	p.beginObj(2)
	p.writeString("<< /Type /Pages /Kids [")
	for i := 0; i < p.pages; i++ {
		if i > 0 {
			p.writeString(" ")
		}
		p.writeString(fmt.Sprintf("%d 0 R", 3+3*i))
	}
	p.writeString(fmt.Sprintf("] /Count %d >>\nendobj\n", p.pages))

	numObjs := 2 + 3*p.pages
	xrefOffset := p.n
	p.writeString(fmt.Sprintf("xref\n0 %d\n", numObjs+1))
	// Each xref entry is exactly 20 bytes, including the trailing space and newline.
	p.writeString("0000000000 65535 f \n")
	for n := 1; n <= numObjs; n++ {
		if n >= len(p.offsets) || p.offsets[n] < 0 {
			p.err = fmt.Errorf("exportimg: missing offset for object %d", n)
			return p.err
		}
		p.writeString(fmt.Sprintf("%010d 00000 n \n", p.offsets[n]))
	}
	p.writeString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", numObjs+1, xrefOffset))
	return p.err
}

func validatePage(p Page) error {
	if err := validateRGBA(p.Width, p.Height, p.Pixels); err != nil {
		return err
	}
	if !isPositiveFinite(p.WidthPt) || !isPositiveFinite(p.HeightPt) {
		return fmt.Errorf("page size must be positive and finite, got %v x %v pt", p.WidthPt, p.HeightPt)
	}
	return nil
}

func validateRGBA(width, height int, rgba []byte) error {
	if width <= 0 || height <= 0 {
		return fmt.Errorf("exportimg: invalid image dimensions %dx%d", width, height)
	}
	if want := int64(width) * int64(height) * 4; int64(len(rgba)) != want {
		return fmt.Errorf("exportimg: pixel buffer has %d bytes, want %d for %dx%d RGBA", len(rgba), want, width, height)
	}
	return nil
}

func isPositiveFinite(v float64) bool {
	return v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v)
}

// formatPt formats a PDF point dimension with up to two decimals and no
// trailing zeros. Tiny positive sizes are clamped so the result is never zero.
func formatPt(v float64) string {
	if v < 0.005 {
		return "0.01"
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

// toRGB converts tightly packed RGBA pixels to packed RGB rows. Alpha is
// dropped; any pixel with alpha < 255 is composited over white so transparent
// pixels do not turn black in the PDF image.
func toRGB(rgba []byte) []byte {
	rgb := make([]byte, 0, len(rgba)/4*3)
	for i := 0; i+3 < len(rgba); i += 4 {
		r, g, b, a := rgba[i], rgba[i+1], rgba[i+2], rgba[i+3]
		if a == 255 {
			rgb = append(rgb, r, g, b)
			continue
		}
		rgb = append(rgb, overWhite(r, a), overWhite(g, a), overWhite(b, a))
	}
	return rgb
}

// overWhite composites one color channel c with alpha a over white (255),
// rounding to the nearest 8-bit value.
func overWhite(c, a byte) byte {
	return byte((uint32(c)*uint32(a) + 255*uint32(255-a) + 127) / 255)
}

func deflate(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
