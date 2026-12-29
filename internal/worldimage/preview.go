package worldimage

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
)

// Preview returns only a checked, decoded and re-encoded local image. No remote URL
// or path is accepted from the renderer.
func Preview(root, id string) ([]byte, error) {
	p, err := worldDir(root, id)
	if err != nil {
		return nil, err
	}
	for _, kind := range []string{"thumbnail", "image"} {
		dir := filepath.Join(p, "images", kind)
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			continue
		}
		img, _, err := load(dir)
		if err != nil {
			return nil, err
		}
		b := img.Bounds()
		if b.Dx() > 800 || b.Dy() > 800 {
			scale := max(b.Dx(), b.Dy())
			w, h := max(1, b.Dx()*800/scale), max(1, b.Dy()*800/scale)
			resized := image.NewRGBA(image.Rect(0, 0, w, h))
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					resized.Set(x, y, img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
				}
			}
			img = resized
		}
		var out bytes.Buffer
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}); err != nil {
			return nil, err
		}
		return out.Bytes(), nil
	}
	return nil, fmt.Errorf("保存された画像がありません")
}
