package main

import (
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAmazon(t *testing.T) {
	for a, b := range map[string]string{"9788576573135": "857657313X", "978-85-359-1484-9": "8535914846", "9791234567896": "", "9788576573136": "", "8535914846": "8535914846"} {
		if g := isbn10(a); g != b {
			t.Error(a, g)
		}
	}
	if isbn13("857657313X") != "9788576573135" {
		t.Error(isbn13("857657313X"))
	}
	for a, b := range map[string]string{
		"https://www.amazon.com.br/Dom-Casmurro/dp/8535914846/ref=sr_1_1?x=1": "8535914846", "https://amazon.de/gp/product/3518188062": "3518188062",
		"https://www.amazon.com.br/dp/B0ABCDEFGH?th=1": "B0ABCDEFGH", "https://amazon.evil.com.fake/x": "", "https://notamazon.com/dp/8535914846": "", "https://www.bertrand.pt/dp/8535914846": ""} {
		if g := asin(a); g != b {
			t.Error(a, g)
		}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "857657313X") {
			jpeg.Encode(w, testImg(100, 150), nil)
		} else {
			jpeg.Encode(w, testImg(1, 1), nil)
		}
	}))
	defer s.Close()
	t.Setenv("LOMBADA_AM", s.URL)
	if amazonCover("9788576573135") == "" || amazonCover("9789896664121") != "" {
		t.Error("capa de 1x1 não vale")
	}
	if u, err := coverFrom("https://www.amazon.com.br/x/dp/857657313X"); err != nil || u != amazonImage("857657313X") {
		t.Error(u, err)
	}
}

// trocar a capa e o app copiar ela pra vault não pode estragar o desfazer
func TestDesfazCapa(t *testing.T) {
	d := t.TempDir()
	v := NewVault(d, "Livros")
	os.MkdirAll(v.BookDir(), 0o755)
	var l []*Book
	for _, n := range []string{"A", "B"} {
		p := filepath.Join(v.BookDir(), n+".md")
		os.WriteFile(p, []byte("---\ntitulo: "+n+"\ncapa: velha.jpg\n---\n"), 0o644)
		l = append(l, &Book{Path: p, Title: n})
	}
	if n, err := v.EditAll(l, "capas", func(*Book) KV { return KV{"capa", yamlStr("https://x/nova.jpg")} }); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	a := &App{vault: v, events: make(chan any, 9), keep: make(chan keepJob, 9), kept: map[string]bool{}}
	a.imgs = NewImages(filepath.Join(d, "c"), func() {})
	src := filepath.Join(d, "nova.jpg")
	f, _ := os.Create(src)
	jpeg.Encode(f, testImg(100, 150), nil)
	f.Close()
	a.books, _, _ = v.Scan(true)
	go a.keeper()
	a.keep <- keepJob{l[0].Path, "https://x/nova.jpg", src, filepath.Join(v.BookDir(), "capas", "A.jpg")}
	(<-a.events).(func())()
	if s, _ := os.ReadFile(l[0].Path); !strings.Contains(string(s), "capas/A.jpg") {
		t.Fatalf("não guardou: %s", s)
	}
	if _, err := v.Undo(); err != nil {
		t.Fatal(err)
	}
	for _, b := range l {
		if s, _ := os.ReadFile(b.Path); !strings.Contains(string(s), "velha.jpg") {
			t.Errorf("não voltou: %s", s)
		}
	}
}
