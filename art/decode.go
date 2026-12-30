package art

import (
	"bytes"
	"image"
)

// Decode reads a picture. WebP keeps black at 16 and white at 235, which Go
// shows as gray, so its levels are spread out here.
func Decode(data []byte) (image.Image, error) {
	img, kind, err := image.Decode(bytes.NewReader(data))
	if err != nil || kind != "webp" {
		return img, err
	}
	switch m := img.(type) {
	case *image.YCbCr:
		fullRange(m)
	case *image.NYCbCrA:
		fullRange(&m.YCbCr)
	}
	return img, nil
}

func fullRange(m *image.YCbCr) {
	var y, c [256]uint8
	for i := range 256 {
		y[i] = uint8(min(max((i-16)*255+109, 0)/219, 255))
		c[i] = uint8(min(max((i-128)*255+128*224+112, 0)/224, 255))
	}
	for i, v := range m.Y {
		m.Y[i] = y[v]
	}
	for i := range m.Cb {
		m.Cb[i] = c[m.Cb[i]]
	}
	for i := range m.Cr {
		m.Cr[i] = c[m.Cr[i]]
	}
}
