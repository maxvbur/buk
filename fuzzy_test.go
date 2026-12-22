package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSim(t *testing.T) {
	for _, x := range [][2]string{{"bixos", "bichos"}, {"clarisse", "clarice"}, {"metamorfoze", "metamorfose"}, {"casmuro", "casmurro"}, {"machdo", "machado"},
		{"mahcado", "machado"}, {"dostoievsky", "dostoievski"}, {"delikti", "delicti"}, {"orwel", "orwell"}, {"aradu", "arado"}, {"shakespear", "shakespeare"}, {"nietzche", "nietzsche"}, {"saramgo", "saramago"}} {
		if s := sim(x[0], x[1], false); s < 0.7 {
			t.Errorf("%v: %.2f", x, s)
		}
	}
	for _, x := range [][2]string{{"castigo", "castelo"}, {"kafka", "kanda"}, {"duna", "nome"}, {"rosa", "raiz"}, {"crime", "clima"}, {"dom", "som"}} {
		if s := sim(x[0], x[1], false); s > 0 {
			t.Errorf("%v parecidos demais: %.2f", x, s)
		}
	}
}

// Simula as bases com as respostas reais medidas em 22/12/2026: o Open Library não perdoa erro, a Apple perdoa um pouco.
func TestTypos(t *testing.T) {
	typePause = 0
	apple.at = nil
	type r = [2]string
	store := map[string][]r{
		"torto aradu":                     {{"Torto arado", "Itamar Vieira Junior"}, {"Torto Arado (Prémio LeYa 2018)", "Itamar Vieira Junior"}},
		"clarisse lispector hora estrela": {{"A hora da estrela: edição com manuscritos e ensaios inéditos", "Clarice Lispector"}, {"Coleção Clarice Lispector Manuscritos", "Clarice Lispector & Pedro Karp Vasquez"}},
		"hary poter pedra filosofal":      {{"Harry Potter e a Pedra Filosofal de J. K. Rowling (Análise do livro)", "Lucile Lhoste"}, {"Harry Potter e a Pedra Filosofal", "J.K. Rowling & Lia Wyler"}},
		"dostoievsky crime castigo":       {{"Crime e Castigo", "Fiódor Dostoiévski"}},
		"kafka metamorfoze":               {{"Metamorfozė", "Franz Kafka"}, {"Metamorfoz Portreler", "Bülent Korucu"}},
		"kafka metamorfose":               {{"A Metamorfose", "Franz Kafka"}},
		"dom casmurro machado":            {{"Dom Casmurro", "Machado de Assis"}},
		"orwel revolucao":                 {{"A Revolução dos Bichos", "George Orwell"}},
		"corpus zeh":                      {{"Corpus Delicti von Juli Zeh", "Juli Zeh & Mario Leis"}},
		"corpus delikti":                  {{"Corpus delicti", "Elias Palm"}, {"Corpus Delicti", "John Foxjohn"}},
	}
	open := map[string][]r{
		"corpus zeh":                {{"Corpus Delicti", "Juli Zeh"}, {"Fragen zu Corpus Delicti", "Juli Zeh"}},
		"dostoievsky crime castigo": {{"Преступление и наказание", "Фёдор Достоевский"}, {"Crime e castigo", "Фёдор Достоевский"}},
		"dom casmurro machado":      {{"Dom Casmurro", "Machado de Assis"}},
	}
	wiki := map[string]string{"dom casmuro machdo": "dom casmurro machado", "kafka metamorfoze": "kanda metamorfose", "orwel revolucao bixos": "ordem revolução bixos", "dostoievsky crime castigo": "dostoievski crime castelo"}
	var count atomic.Int64
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		count.Add(1)
		v := q.URL.Query()
		var o any
		switch q.URL.Path {
		case "/search":
			l := []map[string]string{}
			for _, x := range store[v.Get("term")] {
				l = append(l, map[string]string{"trackName": x[0], "artistName": x[1], "artworkUrl100": "http://c/" + x[0]})
			}
			o = map[string]any{"results": l}
		case "/search.json":
			l := []map[string]any{}
			for _, x := range open[v.Get("q")] {
				l = append(l, map[string]any{"title": x[0], "author_name": []string{x[1]}, "number_of_pages_median": 200, "cover_i": 1})
			}
			o = map[string]any{"docs": l}
		case "/w/api.php":
			o = map[string]any{"query": map[string]any{"searchinfo": map[string]string{"suggestion": wiki[v.Get("srsearch")]}}}
		default:
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(o)
	}))
	defer s.Close()
	for _, k := range []string{"OL", "OLC", "GB", "AP", "BT", "WK"} {
		t.Setenv("LOMBADA_"+k, s.URL)
	}
	for q, want := range map[string]string{
		"dom casmuro machdo":              "Dom Casmurro",
		"torto aradu":                     "Torto arado",
		"orwel revolucao bixos":           "A Revolução dos Bichos",
		"clarisse lispector hora estrela": "A hora da estrela: edição com manuscritos e ensaios inéditos",
		"hary poter pedra filosofal":      "Harry Potter e a Pedra Filosofal",
		"dostoievsky crime castigo":       "Crime e Castigo",
		"kafka metamorfoze":               "A Metamorfose",
		"corpus delikti zeh":              "Corpus Delicti",
	} {
		count.Store(0)
		apple.at = nil
		l, err := searchBooks(q)
		if err != nil || len(l) == 0 || !strings.EqualFold(l[0].Title, want) || q == "corpus delikti zeh" && l[0].Author != "Juli Zeh" {
			t.Errorf("%s: %v %+v", q, err, l)
		}
		n := count.Load()
		if _, err := searchBooks(q); err != nil || count.Load() != n {
			t.Errorf("%s: não usou a memória (%d→%d)", q, n, count.Load())
		}
		t.Logf("%-34s %d chamadas", q, n)
	}
}

func TestLocalFuzzy(t *testing.T) {
	a := &App{query: Input{}, books: []*Book{{Title: "O Nome da Rosa", Author: "Umberto Eco"}, {Title: "Dom Casmurro", Author: "Machado de Assis"}, {Title: "Duna", Author: "Frank Herbert"}}}
	for q, want := range map[string]string{"machdo casmuro": "Dom Casmurro", "eco rosa": "O Nome da Rosa", "herbet": "Duna", "du": "Duna", "asmur": "Dom Casmurro"} {
		a.query.Set(q)
		if l := a.shelf(); len(l) != 1 || l[0].Title != want {
			t.Errorf("%q: %d", q, len(l))
		}
	}
}

func BenchmarkRank(b *testing.B) {
	var l []Book
	for i := 0; i < 60; i++ {
		l = append(l, Book{Title: "A Revolução dos Bichos e outras histórias", Author: "George Orwell"})
	}
	for i := 0; i < b.N; i++ {
		rank(l, "orwel revolucao bixos")
	}
}
