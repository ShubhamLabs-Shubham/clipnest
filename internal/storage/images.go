package storage

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
)

// ProcessImage decodes image data, reads its dimensions, scales it to a max boundary (e.g. 150px)
// for the thumbnail, and returns the width, height, and raw PNG thumbnail bytes.
func ProcessImage(imgBytes []byte, maxThumbSize int) (int, int, []byte, error) {
	reader := bytes.NewReader(imgBytes)
	img, _, err := image.Decode(reader)
	if err != nil {
		// Fallback dimensions if decoding fails
		return 0, 0, imgBytes, err
	}

	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// Calculate thumbnail scale
	thumbW, thumbH := width, height
	if width > maxThumbSize || height > maxThumbSize {
		if width > height {
			thumbW = maxThumbSize
			thumbH = (height * maxThumbSize) / width
		} else {
			thumbH = maxThumbSize
			thumbW = (width * maxThumbSize) / height
		}
	}

	// Simple nearest-neighbor scaling
	thumbImg := image.NewRGBA(image.Rect(0, 0, thumbW, thumbH))
	for y := 0; y < thumbH; y++ {
		for x := 0; x < thumbW; x++ {
			srcX := x * width / thumbW
			srcY := y * height / thumbH
			thumbImg.Set(x, y, img.At(srcX, srcY))
		}
	}

	var thumbBuf bytes.Buffer
	// Encode thumbnail as PNG
	if err := png.Encode(&thumbBuf, thumbImg); err != nil {
		return width, height, imgBytes, fmt.Errorf("failed to encode PNG thumbnail: %w", err)
	}

	return width, height, thumbBuf.Bytes(), nil
}

// Dummy import to bypass unused compilation issues
var _ = draw.Draw
