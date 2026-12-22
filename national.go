package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// BrasilAPI: junta CBL (a agência do ISBN no Brasil), Mercado Editorial e outras.
func searchBR(isbn string) (Book, error) {
	var r struct {
		Title    string   `json:"title"`
		Subtitle string   `json:"subtitle"`
		Authors  []string `json:"authors"`
		Year     int      `json:"year"`
		Pages    int      `json:"page_count"`
		Cover    string   `json:"cover_url"`
	}
	if err := getJSON(envOr("LOMBADA_BR", "https://brasilapi.com.br")+"/api/isbn/v1/"+isbn, &r); err != nil {
		return Book{}, err
	}
	b := Book{Title: r.Title, Year: r.Year, Pages: r.Pages, Cover: r.Cover, ISBN: isbn}
	if r.Subtitle != "" && !strings.Contains(r.Title, r.Subtitle) {
		b.Title += ": " + r.Subtitle
	}
	if len(r.Authors) > 0 {
		b.Author = r.Authors[0]
	}
	if b.Title == "" {
		return b, fmt.Errorf("não tem esse ISBN")
	}
	return b, nil
}

// Biblioteca Nacional da Alemanha (SRU, dados abertos).
func searchDNB(isbn string) (Book, error) {
	u := envOr("LOMBADA_DNB", "https://services.dnb.de") + "/sru/dnb?version=1.1&operation=searchRetrieve&recordSchema=oai_dc&maximumRecords=1&query=" + url.QueryEscape("isbn="+isbn)
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return Book{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := httpc.Do(req)
	if err != nil {
		return Book{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Book{}, fmt.Errorf("http %d", res.StatusCode)
	}
	d, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return Book{}, err
	}
	b, err := parseDC(string(d))
	if err == nil {
		b.ISBN = isbn
	}
	return b, err
}

// national escolhe a biblioteca do país pelo prefixo do ISBN.
func national(n string) (string, func(string) (Book, error)) {
	if len(n) == 10 {
		n = "978" + n
	}
	switch {
	case strings.HasPrefix(n, "97885"), strings.HasPrefix(n, "97865"):
		return "BrasilAPI", searchBR
	case strings.HasPrefix(n, "978972"), strings.HasPrefix(n, "978989"):
		return "Bibl. Nacional PT", searchBNP
	case strings.HasPrefix(n, "9783"):
		return "Bibl. Nacional DE", searchDNB
	}
	return "", nil
}

// searchISBN: a biblioteca do país manda no texto, as outras completam o que faltar.
func searchISBN(n string) ([]Book, error) {
	var nat []Book
	natDone := make(chan bool)
	go func() {
		defer close(natDone)
		if _, f := national(n); f != nil {
			if b, err := f(n); err == nil {
				nat = []Book{b}
			}
		}
	}()
	art := make(chan string, 1)
	go func() { art <- isbnCover(n) }()
	gb, ol, ap, err := ask(
		func() ([]Book, error) { return searchGB("isbn:" + n) },
		func() ([]Book, error) { return searchOL("isbn:" + n) },
		func() ([]Book, error) {
			l, err := appleGet("/lookup?country=br&isbn=" + n)
			if len(l) == 0 {
				l, err = appleGet("/lookup?country=pt&isbn=" + n)
			}
			return l, err
		})
	<-natDone
	exact := <-art
	all := append(append(append(nat, gb...), ap...), ol...) // mesmo ISBN = mesmo livro, não importa a grafia
	if len(all) == 0 || isPT(n) && (all[0].Cover == "" || all[0].Pages == 0) {
		if b, ok := bertrandISBN(n); ok {
			all = append(all, b)
		}
	}
	if len(all) == 0 {
		return nil, err
	}
	b := all[0]
	own := b.Cover
	for _, o := range all[1:] {
		b.Author = first(b.Author, o.Author)
		b.Cover = first(b.Cover, o.Cover)
		if b.Pages == 0 {
			b.Pages = o.Pages
		}
		if b.Year == 0 {
			b.Year = o.Year
		}
		if len(b.Genres) == 0 {
			b.Genres = o.Genres
		}
	}
	if exact != "" && (own == "" || exact == amazonImage(isbn10(n))) { // a capa dessa edição, não a da obra
		b.Cover = exact
	}
	if b.Cover == "" && b.Author != "" {
		if l, err := searchAP(b.Title + " " + b.Author); err == nil {
			for _, x := range l {
				if sameBook(x, b) {
					b.Cover = x.Cover
					break
				}
			}
		}
	}
	b.ISBN = n
	return []Book{b}, nil
}
