package screen

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
)

// dibToPNG converts a CF_DIB or CF_DIBV5 blob (BITMAPINFOHEADER + pixels) to PNG.
func dibToPNG(dib []byte) ([]byte, error) {
	if len(dib) < 40 {
		return nil, fmt.Errorf("clipboard DIB too small")
	}
	biSize := int(binary.LittleEndian.Uint32(dib[0:4]))
	if biSize < 40 || biSize > len(dib) {
		return nil, fmt.Errorf("bad DIB header size %d", biSize)
	}
	width := int(int32(binary.LittleEndian.Uint32(dib[4:8])))
	heightRaw := int(int32(binary.LittleEndian.Uint32(dib[8:12])))
	planes := binary.LittleEndian.Uint16(dib[12:14])
	bitCount := binary.LittleEndian.Uint16(dib[14:16])
	compression := binary.LittleEndian.Uint32(dib[16:20])
	if planes != 1 || width <= 0 || width > 20000 {
		return nil, fmt.Errorf("unsupported DIB")
	}
	topDown := heightRaw < 0
	height := heightRaw
	if height < 0 {
		height = -height
	}
	if height <= 0 || height > 20000 {
		return nil, fmt.Errorf("unsupported DIB height")
	}
	if bitCount != 24 && bitCount != 32 {
		return nil, fmt.Errorf("unsupported DIB bit count %d", bitCount)
	}
	const (
		biRGB       = 0
		biBitfields = 3
	)
	if compression != biRGB && compression != biBitfields {
		return nil, fmt.Errorf("unsupported DIB compression %d", compression)
	}
	offset := biSize
	if compression == biBitfields && biSize == 40 {
		offset += 12
	}
	stride := ((width*int(bitCount) + 31) / 32) * 4
	need := offset + stride*height
	if need > len(dib) {
		return nil, fmt.Errorf("truncated DIB")
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		srcY := y
		if !topDown {
			srcY = height - 1 - y
		}
		row := dib[offset+srcY*stride : offset+(srcY+1)*stride]
		for x := 0; x < width; x++ {
			i := img.PixOffset(x, y)
			if bitCount == 32 {
				img.Pix[i+0] = row[x*4+2]
				img.Pix[i+1] = row[x*4+1]
				img.Pix[i+2] = row[x*4+0]
				img.Pix[i+3] = 255
			} else {
				o := x * 3
				img.Pix[i+0] = row[o+2]
				img.Pix[i+1] = row[o+1]
				img.Pix[i+2] = row[o+0]
				img.Pix[i+3] = 255
			}
		}
	}
	return encodePNG(img)
}

func bgraToPNG(width, height int, pix []byte) ([]byte, error) {
	if width <= 0 || height <= 0 || len(pix) < width*height*4 {
		return nil, fmt.Errorf("short bitmap")
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			o := (y*width + x) * 4
			i := img.PixOffset(x, y)
			img.Pix[i+0] = pix[o+2]
			img.Pix[i+1] = pix[o+1]
			img.Pix[i+2] = pix[o+0]
			img.Pix[i+3] = 255
		}
	}
	return encodePNG(img)
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func trimPNG(b []byte) []byte {
	i := bytes.Index(b, []byte("IEND"))
	if i < 0 || i+8 > len(b) {
		return b
	}
	return b[:i+8]
}
