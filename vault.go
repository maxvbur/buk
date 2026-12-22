package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"
)

const (
	Quero  = "quero-ler"
	Lendo  = "lendo"
	Pausa  = "pausado"
	Lido   = "lido"
	Largou = "abandonado"
	Nunca  = "nao-vou-ler" // tenho mas não vou ler: catalogado e escondido
)

var statusOrder = []string{Lendo, Quero, Pausa, Lido, Largou, Nunca}
var statusLabel = map[string]string{Quero: "quero ler", Lendo: "lendo", Pausa: "pausado", Lido: "lido", Largou: "abandonado", Nunca: "não vou ler"}

type Entry struct {
	Day      string // 2026-12-22
	From, To int
	Min      int
}

// Read é uma leitura anterior, guardada quando o livro é relido.
type Read struct {
	Start, End string
	Pages      int
	Rating     float64
}

type Book struct {
	Path, Title, Author string
	Pages, Page, Year   int
	Status              string
	Rating              float64
	Cover               string // como está na nota
	Genres              []string
	Start, End, ISBN    string
	Log                 []Entry
	Quotes              []string
	Body                string // o resto da nota, sem diário nem citações
	Broken              bool   // frontmatter que o YAML não engole
	Mtime               time.Time
	Past                []Read
	Series              string
	top                 bool // primeiro resultado de alguma base

	key    string // memória de contas caras, só na thread da interface
	src    string
	srcAt  time.Time
	srcSet bool
}

func (b *Book) Key() string {
	if b.key == "" {
		b.key = sameKey(*b)
	}
	return b.key
}

func (b *Book) Pct() float64 {
	if b.Status == Lido {
		return 1
	}
	if b.Pages <= 0 {
		return 0
	}
	return max(0, min(1, float64(b.Page)/float64(b.Pages)))
}

func (b *Book) LastDay() string {
	d := ""
	for _, e := range b.Log {
		d = max(d, e.Day)
	}
	return d
}

func (b *Book) DoneDay() string {
	if b.Status != Lido {
		return ""
	}
	if b.End != "" {
		return b.End
	}
	return b.LastDay()
}

func stripAccents(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	r, _, err := transform.String(t, s)
	if err != nil {
		return s
	}
	return r
}

func fold(s string) string { return strings.ToLower(stripAccents(s)) }

func normKey(k string) string {
	return strings.NewReplacer(" ", "", "_", "", "-", "").Replace(fold(strings.Trim(strings.TrimSpace(k), `"'`)))
}

// chaves aceitas: as nossas e as que plugins tipo Book Search costumam usar
var aliases = map[string]string{}

func init() {
	for canon, list := range map[string]string{
		"titulo":  "titulo title nome livro",
		"autor":   "autor author autores authors autora",
		"paginas": "paginas pages totalpages totalpage pagecount totalpaginas numeropaginas",
		"pagina":  "pagina paginaatual currentpage page",
		"status":  "status estado situacao",
		"nota":    "nota rating avaliacao estrelas myrating",
		"capa":    "capa cover image imagem coverurl thumbnail",
		"ano":     "ano year publishdate published anopublicacao",
		"genero":  "genero generos genre genres category categories categoria",
		"inicio":  "inicio comeco start started startdate startreaddate datainicio",
		"fim":     "fim termino end finished enddate finishreaddate datafim",
		"isbn":    "isbn isbn13 isbn10",
		"tags":    "tags tag",
		"tipo":    "tipo type",
	} {
		for _, a := range strings.Fields(list) {
			aliases[a] = canon
		}
	}
}

func normStatus(s string) string {
	switch normKey(s) {
	case "lendo", "reading", "currentlyreading", "emandamento", "emprogresso", "inprogress":
		return Lendo
	case "lido", "read", "finished", "done", "terminado", "concluido", "completo", "completed":
		return Lido
	case "pausado", "paused", "onhold", "pausa":
		return Pausa
	case "abandonado", "dropped", "dnf", "abandoned", "larguei":
		return Largou
	case "naovouler", "naoquero", "wontread", "willnotread", "notreading", "notinterested":
		return Nunca
	}
	return Quero
}

// splitFM separa o miolo do frontmatter do corpo. off é onde o corpo começa.
func splitFM(s string) (fm string, off int, ok bool) {
	t := strings.TrimPrefix(s, "\ufeff")
	bom := len(s) - len(t)
	first, _, found := strings.Cut(t, "\n")
	if !found || strings.TrimRight(first, " \r") != "---" {
		return "", 0, false
	}
	pos := len(first) + 1
	start := pos
	for pos < len(t) {
		nl := strings.IndexByte(t[pos:], '\n')
		line, next := t[pos:], len(t)
		if nl >= 0 {
			line, next = t[pos:pos+nl], pos+nl+1
		}
		if strings.TrimRight(line, " \r") == "---" {
			return t[start:pos], bom + next, true
		}
		pos = next
	}
	return "", 0, false
}

func nodeList(n *yaml.Node) []string {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag == "!!null" || strings.TrimSpace(n.Value) == "" {
			return nil
		}
		return []string{strings.TrimSpace(n.Value)}
	case yaml.SequenceNode:
		var out []string
		for _, c := range n.Content {
			out = append(out, nodeList(c)...)
		}
		return out
	case yaml.AliasNode:
		if n.Alias != nil && n.Alias.Kind == yaml.ScalarNode {
			return nodeList(n.Alias)
		}
	}
	return nil
}

var (
	reLink  = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]*))?\]\]`)
	reNum   = regexp.MustCompile(`\d+(?:[.,]\d+)?`)
	reDate  = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	reYear  = regexp.MustCompile(`\d{4}`)
	rePast  = regexp.MustCompile(`^\s*[-*]\s+(\d{4}-\d{2}-\d{2}|\?)\s*(?:→|->)\s*(\d{4}-\d{2}-\d{2}|\?)(?:\s*·\s*(\d+)\s*p\.?)?(?:\s*·\s*nota\s*([\d.,]+))?`)
	reEntry = regexp.MustCompile(`^\s*[-*]\s+(?:\[\[)?(\d{4}-\d{2}-\d{2})(?:\]\])?\s*[·|,-]?\s*p\.?\s*(\d+)\s*(?:→|->)\s*(\d+)(?:\s*[·|,-]?\s*(\d+)\s*min)?`)
)

func unlink(s string) string {
	return strings.TrimSpace(reLink.ReplaceAllStringFunc(s, func(m string) string {
		p := reLink.FindStringSubmatch(m)
		if p[2] != "" {
			return p[2]
		}
		return filepath.Base(p[1])
	}))
}

func num(s string) float64 {
	f, _ := strconv.ParseFloat(strings.Replace(reNum.FindString(s), ",", ".", 1), 64)
	return f
}

func parseBook(path, text string) (*Book, map[string][]string) {
	b := &Book{Path: path, Status: ""}
	f := map[string][]string{}
	fm, off, ok := splitFM(text)
	body := text
	if ok {
		body = text[off:]
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(fm), &doc); err != nil {
			b.Broken = true
		} else if len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
			c := doc.Content[0].Content
			for i := 0; i+1 < len(c); i += 2 {
				if canon := aliases[normKey(c[i].Value)]; canon != "" && f[canon] == nil {
					f[canon] = nodeList(c[i+1])
				}
			}
		}
	}
	one := func(k string) string {
		if v := f[k]; len(v) > 0 {
			return norm.NFC.String(v[0])
		}
		return ""
	}
	b.Title = unlink(one("titulo"))
	if b.Title == "" {
		b.Title = norm.NFC.String(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	}
	var au []string
	for _, a := range f["autor"] {
		au = append(au, norm.NFC.String(unlink(a)))
	}
	b.Author = strings.Join(au, ", ")
	b.Pages, b.Page = min(99999, int(num(one("paginas")))), min(99999, int(num(one("pagina"))))
	b.Year, _ = strconv.Atoi(reYear.FindString(one("ano")))
	if b.Rating = num(one("nota")); b.Rating > 5 {
		b.Rating = min(5, b.Rating/2)
	}
	b.Cover = one("capa")
	for _, g := range f["genero"] {
		for _, p := range strings.Split(g, ",") {
			if p = strings.ToLower(unlink(p)); p != "" {
				b.Genres = append(b.Genres, norm.NFC.String(p))
			}
		}
	}
	b.Start, b.End, b.ISBN = reDate.FindString(one("inicio")), reDate.FindString(one("fim")), one("isbn")

	sect := ""
	var rest []string
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			h := normKey(strings.TrimLeft(line, "# "))
			switch h {
			case "diario", "leituras", "diariodeleitura":
				sect = "d"
				continue
			case "citacoes", "quotes", "frases", "trechos":
				sect = "c"
				continue
			case "leiturasanteriores":
				sect = "l"
				continue
			}
			sect = ""
			if strings.HasPrefix(line, "# ") && h == normKey(b.Title) {
				continue
			}
		}
		if m := reEntry.FindStringSubmatch(line); m != nil && sect == "d" {
			e := Entry{Day: m[1]}
			e.From, _ = strconv.Atoi(m[2])
			e.To, _ = strconv.Atoi(m[3])
			e.Min, _ = strconv.Atoi(m[4])
			b.Log = append(b.Log, e)
			continue
		}
		if m := rePast.FindStringSubmatch(line); m != nil && sect == "l" {
			r := Read{Start: strings.Trim(m[1], "?"), End: strings.Trim(m[2], "?"), Rating: num(m[4])}
			r.Pages, _ = strconv.Atoi(m[3])
			b.Past = append(b.Past, r)
			continue
		}
		if sect == "c" {
			q := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), ">-* "))
			if q != "" {
				b.Quotes = append(b.Quotes, norm.NFC.String(q))
			}
			continue
		}
		if sect == "" {
			rest = append(rest, norm.NFC.String(line))
		}
	}
	b.Body = strings.TrimSpace(strings.Join(rest, "\n"))
	if s := one("status"); s != "" {
		b.Status = normStatus(s)
	} else if b.Pages > 0 && b.Page >= b.Pages {
		b.Status = Lido
	} else if b.Page > 0 {
		b.Status = Lendo
	} else {
		b.Status = Quero
	}
	return b, f
}

func isBookNote(f map[string][]string) bool {
	for _, t := range append(append([]string{}, f["tags"]...), f["tipo"]...) {
		for _, p := range strings.FieldsFunc(t, func(r rune) bool { return r == ',' || r == ' ' }) {
			switch strings.TrimPrefix(fold(p), "#") {
			case "livro", "livros", "book", "books":
				return true
			}
		}
	}
	return false
}

// Vault tem duas varreduras: a da pasta dos livros, que é quase de graça e roda sempre,
// e a da vault inteira, atrás de nota com tag livro, que roda de vez em quando e em segundo plano.
type Vault struct {
	mu    sync.Mutex // guarda cache
	full  sync.Mutex // uma varredura completa por vez
	Root  string
	Dir   string // relativo ao Root
	cache map[string]cached
	index string // onde lembrar das notas que não são livro
	undo  []undoRec
}

type cached struct {
	mt   int64
	size int64
	b    *Book // nil = não é livro
}

func NewVault(root, dir string) *Vault {
	return &Vault{Root: root, Dir: dir, cache: map[string]cached{}}
}

// UseIndex evita reler milhares de notas de escola toda vez que o app abre.
func (v *Vault) UseIndex(dir string) {
	h := sha1.Sum([]byte("1|" + v.Root + "|" + v.Dir))
	v.index = filepath.Join(dir, "vault-"+hex.EncodeToString(h[:6])+".json")
	d, err := os.ReadFile(v.index)
	if err != nil {
		return
	}
	var m map[string][2]int64
	if json.Unmarshal(d, &m) != nil {
		return
	}
	for p, x := range m {
		v.cache[filepath.Join(v.Root, p)] = cached{mt: x[0], size: x[1]}
	}
}

func (v *Vault) saveIndex() {
	if v.index == "" {
		return
	}
	m := map[string][2]int64{}
	v.mu.Lock()
	for p, c := range v.cache {
		if c.b == nil {
			if r, err := filepath.Rel(v.Root, p); err == nil {
				m[r] = [2]int64{c.mt, c.size}
			}
		}
	}
	v.mu.Unlock()
	if d, err := json.Marshal(m); err == nil {
		writeAtomic(v.index, d)
	}
}

func (v *Vault) BookDir() string { return filepath.Join(v.Root, filepath.FromSlash(v.Dir)) }

func within(dir, p string) bool {
	r, err := filepath.Rel(dir, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// Scan devolve todos os livros conhecidos. all=false só confere a pasta dos livros.
func (v *Vault) Scan(all bool) (books []*Book, changed bool, err error) {
	if _, err := os.Stat(v.Root); err != nil {
		return nil, false, err
	}
	bd := v.BookDir()
	root := bd
	if all {
		v.full.Lock()
		defer v.full.Unlock()
		root = v.Root
	}
	v.mu.Lock()
	old := map[string]cached{}
	in := bd + string(filepath.Separator)
	for p, c := range v.cache {
		if all || strings.HasPrefix(p, in) {
			old[p] = c
		}
	}
	v.mu.Unlock()

	type job struct {
		p    string
		c    cached
		fail bool
	}
	var jobs []*job
	seen := make(map[string]bool, len(old))
	filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || len(name) < 4 || !strings.EqualFold(name[len(name)-3:], ".md") {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return nil
		}
		seen[p] = true
		mt, size := info.ModTime().UnixNano(), info.Size()
		if c, ok := old[p]; !ok || c.mt != mt || c.size != size {
			jobs = append(jobs, &job{p: p, c: cached{mt: mt, size: size}})
		}
		return nil
	})
	one := func(j *job) {
		b, e := v.read(j.p, within(bd, j.p))
		if j.fail = e != nil; b != nil { // falhou: sync segurando o arquivo, fica o que tinha e tenta depois
			b.Mtime = time.Unix(0, j.c.mt)
			j.c.b = b
		}
	}
	if len(jobs) < 8 {
		for _, j := range jobs {
			one(j)
		}
	} else {
		var wg sync.WaitGroup
		ch := make(chan *job)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range ch {
					one(j)
				}
			}()
		}
		for _, j := range jobs {
			ch <- j
		}
		close(ch)
		wg.Wait()
	}

	v.mu.Lock()
	plain := false
	for _, j := range jobs {
		c, ok := v.cache[j.p]
		if j.fail || ok && c.mt > j.c.mt { // a outra varredura leu depois de mim
			continue
		}
		if c.b != nil || j.c.b != nil {
			changed = true
		} else {
			plain = true
		}
		v.cache[j.p] = j.c
	}
	for p, c := range old {
		if seen[p] || v.cache[p].mt != c.mt {
			continue
		}
		if _, e := os.Lstat(p); e == nil { // apareceu enquanto eu varria
			continue
		}
		changed = changed || c.b != nil
		plain = plain || c.b == nil
		delete(v.cache, p)
	}
	paths := make([]string, 0, 64)
	for p, c := range v.cache {
		if c.b != nil {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		books = append(books, v.cache[p].b)
	}
	v.mu.Unlock()
	if all && plain {
		v.saveIndex()
	}
	return books, changed, nil
}

var headPool = sync.Pool{New: func() any { b := make([]byte, 4096); return &b }}

func (v *Vault) read(p string, inside bool) (*Book, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !inside { // fora da pasta só interessa o frontmatter
		buf := headPool.Get().(*[]byte)
		defer headPool.Put(buf)
		n, err := io.ReadFull(f, *buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, err
		}
		h := bytes.TrimPrefix((*buf)[:n], []byte("\ufeff"))
		if !bytes.HasPrefix(h, []byte("---")) {
			return nil, nil
		}
		if l := bytes.ToLower(h); !bytes.Contains(l, []byte("livro")) && !bytes.Contains(l, []byte("book")) {
			return nil, nil // nem gasta YAML
		}
		if _, k := parseBook(p, string(h)); !isBookNote(k) {
			return nil, nil
		}
		f.Seek(0, io.SeekStart)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	b, _ := parseBook(p, string(data))
	return b, nil
}

// ---- escrita: mexe só na linha que precisa, o resto da nota fica byte a byte igual ----

type KV struct{ K, V string }

var rePlain = regexp.MustCompile(`^[\p{L}][\p{L}\p{N} .,()/-]*$`)

func yamlStr(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	switch strings.ToLower(s) {
	case "":
		return ""
	case "true", "false", "null", "yes", "no", "on", "off", "y", "n":
		return `"` + s + `"`
	}
	if rePlain.MatchString(s) {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func setKeys(text string, kvs ...KV) string {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	fm, off, ok := splitFM(text)
	if !ok {
		var b strings.Builder
		b.WriteString("---" + eol)
		for _, kv := range kvs {
			b.WriteString(strings.TrimRight(kv.K+": "+kv.V, " ") + eol)
		}
		b.WriteString("---" + eol)
		return b.String() + strings.TrimPrefix(text, "\ufeff")
	}
	open := text[:strings.Index(text, "\n")+1]
	closing := text[len(open)+len(fm) : off]
	lines := strings.SplitAfter(fm, "\n")
	if n := len(lines); lines[n-1] == "" {
		lines = lines[:n-1]
	}
	for _, kv := range kvs {
		done := false
		for i := 0; i < len(lines); i++ {
			l := lines[i]
			if l[0] == ' ' || l[0] == '\t' || l[0] == '#' || l[0] == '-' {
				continue
			}
			k, _, has := strings.Cut(l, ":")
			if !has || aliases[normKey(k)] != kv.K {
				continue
			}
			end := i + 1 // engole continuação (listas, blocos)
			for end < len(lines) && (strings.HasPrefix(lines[end], " ") || strings.HasPrefix(lines[end], "\t") || strings.HasPrefix(lines[end], "- ")) {
				end++
			}
			nl := strings.TrimRight(k+": "+kv.V, " ") + eol
			lines = append(append(append([]string{}, lines[:i]...), nl), lines[end:]...)
			done = true
			break
		}
		if !done {
			lines = append(lines, strings.TrimRight(kv.K+": "+kv.V, " ")+eol)
		}
	}
	return open + strings.Join(lines, "") + closing + text[off:]
}

func appendTo(text, heading, line string) string {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
		line = strings.ReplaceAll(line, "\n", eol)
	}
	_, off, _ := splitFM(text)
	lines := strings.SplitAfter(text[off:], "\n")
	at := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "#") && normKey(strings.TrimLeft(strings.TrimSpace(l), "# ")) == normKey(heading) {
			at = i
			break
		}
	}
	if at < 0 {
		t := strings.TrimRight(text, " \r\n")
		return t + eol + eol + "## " + heading + eol + line + eol
	}
	end := at + 1
	for end < len(lines) && !strings.HasPrefix(lines[end], "#") {
		end++
	}
	last := end - 1
	for last > at && strings.TrimSpace(lines[last]) == "" {
		last--
	}
	if !strings.HasSuffix(lines[last], "\n") {
		lines[last] += eol
	}
	out := append(append(append([]string{}, lines[:last+1]...), line+eol), lines[last+1:]...)
	return text[:off] + strings.Join(out, "")
}

func writeAtomic(p string, data []byte) error {
	mode := os.FileMode(0o644)
	if st, err := os.Stat(p); err == nil {
		mode = st.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".lombada-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		os.Chmod(tmp, mode)
		for i := 0; i < 5; i++ { // antivírus e sync adoram segurar arquivo no Windows
			if err = os.Rename(tmp, p); err == nil {
				return nil
			}
			time.Sleep(60 * time.Millisecond)
		}
	}
	os.Remove(tmp)
	return err
}

func changeNote(p string, f func(string) string) (before, after string, err error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return "", "", err
	}
	before = string(data)
	if fm, _, ok := splitFM(before); ok {
		var n yaml.Node
		if yaml.Unmarshal([]byte(fm), &n) != nil {
			return "", "", errors.New("o frontmatter dessa nota tá quebrado, arruma no Obsidian primeiro")
		}
	}
	after = f(before)
	if after == before {
		return before, after, nil
	}
	return before, after, writeAtomic(p, []byte(after))
}

func editNote(p string, f func(string) string) error {
	_, _, err := changeNote(p, f)
	return err
}

type undoRec struct {
	path, label   string
	before, after string
	created       bool
	many          []undoRec // importação: várias de uma vez
	bin           string    // foto de lombada que foi pra lixeira, e de onde ela saiu
	from          string
	pic           bool
}

func (v *Vault) remember(r undoRec) {
	if v.undo = append(v.undo, r); len(v.undo) > 50 {
		v.undo = v.undo[1:]
	}
}

// edit é editNote com volta.
func (v *Vault) edit(b *Book, what string, f func(string) string) error {
	x, y, err := changeNote(b.Path, f)
	if err == nil && x != y {
		v.remember(undoRec{path: b.Path, label: what + " de " + b.Title, before: x, after: y})
	}
	return err
}

// EditAll muda uma chave em vários livros, com um desfazer só.
func (v *Vault) EditAll(l []*Book, label string, kv func(*Book) KV) (int, error) {
	batch := undoRec{label: label}
	var err error
	for _, b := range l {
		var x, y string
		if x, y, err = changeNote(b.Path, func(t string) string { return setKeys(t, kv(b)) }); err != nil {
			break
		}
		if x != y {
			batch.many = append(batch.many, undoRec{path: b.Path, before: x, after: y})
		}
	}
	if len(batch.many) > 0 {
		v.remember(batch)
	}
	return len(batch.many), err
}

// quiet muda a nota sem contar como ação da pessoa; o histórico acompanha, senão o desfazer estranharia.
func (v *Vault) quiet(p string, f func(string) string) error {
	if err := editNote(p, f); err != nil {
		return err
	}
	fix := func(l []undoRec) {
		for i := range l {
			if r := &l[i]; r.path == p {
				if !r.created {
					r.before = f(r.before)
				}
				r.after = f(r.after)
			}
		}
	}
	fix(v.undo)
	for i := range v.undo {
		fix(v.undo[i].many)
	}
	return nil
}

// Undo volta a última ação, mas só se ninguém mexeu na nota depois.
func (v *Vault) Undo() (string, error) {
	if len(v.undo) == 0 {
		return "", errors.New("não tem nada pra desfazer")
	}
	r := v.undo[len(v.undo)-1]
	v.undo = v.undo[:len(v.undo)-1]
	if r.many == nil {
		return r.label, v.revert(r)
	}
	kept := 0
	for _, x := range r.many { // o que você já mexeu fica
		if v.revert(x) != nil {
			kept++
		}
	}
	if kept > 0 {
		return fmt.Sprintf("%s, menos %d que mudaram depois", r.label, kept), nil
	}
	return r.label, nil
}

// PutPic põe, troca ou (sem data) tira a foto da lombada. A antiga vai pra lixeira e o desfazer traz de volta.
func (v *Vault) PutPic(b *Book, old, to string, data []byte) error {
	r := undoRec{label: "foto da lombada de " + b.Title, pic: true, from: old}
	if data != nil {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
	}
	if old != "" {
		var err error
		if r.bin, err = v.trash(old); err != nil {
			return err
		}
	}
	if data != nil {
		if err := writeAtomic(to, data); err != nil {
			if r.bin != "" {
				os.Rename(r.bin, old)
			}
			return err
		}
		r.path = to
	}
	v.remember(r)
	return nil
}

func (v *Vault) revert(r undoRec) error {
	if r.pic {
		if r.path != "" {
			if _, err := v.trash(r.path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		if r.bin != "" {
			if _, err := os.Stat(r.from); err == nil {
				return errors.New("já tem outra foto no lugar, não vou passar por cima")
			}
			return os.Rename(r.bin, r.from)
		}
		return nil
	}
	d, err := os.ReadFile(r.path)
	if err != nil {
		return err
	}
	if string(d) != r.after {
		return errors.New("essa nota mudou depois disso, não vou passar por cima")
	}
	if !r.created {
		return writeAtomic(r.path, []byte(r.before))
	}
	_, err = v.trash(r.path)
	return err
}

// trash move pra .trash, a mesma lixeira do Obsidian.
func (v *Vault) trash(p string) (string, error) {
	dir := filepath.Join(v.Root, ".trash")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name, ext := filepath.Base(p), filepath.Ext(p)
	to := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(to); err != nil {
			break
		}
		to = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
	}
	return to, os.Rename(p, to)
}

// again arquiva a leitura que terminou e abre uma nova do zero.
func again(b *Book) func(string) string {
	d := func(s string) string {
		if s == "" {
			return "?"
		}
		return s
	}
	end := b.DoneDay()
	line := "- " + d(b.Start) + " → " + d(end)
	if b.Pages > 0 {
		line += fmt.Sprintf(" · %d p.", b.Pages)
	}
	if b.Rating > 0 {
		line += " · nota " + strconv.FormatFloat(b.Rating, 'f', -1, 64)
	}
	return func(t string) string {
		t = appendTo(t, "Leituras anteriores", line)
		return setKeys(t, KV{"status", Lendo}, KV{"pagina", "0"}, KV{"inicio", today()}, KV{"fim", ""})
	}
}

// oops: terminou hoje e voltou atrás hoje é engano, não releitura.
func oops(b *Book) bool { return b.Status == Lido && b.DoneDay() == today() }

// MarkPage registra a leitura de hoje. Devolve se terminou o livro.
func (v *Vault) MarkPage(b *Book, page, minutes int) (bool, error) {
	page = max(0, page)
	if b.Pages > 0 {
		page = min(page, b.Pages)
	}
	done := b.Pages > 0 && page == b.Pages && b.Status != Lido
	from, pre := b.Page, func(t string) string { return t }
	kv := []KV{{"pagina", strconv.Itoa(page)}}
	switch {
	case done:
		kv = append(kv, KV{"status", Lido}, KV{"fim", today()})
	case b.Status == Lido && page < b.Pages && oops(b):
		kv = append(kv, KV{"status", Lendo}, KV{"fim", ""})
	case b.Status == Lido && page < b.Pages: // tá relendo
		pre, from = again(b), 0
	case b.Status == Quero || b.Status == Pausa || b.Status == Largou || b.Status == Nunca:
		kv = append(kv, KV{"status", Lendo})
	}
	if b.Start == "" && b.Status != Lido {
		kv = append(kv, KV{"inicio", today()})
	}
	line := fmt.Sprintf("- %s · p. %d → %d", today(), from, page)
	if minutes > 0 {
		line += fmt.Sprintf(" · %d min", minutes)
	}
	return done, v.edit(b, "página", func(t string) string {
		t = setKeys(pre(t), kv...)
		if page != from || minutes > 0 {
			t = appendTo(t, "Diário", line)
		}
		return t
	})
}

func (v *Vault) SetStatus(b *Book, st string) error {
	kv := []KV{{"status", st}}
	switch st {
	case Lendo:
		if b.Status == Lido && !oops(b) {
			return v.edit(b, "status", again(b))
		}
		if b.Status == Lido {
			kv = append(kv, KV{"fim", ""})
			if n := len(b.Log); n > 0 && b.Log[n-1].To == b.Page {
				kv = append(kv, KV{"pagina", strconv.Itoa(b.Log[n-1].From)})
			}
		}
		if b.Start == "" {
			kv = append(kv, KV{"inicio", today()})
		}
	case Lido:
		if b.End == "" {
			kv = append(kv, KV{"fim", today()})
		}
		if b.Pages > 0 {
			kv = append(kv, KV{"pagina", strconv.Itoa(b.Pages)})
		}
	}
	return v.edit(b, "status", func(t string) string { return setKeys(t, kv...) })
}

func (v *Vault) Set(b *Book, kv ...KV) error {
	return v.edit(b, kv[0].K, func(t string) string { return setKeys(t, kv...) })
}

func (v *Vault) AddQuote(b *Book, q string) error {
	q = strings.Join(strings.Fields(q), " ")
	return v.edit(b, "citação", func(t string) string { return appendTo(t, "Citações", "\n> "+q) })
}

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|#^[]`, r) || r < 32 {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 90 {
		s = string(r[:90])
	}
	s = strings.Trim(s, ". ")
	up, _, _ := strings.Cut(strings.ToUpper(s), ".")
	switch up {
	case "", "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "LPT1", "LPT2", "LPT3":
		s = "Livro " + s
	}
	return strings.TrimSpace(s)
}

func (v *Vault) Add(b Book) (string, error) {
	if err := os.MkdirAll(v.BookDir(), 0o755); err != nil {
		return "", err
	}
	name := safeName(b.Title)
	path := filepath.Join(v.BookDir(), name+".md")
	for i := 2; ; i++ {
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			break
		} else if i > 99 {
			return "", errors.New("já tem nota demais com esse nome")
		}
		path = filepath.Join(v.BookDir(), fmt.Sprintf("%s (%d).md", name, i))
	}
	n := func(i int) string {
		if i > 0 {
			return strconv.Itoa(i)
		}
		return ""
	}
	var g []string
	for _, x := range b.Genres {
		g = append(g, yamlStr(x))
	}
	isbn := ""
	if b.ISBN != "" {
		isbn = `"` + b.ISBN + `"`
	}
	rate := ""
	if b.Rating > 0 {
		rate = strconv.FormatFloat(b.Rating, 'f', -1, 64)
	}
	var t strings.Builder
	t.WriteString("---\n")
	for _, kv := range []KV{
		{"titulo", yamlStr(b.Title)}, {"autor", yamlStr(b.Author)}, {"paginas", n(b.Pages)}, {"pagina", strconv.Itoa(b.Page)},
		{"status", b.Status}, {"nota", rate}, {"capa", yamlStr(b.Cover)}, {"ano", n(b.Year)}, {"genero", "[" + strings.Join(g, ", ") + "]"},
		{"inicio", b.Start}, {"fim", b.End}, {"isbn", isbn}, {"tags", "[livro]"},
	} {
		t.WriteString(strings.TrimRight(kv.K+": "+kv.V, " ") + "\n")
	}
	if b.Series != "" {
		t.WriteString("serie: " + yamlStr(b.Series) + "\n")
	}
	t.WriteString("---\n\n## Diário\n\n## Citações\n\n## Notas\n")
	if b.Body != "" {
		t.WriteString("\n" + b.Body + "\n")
	}
	if err := writeAtomic(path, []byte(t.String())); err != nil {
		return "", err
	}
	v.remember(undoRec{path: path, label: "a chegada de " + b.Title, after: t.String(), created: true})
	return path, nil
}

// CoverSrc resolve a capa da nota: URL, [[anexo]], ![](x) ou caminho.
func (v *Vault) CoverSrc(b *Book) string {
	if !b.srcSet || b.src == "" && b.Cover != "" && time.Since(b.srcAt) > 10*time.Second { // anexo pode chegar pelo sync
		if b.srcSet {
			attMu.Lock()
			clear(attach)
			attMu.Unlock()
		}
		b.src, b.srcAt, b.srcSet = v.coverSrc(b), time.Now(), true
	}
	return b.src
}

func (v *Vault) coverSrc(b *Book) string {
	c := strings.TrimSpace(b.Cover)
	if c == "" {
		return ""
	}
	if strings.HasPrefix(c, "http://") || strings.HasPrefix(c, "https://") {
		return c
	}
	c = strings.TrimPrefix(c, "!")
	if m := reLink.FindStringSubmatch(c); m != nil {
		c = m[1]
	}
	c = filepath.FromSlash(c)
	for _, p := range []string{c, filepath.Join(v.Root, c), filepath.Join(filepath.Dir(b.Path), c)} {
		if !filepath.IsAbs(p) {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return v.findAttachment(filepath.Base(c))
}

var attMu sync.Mutex
var attach = map[string]string{}

func (v *Vault) findAttachment(name string) string {
	attMu.Lock()
	defer attMu.Unlock()
	if p, ok := attach[name]; ok {
		return p
	}
	found := ""
	filepath.WalkDir(v.Root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return nil
		}
		if d.IsDir() && p != v.Root && strings.HasPrefix(d.Name(), ".") {
			return fs.SkipDir
		}
		if !d.IsDir() && strings.EqualFold(d.Name(), name) {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	attach[name] = found
	return found
}

// ---- estatística ----

var fakeNow = os.Getenv("LOMBADA_HOJE")

func now() time.Time {
	if t, err := time.ParseInLocation("2006-01-02", fakeNow, time.Local); err == nil {
		return t.Add(20 * time.Hour)
	}
	return time.Now()
}
func dayStr(t time.Time) string { return t.Format("2006-01-02") }
func today() string             { return dayStr(now()) }
func daysAgo(n int) string      { return dayStr(now().AddDate(0, 0, -n)) }

type Stats struct {
	Pages, Mins map[string]int
	Streak      int
	Best        string
	Shelf       []*Book // terminados nos últimos 12 meses, em ordem
}

func calcStats(books []*Book) Stats {
	s := Stats{Pages: map[string]int{}, Mins: map[string]int{}}
	year := daysAgo(365)
	for _, b := range books {
		for _, e := range b.Log {
			s.Pages[e.Day] += e.To - e.From
			s.Mins[e.Day] += e.Min
		}
		if b.DoneDay() > year {
			s.Shelf = append(s.Shelf, b)
		}
		for _, r := range b.Past { // releitura conta de novo
			if r.End > year {
				c := *b
				c.Status, c.Start, c.End, c.Rating = Lido, r.Start, r.End, r.Rating
				s.Shelf = append(s.Shelf, &c)
			}
		}
	}
	for d, p := range s.Pages {
		if p < 0 {
			s.Pages[d] = 0
		}
		if p > s.Pages[s.Best] || p == s.Pages[s.Best] && p > 0 && d < s.Best {
			s.Best = d
		}
	}
	read := func(d string) bool { return s.Pages[d] > 0 || s.Mins[d] > 0 }
	i := 0
	if !read(today()) {
		i = 1
	}
	for read(daysAgo(i)) {
		s.Streak++
		i++
	}
	sort.SliceStable(s.Shelf, func(i, j int) bool { return s.Shelf[i].DoneDay() < s.Shelf[j].DoneDay() })
	return s
}

// eta: ritmo dos últimos 14 dias; sem histórico, usa a meta diária.
func eta(b *Book, goal int) (time.Time, bool, bool) {
	if b.Pages <= 0 || b.Page >= b.Pages {
		return time.Time{}, false, false
	}
	sum, first := 0, ""
	for _, e := range b.Log {
		if e.Day > daysAgo(14) {
			sum += e.To - e.From
			if first == "" || e.Day < first {
				first = e.Day
			}
		}
	}
	pace, real := float64(goal), false
	if t, err := time.ParseInLocation("2006-01-02", first, time.Local); err == nil && sum > 0 {
		pace, real = float64(sum)/max(1, float64(int(now().Sub(t).Hours()/24)+1)), true
	}
	if pace <= 0 {
		return time.Time{}, false, false
	}
	d := int(float64(b.Pages-b.Page)/pace + 0.999)
	if d > 3000 {
		return time.Time{}, false, false
	}
	return now().AddDate(0, 0, d), real, true
}
