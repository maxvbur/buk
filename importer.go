package main

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Colunas aceitas. A primeira grafia é a do Goodreads; as outras, do StoryGraph e parecidos.
var csvCols = map[string][]string{
	"title":  {"title", "titulo"},
	"author": {"author", "authors", "creators", "autor"},
	"isbn13": {"isbn13", "ean_isbn13", "isbn_13", "isbn/uid", "isbn"},
	"isbn10": {"isbn", "upc_isbn10", "isbn_10"},
	"rating": {"my rating", "star rating", "rating", "nota"},
	"pages":  {"number of pages", "pages", "length", "length_of", "paginas"},
	"year":   {"original publication year", "year published", "publish_date", "ano"},
	"year2":  {"year published"},
	"read":   {"date read", "last date read", "completed", "completed_date"},
	"shelf":  {"exclusive shelf", "read status", "status"},
	"tags":   {"bookshelves", "tags"},
	"review": {"my review", "review"},
	"notes":  {"private notes", "notes"},
	"start":  {"began", "began_date"},
	"group":  {"group"},
	"type":   {"item_type"},
}

var (
	reSerie = regexp.MustCompile(`\s*\(([^()]*?),?\s*#\s*([\d.\-–]+)\)\s*$`)
	reBr    = regexp.MustCompile(`(?i)<br\s*/?>`)
)

type imported struct {
	books   []Book
	have    []string // já estavam na estante
	skipped int      // linha sem título
}

func (r imported) summary() string {
	n := map[string]int{}
	for _, b := range r.books {
		n[b.Status]++
	}
	var p []string
	for _, s := range statusOrder {
		if n[s] > 0 {
			p = append(p, fmt.Sprintf("%d %s", n[s], statusLabel[s]))
		}
	}
	return strings.Join(p, ", ")
}

func csvStatus(s string) string {
	switch normKey(s) {
	case "toread", "wanttoread", "queroler", "notbegun", "notstarted", "":
		return Quero
	case "didnotfinish", "dnf", "couldnotfinish", "naoterminei":
		return Largou
	}
	return normStatus(s)
}

func csvDate(s string) string {
	s = strings.TrimSpace(s)
	for _, f := range []string{"2006/01/02", "2006-01-02", "2006/1/2", "02/01/2006", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(f, s); err == nil {
			return dayStr(t)
		}
	}
	return ""
}

func plainText(s string) string {
	s = reBr.ReplaceAllString(s, "\n")
	s = html.UnescapeString(reTag.ReplaceAllString(s, ""))
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") { // não deixa a resenha virar seção da nota
			l = `\` + l
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// readCSV entende a exportação do Goodreads e separa o que ainda não existe na estante.
func readCSV(path string, have []*Book) (imported, error) {
	var r imported
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	first, _, _ := strings.Cut(text, "\n")
	c := csv.NewReader(strings.NewReader(text))
	c.LazyQuotes, c.FieldsPerRecord = true, -1
	if strings.Count(first, ";") > strings.Count(first, ",") { // passou pelo Excel brasileiro
		c.Comma = ';'
	}
	rows, err := c.ReadAll()
	if err != nil {
		return r, fmt.Errorf("esse CSV tá quebrado: %w", err)
	}
	if len(rows) == 0 {
		return r, errors.New("esse arquivo tá vazio")
	}
	at := map[string]int{}
	for k, names := range csvCols {
	find:
		for _, n := range names {
			for i, h := range rows[0] {
				if fold(strings.TrimSpace(h)) == n {
					at[k] = i
					break find
				}
			}
		}
	}
	if _, ok := at["title"]; !ok {
		return r, errors.New("não conheço esse CSV: falta a coluna do título")
	}
	known := map[string]string{}
	remember := func(b Book) {
		known[sameKey(b)] = b.Title
		if n, ok := cleanISBN(b.ISBN); ok {
			known[n] = b.Title
		}
	}
	for _, b := range have {
		remember(*b)
	}
	for _, row := range rows[1:] {
		get := func(k string) string {
			if i, ok := at[k]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		if t := fold(get("type")); t != "" && t != "book" && t != "books" { // o Libib também guarda filme e jogo
			r.skipped++
			continue
		}
		b := Book{Title: strings.Join(strings.Fields(get("title")), " "), Author: strings.Join(strings.Fields(get("author")), " ")}
		if b.Title == "" {
			r.skipped++
			continue
		}
		if m := reSerie.FindStringSubmatch(b.Title); m != nil { // "Duna (Crônicas de Duna, #1)"
			if t := reSerie.ReplaceAllString(b.Title, ""); t != "" {
				b.Title, b.Series = t, strings.TrimSpace(m[1])+" #"+m[2]
			}
		}
		for _, k := range []string{"isbn13", "isbn10"} { // vem como ="978..."
			if n, ok := cleanISBN(strings.Trim(get(k), `="' `)); ok && b.ISBN == "" {
				b.ISBN = n
			}
		}
		if n, _, ok := strings.Cut(b.Author, ", "); ok && strings.Contains(n, " ") { // "Fulano de Tal, Outra Pessoa"
			b.Author = n
		}
		if g := get("group"); g != "" && b.Series == "" {
			b.Series = g
		}
		b.Pages, b.Rating = min(99999, int(num(get("pages")))), min(5, num(get("rating")))
		b.Status = csvStatus(get("shelf"))
		b.Year, _ = strconv.Atoi(reYear.FindString(first2(get("year"), get("year2"))))
		b.Start = csvDate(get("start"))
		if b.Status == Lido {
			b.Page, b.End = b.Pages, csvDate(get("read"))
		}
		for _, t := range strings.Split(get("tags"), ",") { // prateleira sua vira gênero
			if normStatus(t) == Nunca { // etiqueta "não vou ler" no Libib, prateleira no Goodreads
				if b.Status != Lido {
					b.Status = Nunca
				}
				continue
			}
			switch t = strings.TrimSpace(t); csvKey(t) {
			case "", "read", "toread", "currentlyreading", "didnotfinish", csvKey(get("shelf")):
			default:
				b.Genres = append(b.Genres, strings.ToLower(strings.ReplaceAll(t, "-", " ")))
			}
		}
		b.Body = strings.TrimSpace(plainText(get("review")) + "\n\n" + plainText(get("notes")))
		dup, ok := known[sameKey(b)]
		if !ok && b.ISBN != "" {
			dup, ok = known[b.ISBN]
		}
		if ok {
			r.have = append(r.have, dup)
			continue
		}
		remember(b)
		r.books = append(r.books, b)
	}
	return r, nil
}

func csvKey(s string) string { return normKey(s) }

func first2(a, b string) string {
	if num(a) > 0 {
		return a
	}
	return b
}

// AddAll cria as notas de uma vez, com um desfazer só.
func (v *Vault) AddAll(l []Book, label string) (int, error) {
	from := len(v.undo)
	batch := undoRec{label: label}
	for i, b := range l {
		if _, err := v.Add(b); err != nil {
			if len(batch.many) > 0 {
				v.remember(batch)
			}
			return i, err
		}
		batch.many = append(batch.many, v.undo[len(v.undo)-1])
		v.undo = v.undo[:min(from, len(v.undo)-1)]
	}
	if len(batch.many) > 0 {
		v.remember(batch)
	}
	return len(l), nil
}

// newestCSV acha a exportação mais nova na pasta de downloads.
func newestCSV() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	type f struct {
		p string
		t time.Time
	}
	var l []f
	for _, d := range []string{"Downloads", "Transferências", "Desktop"} {
		var m []string
		for _, n := range []string{"*oodreads*.csv", "*ibib*.csv", "*ibrary*.csv", "*ollection*.csv"} {
			x, _ := filepath.Glob(filepath.Join(h, d, n))
			m = append(m, x...)
		}
		for _, p := range m {
			if i, err := os.Stat(p); err == nil {
				l = append(l, f{p, i.ModTime()})
			}
		}
	}
	if len(l) == 0 {
		return ""
	}
	sort.Slice(l, func(i, j int) bool { return l[i].t.After(l[j].t) })
	return l[0].p
}

// importCmd é o `lombada importa`.
func importCmd(cfg Config, args []string) error {
	if cfg.Vault == "" {
		return errors.New("abre o lombada uma vez sem argumento pra escolher a vault")
	}
	yes, path := false, ""
	for _, a := range args {
		if a == "-s" || a == "--sim" {
			yes = true
		} else {
			path = cleanPath(a)
		}
	}
	if path == "" {
		if path = newestCSV(); path == "" {
			return errors.New("não achei CSV do Goodreads nem do Libib em Downloads. passa o caminho: lombada importa arquivo.csv")
		}
	}
	v := NewVault(cfg.Vault, cfg.Pasta)
	v.UseIndex(cacheDir())
	have, _, err := v.Scan(true)
	if err != nil {
		return err
	}
	r, err := readCSV(path, have)
	if err != nil {
		return err
	}
	fmt.Println(path)
	if len(r.have) > 0 {
		fmt.Printf("%d já estão na estante, não mexo\n", len(r.have))
	}
	if len(r.books) == 0 {
		fmt.Println("nada novo pra trazer")
		return nil
	}
	fmt.Printf("%s: %s\n", plural(len(r.books), "livro novo", "livros novos"), r.summary())
	for i, b := range r.books {
		if i == 8 && len(r.books) > 9 {
			fmt.Printf("  … e mais %d\n", len(r.books)-8)
			break
		}
		fmt.Printf("  %s, %s\n", b.Title, b.Author)
	}
	if !yes {
		fmt.Printf("crio as notas em %s? [s/N] ", v.BookDir())
		l, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := fold(strings.TrimSpace(l)); a != "s" && a != "sim" {
			fmt.Println("beleza, não mexi em nada")
			return nil
		}
	}
	n, err := v.AddAll(r.books, "importação")
	if err != nil {
		return fmt.Errorf("parei no %dº livro: %w", n+1, err)
	}
	fmt.Printf("pronto, %s. abre o lombada que as capas vão chegando\n", plural(n, "nota criada", "notas criadas"))
	return nil
}

func (a *App) askImport() {
	if a.demo {
		a.say("na demo não, faz na sua estante")
		return
	}
	m := &Modal{title: "importar estante", hint: "caminho do CSV do Goodreads ou do Libib. arrastar o arquivo pra cá também serve", input: true, ok: func(t string) {
		if t == "" {
			return
		}
		r, err := readCSV(cleanPath(t), a.books)
		if err != nil {
			a.fail(err)
			return
		}
		if len(r.books) == 0 {
			a.say("nada novo, os %d já tão aqui", len(r.have))
			return
		}
		h := r.summary() + "."
		if len(r.have) > 0 {
			h += fmt.Sprintf(" %d você já tem, esses eu não mexo.", len(r.have))
		}
		bring := func() {
			n, err := a.vault.AddAll(r.books, fmt.Sprintf("importação de %d livros", len(r.books)))
			a.finding, a.detail, a.view = false, "", vEstante
			a.rescan()
			if err != nil {
				a.fail(fmt.Errorf("parei no %dº: %w", n+1, err))
				return
			}
			a.say("%d livros na estante, sua culta. as capas vão chegando", n)
		}
		a.modal = &Modal{title: plural(len(r.books), "livro novo", "livros novos"), hint: h, items: []item{
			{"trazer tudo", bring},
			{"trazer tudo como \"não vou ler\"", func() {
				for i := range r.books {
					if r.books[i].Status != Lido {
						r.books[i].Status = Nunca
					}
				}
				bring()
				a.setFilter(Nunca)
			}},
			{"deixa pra lá", func() {}},
		}}
	}}
	m.in.Set(newestCSV())
	a.modal = m
}
