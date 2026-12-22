package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// A Amazon guarda a capa de cada edição num endereço com o ISBN-10. É só a imagem, sem abrir a loja.
func amazonImage(code string) string {
	return envOr("LOMBADA_AM", "https://m.media-amazon.com") + "/images/P/" + code + ".01._SCLZZZZZZZ_.jpg"
}

// isbn10 converte; livro 979 não tem ISBN-10.
func isbn10(isbn string) string {
	n, ok := cleanISBN(isbn)
	if ok && len(n) == 10 {
		return n
	}
	if !ok || !strings.HasPrefix(n, "978") {
		return ""
	}
	sum := 0
	for i, r := range n[3:12] {
		sum += int(r-'0') * (10 - i)
	}
	d := (11 - sum%11) % 11
	if d == 10 {
		return n[3:12] + "X"
	}
	return n[3:12] + fmt.Sprint(d)
}

func isbn13(n string) string {
	if len(n) != 10 {
		return n
	}
	n = "978" + n[:9]
	sum := 0
	for i, r := range n {
		sum += int(r-'0') * (1 + i%2*2)
	}
	return n + fmt.Sprint((10-sum%10)%10)
}

// realCover confere que é imagem de verdade: sem capa, a Amazon manda um pontinho de 1x1.
func realCover(u string) bool {
	d, err := fetchImage(u)
	if err != nil {
		return false
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(d))
	return err == nil && c.Width >= 60 && c.Height >= 60
}

func amazonCover(isbn string) string {
	if n := isbn10(isbn); n != "" {
		if u := amazonImage(n); realCover(u) {
			return u
		}
	}
	return ""
}

var reASIN = regexp.MustCompile(`/(?:dp|gp/product|gp/aw/d|product)/([A-Z0-9]{10})(?:[/?#]|$)`)

// asin tira o código do produto de um link da Amazon (/dp/8535914846).
func asin(link string) string {
	u, err := url.Parse(link)
	if err != nil || !strings.Contains("."+u.Hostname(), ".amazon.") {
		return ""
	}
	if m := reASIN.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

// fromAmazon: em livro físico o código do link é o ISBN-10, aí dá pra achar nas bases.
func fromAmazon(link string) (Book, bool) {
	c := asin(link)
	if n, ok := cleanISBN(c); ok && len(n) == 10 {
		if l, err := searchISBN(isbn13(n)); err == nil && len(l) > 0 {
			return l[0], true
		}
	}
	return Book{}, false
}

// coverFrom aceita link da imagem, ou da página do livro numa loja.
func coverFrom(t string) (string, error) {
	if !isLink(t) {
		return t, nil
	}
	if c := asin(t); c != "" {
		if u := amazonImage(c); realCover(u) {
			return u, nil
		}
		return "", errors.New("a Amazon não me deu a capa desse. copia o link da imagem que vai")
	}
	if realCover(t) {
		return t, nil
	}
	if b, err := fromShop(t); err == nil && b.Cover != "" && realCover(b.Cover) {
		return b.Cover, nil
	}
	return "", errors.New("não achei capa nesse link")
}

// amazonAll procura a capa da Amazon pra todo livro com ISBN e troca de uma vez, com um desfazer só.
func (a *App) amazonAll() {
	type job struct{ path, isbn, cover string }
	var l []job
	for _, b := range a.books {
		if n := isbn10(b.ISBN); n != "" && !b.Broken && !strings.Contains(b.Cover, a.coverName(b, amazonImage(n))) {
			l = append(l, job{b.Path, n, b.Cover})
		}
	}
	if len(l) == 0 {
		a.say("ninguém pra trocar: ou já é da Amazon, ou tá sem ISBN")
		return
	}
	if a.amazing {
		a.say("calma, ainda tô na Amazon")
		return
	}
	a.modal = &Modal{title: "capas da Amazon", hint: plural(len(l), "livro com ISBN", "livros com ISBN") + " pra olhar. onde a Amazon tiver, troca a capa, até a que você escolheu na mão. u desfaz tudo.", items: []item{
		{"trocar", func() {
			a.amazing = true
			a.say("olhando %s na Amazon. pode ir usando, te aviso", plural(len(l), "livro", "livros"))
			go func() {
				found := map[string]string{}
				for _, j := range l {
					if u := amazonCover(j.isbn); u != "" {
						found[j.path] = u
					}
					time.Sleep(250 * time.Millisecond)
				}
				a.events <- func() {
					a.amazing = false
					var bs []*Book
					for _, j := range l {
						if b := a.book(j.path); b != nil && found[j.path] != "" && b.Cover == j.cover { // mudou no meio? deixa
							bs = append(bs, b)
						}
					}
					n, err := a.vault.EditAll(bs, "capas da Amazon", func(b *Book) KV { return KV{"capa", yamlStr(found[b.Path])} })
					a.rescan()
					if err != nil {
						a.fail(err)
						return
					}
					a.say("%s da Amazon. %d ela não tinha", plural(n, "capa", "capas"), len(l)-len(found))
				}
			}()
		}},
		{"deixa pra lá", func() {}},
	}}
}
