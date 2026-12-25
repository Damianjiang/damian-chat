package main

import (
	"bytes"
	"compress/zlib"
	"crypto/rand"
	"encoding/hex"
	"hash/crc32"
	"io"
	"math"
)

func randomInt(n int) int {
	if n <= 0 {
		return 0
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	return int(uint32(b[0])|uint32(b[1])<<8|uint32(b[2])<<16|uint32(b[3])<<24) % n
}

func randomIntRange(min, max int) int {
	if max < min {
		return min
	}
	return min + randomInt(max-min+1)
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randomJitter(amp float64) float64 {
	return (float64(randomInt(2001)) - 1000) / 1000.0 * amp
}

type raster struct {
	w, h int
	px   []byte
}

func newRaster(w, h int) *raster {
	return &raster{w: w, h: h, px: make([]byte, w*h*4)}
}

func newRasterRGBA(w, h int, rgba []byte) *raster {
	return &raster{w: w, h: h, px: rgba}
}

func (r *raster) fillRect(x, y, w, h float64, rr, gg, bb byte, alpha float64) {
	x0 := int(math.Max(0, math.Ceil(x)))
	x1 := int(math.Min(float64(r.w-1), float64(int(x+w))-1))
	y0 := int(math.Max(0, math.Ceil(y)))
	y1 := int(math.Min(float64(r.h-1), float64(int(y+h))-1))
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			r.blend(px, py, rr, gg, bb, alpha)
		}
	}
}

func (r *raster) verticalGradient(top, bottom [3]byte) {
	for y := 0; y < r.h; y++ {
		t := 0.0
		if r.h > 1 {
			t = float64(y) / float64(r.h-1)
		}
		rr := byte(float64(top[0]) + (float64(bottom[0])-float64(top[0]))*t)
		gg := byte(float64(top[1]) + (float64(bottom[1])-float64(top[1]))*t)
		bb := byte(float64(top[2]) + (float64(bottom[2])-float64(top[2]))*t)
		for x := 0; x < r.w; x++ {
			r.setOpaque(x, y, rr, gg, bb)
		}
	}
}

func (r *raster) softBlob(cx, cy, radius float64, rr, gg, bb byte, alpha float64) {
	if alpha <= 0 {
		return
	}
	x0 := int(math.Max(0, float64(int(cx-radius))))
	x1 := int(math.Min(float64(r.w-1), float64(int(cx+radius))))
	y0 := int(math.Max(0, float64(int(cy-radius))))
	y1 := int(math.Min(float64(r.h-1), float64(int(cy+radius))))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			d := math.Sqrt(dx*dx + dy*dy)
			if d >= radius {
				continue
			}
			a := alpha * (1 - d/radius)
			r.blend(x, y, rr, gg, bb, a)
		}
	}
}

func (r *raster) fillCircle(cx, cy, radius float64, rr, gg, bb byte, alpha float64) {
	x0 := int(math.Max(0, float64(int(cx-radius-1))))
	x1 := int(math.Min(float64(r.w-1), float64(int(cx+radius+1))))
	y0 := int(math.Max(0, float64(int(cy-radius-1))))
	y1 := int(math.Min(float64(r.h-1), float64(int(cy+radius+1))))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			d := math.Sqrt(dx*dx + dy*dy)
			if d <= radius {
				r.blend(x, y, rr, gg, bb, alpha)
			}
		}
	}
}

func (r *raster) fillRoundRect(x, y, w, h, rad float64, rr, gg, bb byte, alpha float64) {
	r.sdfRoundRect(x, y, w, h, rad, func(px, py int, sdf float64) {
		if sdf <= 0 {
			r.blend(px, py, rr, gg, bb, alpha)
		}
	})
}

// copyRoundRectFrom 把 src 中以 (x,y) 为左上角的 w×h 区域按圆角矩形形状复制到当前画布（左上角 0,0），
// 圆角之外的像素保持透明。用于从底图裁出与缺口同形状的拼块。
func (r *raster) copyRoundRectFrom(src *raster, x, y, w, h int, rad float64) {
	r.sdfRoundRect(0, 0, float64(w), float64(h), rad, func(px, py int, sdf float64) {
		if sdf > 0 {
			return
		}
		sx, sy := x+px, y+py
		if sx < 0 || sy < 0 || sx >= src.w || sy >= src.h {
			return
		}
		si := (sy*src.w + sx) * 4
		di := (py*r.w + px) * 4
		copy(r.px[di:di+4], src.px[si:si+4])
		r.px[di+3] = 255
	})
}

func (r *raster) strokeRoundRect(x, y, w, h, rad, thick float64, rr, gg, bb byte, alpha float64) {
	half := thick / 2
	r.sdfRoundRect(x, y, w, h, rad, func(px, py int, sdf float64) {
		if math.Abs(sdf) <= half {
			r.blend(px, py, rr, gg, bb, alpha)
		}
	})
}

func (r *raster) line(ax, ay, bx, by, thick float64, rr, gg, bb byte, alpha float64) {
	half := thick / 2
	px0 := int(math.Max(0, math.Min(ax, bx)-half-1))
	px1 := int(math.Min(float64(r.w-1), math.Max(ax, bx)+half+1))
	py0 := int(math.Max(0, math.Min(ay, by)-half-1))
	py1 := int(math.Min(float64(r.h-1), math.Max(ay, by)+half+1))
	for y := py0; y <= py1; y++ {
		for x := px0; x <= px1; x++ {
			d := distanceToSegment(float64(x)+0.5, float64(y)+0.5, ax, ay, bx, by)
			if d <= half {
				r.blend(x, y, rr, gg, bb, alpha)
			}
		}
	}
}

func (r *raster) noise(count int, rr, gg, bb byte, alpha float64) {
	for i := 0; i < count; i++ {
		r.blend(randomInt(r.w), randomInt(r.h), rr, gg, bb, alpha)
	}
}

func (r *raster) toPng() []byte { return encodePng(r.w, r.h, r.px) }

func (r *raster) sdfRoundRect(x, y, w, h, rad float64, plot func(px, py int, sdf float64)) {
	cx := x + w/2
	cy := y + h/2
	hw := w/2 - rad
	hh := h/2 - rad
	x0 := int(math.Max(0, float64(int(x)-1)))
	x1 := int(math.Min(float64(r.w-1), float64(int(x+w)+1)))
	y0 := int(math.Max(0, float64(int(y)-1)))
	y1 := int(math.Min(float64(r.h-1), float64(int(y+h)+1)))
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			dx := math.Abs(float64(px)+0.5-cx) - hw
			dy := math.Abs(float64(py)+0.5-cy) - hh
			ox := math.Max(dx, 0)
			oy := math.Max(dy, 0)
			sdf := math.Sqrt(ox*ox+oy*oy) + math.Min(math.Max(dx, dy), 0) - rad
			plot(px, py, sdf)
		}
	}
}

func distanceToSegment(px, py, ax, ay, bx, by float64) float64 {
	abx := bx - ax
	aby := by - ay
	len2 := abx*abx + aby*aby
	var t float64
	if len2 <= 0 {
		t = 0
	} else {
		t = ((px-ax)*abx + (py-ay)*aby) / len2
		t = math.Max(0, math.Min(1, t))
	}
	dx := px - (ax + abx*t)
	dy := py - (ay + aby*t)
	return math.Sqrt(dx*dx + dy*dy)
}

func (r *raster) setOpaque(x, y int, rr, gg, bb byte) {
	i := (y*r.w + x) * 4
	r.px[i] = rr
	r.px[i+1] = gg
	r.px[i+2] = bb
	r.px[i+3] = 255
}

func (r *raster) blend(x, y int, rr, gg, bb byte, alpha float64) {
	if x < 0 || y < 0 || x >= r.w || y >= r.h || alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	i := (y*r.w + x) * 4
	inv := 1 - alpha
	r.px[i] = byte(float64(rr)*alpha + float64(r.px[i])*inv)
	r.px[i+1] = byte(float64(gg)*alpha + float64(r.px[i+1])*inv)
	r.px[i+2] = byte(float64(bb)*alpha + float64(r.px[i+2])*inv)
	r.px[i+3] = 255
}

var pngFileSignature = [8]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}

func writeBe32(buf []byte, offset int, value uint32) {
	buf[offset] = byte(value >> 24)
	buf[offset+1] = byte(value >> 16)
	buf[offset+2] = byte(value >> 8)
	buf[offset+3] = byte(value)
}

func encodePng(width, height int, rgba []byte) []byte {
	var buf bytes.Buffer
	buf.Write(pngFileSignature[:])

	ihdr := make([]byte, 13)
	writeBe32(ihdr, 0, uint32(width))
	writeBe32(ihdr, 4, uint32(height))
	ihdr[8] = 8
	ihdr[9] = 6
	ihdr[10] = 0
	ihdr[11] = 0
	ihdr[12] = 0
	writePngChunk(&buf, "IHDR", ihdr)

	stride := width * 4
	raw := make([]byte, (stride+1)*height)
	for y := 0; y < height; y++ {
		copy(raw[y*(stride+1)+1:], rgba[y*stride:(y+1)*stride])
	}
	var zbuf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&zbuf, zlib.BestSpeed)
	if zw != nil {
		_, _ = zw.Write(raw)
		_ = zw.Close()
	}
	writePngChunk(&buf, "IDAT", zbuf.Bytes())

	writePngChunk(&buf, "IEND", nil)
	return buf.Bytes()
}

func writePngChunk(buf *bytes.Buffer, typ string, data []byte) {
	typeBytes := []byte(typ)
	lenBuf := make([]byte, 4)
	writeBe32(lenBuf, 0, uint32(len(data)))
	buf.Write(lenBuf)
	buf.Write(typeBytes)
	buf.Write(data)
	crcInput := append(append([]byte{}, typeBytes...), data...)
	crc := make([]byte, 4)
	writeBe32(crc, 0, crc32.ChecksumIEEE(crcInput))
	buf.Write(crc)
}

func decodePng(png []byte) (width, height int, rgba []byte, ok bool) {
	width, height = 0, 0
	rgba = nil
	if len(png) < 57 || len(png) > 1024*1024 {
		return 0, 0, nil, false
	}
	if !bytes.Equal(png[:8], pngFileSignature[:]) {
		return 0, 0, nil, false
	}

	typ, ihdr, next, valid := readPngChunk(png, 8)
	if !valid || typ != "IHDR" || len(ihdr) != 13 {
		return 0, 0, nil, false
	}
	width = int(ihdr[0])<<24 | int(ihdr[1])<<16 | int(ihdr[2])<<8 | int(ihdr[3])
	height = int(ihdr[4])<<24 | int(ihdr[5])<<16 | int(ihdr[6])<<8 | int(ihdr[7])
	depth := ihdr[8]
	colorType := ihdr[9]
	compression := ihdr[10]
	filterMethod := ihdr[11]
	interlace := ihdr[12]
	if depth != 8 || compression != 0 || filterMethod != 0 || interlace != 0 {
		return 0, 0, nil, false
	}
	if colorType != 2 && colorType != 6 {
		return 0, 0, nil, false
	}
	if width < 8 || width > 2000 || height < 8 || height > 1200 {
		return 0, 0, nil, false
	}

	bpp := 3
	if colorType == 6 {
		bpp = 4
	}

	var idat [][]byte
	pos := next
	for pos < len(png) {
		t, data, n, v := readPngChunk(png, pos)
		if !v {
			return 0, 0, nil, false
		}
		if t == "IDAT" {
			idat = append(idat, data)
		} else if t == "IEND" {
			break
		}
		pos = n
	}
	if len(idat) == 0 {
		return 0, 0, nil, false
	}

	var idatBuf bytes.Buffer
	for _, d := range idat {
		idatBuf.Write(d)
	}
	zr, err := zlib.NewReader(&idatBuf)
	if err != nil {
		return 0, 0, nil, false
	}
	defer zr.Close()

	stride := width * bpp
	expected := (stride + 1) * height
	raw := make([]byte, expected)
	if _, err := io.ReadFull(zr, raw); err != nil {
		return 0, 0, nil, false
	}
	extra := make([]byte, 1)
	if n, _ := zr.Read(extra); n > 0 {
		return 0, 0, nil, false
	}

	defiltered := make([]byte, stride*height)
	for y := 0; y < height; y++ {
		filter := raw[y*(stride+1)]
		if filter > 4 {
			return 0, 0, nil, false
		}
		rowStart := y*(stride+1) + 1
		outStart := y * stride
		for i := 0; i < stride; i++ {
			x := raw[rowStart+i]
			var a, b, c byte
			if i >= bpp {
				a = defiltered[outStart+i-bpp]
			}
			if y > 0 {
				b = defiltered[outStart+i-stride]
			}
			if i >= bpp && y > 0 {
				c = defiltered[outStart+i-bpp-stride]
			}
			switch filter {
			case 0:
				defiltered[outStart+i] = x
			case 1:
				defiltered[outStart+i] = x + a
			case 2:
				defiltered[outStart+i] = x + b
			case 3:
				defiltered[outStart+i] = x + (a+b)/2
			case 4:
				defiltered[outStart+i] = x + byte(paeth(int(a), int(b), int(c)))
			}
		}
	}

	if colorType == 6 {
		return width, height, defiltered, true
	}
	rgba = make([]byte, width*height*4)
	for i := 0; i < width*height; i++ {
		rgba[i*4] = defiltered[i*3]
		rgba[i*4+1] = defiltered[i*3+1]
		rgba[i*4+2] = defiltered[i*3+2]
		rgba[i*4+3] = 255
	}
	return width, height, rgba, true
}

func paeth(a, b, c int) int {
	p := a + b - c
	pa := intAbs(p - a)
	pb := intAbs(p - b)
	pc := intAbs(p - c)
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func intAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func readPngChunk(png []byte, offset int) (typ string, data []byte, next int, ok bool) {
	if offset+8 > len(png) {
		return "", nil, offset, false
	}
	length := int(png[offset])<<24 | int(png[offset+1])<<16 | int(png[offset+2])<<8 | int(png[offset+3])
	if length < 0 || offset+12+length > len(png) {
		return "", nil, offset, false
	}
	typ = string(png[offset+4 : offset+8])
	data = png[offset+8 : offset+8+length]
	next = offset + 12 + length
	return typ, data, next, true
}

// 每个字形：若干折线段，点对 [x0,y0,x1,y1,...]，坐标系 20 宽 × 26 高，y 向下。
var strokeGlyphs = map[rune][][]int{
	'A': {{2, 26, 10, 0, 18, 26}, {6, 17, 14, 17}},
	'B': {{2, 0, 2, 26}, {2, 0, 12, 0, 17, 2, 17, 10, 12, 12, 2, 12}, {2, 12, 13, 12, 18, 14, 18, 24, 13, 26, 2, 26}},
	'C': {{17, 4, 13, 1, 7, 1, 2, 5, 2, 21, 7, 25, 13, 25, 17, 22}},
	'D': {{2, 0, 2, 26}, {2, 0, 10, 0, 17, 5, 17, 21, 10, 26, 2, 26}},
	'E': {{17, 1, 2, 1, 2, 25, 17, 25}, {2, 13, 13, 13}},
	'F': {{17, 1, 2, 1, 2, 25}, {2, 13, 12, 13}},
	'G': {{17, 4, 13, 1, 7, 1, 2, 5, 2, 21, 7, 25, 13, 25, 17, 21, 17, 14, 9, 14}},
	'H': {{2, 0, 2, 26}, {18, 0, 18, 26}, {2, 13, 18, 13}},
	'J': {{15, 0, 15, 22, 12, 25, 6, 25, 3, 22}},
	'K': {{2, 0, 2, 26}, {17, 0, 2, 15}, {7, 10, 18, 26}},
	'L': {{2, 0, 2, 25, 17, 25}},
	'M': {{2, 25, 2, 1, 10, 15, 18, 1, 18, 25}},
	'N': {{2, 25, 2, 1, 18, 25, 18, 1}},
	'P': {{2, 25, 2, 1, 13, 1, 17, 3, 17, 10, 13, 12, 2, 12}},
	'Q': {{2, 1, 13, 1, 17, 5, 17, 18, 13, 22, 6, 22, 2, 18, 2, 1}, {10, 15, 18, 25}},
	'R': {{2, 25, 2, 1, 13, 1, 17, 3, 17, 10, 13, 12, 2, 12}, {8, 12, 17, 25}},
	'S': {{16, 3, 13, 1, 6, 1, 2, 4, 2, 9, 6, 12, 13, 12, 17, 15, 17, 22, 13, 25, 6, 25, 2, 23}},
	'T': {{1, 1, 19, 1}, {10, 1, 10, 25}},
	'U': {{2, 0, 2, 21, 5, 25, 14, 25, 17, 21, 17, 0}},
	'V': {{2, 0, 10, 25, 18, 0}},
	'W': {{1, 0, 5, 25, 10, 10, 15, 25, 19, 0}},
	'X': {{2, 0, 18, 25}, {18, 0, 2, 25}},
	'Y': {{2, 0, 10, 12}, {18, 0, 10, 12, 10, 25}},
	'Z': {{2, 1, 18, 1, 2, 25, 18, 25}},
	'2': {{3, 4, 6, 1, 14, 1, 17, 4, 17, 8, 2, 25, 17, 25}},
	'3': {{3, 4, 6, 1, 13, 1, 17, 4, 17, 9, 13, 12, 8, 12}, {13, 12, 17, 15, 17, 22, 13, 25, 5, 25, 2, 22}},
	'4': {{14, 25, 14, 1, 2, 17, 18, 17}},
	'5': {{17, 1, 3, 1, 2, 12, 12, 12, 17, 15, 17, 22, 13, 25, 4, 25, 2, 23}},
	'6': {{16, 3, 12, 1, 6, 1, 2, 6, 2, 20, 6, 25, 13, 25, 17, 21, 17, 17, 13, 13, 6, 13, 2, 17}},
	'7': {{1, 1, 19, 1, 8, 25}},
	'8': {{7, 1, 13, 1, 17, 4, 17, 9, 13, 12, 7, 12, 3, 9, 3, 4, 7, 1}, {7, 12, 14, 12, 18, 16, 18, 22, 14, 25, 6, 25, 2, 22, 2, 16, 6, 12}},
	'9': {{3, 23, 6, 25, 13, 25, 17, 20, 17, 6, 13, 1, 6, 1, 2, 5, 2, 9, 6, 13, 13, 13, 17, 9}},
}

func strokeFontDraw(r *raster, ch rune, x, y, scale, rotationDeg, jitter float64, rr, gg, bb byte, alpha, thick float64) {
	polylines, ok := strokeGlyphs[ch]
	if !ok {
		return
	}
	rad := rotationDeg * math.Pi / 180.0
	cos := math.Cos(rad)
	sin := math.Sin(rad)
	cx := 10 * scale
	cy := 13 * scale

	for _, line := range polylines {
		pts := make([][2]float64, len(line)/2)
		for i := 0; i < len(pts); i++ {
			px := float64(line[i*2])*scale + randomJitter(jitter)
			py := float64(line[i*2+1])*scale + randomJitter(jitter)
			ox := px - cx
			oy := py - cy
			pts[i] = [2]float64{
				x + cx + ox*cos - oy*sin,
				y + cy + ox*sin + oy*cos,
			}
		}
		for i := 0; i+1 < len(pts); i++ {
			r.line(pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1], thick, rr, gg, bb, alpha)
		}
	}
}
