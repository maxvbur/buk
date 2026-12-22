package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

var reLivro = regexp.MustCompile(`href=["'](?:https?://[^"'/]+)?(/livro/[a-z0-9-]+/\d+)`)

func bertrandBase() string { return envOr("LOMBADA_BT", "https://www.bertrand.pt") }

// searchBertrand cobre o que os catálogos não têm: edição portuguesa.
// Abre a busca da loja e lê a página de até n resultados.
func searchBertrand(q string, n int) ([]Book, error) {
	req, err := http.NewRequest("GET", bertrandBase()+"/pesquisa/"+url.PathEscape(q), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	res, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("http %d", res.StatusCode)
	}
	d, err := io.ReadAll(io.LimitReader(res.Body, 6<<20))
	if err != nil {
		return nil, err
	}
	var links []string
	seen := map[string]bool{}
	for _, m := range reLivro.FindAllStringSubmatch(string(d), -1) {
		if !seen[m[1]] && len(links) < n {
			seen[m[1]] = true
			links = append(links, bertrandBase()+m[1])
		}
	}
	got := make([]Book, len(links))
	errs := make([]error, len(links))
	var wg sync.WaitGroup
	for i, l := range links {
		wg.Add(1)
		go func() { defer wg.Done(); got[i], errs[i] = fromShop(l) }()
	}
	wg.Wait()
	var out []Book
	for i, b := range got {
		if errs[i] == nil {
			out = append(out, b)
		}
	}
	if len(links) > 0 && len(out) == 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

// bertrandISBN só aceita se a página confirma o mesmo ISBN.
func bertrandISBN(n string) (Book, bool) {
	l, err := searchBertrand(n, 3)
	if err != nil {
		return Book{}, false
	}
	for _, b := range l {
		if b.ISBN == n {
			return b, true
		}
	}
	return Book{}, false
}

func isPT(n string) bool { return strings.HasPrefix(n, "978972") || strings.HasPrefix(n, "978989") }
