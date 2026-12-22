package main

import (
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// palavras que não ajudam a distinguir livro nenhum
var stop = map[string]bool{"o": true, "a": true, "os": true, "as": true, "um": true, "uma": true, "de": true, "do": true, "da": true, "dos": true, "das": true,
	"e": true, "em": true, "no": true, "na": true, "por": true, "para": true, "com": true, "the": true, "of": true, "and": true, "an": true,
	"der": true, "die": true, "das_": true, "und": true, "von": true, "el": true, "la": true, "y": true,
	"livro": true, "livros": true, "ebook": true, "pdf": true, "autor": true, "autora": true}

func tokens(s string) []string {
	return strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

var phonMemo sync.Map
var phonRules = strings.NewReplacer("ch", "x", "sh", "x", "ph", "f", "th", "t", "qu", "k", "ck", "k", "lh", "l", "nh", "n",
	"ce", "se", "ci", "si", "cy", "si", "ge", "je", "gi", "ji")

// phon reduz a palavra ao som, no ouvido de quem escreve em português: bixos = bichos, clarisse = clarice.
func phon(w string) string {
	if v, ok := phonMemo.Load(w); ok {
		return v.(string)
	}
	in := w
	w = phonRules.Replace(w)
	var b strings.Builder
	var last rune
	for _, r := range w {
		switch r {
		case 'c', 'q':
			r = 'k'
		case 'z', 'ç':
			r = 's'
		case 'y':
			r = 'i'
		case 'w':
			r = 'v'
		case 'h':
			continue
		}
		if r != last {
			b.WriteRune(r)
		}
		last = r
	}
	phonMemo.Store(in, b.String())
	return b.String()
}

// dist é a distância de edição contando troca de vizinhas (machdao) como um erro só.
func dist(a, b string) int {
	x, y := []rune(a), []rune(b)
	if d := len(x) - len(y); d > 2 || d < -2 {
		return 9
	}
	p2, p1 := make([]int, len(y)+1), make([]int, len(y)+1)
	for j := range p1 {
		p1[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur := make([]int, len(y)+1)
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			c := 1
			if x[i-1] == y[j-1] {
				c = 0
			}
			cur[j] = min(p1[j]+1, cur[j-1]+1, p1[j-1]+c)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				cur[j] = min(cur[j], p2[j-2]+1)
			}
		}
		p2, p1 = p1, cur
	}
	return p1[len(y)]
}

// sim: quanto a palavra digitada q parece com w (0 a 1). partial vale pra última palavra, ainda no meio.
func sim(q, w string, partial bool) float64 {
	if q == w {
		return 1
	}
	pq, pw := phon(q), phon(w)
	if len(q) > 3 && pq == pw {
		return 0.98
	}
	if partial && len(q) >= 2 && strings.HasPrefix(w, q) || len(pq) >= 4 && strings.HasPrefix(pw, pq) {
		return 0.92
	}
	n := min(len([]rune(pq)), len([]rune(pw)))
	d := dist(pq, pw)
	switch {
	case d == 1 && n >= 4:
		return 0.85
	case d == 2 && n >= 8:
		return 0.7
	case d == 1 && n == 3 && q[0] == w[0]:
		return 0.6
	}
	return 0
}

// match compara a busca com um texto. Devolve cobertura ponderada pelo tamanho das palavras.
func match(q []string, text string) float64 {
	hay := tokens(text)
	sum, tot := 0.0, 0.0
	for i, w := range q {
		weight := float64(min(8, max(3, len(w))))
		if stop[w] {
			weight = 0.3
		}
		best := 0.0
		for _, h := range hay {
			best = max(best, sim(w, h, i == len(q)-1))
			if best == 1 {
				break
			}
		}
		sum += best * weight
		tot += weight
	}
	if tot == 0 {
		return 0
	}
	return sum / tot
}

// matchAll exige que toda palavra que importa apareça. Pra filtrar a própria estante.
func matchAll(q []string, text string) (float64, bool) {
	hay := tokens(text)
	for i, w := range q {
		ok := stop[w]
		for _, h := range hay {
			if ok = ok || sim(w, h, i == len(q)-1) > 0 || len(w) >= 3 && strings.Contains(h, w); ok {
				break
			}
		}
		if !ok {
			return 0, false
		}
	}
	return match(q, text), true
}

var derived = []string{"analise", "resumo", "summary", "study guide", "guia de leitura", "guia de estudo", "interpretation", "lekture", "conversation starters", "workbook"}

// rate: o quanto b é o que a pessoa pediu.
func rate(b Book, q []string, raw string) float64 {
	s := match(q, b.Title+" "+b.Author)
	head, _, _ := strings.Cut(b.Title, ":")
	extra := 0.0
next:
	for _, w := range tokens(head) {
		if stop[w] {
			continue
		}
		for i, x := range q {
			if sim(x, w, i == len(q)-1) > 0 {
				continue next
			}
		}
		extra += 0.04
	}
	s -= min(0.2, extra)
	t := fold(b.Title)
	for _, d := range derived { // resumo e apostila não passam na frente do livro
		if strings.Contains(t, d) && !strings.Contains(raw, d) {
			s -= 0.3
			break
		}
	}
	if f := tokens(b.Author); len(f) > 0 { // "Tal Livro de Fulano" costuma ser apostila sobre o livro do Fulano
		if last := f[len(f)-1]; len(last) > 2 && strings.Contains(" "+strings.Join(tokens(b.Title), " ")+" ", " "+last+" ") {
			s -= 0.1
		}
	}
	for _, r := range b.Title { // edição em alfabeto que ninguém pediu
		if r > 0xFF && unicode.IsLetter(r) {
			s -= 0.2
			break
		}
	}
	return s
}

func byAuthor(b Book, q []string) bool {
	inTitle, inAuthor := false, false
	t, au := tokens(b.Title), tokens(b.Author)
	for i, w := range q {
		if stop[w] || len(w) < 3 {
			continue
		}
		hit := func(l []string) bool {
			for _, h := range l {
				if len(h) > 2 && sim(w, h, i == len(q)-1) > 0 {
					return true
				}
			}
			return false
		}
		if hit(au) {
			inAuthor = true
		} else if hit(t) {
			inTitle = true
		}
	}
	return inTitle && inAuthor
}

func rank(l []Book, query string) []Book {
	q, raw := tokens(query), fold(query)
	type sc struct {
		b Book
		s float64
	}
	x := make([]sc, len(l))
	for i, b := range l {
		s := rate(b, q, raw)
		if b.top { // a base entende sinônimo e tradução melhor que eu
			s += 0.12
		}
		if byAuthor(b, q) { // digitou título e autor: quem bate nos dois ganha
			s += 0.25
		}
		if b.Cover == "" {
			s -= 0.03
		}
		x[i] = sc{b, s}
	}
	sort.SliceStable(x, func(i, j int) bool { return x[i].s > x[j].s })
	var out []Book
	for i, y := range x {
		if i >= 8 && y.s < 0.3 { // cauda de lixo
			break
		}
		out = append(out, y.b)
	}
	return out
}

func best(l []Book, query string) float64 {
	q, raw, m := tokens(query), fold(query), 0.0
	for _, b := range l {
		m = max(m, rate(b, q, raw))
	}
	return m
}

const good = 0.86

// corrected pede a correção pra Wikipédia e só aceita palavra por palavra, se for parecida mesmo.
func corrected(query string) string {
	var r struct {
		Query struct {
			Info struct {
				S string `json:"suggestion"`
			} `json:"searchinfo"`
		} `json:"query"`
	}
	u := envOr("LOMBADA_WK", "https://pt.wikipedia.org") + "/w/api.php?format=json&action=query&list=search&srlimit=1&srinfo=suggestion&srprop=&srsearch=" + url.QueryEscape(query)
	if getJSON(u, &r) != nil {
		return ""
	}
	a, b := tokens(query), tokens(r.Query.Info.S)
	if len(a) != len(b) {
		return ""
	}
	diff := false
	for i := range a {
		if a[i] != b[i] && (phon(a[i]) == phon(b[i]) || dist(phon(a[i]), phon(b[i])) <= 1) {
			a[i], diff = b[i], true
		}
	}
	if !diff {
		return ""
	}
	return strings.Join(a, " ")
}

// relaxed solta uma palavra por vez: a errada cai fora em alguma das tentativas.
func relaxed(query string) []string {
	var w []string
	for _, t := range tokens(query) {
		if !stop[t] {
			w = append(w, t)
		}
	}
	n := len(w)
	switch {
	case n < 2:
		return nil
	case n == 2:
		if len(w[0]) >= len(w[1]) {
			return []string{w[0], w[1]}
		}
		return []string{w[1], w[0]}
	case n == 3:
		return []string{w[0] + " " + w[1], w[1] + " " + w[2], w[0] + " " + w[2]}
	}
	h := (n + 1) / 2
	return []string{strings.Join(w[:h], " "), strings.Join(w[n-h:], " "), w[0] + " " + w[n-1]}
}

var memo = struct {
	sync.Mutex
	m map[string][]Book
}{m: map[string][]Book{}}

// settled espera a pessoa parar de digitar antes de gastar as tentativas extras.
func settled(alive func() bool) bool {
	for i := 0; i < 5; i++ {
		if !alive() {
			return false
		}
		time.Sleep(typePause / 5)
	}
	return alive()
}

var typePause = 400 * time.Millisecond

var asked = struct {
	sync.Mutex
	m map[string][]Book
}{m: map[string][]Book{}}

// once guarda cada resposta de cada base: apagar e redigitar não pergunta de novo.
func once(name string, f func(string) ([]Book, error), q string) ([]Book, error) {
	k := name + "|" + strings.Join(tokens(q), " ")
	asked.Lock()
	l, ok := asked.m[k]
	asked.Unlock()
	if !ok {
		var err error
		if l, err = f(q); err != nil {
			return nil, err
		}
		asked.Lock()
		if len(asked.m) > 400 {
			asked.m = map[string][]Book{}
		}
		asked.m[k] = l
		asked.Unlock()
	}
	return append([]Book{}, l...), nil
}

// findBooks responde em etapas: show recebe o que já tem, alive diz se a pessoa ainda quer essa busca.
func findBooks(query string, show func([]Book), alive func() bool) ([]Book, error) {
	key := strings.Join(tokens(query), " ")
	memo.Lock()
	hit, ok := memo.m[key]
	memo.Unlock()
	if ok {
		return append([]Book{}, hit...), nil
	}
	var mu sync.Mutex
	var gb, ol, ap []Book
	var fails []error
	cur := func() []Book { return rank(merge(gb, ol, ap), query) }
	run := func(jobs ...func() error) {
		var wg sync.WaitGroup
		for _, j := range jobs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				err := j()
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					fails = append(fails, err)
				}
				if l := cur(); len(l) > 0 && show != nil && alive() {
					show(l)
				}
			}()
		}
		wg.Wait()
	}
	from := func(dst *[]Book, name string, f func(string) ([]Book, error), q string) func() error {
		return func() error {
			l, err := once(name, f, q)
			mu.Lock()
			*dst = append(*dst, l...)
			mu.Unlock()
			return err
		}
	}
	jobs := []func() error{from(&ol, "ol", searchOL, query), from(&ap, "ap", searchAP, query)}
	if googleKey != "" {
		jobs = append(jobs, from(&gb, "gb", searchGB, query))
	}
	run(jobs...)
	total := len(jobs)
	if best(cur(), query) < good && settled(alive) { // veio fraco: provavelmente tem erro de digitação
		var more []func() error
		seen := map[string]bool{key: true}
		fix := corrected(query)
		if fix != "" && !seen[fix] {
			seen[fix] = true
			more = append(more, from(&ol, "ol", searchOL, fix), from(&ap, "ap", searchAP, fix))
		}
		run(more...)
		total += len(more)
		if best(cur(), query) < good && alive() {
			for _, r := range relaxed(query) { // uma por vez, e para assim que acertar
				if seen[r] {
					continue
				}
				seen[r] = true
				more = []func() error{from(&ol, "ol", searchOL, r)}
				if appleLeft() > 4 { // guarda umas pra próxima busca
					more = append(more, from(&ap, "ap", searchAP, r))
				}
				run(more...)
				total += len(more)
				if best(cur(), query) >= good || !alive() {
					break
				}
			}
		}
		if best(cur(), query) < 0.7 && alive() {
			run(from(&gb, "bt", func(q string) ([]Book, error) { return searchBertrand(q, 5) }, query))
			total++
		}
	}
	out := cur()
	if len(out) > 0 && out[0].Pages == 0 && out[0].Author != "" && alive() { // achou pelo caminho torto: busca as páginas com o nome certo
		t, _, _ := strings.Cut(out[0].Title, ":")
		if l, err := searchOL(t + " " + out[0].Author); err == nil {
			for _, x := range l {
				if x = tidy(x); sameKey(x) == sameKey(out[0]) && x.Pages > 0 {
					out[0].Pages = x.Pages
					break
				}
			}
		}
	}
	if len(out) == 0 && len(fails) == total && len(fails) > 0 {
		return nil, fails[0]
	}
	if len(fails) == 0 { // resposta capenga não entra na memória
		memo.Lock()
		if len(memo.m) > 200 {
			memo.m = map[string][]Book{}
		}
		memo.m[key] = append([]Book{}, out...)
		memo.Unlock()
	}
	return out, nil
}
