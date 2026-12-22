package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

func TestSpineSheet(t *testing.T) {
	out := image.NewRGBA(image.Rect(0, 0, 1240, 620))
	bg := toRGBA(0xECE4D4)
	draw.Draw(out, out.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	for row, h := range []int{14, 7} {
		x := 10
		for i, b := range append([]struct{ title, author, why string }{{"Преступление и наказание", "Фёдор Достоевский", ""}, {"1984", "George Orwell", ""}, {"Máquina de escrever sentimentos", "Inês Meneses", ""},
			{"C Programming: A Modern Approach", "K. N. King", ""}, {"Woyzeck", "Georg Büchner", ""}, {"Torto Arado", "Itamar Vieira Junior", ""}}, starters...) {
			s := spineSpec{title: b.title, author: b.author, tint: cloth[i%len(cloth)], bg: 0xECE4D4, accent: 0xB9301C, w: 3 + i%5, h: h, cw: 10, ch: 20, fill: -1, drop: i * 5 % 15}
			if i == 4 {
				s.fill = h
			}
			f, p := bind(s, nil)
			if f.Bounds().Dx() != s.w*10 || p == nil {
				t.Fatal("tamanho")
			}
			draw.Draw(out, f.Bounds().Add(image.Pt(x, 10+row*320)), f, image.Point{}, draw.Src)
			x += s.w * 10
		}
	}
	if p := os.Getenv("SPINE_PNG"); p != "" {
		f, _ := os.Create(p)
		png.Encode(f, out)
		f.Close()
	}
	bind(spineSpec{title: "x", w: 3, h: 2, cw: 8, ch: 16, fill: 1}, testImg(3, 4))
	bind(spineSpec{title: "", w: 3, h: 12, cw: 6, ch: 12, fill: 0, fade: 50}, nil)
}

func BenchmarkSpine(b *testing.B) {
	for i := 0; i < b.N; i++ {
		f, _ := bind(spineSpec{title: "A Revolução dos Bichos", author: "George Orwell", w: 5, h: 14, cw: 10, ch: 20, fill: -1}, nil)
		sixel(f, 280)
	}
}
