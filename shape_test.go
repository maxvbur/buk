package main

import (
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestForma(t *testing.T) {
	d := t.TempDir()
	a := &App{cw: 10, ch: 20}
	a.imgs = NewImages(filepath.Join(d, "c"), func() {})
	mk := func(w, h int) string {
		p := filepath.Join(d, time.Now().Format("150405.000000000")+".jpg")
		f, _ := os.Create(p)
		jpeg.Encode(f, testImg(w, h), nil)
		f.Close()
		for i := 0; i < 200 && a.imgs.Aspect(p) == 0; i++ {
			time.Sleep(5 * time.Millisecond)
		}
		return p
	}
	for _, c := range []struct{ w, h int }{{200, 300}, {300, 300}, {150, 300}, {400, 300}} {
		got := a.imgs.Aspect(mk(c.w, c.h))
		if want := float64(c.w) / float64(c.h); got < want-.01 || got > want+.01 {
			t.Errorf("%v: %v", c, got)
		}
	}
	if h := a.bookH(1, 14); h != 11 {
		t.Error("quadrado", h)
	}
	if h := a.bookH(.5, 14); h != 14 {
		t.Error("comprido não pode passar da prateleira", h)
	}
}
