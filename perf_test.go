package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func bigApp(b testing.TB, books, notes int) *App {
	dir := b.TempDir()
	v := NewVault(dir, "Livros")
	for i := 0; i < books; i++ {
		v.Add(Book{Title: fmt.Sprintf("O Livro Número %d", i), Author: fmt.Sprintf("Fulana %d de Tal", i%40), Pages: 100 + i, Status: statusOrder[i%5], Genres: []string{"romance"}})
	}
	os.MkdirAll(filepath.Join(dir, "escola"), 0o755)
	for i := 0; i < notes; i++ {
		os.WriteFile(filepath.Join(dir, "escola", fmt.Sprintf("n%d.md", i)), []byte("---\ntags: [aula]\n---\ntexto\n"), 0o644)
	}
	a := newApp(Config{Vault: dir, Pasta: "Livros", MetaDia: 10, MetaAno: 12, Imagem: "nada"})
	a.demo = true
	a.imgs = NewImages(b.TempDir(), func() {})
	a.s = NewScreen(func([]byte) {})
	a.s.Resize(120, 36)
	return a
}

func BenchmarkOpen(b *testing.B) {
	a := bigApp(b, 300, 3000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.openVault()
	}
}

func BenchmarkRescan(b *testing.B) {
	a := bigApp(b, 300, 3000)
	a.openVault()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.rescan()
	}
}

func BenchmarkFrame(b *testing.B) {
	for _, k := range []string{"1", "2", "2v", "3"} {
		b.Run(k, func(b *testing.B) {
			a := bigApp(b, 300, 0)
			a.openVault()
			for _, r := range k {
				a.key(Key{Name: string(r)})
			}
			a.draw()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a.draw()
			}
		})
	}
}

func BenchmarkCover(b *testing.B) {
	m := testImg(480, 720)
	for i := 0; i < b.N; i++ {
		render(m, 16, 12, 10, 20, "sixel")
	}
}

func BenchmarkStored(b *testing.B) {
	im := NewImages(filepath.Join(b.TempDir(), "capas"), func() {})
	k := varKey{"https://x/y", [4]int{16, 12, 10, 20}, "sixel"}
	im.store(k, render(testImg(480, 720), 16, 12, 10, 20, "sixel"))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		im.stored(k)
	}
}
