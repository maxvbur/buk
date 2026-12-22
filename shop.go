package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// cleanISBN devolve só os dígitos se t for um ISBN; ok diz se o dígito verificador bate.
func cleanISBN(t string) (n string, ok bool) {
	t = strings.ToUpper(strings.TrimSpace(t))
	t = strings.TrimSpace(strings.TrimLeft(strings.TrimPrefix(t, "ISBN"), ": "))
	for _, r := range t {
		switch {
		case r >= '0' && r <= '9' || r == 'X':
			n += string(r)
		case r == '-' || r == ' ' || r == '–':
		default:
			return "", false
		}
	}
	sum := 0
	switch len(n) {
	case 13:
		for i, r := range n {
			if r == 'X' {
				return "", false
			}
			sum += int(r-'0') * (1 + i%2*2)
		}
		return n, sum%10 == 0
	case 10:
		for i, r := range n {
			d := int(r - '0')
			if r == 'X' {
				if i != 9 {
					return "", false
				}
				d = 10
			}
			sum += d * (10 - i)
		}
		return n, sum%11 == 0
	}
	return "", false
}

func isLink(t string) bool {
	return strings.HasPrefix(t, "https://") || strings.HasPrefix(t, "http://")
}

var (
	reLD    = regexp.MustCompile(`(?is)<script[^>]+application/ld\+json[^>]*>(.*?)</script>`)
	reMeta  = regexp.MustCompile(`(?is)<meta\s[^>]*>`)
	reAttr  = regexp.MustCompile(`(?is)([a-z:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	reTag   = regexp.MustCompile(`(?s)<[^>]*>`)
	reCode  = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)>`)
	rePages = regexp.MustCompile(`(?i)(?:n[º°.o]*\s*(?:de\s+)?)?p[áa]ginas\s*:?\s*(\d{1,5})\b`)
	reWhen  = regexp.MustCompile(`(?i)(?:data de (?:publica[çc][ãa]o|lan[çc]amento)|edi[çc][ãa]o/reimpress[ãa]o)\s*:?\s*[^0-9]{0,20}(?:\d{1,2}[-/])?(\d{4})`)
	reIsbn  = regexp.MustCompile(`97[89][\d-]{10,14}`)
)

// fromShop lê a página do livro numa livraria, pelos dados que ela mesma publica (JSON-LD e OpenGraph).
func fromShop(link string) (Book, error) {
	req, err := http.NewRequest("GET", link, nil)
	if err != nil {
		return Book{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Accept-Language", "pt-PT,pt;q=0.9")
	res, err := httpc.Do(req)
	if err != nil {
		return Book{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Book{}, fmt.Errorf("a loja recusou (http %d)", res.StatusCode)
	}
	d, err := io.ReadAll(io.LimitReader(res.Body, 6<<20))
	if err != nil {
		return Book{}, err
	}
	b := parseShop(string(d))
	if b.Title == "" {
		return b, errors.New("não achei livro nessa página")
	}
	if base := res.Request.URL; b.Cover != "" {
		if u, err := base.Parse(b.Cover); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			b.Cover = u.String()
		} else {
			b.Cover = ""
		}
	}
	return b, nil
}

func parseShop(page string) Book {
	var b Book
	for _, m := range reLD.FindAllStringSubmatch(page, -1) {
		var v any
		if json.Unmarshal([]byte(strings.TrimSpace(m[1])), &v) == nil {
			walkLD(v, &b, 0)
		}
	}
	og := map[string]string{}
	for _, tag := range reMeta.FindAllString(page, -1) {
		k, c := "", ""
		for _, a := range reAttr.FindAllStringSubmatch(tag, -1) {
			val := html.UnescapeString(a[2] + a[3])
			switch strings.ToLower(a[1]) {
			case "property", "name":
				k = strings.ToLower(val)
			case "content":
				c = strings.TrimSpace(val)
			}
		}
		if k != "" && c != "" && og[k] == "" {
			og[k] = c
		}
	}
	if b.Title == "" {
		t := og["og:title"]
		for _, sep := range []string{" | ", " - ", " – "} {
			if i := strings.LastIndex(t, sep); i > 0 {
				t = t[:i]
			}
		}
		b.Title = strings.TrimSpace(t)
		if i := strings.LastIndex(b.Title, ", de "); i > 0 { // "Título, de Autor"
			b.Author = first(b.Author, b.Title[i+5:])
			b.Title = b.Title[:i]
		}
	}
	if b.Author == "" && !isLink(og["book:author"]) {
		b.Author = og["book:author"]
	}
	if o := og["og:image"]; b.Cover == "" || strings.HasPrefix(o, b.Cover) { // mesma imagem, maior
		b.Cover = first(o, b.Cover)
	}
	text := strings.Join(strings.Fields(html.UnescapeString(reTag.ReplaceAllString(reCode.ReplaceAllString(page, " "), " "))), " ")
	if b.Pages == 0 {
		if m := rePages.FindStringSubmatch(text); m != nil {
			b.Pages, _ = strconv.Atoi(m[1])
		}
	}
	if b.Year == 0 {
		if m := reWhen.FindStringSubmatch(text); m != nil {
			b.Year, _ = strconv.Atoi(m[1])
		}
	}
	if b.ISBN == "" {
		if n, ok := cleanISBN(first(og["book:isbn"], reIsbn.FindString(text))); ok {
			b.ISBN = n
		}
	}
	return b
}

func first(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// ldText acha um texto em string, lista ou objeto com name/url.
func ldText(v any, key string) string {
	switch v := v.(type) {
	case string:
		return strings.TrimSpace(html.UnescapeString(v))
	case float64:
		return strconv.Itoa(int(v))
	case []any:
		for _, x := range v {
			if s := ldText(x, key); s != "" {
				return s
			}
		}
	case map[string]any:
		return ldText(v[key], key)
	}
	return ""
}

func walkLD(v any, b *Book, depth int) {
	if depth > 12 {
		return
	}
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			walkLD(x, b, depth+1)
		}
	case map[string]any:
		if t := fmt.Sprint(v["@type"]); (strings.Contains(t, "Book") || strings.Contains(t, "Product")) && ldText(v["name"], "name") != "" {
			if b.Title == "" {
				b.Title = ldText(v["name"], "name")
			}
			if ldText(v["name"], "name") == b.Title { // não mistura com "quem viu também viu"
				b.Author = first(b.Author, ldText(v["author"], "name"))
				b.Cover = first(b.Cover, ldText(v["image"], "url"))
				if b.Pages == 0 {
					b.Pages = int(num(ldText(v["numberOfPages"], "value")))
				}
				if n, ok := cleanISBN(first(ldText(v["isbn"], ""), ldText(v["gtin13"], ""))); ok && b.ISBN == "" {
					b.ISBN = n
				}
				if b.Year == 0 {
					b.Year, _ = strconv.Atoi(reYear.FindString(ldText(v["datePublished"], "")))
				}
			}
		}
		for _, k := range []string{"@graph", "mainEntity", "workExample", "itemOffered"} {
			walkLD(v[k], b, depth+1)
		}
	}
}
