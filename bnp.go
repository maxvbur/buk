package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Dados abertos da Biblioteca Nacional de Portugal (PORBASE): todo livro publicado lá, por ISBN.
func searchBNP(isbn string) (Book, error) {
	req, err := http.NewRequest("GET", envOr("LOMBADA_BN", "https://urn.porbase.org")+"/isbn/dc/xml?id="+isbn, nil)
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

var (
	reLife  = regexp.MustCompile(`,?\s*\d{3,4}\??\s*-\s*(?:\d{3,4})?\??\.?$`)
	reBNPpg = regexp.MustCompile(`^(.*?)\s*(?:p\.|S\.|Seiten)`)
	reInt   = regexp.MustCompile(`\d+`)
)

func parseDC(doc string) (Book, error) {
	var b Book
	dec := xml.NewDecoder(strings.NewReader(doc))
	dec.Strict = false
	for {
		t, err := dec.Token()
		if err != nil {
			break
		}
		if e, ok := t.(xml.EndElement); ok && e.Name.Local == "dc" && b.Title != "" {
			break // só o primeiro registro
		}
		s, ok := t.(xml.StartElement)
		if !ok || s.Name.Local == "dc" {
			continue
		}
		var v string
		switch s.Name.Local {
		case "title", "creator", "date", "format", "identifier":
			if dec.DecodeElement(&v, &s) != nil {
				continue
			}
		default:
			continue
		}
		v = strings.TrimSpace(v)
		switch s.Name.Local {
		case "title":
			if b.Title == "" { // <O >livro: marca de artigo do catálogo
				b.Title = strings.Join(strings.Fields(strings.NewReplacer("<", "", ">", "").Replace(v)), " ")
				if t, _, ok := strings.Cut(b.Title, " / "); ok { // "Título / Autor"
					b.Title = t
				}
				b.Title = strings.Replace(b.Title, " : ", ": ", 1)
			}
		case "creator":
			if b.Author == "" {
				v, _, _ = strings.Cut(v, "[") // [Verfasser]
				v = reLife.ReplaceAllString(strings.TrimSpace(v), "")
				if sur, name, ok := strings.Cut(v, ","); ok {
					v = strings.TrimSpace(name) + " " + strings.TrimSpace(sur)
				}
				b.Author = v
			}
		case "date":
			b.Year, _ = strconv.Atoi(reYear.FindString(v))
		case "format": // "79, [1] p., il., 19 cm"
			if m := reBNPpg.FindStringSubmatch(v); m != nil && b.Pages == 0 {
				for _, n := range reInt.FindAllString(m[1], -1) {
					i, _ := strconv.Atoi(n)
					b.Pages += i
				}
				if b.Pages > 9999 {
					b.Pages = 0
				}
			}
		case "identifier":
			if b.Cover == "" && isLink(v) && strings.Contains(v, "winlibimg") {
				v = strings.Replace(v, "http://rnod.", "https://rnod.", 1)
				b.Cover = strings.TrimSuffix(v, "&save=true")
			}
		}
	}
	if b.Title == "" {
		return b, errors.New("não tem esse ISBN")
	}
	return b, nil
}

// diag mostra o que cada fonte respondeu, pra saber quem tá mentindo.
func diag(q string) {
	fmt.Println("lombada", version)
	show := func(name string, f func() ([]Book, error)) {
		t := time.Now()
		l, err := f()
		ms := time.Since(t).Milliseconds()
		switch {
		case err != nil:
			fmt.Printf("%-20s ERRO    %5dms  %v\n", name, ms, err)
		case len(l) == 0:
			fmt.Printf("%-20s nada    %5dms\n", name, ms)
		default:
			capa := "sem capa"
			if l[0].Cover != "" {
				capa = "com capa"
				if _, err := fetchImage(l[0].Cover); err != nil {
					capa = "capa não baixa: " + err.Error()
				}
			}
			fmt.Printf("%-20s achou %d %5dms  %s | %s | %d p. | %s\n", name, len(l), ms, l[0].Title, l[0].Author, l[0].Pages, capa)
		}
	}
	n, ok := cleanISBN(q)
	g := q
	if ok {
		g = "isbn:" + n
		if name, f := national(n); f != nil {
			show(name, func() ([]Book, error) {
				b, err := f(n)
				if err != nil {
					return nil, err
				}
				return []Book{b}, nil
			})
		}
	}
	show("Google Books", func() ([]Book, error) { return searchGB(g) })
	show("Open Library", func() ([]Book, error) { return searchOL(g) })
	show("Apple Books", func() ([]Book, error) {
		if ok {
			return appleGet("/lookup?country=pt&isbn=" + n)
		}
		return searchAP(q)
	})
	show("Bertrand", func() ([]Book, error) {
		if ok {
			q = n
		}
		return searchBertrand(q, 3)
	})
	show(">> resultado final", func() ([]Book, error) { return searchBooks(q) })
}
