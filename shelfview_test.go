package main

import (
	"bytes"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestSpinePhotos(t *testing.T) {
	v := NewVault(t.TempDir(), "Livros")
	for _, b := range []Book{{Title: "Dom Casmurro", Author: "Machado de Assis"}, {Title: "Duna", Author: "Frank Herbert", ISBN: "9789896664121"}, {Title: "A Hora da Estrela", Author: "Clarice Lispector"}} {
		b.Status = Quero
		v.Add(b)
	}
	os.MkdirAll(v.PicDir(), 0o755)
	var j bytes.Buffer
	jpeg.Encode(&j, testImg(300, 40), nil) // deitada
	for _, n := range []string{"dom casmurro.jpg", "9789896664121.png", "hora estrela clarisse.jpeg", "ferias na praia.jpg", "nota.txt"} {
		os.WriteFile(filepath.Join(v.PicDir(), n), j.Bytes(), 0o644)
	}
	bs, _, _ := v.Scan(false)
	p := v.Pics(bs)
	if len(p) != 3 {
		t.Fatalf("%d fotos: %v", len(p), p)
	}
	im := NewImages(filepath.Join(t.TempDir(), "c"), func() {})
	for _, x := range p {
		if r := im.Ratio(x); r < 0.12 || r > 0.14 {
			t.Fatal(r)
		}
		m, err := im.load(x.path)
		if err != nil {
			t.Fatal(err)
		}
		f, _ := bind(spineSpec{photo: x.path, title: "x", w: 3, h: 10, cw: 10, ch: 20, fill: -1}, m)
		if f.Bounds().Dy() != 200 {
			t.Fatal(f.Bounds())
		}
		break
	}
}

func TestTurn(t *testing.T) {
	m := testImg(5, 3)
	for _, o := range []int{3, 6, 8} {
		n := turn(turn(turn(turn(m, o), o), o), o)
		if !bytes.Equal(n.Pix, m.Pix) {
			t.Fatal("quatro voltas deviam dar no mesmo", o)
		}
	}
	if q := turn(m, 6); q.Bounds().Dx() != 3 || q.RGBAAt(2, 0) != m.RGBAAt(0, 0) {
		t.Fatal("6 é 90° no sentido horário")
	}
	if orientation([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, 0}) != 1 || orientation(nil) != 1 {
		t.Fatal("lixo")
	}
	ex := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, 34}, []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")...)
	if o := orientation(ex); o != 6 {
		t.Fatal(o)
	}
}

func TestHue(t *testing.T) {
	last := -1.0
	for _, c := range []Color{0x050505, 0xB02020, 0xE0A020, 0x208030, 0x2040A0, 0x703090, 0xF5F2EA} {
		if k := hueKey(c); k <= last {
			t.Fatalf("%06x fora do lugar", c)
		} else {
			last = k
		}
	}
}
