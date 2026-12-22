package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// formatos copiados das respostas reais (22/12/2026)
func TestNational(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		switch {
		case strings.Contains(r.URL.Path, "/api/isbn/v1/9788532530783"):
			w.Write([]byte(`{"isbn":"9788532530783","title":"Harry Potter e a pedra filosofal","subtitle":null,"authors":[],"publisher":"Editora Rocco","year":null,"page_count":null,"cover_url":null,"provider":"cbl"}`))
		case strings.Contains(r.URL.Path, "/sru/dnb"):
			w.Write([]byte(`<searchRetrieveResponse xmlns="http://www.loc.gov/zing/srw/"><numberOfRecords>1</numberOfRecords><records><record><recordData><dc xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Corpus Delicti : ein Prozess / Juli Zeh</dc:title><dc:creator>Zeh, Juli [Verfasser]</dc:creator><dc:date>2010</dc:date><dc:format>263 S.</dc:format></dc></recordData></record></records></searchRetrieveResponse>`))
		case r.URL.Path == "/search.json" && q == "isbn:9788532530783":
			w.Write([]byte(`{"docs":[{"title":"Harry Potter and the Philosopher's Stone","author_name":["J. K. Rowling"],"number_of_pages_median":302,"cover_i":7}]}`))
		case r.URL.Path == "/search.json" && strings.HasPrefix(q, "harry"):
			w.Write([]byte(`{"docs":[{"title":"Harry Potter and the Philosopher's Stone","author_name":["J. K. Rowling"],"number_of_pages_median":302,"cover_i":7}]}`))
		case r.URL.Path == "/search.json" && strings.HasPrefix(q, "c prog"):
			w.Write([]byte(`{"docs":[{"title":"C Programming","author_name":["&nbsp;K. N. King"],"number_of_pages_median":216},{"title":"dom casmurro /","author_name":["machado de assis"]}]}`))
		case r.URL.Path == "/search":
			w.Write([]byte(`{"results":[{"trackName":"The Adventures of Harry Potter","artistName":"Harsh Agarwal","artworkUrl100":"x"},{"trackName":"Harry Potter e a Pedra Filosofal","artistName":"J.K. Rowling & Lia Wyler","artworkUrl100":"y"}]}`))
		case r.URL.Path == "/lookup":
			w.Write([]byte(`{"results":[]}`))
		case r.URL.Path == "/search.json":
			w.Write([]byte(`{"docs":[]}`))
		default:
			w.WriteHeader(429)
		}
	}))
	defer s.Close()
	for _, k := range []string{"OL", "OLC", "GB", "AP", "BT", "BN", "BR", "DNB"} {
		t.Setenv("LOMBADA_"+k, s.URL)
	}
	l, err := searchBooks("978-85-325-3078-3")
	if err != nil || len(l) != 1 || l[0].Title != "Harry Potter e a pedra filosofal" || l[0].Author != "J. K. Rowling" || l[0].Pages != 302 || l[0].Cover == "" {
		t.Fatalf("%v %+v", err, l)
	}
	l, err = searchBooks("9783442740666")
	if err != nil || len(l) != 1 || l[0].Title != "Corpus Delicti: ein Prozess" || l[0].Author != "Juli Zeh" || l[0].Pages != 263 {
		t.Fatalf("%v %+v", err, l)
	}
	l, _ = searchBooks("harry potter e a pedra filosofal")
	if l[0].Title != "Harry Potter e a Pedra Filosofal" || l[0].Author != "J.K. Rowling" {
		t.Fatalf("%+v", l)
	}
	l, _ = searchBooks("c programming king")
	if l[0].Author != "K. N. King" {
		t.Fatalf("%+v", l[0])
	}
	if b := tidy(Book{Title: "dom casmurro /", Author: "machado de assis"}); b.Title != "dom casmurro" || sameKey(b) != sameKey(Book{Title: "Dom Casmurro", Author: "Machado de Assis"}) {
		t.Fatalf("%+v", b)
	}
}

func TestAppleSmallCover(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "600x600") {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer s.Close()
	if d, err := fetchImage(s.URL + "/a/600x600bb.jpg"); err != nil || string(d) != "ok" {
		t.Fatal(err)
	}
}
