// Package exportimg encodes tightly packed RGBA raster images as PNG and PDF.
package exportimg

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"image/png"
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
	for i, p := range pages {
		if err := validateRGBA(p.Width, p.Height, p.Pixels); err != nil {
			return nil, fmt.Errorf("exportimg: page %d: %w", i+1, err)
		}
		if !isPositiveFinite(p.WidthPt) || !isPositiveFinite(p.HeightPt) {
			return nil, fmt.Errorf("exportimg: page %d: page size must be positive and finite, got %v x %v pt",
				i+1, p.WidthPt, p.HeightPt)
		}
	}

	// Object numbering:
	//   1: catalog, 2: page tree
	//   for page i (0-based): page = 3+3i, content stream = 4+3i, image XObject = 5+3i.
	const catalogObj, pagesObj, firstPageObj = 1, 2, 3
	pageObj := func(i int) int { return firstPageObj + 3*i }
	contentObj := func(i int) int { return firstPageObj + 3*i + 1 }
	imageObj := func(i int) int { return firstPageObj + 3*i + 2 }
	numObjs := 2 + 3*len(pages)

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	// offsets[n] is the byte offset of object n, recorded as each object starts.
	offsets := make([]int, numObjs+1)
	beginObj := func(n int) {
		offsets[n] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", n)
	}

	beginObj(catalogObj)
	fmt.Fprintf(&buf, "<< /Type /Catalog /Pages %d 0 R >>\nendobj\n", pagesObj)

	beginObj(pagesObj)
	buf.WriteString("<< /Type /Pages /Kids [")
	for i := range pages {
		if i > 0 {
			buf.WriteByte(' ')
		}
		fmt.Fprintf(&buf, "%d 0 R", pageObj(i))
	}
	fmt.Fprintf(&buf, "] /Count %d >>\nendobj\n", len(pages))

	for i, p := range pages {
		name := "Im" + strconv.Itoa(i)
		w, h := formatPt(p.WidthPt), formatPt(p.HeightPt)

		beginObj(pageObj(i))
		fmt.Fprintf(&buf, "<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] "+
			"/Resources << /XObject << /%s %d 0 R >> >> /Contents %d 0 R >>\nendobj\n",
			pagesObj, w, h, name, imageObj(i), contentObj(i))

		// Content stream: scale the unit square to the full page and paint the image.
		content := fmt.Sprintf("q %s 0 0 %s 0 0 cm /%s Do Q", w, h, name)
		beginObj(contentObj(i))
		fmt.Fprintf(&buf, "<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content)

		compressed, err := deflate(toRGB(p.Pixels))
		if err != nil {
			return nil, fmt.Errorf("exportimg: page %d: compress image: %w", i+1, err)
		}
		beginObj(imageObj(i))
		fmt.Fprintf(&buf, "<< /Type /XObject /Subtype /Image /Width %d /Height %d "+
			"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n",
			p.Width, p.Height, len(compressed))
		buf.Write(compressed)
		buf.WriteString("\nendstream\nendobj\n")
	}

	xrefOffset := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", numObjs+1)
	// Each xref entry is exactly 20 bytes, including the trailing space and newline.
	buf.WriteString("0000000000 65535 f \n")
	for n := 1; n <= numObjs; n++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[n])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		numObjs+1, catalogObj, xrefOffset)
	return buf.Bytes(), nil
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
