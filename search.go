package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const version = "1.15"

const userAgent = "lombada/" + version + " (estante pessoal de terminal)"

var httpc = &http.Client{Timeout: 9 * time.Second}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func getJSON(u string, v any) error {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := httpc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) { // sem a URL, que pode levar a chave do Google
			return ue.Err
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("http %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(v)
}

func searchOL(q string) ([]Book, error) {
	var r struct {
		Docs []struct {
			Title  string   `json:"title"`
			Sub    string   `json:"subtitle"`
			Author []string `json:"author_name"`
			Year   int      `json:"first_publish_year"`
			Pages  int      `json:"number_of_pages_median"`
			Cover  int      `json:"cover_i"`
		} `json:"docs"`
	}
	u := envOr("LOMBADA_OL", "https://openlibrary.org") + "/search.json?limit=12&fields=title,subtitle,author_name,first_publish_year,number_of_pages_median,cover_i&q=" + url.QueryEscape(q)
	if err := getJSON(u, &r); err != nil {
		return nil, err
	}
	var out []Book
	for _, d := range r.Docs {
		b := Book{Title: d.Title, Pages: d.Pages, Year: d.Year}
		if d.Sub != "" && !strings.Contains(fold(d.Title), fold(d.Sub)) {
			b.Title += ": " + d.Sub
		}
		if len(d.Author) > 0 {
			b.Author = d.Author[0]
		}
		if d.Cover > 0 {
			b.Cover = envOr("LOMBADA_OLC", "https://covers.openlibrary.org") + "/b/id/" + strconv.Itoa(d.Cover) + "-L.jpg"
		}
		out = append(out, b)
	}
	return out, nil
}

func searchGB(q string) ([]Book, error) {
	if googleKey == "" { // sem chave ele recusa sempre, nem gasta a viagem
		return nil, errors.New("desligado, precisa de chave")
	}
	var r struct {
		Items []struct {
			V struct {
				Title string   `json:"title"`
				Auth  []string `json:"authors"`
				Date  string   `json:"publishedDate"`
				Pages int      `json:"pageCount"`
				Cats  []string `json:"categories"`
				IDs   []struct {
					T string `json:"type"`
					I string `json:"identifier"`
				} `json:"industryIdentifiers"`
				Img struct {
					T string `json:"thumbnail"`
				} `json:"imageLinks"`
			} `json:"volumeInfo"`
		} `json:"items"`
	}
	u := envOr("LOMBADA_GB", "https://www.googleapis.com") + "/books/v1/volumes?maxResults=12&printType=books&country=BR&q=" + url.QueryEscape(q)
	if googleKey != "" {
		u += "&key=" + url.QueryEscape(googleKey)
	}
	if err := getJSON(u, &r); err != nil {
		return nil, err
	}
	var out []Book
	for _, it := range r.Items {
		v := it.V
		if v.Title == "" {
			continue
		}
		b := Book{Title: v.Title, Pages: v.Pages}
		if len(v.Auth) > 0 {
			b.Author = v.Auth[0]
		}
		b.Year, _ = strconv.Atoi(reYear.FindString(v.Date))
		for _, c := range v.Cats {
			b.Genres = append(b.Genres, strings.ToLower(c))
		}
		for _, id := range v.IDs {
			if id.T == "ISBN_13" {
				b.ISBN = id.I
			}
		}
		c := strings.Replace(v.Img.T, "&edge=curl", "", 1)
		if strings.HasPrefix(c, "http://books.google") {
			c = "https" + c[4:]
		}
		b.Cover = c
		out = append(out, b)
	}
	return out, nil
}

// googleKey é opcional: sem chave o Google quase sempre responde 429.
var googleKey string

// tidy limpa o lixo que vem dos catálogos: entidades HTML, barra no fim, tradutor grudado no autor.
func tidy(b Book) Book {
	c := func(s string) string { return strings.Join(strings.Fields(html.UnescapeString(s)), " ") }
	b.Title = strings.TrimSpace(strings.TrimRight(c(b.Title), " /:;,"))
	b.Author, _, _ = strings.Cut(c(b.Author), " & ")
	return b
}

func sameKey(b Book) string {
	t, _, _ := strings.Cut(b.Title, ":")
	last := ""
	au, _, _ := strings.Cut(b.Author, " & ")
	au, _, _ = strings.Cut(au, ",")
	if f := strings.Fields(au); len(f) > 0 {
		last = f[len(f)-1]
	}
	return normKey(t) + "|" + normKey(last)
}

// Apple Books, loja brasileira: capa grande e das edições daqui. Não informa páginas.
func searchAP(q string) ([]Book, error) {
	return appleGet("/search?media=ebook&country=br&limit=25&term=" + url.QueryEscape(q))
}

// a Apple aceita poucas consultas por minuto; melhor eu me segurar do que ela me trancar
var apple struct {
	sync.Mutex
	at    []time.Time
	until time.Time
}

const appleMax = 18

// appleLeft: quantas consultas ainda cabem neste minuto.
func appleLeft() int {
	apple.Lock()
	defer apple.Unlock()
	return appleRoom()
}

func appleRoom() int {
	n := time.Now()
	if n.Before(apple.until) {
		return 0
	}
	i := 0
	for i < len(apple.at) && n.Sub(apple.at[i]) > time.Minute {
		i++
	}
	apple.at = apple.at[i:]
	return appleMax - len(apple.at)
}

func appleGet(path string) ([]Book, error) {
	apple.Lock()
	if appleRoom() <= 0 {
		apple.Unlock()
		return nil, errors.New("pausa pra não estourar o limite da Apple")
	}
	apple.at = append(apple.at, time.Now())
	apple.Unlock()
	var r struct {
		Results []struct {
			Title  string   `json:"trackName"`
			Author string   `json:"artistName"`
			Art    string   `json:"artworkUrl100"`
			Date   string   `json:"releaseDate"`
			Genres []string `json:"genres"`
		} `json:"results"`
	}
	if err := getJSON(envOr("LOMBADA_AP", "https://itunes.apple.com")+path, &r); err != nil {
		if m := err.Error(); m == "http 403" || m == "http 429" {
			apple.Lock()
			apple.until = time.Now().Add(time.Minute)
			apple.Unlock()
		}
		return nil, err
	}
	var out []Book
	for _, x := range r.Results {
		if x.Title == "" {
			continue
		}
		b := Book{Title: x.Title, Author: x.Author, Cover: strings.Replace(x.Art, "100x100", "600x600", 1)}
		b.Year, _ = strconv.Atoi(reYear.FindString(x.Date))
		for _, g := range x.Genres {
			if g = strings.ToLower(g); g != "livros" && g != "books" {
				b.Genres = append(b.Genres, g)
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// askAll pergunta em todas as bases ao mesmo tempo. Só dá erro se todas caírem.
func askAll(q string) (gb, ol, ap []Book, err error) {
	return ask(func() ([]Book, error) { return searchGB(q) }, func() ([]Book, error) { return searchOL(q) },
		func() ([]Book, error) { return searchAP(q) })
}

func ask(fg, fo, fa func() ([]Book, error)) (gb, ol, ap []Book, err error) {
	var e [3]error
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); gb, e[0] = fg() }()
	go func() { defer wg.Done(); ol, e[1] = fo() }()
	go func() { defer wg.Done(); ap, e[2] = fa() }()
	wg.Wait()
	if e[0] != nil && e[1] != nil && e[2] != nil {
		err = errors.Join(e[:]...)
	}
	return
}

type Cover struct{ URL, From, Title, Author string }

// findCovers junta as capas que existem de verdade nas bases, a do livro certo primeiro.
func findCovers(b Book) ([]Cover, error) {
	gb, ol, ap, err := askAll(strings.TrimSpace(b.Title + " " + b.Author))
	if err != nil && !isPT(normKey(b.ISBN)) {
		return nil, err
	}
	var right, near []Cover
	seen := map[string]bool{}
	if u := amazonCover(b.ISBN); u != "" {
		seen[u] = true
		right = append(right, Cover{u, "Amazon", b.Title, b.Author})
	}
	if u := openCover(b.ISBN); u != "" {
		seen[u] = true
		right = append(right, Cover{u, "ISBN", b.Title, b.Author})
	}
	n, okN := cleanISBN(b.ISBN)
	if name, f := national(n); okN && f != nil {
		if x, err := f(n); err == nil && x.Cover != "" && !seen[x.Cover] {
			seen[x.Cover] = true
			right = append(right, Cover{x.Cover, name, b.Title, b.Author})
		}
	}
	if okN && isPT(n) {
		if x, ok := bertrandISBN(n); ok && x.Cover != "" {
			seen[x.Cover] = true
			right = append(right, Cover{x.Cover, "Bertrand", b.Title, b.Author})
		}
	}
	want := strings.Split(sameKey(b), "|")[0]
	for _, src := range []struct {
		n string
		l []Book
	}{{"Apple Books", ap}, {"Open Library", ol}, {"Google Books", gb}} {
		for _, r := range src.l {
			if r.Cover == "" || seen[r.Cover] {
				continue
			}
			seen[r.Cover] = true
			c := Cover{r.Cover, src.n, r.Title, r.Author}
			if sameBook(r, b) {
				right = append(right, c)
			} else if strings.Contains(normKey(r.Title), want) {
				near = append(near, c)
			}
		}
	}
	return append(right, near...), nil
}

// quickCover tenta só o que se acha direto pelo ISBN.
func quickCover(b Book) string {
	n, ok := cleanISBN(b.ISBN)
	if !ok {
		return ""
	}
	if u := amazonCover(n); u != "" {
		return u
	}
	if _, f := national(n); f != nil {
		if x, err := f(n); err == nil && x.Cover != "" {
			if _, err := fetchImage(x.Cover); err == nil {
				return x.Cover
			}
		}
	}
	return openCover(n)
}

func sameBook(r, b Book) bool {
	return sameKey(r) == sameKey(b) || b.Author == "" && normKey(r.Title) == normKey(b.Title)
}

// isbnCover: a capa dessa edição, de preferência a da Amazon.
func isbnCover(isbn string) string {
	if u := amazonCover(isbn); u != "" {
		return u
	}
	return openCover(isbn)
}

func openCover(isbn string) string {
	n := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == 'X' {
			return r
		}
		return -1
	}, strings.ToUpper(isbn))
	if len(n) != 10 && len(n) != 13 {
		return ""
	}
	u := envOr("LOMBADA_OLC", "https://covers.openlibrary.org") + "/b/isbn/" + n + "-L.jpg?default=false"
	if _, err := fetchImage(u); err != nil {
		return ""
	}
	return u
}

func searchBooks(q string) ([]Book, error) {
	if isLink(q) {
		if b, ok := fromAmazon(q); ok {
			return []Book{b}, nil
		}
		b, err := fromShop(q)
		if err != nil {
			return nil, err
		}
		if c := asin(q); c != "" && realCover(amazonImage(c)) {
			b.Cover = amazonImage(c)
		}
		return []Book{b}, nil
	}
	if n, ok := cleanISBN(q); ok {
		return searchISBN(n)
	}
	return findBooks(q, nil, func() bool { return true })
}

func merge(gb, ol, ap []Book) []Book {
	var out []Book
	at := map[string]int{}
	add := func(b Book) {
		if b = tidy(b); b.Title == "" {
			return
		}
		k := sameKey(b)
		i, ok := at[k]
		if !ok {
			at[k] = len(out)
			out = append(out, b)
			return
		}
		o := &out[i]
		o.top = o.top || b.top
		if o.Pages == 0 {
			o.Pages = b.Pages
		}
		if o.Cover == "" || strings.Contains(o.Cover, "books.google") && strings.Contains(b.Cover, "openlibrary") {
			if b.Cover != "" { // a do Open Library é maior
				o.Cover = b.Cover
			}
		}
		if b.Year > 0 && (o.Year == 0 || b.Year < o.Year) {
			o.Year = b.Year
		}
		if o.ISBN == "" {
			o.ISBN = b.ISBN
		}
		if len(o.Genres) == 0 {
			o.Genres = b.Genres
		}
	}
	art := map[string]string{}
	for _, b := range ap {
		if k := sameKey(tidy(b)); art[k] == "" {
			art[k] = b.Cover
		}
	}
	for i := 0; i < max(len(gb), len(ol), len(ap)); i++ { // intercala pra nenhuma fonte dominar o topo
		if i < len(gb) {
			gb[i].top = i == 0
			add(gb[i])
		}
		if i < len(ap) { // vem antes: é a loja brasileira, em ordem de relevância
			ap[i].top = i == 0
			add(ap[i])
		}
		if i < len(ol) {
			ol[i].top = i == 0
			add(ol[i])
		}
	}
	named := map[string]bool{}
	for _, b := range out {
		if b.Author != "" {
			named[normKey(b.Title)] = true
		}
	}
	keep := out[:0]
	for _, b := range out { // registro capenga, sem autor, de livro que já tá na lista
		if b.Author != "" || !named[normKey(b.Title)] {
			keep = append(keep, b)
		}
	}
	out = keep
	for i := range out { // capa da Apple é a maior e é da edição brasileira
		if c := art[sameKey(out[i])]; c != "" {
			out[i].Cover = c
		}
	}
	return out
}

// AutoCover procura capa pra nota que não tem, sem escrever nada na nota.
type AutoCover struct {
	mu     sync.Mutex
	path   string
	known  map[string]string
	queue  chan Book
	asked  map[string]bool
	notify func()
}

func NewAutoCover(dir string, notify func()) *AutoCover {
	a := &AutoCover{path: filepath.Join(dir, "capas3.json"), known: map[string]string{}, asked: map[string]bool{},
		queue: make(chan Book, 4096), notify: notify}
	if d, err := os.ReadFile(a.path); err == nil {
		json.Unmarshal(d, &a.known)
	}
	if a.known == nil {
		a.known = map[string]string{}
	}
	go func() {
		for b := range a.queue {
			var l []Cover
			var err error
			if q := quickCover(b); q != "" { // por ISBN não gasta a cota da Apple
				l = []Cover{{URL: q, From: "ISBN"}}
			} else {
				for appleLeft() < 5 { // estante grande importada: vai no ritmo que a Apple deixa
					time.Sleep(3 * time.Second)
				}
				l, err = findCovers(b)
			}
			if err != nil { // sem internet: não anota como "não existe", tenta de novo depois
				time.Sleep(20 * time.Second)
				a.mu.Lock()
				delete(a.asked, sameKey(b))
				a.mu.Unlock()
				continue
			}
			c := "" // só vale se título e autor batem; na dúvida fica sem
			for _, x := range l {
				if x.From == "ISBN" || x.From == "Amazon" || sameBook(Book{Title: x.Title, Author: x.Author}, b) {
					c = x.URL
					break
				}
			}
			a.mu.Lock()
			a.known[sameKey(b)] = c
			d, _ := json.Marshal(a.known)
			a.mu.Unlock()
			writeAtomic(a.path, d)
			a.notify()
			time.Sleep(700 * time.Millisecond)
		}
	}()
	return a
}

func (a *AutoCover) Pending(b *Book) bool {
	k := b.Key()
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.known[k]
	return !ok && a.asked[k]
}

func (a *AutoCover) Get(b *Book) string {
	k := b.Key()
	a.mu.Lock()
	defer a.mu.Unlock()
	if c, ok := a.known[k]; ok {
		return c
	}
	if !a.asked[k] {
		select {
		case a.queue <- Book{Title: b.Title, Author: b.Author, ISBN: b.ISBN}:
			a.asked[k] = true
		default:
		}
	}
	return ""
}
