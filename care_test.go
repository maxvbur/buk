package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func one(t *testing.T, v *Vault, p string) *Book {
	t.Helper()
	bs, _, err := v.Scan(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Path == p {
			return b
		}
	}
	return nil
}

func TestUndoAndReread(t *testing.T) {
	defer func() { fakeNow = "" }()
	fakeNow = "2026-06-01"
	v := NewVault(t.TempDir(), "Livros")
	p, err := v.Add(Book{Title: "Duna", Author: "Frank Herbert", Pages: 700, Status: Lendo})
	if err != nil {
		t.Fatal(err)
	}
	read := func() string { d, _ := os.ReadFile(p); return string(d) }
	v0 := read()

	// 700 em vez de 70: termina o livro sem querer
	if done, err := v.MarkPage(one(t, v, p), 700, 0); !done || err != nil {
		t.Fatal(done, err)
	}
	// a faxina das capas mexe na nota no meio; o desfazer tem que continuar valendo
	if err := v.quiet(p, func(s string) string { return setKeys(s, KV{"capa", `"[[Livros/capas/x.jpg]]"`}) }); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Undo(); err != nil {
		t.Fatal(err)
	}
	if want := setKeys(v0, KV{"capa", `"[[Livros/capas/x.jpg]]"`}); read() != want {
		t.Fatalf("%s", read())
	}

	// terminou e corrigiu no mesmo dia: engano, não vira releitura
	v.MarkPage(one(t, v, p), 700, 0)
	v.MarkPage(one(t, v, p), 70, 0)
	if b := one(t, v, p); b.Status != Lendo || b.Page != 70 || len(b.Past) != 0 || b.End != "" {
		t.Fatalf("%+v", b)
	}

	// termina de verdade, dá nota, e meses depois relê
	v.MarkPage(one(t, v, p), 700, 0)
	v.Set(one(t, v, p), KV{"nota", "5"})
	fakeNow = "2026-12-22"
	if err := v.SetStatus(one(t, v, p), Lendo); err != nil {
		t.Fatal(err)
	}
	b := one(t, v, p)
	if b.Status != Lendo || b.Page != 0 || b.Start != "2026-12-22" || len(b.Past) != 1 || b.Past[0] != (Read{"2026-06-01", "2026-06-01", 700, 5}) {
		t.Fatalf("%+v", b)
	}
	if s := calcStats([]*Book{b}); len(s.Shelf) != 1 || s.Shelf[0].Status != Lido || s.Shelf[0].Path != p {
		t.Fatal("a leitura antiga sumiu da estante")
	}
	v.MarkPage(b, 700, 0)
	if s := calcStats([]*Book{one(t, v, p)}); len(s.Shelf) != 2 {
		t.Fatalf("releitura devia contar: %d", len(s.Shelf))
	}
	// marcar página num livro lido há tempos também é reler
	fakeNow = "2027-03-01"
	v.MarkPage(one(t, v, p), 30, 0)
	if b := one(t, v, p); len(b.Past) != 2 || b.Page != 30 || b.Log[len(b.Log)-1].From != 0 {
		t.Fatalf("%+v", b)
	}

	// se mexeram por fora, não passa por cima
	os.WriteFile(p, []byte(read()+"\nescrevi no Obsidian"), 0o644)
	if _, err := v.Undo(); err == nil || !strings.HasSuffix(read(), "escrevi no Obsidian") {
		t.Fatal("desfez por cima do que a pessoa escreveu")
	}
}

func TestUndoAddGoesToTrash(t *testing.T) {
	v := NewVault(t.TempDir(), "Livros")
	p, _ := v.Add(Book{Title: "Engano", Status: Quero})
	if _, err := v.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("continua lá")
	}
	if _, err := os.Stat(filepath.Join(v.Root, ".trash", "Engano.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Undo(); err == nil {
		t.Fatal("desfez o nada")
	}
}

func TestPartialScanAndIndex(t *testing.T) {
	dir, ix := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(dir, "escola"), 0o755)
	os.WriteFile(filepath.Join(dir, "escola", "a.md"), []byte("---\ntags: [aula]\n---\n"), 0o644)
	w := filepath.Join(dir, "escola", "w.md")
	os.WriteFile(w, []byte("---\ntags: [livro]\n---\n"), 0o644)
	v := NewVault(dir, "Livros")
	v.UseIndex(ix)
	v.Add(Book{Title: "X", Status: Quero})
	if b, _, _ := v.Scan(false); len(b) != 1 {
		t.Fatal(len(b))
	}
	if b, ch, _ := v.Scan(true); len(b) != 2 || !ch {
		t.Fatal(len(b), ch)
	}
	if b, ch, _ := v.Scan(false); len(b) != 2 || ch { // a parcial não esquece o de fora
		t.Fatal(len(b), ch)
	}
	n := NewVault(dir, "Livros")
	n.UseIndex(ix)
	if len(n.cache) != 1 {
		t.Fatalf("índice: %d", len(n.cache))
	}
	// nota que virou livro depois tem que ser percebida
	a := filepath.Join(dir, "escola", "a.md")
	os.WriteFile(a, []byte("---\ntags: [aula, livro]\n---\n"), 0o644)
	if b, _, _ := n.Scan(true); len(b) != 3 {
		t.Fatal(len(b))
	}
	os.Remove(w)
	if b, ch, _ := n.Scan(true); len(b) != 2 || !ch {
		t.Fatal(len(b), ch)
	}
}

func TestRenderStore(t *testing.T) {
	d := t.TempDir()
	im := NewImages(filepath.Join(d, "capas"), func() {})
	k := varKey{"https://x/y", [4]int{12, 9, 10, 20}, "sixel"}
	r := render(testImg(200, 300), 12, 9, 10, 20, "sixel")
	r.tint = 0x123456
	im.store(k, r)
	g := im.stored(k)
	if g == nil || g.seq != r.seq || g.tint != r.tint || g.half[7] != r.half[7] {
		t.Fatal("não voltou igual")
	}
	os.WriteFile(im.file(k), []byte("LMB3lixo"), 0o644)
	if im.stored(k) != nil {
		t.Fatal("aceitou lixo")
	}
}

func TestAppleBudget(t *testing.T) {
	apple.at, apple.until = nil, time.Time{}
	defer func() { apple.at = nil }()
	for i := 0; i < appleMax; i++ {
		apple.at = append(apple.at, time.Now())
	}
	if appleLeft() != 0 {
		t.Fatal(appleLeft())
	}
	if _, err := appleGet("/x"); err == nil {
		t.Fatal("furou o limite")
	}
	apple.at[0] = time.Now().Add(-2 * time.Minute)
	if appleLeft() != 1 {
		t.Fatal(appleLeft())
	}
}
