//go:build ignore

// gen_ico_from_logo generates a crisp multi-size PNG-in-ICO Windows icon
// (16, 24, 32, 48, 64, 128, 256 px) from the official assets/logo.png using
// only the Go standard library (premultiplied-alpha separable scaled
// Catmull-Rom resampling — zero external dependencies).
//
// Usage:
//
//	go run ./scripts/gen_ico_from_logo.go
//	go run ./scripts/gen_ico_from_logo.go -in assets/logo.png -out assets/icons/si-voice.ico
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

var iconSizes = []int{16, 24, 32, 48, 64, 128, 256}

type fPixel struct {
	r, g, b, a float64 // premultiplied RGBA in [0, 1]
}

func main() {
	inPath := flag.String("in", "assets/logo.png", "path to source PNG logo")
	outPath := flag.String("out", "assets/icons/si-voice.ico", "path to output multi-size .ico file")
	previewPath := flag.String("preview", "", "optional path to write a visual dark/light taskbar preview PNG")
	flag.Parse()

	if err := run(*inPath, *outPath, *previewPath); err != nil {
		fmt.Fprintf(os.Stderr, "gen_ico_from_logo: %v\n", err)
		os.Exit(1)
	}
}

func run(inPath, outPath, previewPath string) error {
	f, err := os.Open(inPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", inPath, err)
	}
	defer f.Close()

	srcImg, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("decode png %s: %w", inPath, err)
	}

	sq := toPremulSquare(srcImg)
	srcDim := sq.size

	frames := make([][]byte, 0, len(iconSizes))
	rendered := make([]*image.NRGBA, 0, len(iconSizes))
	enc := png.Encoder{CompressionLevel: png.BestCompression}

	for _, sz := range iconSizes {
		dst := resizeCatmullRom(sq, sz)
		rendered = append(rendered, dst)

		var buf bytes.Buffer
		if err := enc.Encode(&buf, dst); err != nil {
			return fmt.Errorf("encode %dx%d png: %w", sz, sz, err)
		}
		frames = append(frames, buf.Bytes())
	}

	icoBytes := buildICO(iconSizes, frames)
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(outPath), err)
	}
	tmp := outPath + ".tmp"
	if err := os.WriteFile(tmp, icoBytes, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, outPath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename %s -> %s: %w", tmp, outPath, err)
	}

	if previewPath != "" {
		if err := writePreviewSheet(previewPath, rendered); err != nil {
			return fmt.Errorf("write preview %s: %w", previewPath, err)
		}
	}

	fmt.Printf("gen_ico_from_logo: %s (%dx%d) -> %s (%d bytes, %d PNG frames: %v)\n",
		inPath, srcDim, srcDim, outPath, len(icoBytes), len(frames), iconSizes)
	return nil
}

type squareBuf struct {
	size int
	pix  []fPixel
}

// toPremulSquare converts any image.Image into a square premultiplied float64 buffer.
// Non-square images are centered transparently inside a max(w, h) square.
func toPremulSquare(img image.Image) squareBuf {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dim := w
	if h > dim {
		dim = h
	}
	offX := (dim - w) / 2
	offY := (dim - h) / 2

	buf := squareBuf{
		size: dim,
		pix:  make([]fPixel, dim*dim),
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			a := float64(c.A) / 255.0
			buf.pix[(y+offY)*dim+(x+offX)] = fPixel{
				r: (float64(c.R) / 255.0) * a,
				g: (float64(c.G) / 255.0) * a,
				b: (float64(c.B) / 255.0) * a,
				a: a,
			}
		}
	}
	return buf
}

// catmullRom evaluates the cubic Catmull-Rom spline kernel (a = -0.5).
func catmullRom(x float64) float64 {
	x = math.Abs(x)
	if x < 1.0 {
		return (1.5*x-2.5)*x*x + 1.0
	}
	if x < 2.0 {
		return ((-0.5*x+2.5)*x-4.0)*x + 2.0
	}
	return 0.0
}

// resizeCatmullRom performs 2-pass separable scaled Catmull-Rom resampling in
// premultiplied RGBA space, avoiding aliasing on large downscale ratios and
// preventing dark fringes along transparent icon edges.
func resizeCatmullRom(src squareBuf, dstSize int) *image.NRGBA {
	srcSize := src.size
	scale := float64(srcSize) / float64(dstSize)
	filterScale := scale
	if filterScale < 1.0 {
		filterScale = 1.0
	}
	radius := 2.0 * filterScale

	type tap struct {
		idx int
		w   float64
	}
	buildTaps := func(dstN, srcN int) [][]tap {
		taps := make([][]tap, dstN)
		for i := 0; i < dstN; i++ {
			center := (float64(i)+0.5)*scale - 0.5
			left := int(math.Floor(center - radius))
			right := int(math.Ceil(center + radius))
			if left < 0 {
				left = 0
			}
			if right >= srcN {
				right = srcN - 1
			}
			row := make([]tap, 0, right-left+1)
			sum := 0.0
			for j := left; j <= right; j++ {
				w := catmullRom((float64(j) - center) / filterScale)
				if w != 0 {
					row = append(row, tap{idx: j, w: w})
					sum += w
				}
			}
			if sum != 0 {
				inv := 1.0 / sum
				for k := range row {
					row[k].w *= inv
				}
			}
			taps[i] = row
		}
		return taps
	}

	xTaps := buildTaps(dstSize, srcSize)
	yTaps := buildTaps(dstSize, srcSize)

	// Pass 1: Horizontal (srcSize x srcSize -> dstSize x srcSize)
	tmp := make([]fPixel, dstSize*srcSize)
	for y := 0; y < srcSize; y++ {
		srcRow := src.pix[y*srcSize:]
		tmpRow := tmp[y*dstSize:]
		for x := 0; x < dstSize; x++ {
			var acc fPixel
			for _, t := range xTaps[x] {
				p := srcRow[t.idx]
				acc.r += p.r * t.w
				acc.g += p.g * t.w
				acc.b += p.b * t.w
				acc.a += p.a * t.w
			}
			tmpRow[x] = acc
		}
	}

	// Pass 2: Vertical (dstSize x srcSize -> dstSize x dstSize)
	out := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))
	for y := 0; y < dstSize; y++ {
		yt := yTaps[y]
		for x := 0; x < dstSize; x++ {
			var acc fPixel
			for _, t := range yt {
				p := tmp[t.idx*dstSize+x]
				acc.r += p.r * t.w
				acc.g += p.g * t.w
				acc.b += p.b * t.w
				acc.a += p.a * t.w
			}
			a := clamp01(acc.a)
			var r, g, b float64
			if a > 1e-6 {
				r = clamp01(acc.r / a)
				g = clamp01(acc.g / a)
				b = clamp01(acc.b / a)
			}
			out.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(r * 255.0)),
				G: uint8(math.Round(g * 255.0)),
				B: uint8(math.Round(b * 255.0)),
				A: uint8(math.Round(a * 255.0)),
			})
		}
	}
	return out
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func buildICO(sizes []int, frames [][]byte) []byte {
	var buf bytes.Buffer
	count := len(sizes)

	// ICONDIR (6 bytes)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))     // idReserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))     // idType (1 = ICO)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(count)) // idCount

	// ICONDIRENTRY table (16 bytes each)
	offset := uint32(6 + count*16)
	for i, sz := range sizes {
		w := uint8(sz)
		h := uint8(sz)
		if sz >= 256 {
			w = 0
			h = 0
		}
		buf.WriteByte(w)                                                   // bWidth
		buf.WriteByte(h)                                                   // bHeight
		buf.WriteByte(0)                                                   // bColorCount
		buf.WriteByte(0)                                                   // bReserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))             // wPlanes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))            // wBitCount
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(frames[i]))) // dwBytesInRes
		_ = binary.Write(&buf, binary.LittleEndian, offset)                // dwImageOffset
		offset += uint32(len(frames[i]))
	}

	for _, f := range frames {
		buf.Write(f)
	}
	return buf.Bytes()
}

func writePreviewSheet(path string, imgs []*image.NRGBA) error {
	pad := 20
	totalW := pad
	for _, im := range imgs {
		totalW += im.Bounds().Dx() + pad
	}
	rowH := 256 + 2*pad
	sheet := image.NewNRGBA(image.Rect(0, 0, totalW, rowH*2))

	// Top strip: Windows 11 Dark Taskbar (#1C1C1C), Bottom strip: Light Taskbar (#F3F3F3)
	darkBG := color.NRGBA{R: 0x1C, G: 0x1C, B: 0x1C, A: 0xFF}
	lightBG := color.NRGBA{R: 0xF3, G: 0xF3, B: 0xF3, A: 0xFF}
	for y := 0; y < rowH*2; y++ {
		bg := darkBG
		if y >= rowH {
			bg = lightBG
		}
		for x := 0; x < totalW; x++ {
			sheet.SetNRGBA(x, y, bg)
		}
	}

	composite := func(dst *image.NRGBA, src *image.NRGBA, ox, oy int) {
		b := src.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				sc := src.NRGBAAt(x, y)
				if sc.A == 0 {
					continue
				}
				dc := dst.NRGBAAt(ox+x, oy+y)
				sa := float64(sc.A) / 255.0
				da := 1.0 - sa
				dst.SetNRGBA(ox+x, oy+y, color.NRGBA{
					R: uint8(math.Round(float64(sc.R)*sa + float64(dc.R)*da)),
					G: uint8(math.Round(float64(sc.G)*sa + float64(dc.G)*da)),
					B: uint8(math.Round(float64(sc.B)*sa + float64(dc.B)*da)),
					A: 0xFF,
				})
			}
		}
	}

	x := pad
	for _, im := range imgs {
		sz := im.Bounds().Dx()
		yOff := (rowH - sz) / 2
		composite(sheet, im, x, yOff)
		composite(sheet, im, x, rowH+yOff)
		x += sz + pad
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, sheet)
}
