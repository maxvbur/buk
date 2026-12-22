package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const grHead = `Book Id,Title,Author,Author l-f,Additional Authors,ISBN,ISBN13,My Rating,Average Rating,Publisher,Binding,Number of Pages,Year Published,Original Publication Year,Date Read,Date Added,Bookshelves,Bookshelves with positions,Exclusive Shelf,My Review,Spoiler,Private Notes,Read Count,Owned Copies
`

func TestGoodreads(t *testing.T) {
	d := t.TempDir()
	v := NewVault(d, "Livros")
	v.Add(Book{Title: "Dom Casmurro", Author: "Machado de Assis", Status: Lido})
	f := filepath.Join(d, "goodreads_library_export.csv")
	os.WriteFile(f, []byte("\ufeff"+grHead+
		`1,"Duna (Crônicas de Duna, #1)",Frank  Herbert,"Herbert, Frank",,"=""857657313X""","=""9788576573135""",5,4.2,Aleph,Hardcover,680,2017,1965,2026/08/29,2026/07/01,"ficção-científica, favoritos","ficção-científica (#1), favoritos (#2)",read,"Que livro.<br/><br/># Areia &amp; verme",,,1,1
2,Dom Casmurro,Machado de Assis,,,"=""""","=""""",0,4.1,,,256,,1899,,2026/12/22,to-read,to-read (#1),to-read,,,,0,0
3,Máquina de Escrever Sentimentos,Inês Meneses,,,"=""""","=""9789896664121""",0,4,,,80,2023,,,2026/12/22,currently-reading,,currently-reading,,,,1,0
4,"Ulysses, ou quase",James Joyce,,,,,0,4,,,1112,2020,1922,,2026/12/22,did-not-finish,,did-not-finish,,,,1,0
5,,Sem Título,,,,,0,4,,,1,,,,,,,read,,,,1,0
6,Duna,Frank Herbert,,,,,0,4,,,700,,,,,,,to-read,,,,0,0
`), 0o644)
	bs, _, _ := v.Scan(false)
	r, err := readCSV(f, bs)
	if err != nil || len(r.books) != 3 || len(r.have) != 2 || r.skipped != 1 {
		t.Fatalf("%v novos=%d tem=%v pulou=%d", err, len(r.books), r.have, r.skipped)
	}
	n := len(v.undo)
	if c, err := v.AddAll(r.books, "importação"); c != 3 || err != nil || len(v.undo) != n+1 {
		t.Fatal(c, err, len(v.undo))
	}
	bs, _, _ = v.Scan(false)
	got := map[string]*Book{}
	for _, b := range bs {
		got[b.Title] = b
	}
	b := got["Duna"]
	if b == nil || b.Author != "Frank Herbert" || b.ISBN != "9788576573135" || b.Rating != 5 || b.Status != Lido || b.End != "2026-08-29" || b.Page != 680 || b.Year != 1965 ||
		strings.Join(b.Genres, ",") != "ficção científica,favoritos" || !strings.Contains(b.Body, "Que livro.") || !strings.Contains(b.Body, `\# Areia & verme`) {
		t.Fatalf("%+v", b)
	}
	raw, _ := os.ReadFile(b.Path)
	if !strings.Contains(string(raw), "serie: \"Crônicas de Duna #1\"") {
		t.Fatal(string(raw))
	}
	if b := got["Máquina de Escrever Sentimentos"]; b.Status != Lendo || b.End != "" {
		t.Fatalf("%+v", b)
	}
	if b := got["Ulysses, ou quase"]; b.Status != Largou {
		t.Fatalf("%+v", b)
	}
	// repetir a importação não duplica
	if r, _ := readCSV(f, bs); len(r.books) != 0 {
		t.Fatal("duplicou")
	}
	// desfaz tudo, menos a nota que a pessoa editou
	p := got["Duna"].Path
	os.WriteFile(p, append(raw, []byte("mexi")...), 0o644)
	if s, err := v.Undo(); err != nil || !strings.Contains(s, "menos 1") {
		t.Fatal(s, err)
	}
	if bs, _, _ = v.Scan(false); len(bs) != 2 {
		t.Fatal(len(bs))
	}
}

func TestCSVOdd(t *testing.T) {
	d := t.TempDir()
	w := func(s string) string {
		p := filepath.Join(d, "x.csv")
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	if r, err := readCSV(w("Title;Author;Exclusive Shelf;Number of Pages\nA;B;read;10\n"), nil); err != nil || len(r.books) != 1 || r.books[0].Pages != 10 {
		t.Fatal(err, r)
	}
	if r, err := readCSV(w("Title,Authors,ISBN/UID,Read Status,Star Rating,Last Date Read\nA,B,9788576573135,read,4.5,2026/01/02\n"), nil); err != nil || r.books[0].Rating != 4.5 || r.books[0].End != "2026-01-02" {
		t.Fatal(err, r)
	}
	r, err := readCSV(w("item_type,title,creators,first_name,last_name,ean_isbn13,upc_isbn10,description,publisher,publish_date,group,tags,notes,price,length,rating,review,review_date,status,began,completed,added,copies\n"+
		"book,Máquina de Escrever Sentimentos,\"Inês Meneses, Maria Inês\",Inês,Meneses,9789896664121,,blá,Contraponto,2023-11-01,,\"casa, poesia\",emprestei,,80,,,,Not Begun,,,2026-12-22,1\n"+
		"book,Duna,Frank Herbert,,,9788576573135,,,,1965,Duna,,,,680,4.5,,,Completed,2026-07-01,2026-08-29,2026-12-22,1\n"+
		"movie,Duna,Denis Villeneuve,,,,,,,2021,,,,,155,,,,Completed,,,,1\n"), nil)
	if err != nil || len(r.books) != 2 || r.skipped != 1 {
		t.Fatal(err, r)
	}
	if b := r.books[0]; b.Author != "Inês Meneses" || b.ISBN != "9789896664121" || b.Pages != 80 || b.Year != 2023 || b.Status != Quero || b.Body != "emprestei" || len(b.Genres) != 2 {
		t.Fatalf("%+v", b)
	}
	if b := r.books[1]; b.Status != Lido || b.End != "2026-08-29" || b.Start != "2026-07-01" || b.Series != "Duna" || b.Rating != 4.5 {
		t.Fatalf("%+v", b)
	}
	for _, s := range []string{"", "oi,tchau\n1,2\n"} {
		if _, err := readCSV(w(s), nil); err == nil {
			t.Fatalf("aceitou %q", s)
		}
	}
}

func BenchmarkImport500(b *testing.B) {
	var s strings.Builder
	s.WriteString("Title,Author,Exclusive Shelf\n")
	for i := 0; i < 500; i++ {
		s.WriteString("Livro " + strings.Repeat("x", i%40) + string(rune('a'+i%26)) + "," + strings.Repeat("y", 1+i%13) + ",read\n")
	}
	p := filepath.Join(b.TempDir(), "x.csv")
	os.WriteFile(p, []byte(s.String()), 0o644)
	for i := 0; i < b.N; i++ {
		v := NewVault(b.TempDir(), "Livros")
		r, _ := readCSV(p, nil)
		v.AddAll(r.books, "x")
	}
}
