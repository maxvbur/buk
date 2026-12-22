package main

import "testing"

// respostas reais do Open Library e da Apple BR (22/12/2026), resumidas
func TestRankReal(t *testing.T) {
	type b = Book
	c := "capa"
	for _, x := range []struct {
		q, title, author string
		ol, ap           []Book
	}{
		{"duna", "Duna", "Frank Herbert",
			[]b{{Title: "Sisterhood of Dune", Author: "Brian Herbert", Pages: 568, Cover: c}, {Title: "Dune", Author: "Frank Herbert", Pages: 604, Cover: c}, {Title: "DUNA", Author: "Muriel Villanueva Perarnau", Pages: 180, Cover: c}, {Title: "Casa na duna", Author: "Carlos de Oliveira", Cover: c}},
			[]b{{Title: "Duna", Author: "Frank Herbert", Cover: c}, {Title: "Duna", Author: "RocketPig", Cover: c}, {Title: "Messias de Duna", Author: "Frank Herbert", Cover: c}}},
		{"c programming modern approach king", "C programming", "K. N. King",
			[]b{{Title: "C programming", Author: "K. N. King", Pages: 824, Cover: c}, {Title: "Artificial Intelligence: a modern approach", Author: "Stuart J. Russell", Pages: 1144, Cover: c}, {Title: "C Programming", Author: "&nbsp;K. N. King", Pages: 216}, {Title: "C Programming a Modern Approach", Author: "Harry Chaudhary.", Pages: 394}},
			[]b{{Title: "Systems Development with Rust: A Modern Approach to Low-Level Programming", Author: "Aaron Blake", Cover: c}, {Title: "C Programming", Author: "Netra", Cover: c}}},
		{"é assim que acaba", "É assim que acaba", "Colleen Hoover",
			[]b{{Title: "It Ends With Us", Author: "Colleen Hoover", Pages: 384, Cover: c}, {Title: "É assim que acaba ", Cover: c}, {Title: "É assim que acaba "}},
			[]b{{Title: "É assim que acaba", Author: "Colleen Hoover", Cover: c}, {Title: "É assim que começa (Vol. 2 É assim que acaba)", Author: "Colleen Hoover", Cover: c}}},
		{"quarto de despejo", "Quarto de Despejo", "Carolina Maria de Jesus",
			[]b{{Title: "Quarto de Despejo", Author: "Carolina Maria de Jesus", Pages: 182, Cover: c}, {Title: "Quarto de despejo (teatro)", Author: "Edy Lima"}, {Title: "Quarto de despejo", Author: "Denise Gabriel Witzel"}},
			[]b{{Title: "Quarto de Despejo — Carolina Maria de Jesus (análise de livro)", Author: "Tomás Rodrigues", Cover: c}, {Title: "Carolina Maria de Jesus", Author: "Joel Rufino dos Santos", Cover: c}}},
		{"corpus delicti juli zeh", "Corpus Delicti", "Juli Zeh",
			[]b{{Title: "Corpus Delicti", Author: "Juli Zeh", Pages: 247, Cover: c}, {Title: "Fragen zu Corpus Delicti", Author: "Juli Zeh", Pages: 227}},
			[]b{{Title: "Corpus Delicti von Juli Zeh", Author: "Juli Zeh & Mario Leis", Cover: c}}},
		{"harry potter e a pedra filosofal", "Harry Potter e a Pedra Filosofal", "J.K. Rowling",
			[]b{{Title: "Harry Potter and the Philosopher's Stone", Author: "J. K. Rowling", Pages: 302, Cover: c}},
			[]b{{Title: "Harry Potter e a Pedra Filosofal", Author: "J.K. Rowling & Lia Wyler", Cover: c}, {Title: "The Adventures of Harry Potter", Author: "Harsh Agarwal", Cover: c}}},
		{"a canção de aquiles", "A canção de Aquiles", "Madeline Miller",
			[]b{{Title: "The Song of Achilles", Author: "Madeline Miller", Pages: 386, Cover: c}, {Title: "Energia nuclear e outras mitologias", Author: "Rogério C. de Cerqueira Leite"}},
			[]b{{Title: "A canção de Aquiles", Author: "Madeline Miller", Cover: c}, {Title: "Pandora", Author: "Susan Stokes-Chapman", Cover: c}}},
	} {
		l := rank(merge(nil, x.ol, x.ap), x.q)
		if l[0].Title != x.title || l[0].Author != x.author {
			t.Errorf("%s: %s / %s", x.q, l[0].Title, l[0].Author)
		}
		n := 0
		for _, r := range l {
			if normKey(r.Title) == normKey(x.title) && r.Author == "" {
				n++
			}
		}
		if n > 0 {
			t.Errorf("%s: sobrou registro sem autor", x.q)
		}
	}

	l := rank(merge(nil, []b{{Title: "C programming", Author: "K. N. King", Cover: c}, {Title: "Artificial Intelligence: A Modern Approach", Author: "Stuart J. Russell", Cover: c}, {Title: "C Programming a Modern Approach", Author: "Harry Chaudhary."}}, nil), "c programming a modern approach")
	if l[0].Author != "K. N. King" && l[1].Author != "K. N. King" {
		t.Errorf("King sumiu do topo: %+v", l)
	}
}
