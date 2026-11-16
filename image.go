package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
)

const maxImageBytes = 64 << 20
const maxImagePixels = 40_000_000

func readImage(r io.Reader) ([]byte, int, int, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxImageBytes+1))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("read image: %w", err)
	}
	if len(data) > maxImageBytes {
		return nil, 0, 0, fmt.Errorf("image exceeds %d MiB", maxImageBytes>>20)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("decode image (supported: JPEG, PNG, GIF): %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return nil, 0, 0, fmt.Errorf("image must contain between 1 and %d pixels", maxImagePixels)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("decode image: %w", err)
	}
	w, h := config.Width, config.Height
	rgb := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(x+img.Bounds().Min.X, y+img.Bounds().Min.Y)).(color.NRGBA)
			// Composite transparency onto white for documents and transparent PNGs.
			a := uint32(c.A)
			i := (y*w + x) * 3
			for j, v := range []uint8{c.R, c.G, c.B} {
				rgb[i+j] = byte((uint32(v)*a + 255*(255-a) + 127) / 255)
			}
		}
	}
	rgb, w, h = orientRGB(rgb, w, h, jpegOrientation(data))
	return rgb, w, h, nil
}
