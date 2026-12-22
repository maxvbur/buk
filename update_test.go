package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestAtualiza(t *testing.T) {
	for _, c := range []struct {
		a, b string
		w    bool
	}{{"v1.10", "1.9", true}, {"1.9", "1.10", false}, {"v1.15", "1.15", false}, {"2.0", "1.99", true}, {"1.15.1", "1.15", true}} {
		if newer(c.a, c.b) != c.w {
			t.Error(c)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("mexeria no registro")
	}
	t.Setenv("HOME", t.TempDir())
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("novo")))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/latest"):
			fmt.Fprint(w, `{"tag_name":"v99.0"}`)
		case strings.HasSuffix(r.URL.Path, "SHA256SUMS"):
			fmt.Fprintf(w, "%s  lombada-%s-%s\n", sum, runtime.GOOS, runtime.GOARCH)
		default:
			fmt.Fprint(w, "novo")
		}
	}))
	defer s.Close()
	t.Setenv("LOMBADA_GH", s.URL)
	t.Setenv("LOMBADA_GHA", s.URL)
	if err := cmdUpdate(); err != nil {
		t.Fatal(err)
	}
	to, _ := installTo()
	if d, _ := os.ReadFile(to); string(d) != "novo" {
		t.Fatal("não instalou")
	}
	sum = strings.Repeat("0", 64)
	os.WriteFile(to, []byte("velho"), 0o755)
	if cmdUpdate() == nil {
		t.Fatal("aceitou arquivo adulterado")
	}
	if d, _ := os.ReadFile(to); string(d) != "velho" {
		t.Fatal("estragou o instalado")
	}
}
