package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNaoVouLer(t *testing.T) {
	for _, s := range []string{"não vou ler", "nao-vou-ler", "Não_Vou_Ler", "wont-read"} {
		if normStatus(s) != Nunca {
			t.Error(s)
		}
	}
	p := filepath.Join(t.TempDir(), "a.csv")
	os.WriteFile(p, []byte("item_type,title,creators,tags,status\nbook,Pai Rico,Robert K,\"casa, Não vou ler\",Not Begun\nbook,Duna,Herbert,casa,Not Begun\nbook,Lido,X Y,não vou ler,Completed\n"), 0o644)
	r, err := readCSV(p, nil)
	if err != nil || len(r.books) != 3 {
		t.Fatal(err, r)
	}
	if b := r.books[0]; b.Status != Nunca || len(b.Genres) != 1 {
		t.Fatalf("%+v", b)
	}
	if r.books[1].Status != Quero || r.books[2].Status != Lido {
		t.Fatal(r.books)
	}
	a := &App{books: []*Book{{Title: "Duna", Status: Quero, Path: "1"}, {Title: "Pai Rico", Status: Nunca, Path: "2"}}}
	if l := a.makeShelf(); len(l) != 1 || l[0].Title != "Duna" {
		t.Fatal("não escondeu", l)
	}
	a.filter = Nunca
	if l := a.makeShelf(); len(l) != 1 || l[0].Title != "Pai Rico" {
		t.Fatal("sumiu do X", l)
	}
	a.filter = ""
	a.query.Set("pai rico")
	if l := a.makeShelf(); len(l) != 1 {
		t.Fatal("busca não achou", l)
	}
}
