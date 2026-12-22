package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSetKeysPreservesNote(t *testing.T) {
	in := "---\r\nTitle: \"Duna\"\r\n# comentario\r\ncurrentPage: 10\r\ntags:\r\n  - livro\r\n  - scifi\r\ncustom: {a: 1}\r\n---\r\n\r\n# Duna\r\ntexto  com espaço \r\n"
	out := setKeys(in, KV{"pagina", "42"}, KV{"status", Lendo})
	want := strings.Replace(strings.Replace(in, "currentPage: 10", "currentPage: 42", 1), "custom: {a: 1}\r\n", "custom: {a: 1}\r\nstatus: lendo\r\n", 1)
	if out != want {
		t.Fatalf("\n%q\n%q", out, want)
	}
	// lista em bloco vira valor único sem deixar resto
	o := setKeys("---\nautor:\n- X\n- Y\nz: 1\n---\n", KV{"autor", "Q"})
	if o != "---\nautor: Q\nz: 1\n---\n" {
		t.Fatalf("%q", o)
	}
	if o := setKeys("so texto\n", KV{"status", Lendo}); o != "---\nstatus: lendo\n---\nso texto\n" {
		t.Fatalf("%q", o)
	}
	if o := setKeys("---\n---\nx", KV{"nota", "4"}); o != "---\nnota: 4\n---\nx" {
		t.Fatalf("%q", o)
	}
}

func TestAppendTo(t *testing.T) {
	in := "---\na: 1\n---\n\n## Diário\n- 2026-01-01 · p. 0 → 5\n\n## Notas\noi\n"
	o := appendTo(in, "Diário", "- novo")
	if o != "---\na: 1\n---\n\n## Diário\n- 2026-01-01 · p. 0 → 5\n- novo\n\n## Notas\noi\n" {
		t.Fatalf("%q", o)
	}
	if o := appendTo("oi", "Diário", "- n"); o != "oi\n\n## Diário\n- n\n" {
		t.Fatalf("%q", o)
	}
	if o := appendTo("## Diário", "Diário", "- n"); o != "## Diário\n- n\n" {
		t.Fatalf("%q", o)
	}
}

func TestParseForeign(t *testing.T) {
	b, _ := parseBook("/v/x.md", "---\ntitle: 1984\nauthor: [[George Orwell]]\ntotalPage: 416\nstatus: Reading\nrating: 8\ncover: \"[[capa.png]]\"\npublishDate: 1949-06-08\n---\ncorpo [[link|nome]]\n")
	if b.Title != "1984" || b.Pages != 416 || b.Status != Lendo || b.Rating != 4 || b.Year != 1949 {
		t.Fatalf("%+v", b)
	}
	b, _ = parseBook("/v/x.md", "---\nauthor: \"[[pessoas/George Orwell]]\"\n---\n")
	if b.Author != "George Orwell" || b.Title != "x" {
		t.Fatalf("%+v", b)
	}
	b, _ = parseBook("/v/ruim.md", "---\na: [1\n b: }\n---\n")
	if !b.Broken || b.Title != "ruim" {
		t.Fatalf("%+v", b)
	}
}

func TestLifecycle(t *testing.T) {
	fakeNow = "2026-12-22"
	defer func() { fakeNow = "" }()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Escola"), 0o755)
	os.MkdirAll(filepath.Join(dir, ".obsidian"), 0o755)
	os.WriteFile(filepath.Join(dir, "Escola", "aula.md"), []byte("---\ntags: [mathe]\n---\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "Escola", "woyzeck.md"), []byte("---\ntags:\n  - livro\n---\n"), 0o644)
	os.WriteFile(filepath.Join(dir, ".obsidian", "x.md"), []byte("---\ntags: [livro]\n---\n"), 0o644)
	v := NewVault(dir, "Livros")
	p, err := v.Add(Book{Title: `Que: "título"? é/esse`, Author: "Zé: O Tal", Pages: 100, Status: Lendo, Genres: []string{"a: b"}, ISBN: "9780000000000"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Add(Book{Title: `Que: "título"? é/esse`}); err != nil {
		t.Fatal(err)
	}
	get := func() *Book {
		bs, _, _ := v.Scan(true)
		if len(bs) != 3 {
			t.Fatalf("%d livros", len(bs))
		}
		for _, b := range bs {
			if b.Path == p {
				return b
			}
		}
		t.Fatal("sumiu")
		return nil
	}
	b := get()
	if b.Title != `Que: "título"? é/esse` || b.Author != "Zé: O Tal" || b.Broken || !reflect.DeepEqual(b.Genres, []string{"a: b"}) {
		t.Fatalf("%+v", b)
	}
	if d, err := v.MarkPage(b, 30, 25); d || err != nil {
		t.Fatal(d, err)
	}
	b = get()
	if err := v.AddQuote(b, "  uma frase\n boa (p. 3)"); err != nil {
		t.Fatal(err)
	}
	b = get()
	if b.Page != 30 || len(b.Log) != 1 || b.Log[0] != (Entry{"2026-12-22", 0, 30, 25}) || len(b.Quotes) != 1 {
		t.Fatalf("%+v", b)
	}
	if d, err := v.MarkPage(b, 999, 0); !d || err != nil {
		t.Fatal(d, err)
	}
	b = get()
	if b.Status != Lido || b.End != "2026-12-22" || b.Page != 100 {
		t.Fatalf("%+v", b)
	}
	s := calcStats([]*Book{b})
	if s.Streak != 1 || s.Pages[today()] != 100 || len(s.Shelf) != 1 {
		t.Fatalf("%+v", s)
	}
	raw, _ := os.ReadFile(p)
	t.Log("\n" + string(raw))
}

func TestKeys(t *testing.T) {
	names := func(b string, fin bool) (o []string) {
		k, _ := parseKeys([]byte(b), fin)
		for _, x := range k {
			o = append(o, x.Name)
		}
		return
	}
	for in, want := range map[string][]string{
		"\x1b[A\x1bOBç":               {"up", "down", "ç"},
		"\x1b[1;5C\r\x7f\x03":         {"right", "enter", "backspace", "ctrl+c"},
		"\x1b[<0;10;5M\x1b[<0;10;5m":  {"click"},
		"\x1b[?62;4;22c\x1b[6;20;10t": {"da1", "cell"},
		"\x1b_Gi=31;OK\x1b\\x":        {"kitty", "x"},
		"\x1b_Gi=31;EINVAL:x\x1b\\":   nil,
		"\x1b[200~oi\ntudo\x1b[201~z": {"paste", "z"},
		"\x1b":                        {"esc"},
		"\x1b[24;5~":                  nil,
	} {
		if got := names(in, true); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v", in, got)
		}
	}
	if k, r := parseKeys([]byte("\xc3"), false); len(k) != 0 || len(r) != 1 {
		t.Error("utf8 partido")
	}
}

func TestSmall(t *testing.T) {
	if s := trunc("abcdef", 4); s != "abc…" {
		t.Error(s)
	}
	if w := wrap("uma palavraenorme aqui", 6); !reflect.DeepEqual(w, []string{"uma", "palavr", "aenorm", "e aqui"}) {
		t.Errorf("%q", w)
	}
	for _, x := range []string{"../fora", "/", "a/../../b", ""} {
		if f, ok := cleanFolder(x); ok && !filepath.IsLocal(f) {
			t.Error(x, f)
		}
	}
	b := &Book{Page: 10, Pages: 200}
	for in, want := range map[string]int{"50": 50, "+5": 15, "40%": 80, "x": -1, "-3": -1} {
		n, ok := parsePage(in, b)
		if ok != (want >= 0) || ok && n != want {
			t.Error(in, n, ok)
		}
	}
}

func testImg(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8((x + y) & 255), 255})
		}
	}
	return m
}

func TestEncode(t *testing.T) {
	t0 := time.Now()
	r := render(testImg(480, 720), 32, 24, 10, 20, "sixel")
	t.Log("sixel 320x480:", time.Since(t0), len(r.seq)/1024, "KB")
	for _, z := range [][2]int{{1, 1}, {7, 5}} {
		render(testImg(z[0], z[1]), 12, 9, 10, 20, "sixel")
	}
}

func BenchmarkScan1000(b *testing.B) {
	dir := b.TempDir()
	v := NewVault(dir, "Livros")
	for i := 0; i < 300; i++ {
		v.Add(Book{Title: "Livro " + time.Duration(i).String(), Pages: 100, Status: Quero})
	}
	os.MkdirAll(filepath.Join(dir, "x"), 0o755)
	for i := 0; i < 3000; i++ {
		os.WriteFile(filepath.Join(dir, "x", time.Duration(i).String()+".md"), []byte("---\ntags: [a]\n---\n"), 0o644)
	}
	t0 := time.Now()
	v.Scan(true)
	b.Log("primeira varredura:", time.Since(t0))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Scan(true)
	}
}
