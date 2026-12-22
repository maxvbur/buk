package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesfazFoto(t *testing.T) {
	d := t.TempDir()
	v := NewVault(d, "Livros")
	b := &Book{Title: "Duna", Path: filepath.Join(v.BookDir(), "Duna.md")}
	to := filepath.Join(v.PicDir(), "Duna.jpg")
	is := func(want string) {
		t.Helper()
		if g, _ := os.ReadFile(to); string(g) != want {
			t.Fatalf("tem %q, queria %q", g, want)
		}
	}
	undo := func() {
		t.Helper()
		if _, err := v.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	v.PutPic(b, "", to, []byte("um"))
	v.PutPic(b, to, to, []byte("dois"))
	is("dois")
	v.PutPic(b, to, "", nil)
	is("")
	undo()
	is("dois")
	undo()
	is("um")
	undo()
	is("")
}

func TestInstalaPorCima(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "novo"), filepath.Join(d, "x", "lombada")
	for _, s := range []string{"v1", "v2"} {
		os.WriteFile(a, []byte(s), 0o644)
		if err := replaceExe(a, b); err != nil {
			t.Fatal(err)
		}
		if g, _ := os.ReadFile(b); string(g) != s {
			t.Fatal(string(g))
		}
	}
	if l, _ := os.ReadDir(filepath.Dir(b)); len(l) != 1 {
		t.Fatal("sobrou lixo", l)
	}
}
