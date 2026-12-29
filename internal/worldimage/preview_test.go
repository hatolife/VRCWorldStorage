package worldimage

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewValidatedLocalImage(t *testing.T) {
	root := t.TempDir()
	id := "wrld_01234567-89ab-cdef-0123-456789abcdef"
	world := filepath.Join(root, "data", "worlds", id)
	if err := os.MkdirAll(world, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(world, "world.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"../bad", id, "", id + "?path=outside"} {
		if _, err := Preview(root, invalid); err == nil {
			t.Fatal("unexpected preview")
		}
	}
	for _, test := range []struct {
		kind         string
		source, want image.Rectangle
	}{
		{"image", image.Rect(0, 0, 1800, 900), image.Rect(0, 0, 800, 400)},
		{"thumbnail", image.Rect(0, 0, 90, 45), image.Rect(0, 0, 90, 45)},
	} {
		var in bytes.Buffer
		if err := png.Encode(&in, image.NewRGBA(test.source)); err != nil {
			t.Fatal(err)
		}
		if _, err := SaveBytes(context.Background(), root, id, test.kind, "mock", in.Bytes()); err != nil {
			t.Fatal(err)
		}
		data, err := Preview(root, id)
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds() != test.want {
			t.Fatal("unexpected JPEG dimensions", err)
		}
	}
	if err := os.WriteFile(filepath.Join(world, "images", "thumbnail", "original.png"), []byte("corrupted"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Preview(root, id); err == nil {
		t.Fatal("did not validate preview data")
	}
}
