package main

import (
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
)

// makeThumb renders (or reuses a cached) JPEG thumbnail of at most maxDim px
// on the long edge. Stdlib-only nearest-neighbour downscale is plenty for thumbs.
func makeThumb(src, dst string, maxDim int) error {
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		if srcSt, err2 := os.Stat(src); err2 == nil && st.ModTime().After(srcSt.ModTime()) {
			return nil
		}
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		// still normalize to jpeg so <img> handling is uniform
	} else if w >= h {
		h = h * maxDim / w
		w = maxDim
	} else {
		w = w * maxDim / h
		h = maxDim
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := b.Min.Y + y*b.Dy()/h
		for x := 0; x < w; x++ {
			sx := b.Min.X + x*b.Dx()/w
			out.Set(x, y, img.At(sx, sy))
		}
	}
	tmp := dst + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(file, out, &jpeg.Options{Quality: 82}); err != nil {
		file.Close()
		return err
	}
	file.Close()
	_ = os.MkdirAll(filepath.Dir(dst), 0o755)
	return os.Rename(tmp, dst)
}
