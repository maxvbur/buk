package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	vHoje = iota
	vEstante
	vNumeros
)

type (
	scanEvent struct {
		gen   int
		books []*Book
		err   error
	}
	resizeEvent struct{ w, h int }
	foundEvent  struct {
		q    string
		res  []Book
		err  error
		more bool
	}
	hit struct {
		x, y, w, h int
		fn         func()
	}
	item struct {
		label string
		fn    func()
	}
)

type Modal struct {
	title, hint string
	input       bool
	in          Input
	items       []item
	hints       []string // atalho à direita
	groups      []string // título da seção de cada item
	late        int      // a partir daqui, só aparece quando se digita (livros na paleta)
	find        bool
	move        func(int)
	sel         int
	help        bool
	ok          func(string)
	cancel      func()
}

type App struct {
	cfg    Config
	th     Theme
	s      *Screen
	vault  *Vault
	imgs   *Images
	auto   *AutoCover
	events chan any
	quit   bool
	demo   bool

	books []*Book
	st    Stats
	gen   int
	ready bool

	view    int
	modal   *Modal
	toast   string
	toastAt time.Time
	bad     bool
	hits    []hit

	nowIdx int // qual "lendo" está em destaque
	seed   int

	filter  string
	query   Input
	typing  bool
	sortBy  int
	spines  bool
	sorted  bool // a pessoa escolheu a ordem
	lay     [][]slot
	pics    map[string]pic
	sel     int
	top     int
	perRow  int
	perPage int

	detail string // path
	scroll int

	finding  bool
	fin      Input
	finq     string
	finBusy  bool
	finGot   string // busca a que finRes responde
	finErr   string
	finRes   []Book
	finSel   int
	finTimer *time.Timer
	want     atomic.Value // busca que ainda interessa

	cam      *camera
	amazing  bool   // procurando capas na Amazon
	pick     string // path do livro escolhendo capa
	pickL    []Cover
	pickSel  int
	pickPer  int
	pickBusy bool
	pickErr  bool

	timing  string // path do livro em sessão
	tStart  time.Time
	tAcc    time.Duration
	tPaused bool

	frame int
	keep  chan keepJob
	kept  map[string]bool

	shelfFor  string
	shelfList []*Book

	cw, ch   int
	hasSixel bool
	hasKitty bool
}

func (a *App) say(f string, v ...any) {
	a.toast, a.toastAt, a.bad = fmt.Sprintf(f, v...), time.Now(), false
}
func (a *App) fail(err error) {
	a.toast, a.toastAt, a.bad = "deu ruim: "+err.Error(), time.Now(), true
}

func (a *App) post(e any) {
	select {
	case a.events <- e:
	default: // só eventos de "redesenha", perder um não faz diferença
	}
}

func (a *App) proto() string {
	switch a.cfg.Imagem {
	case "sixel", "kitty", "blocos", "nada":
		return a.cfg.Imagem
	}
	if a.hasKitty {
		return "kitty"
	}
	if a.hasSixel {
		return "sixel"
	}
	return "blocos"
}

func (a *App) setTheme(n string) {
	a.th = themes[0]
	for _, t := range themes {
		if t.Name == n {
			a.th = t
		}
	}
	a.cfg.Tema = a.th.Name
}

func (a *App) openVault() {
	a.vault = NewVault(a.cfg.Vault, a.cfg.Pasta)
	if !a.demo {
		a.vault.UseIndex(cacheDir())
	}
	a.rescan() // só a pasta dos livros: a tela aparece na hora, o resto da vault chega depois
}

func (a *App) apply(books []*Book) {
	sort.SliceStable(books, func(i, j int) bool { return fold(books[i].Title) < fold(books[j].Title) })
	a.books, a.st, a.ready = books, calcStats(books), true
	a.shelfFor = ""
	if a.vault != nil {
		old := a.pics
		a.pics = a.vault.Pics(books)
		for k, p := range a.pics {
			if o, ok := old[k]; ok && o.path == p.path && o.mt != p.mt && a.imgs != nil {
				a.imgs.Forget(p.path)
			}
		}
	}
	for _, b := range books {
		if isLink(b.Cover) {
			a.keepCover(b, b.Cover)
		} else if b.Cover == "" && a.auto != nil && a.vault != nil {
			if u := a.auto.Get(b); u != "" { // já entra na fila, sem esperar aparecer na tela
				a.keepCover(b, u)
			}
		}
	}
	if a.detail != "" && a.book(a.detail) == nil {
		a.detail = ""
	}
}

// rescan roda logo depois de cada edição; o cache deixa barato.
func (a *App) rescan() {
	a.gen++
	books, _, err := a.vault.Scan(false)
	if err != nil {
		a.fail(err)
		return
	}
	a.apply(books)
}

func (a *App) watch() {
	var last *Vault
	var stamp int64
	for i := 1; ; i++ {
		if last != nil {
			time.Sleep(2 * time.Second)
		} else {
			time.Sleep(50 * time.Millisecond)
		}
		reply := make(chan any, 1)
		a.events <- func() { reply <- [2]any{a.vault, a.gen} }
		r := (<-reply).([2]any)
		v, _ := r[0].(*Vault)
		if v == nil {
			continue
		}
		all := v != last || i%30 == 0 // a vault inteira só ao abrir e a cada minuto
		last = v
		books, changed, err := v.Scan(all)
		if t := v.picStamp(); t != stamp { // caiu foto nova na pasta
			stamp, changed = t, true
		}
		if changed && err == nil {
			a.events <- scanEvent{gen: r[1].(int), books: books}
		}
	}
}

func (a *App) book(path string) *Book {
	for _, b := range a.books {
		if b.Path == path {
			return b
		}
	}
	return nil
}

func (a *App) withStatus(st string) (out []*Book) {
	for _, b := range a.books {
		if b.Status == st {
			out = append(out, b)
		}
	}
	return
}

func (a *App) reading() []*Book {
	r := a.withStatus(Lendo)
	sort.SliceStable(r, func(i, j int) bool {
		return max(r[i].LastDay(), r[i].Start) > max(r[j].LastDay(), r[j].Start)
	})
	return r
}

func (a *App) current() *Book {
	r := a.reading()
	if len(r) == 0 {
		return nil
	}
	return r[((a.nowIdx%len(r))+len(r))%len(r)]
}

func (a *App) cover(b *Book) string {
	if s := a.vault.CoverSrc(b); s != "" && (!a.imgs.Failed(s) || a.auto == nil) { // link morto: procura outra
		return s
	}
	if a.auto == nil {
		return ""
	}
	s := a.auto.Get(b)
	if s != "" && b.Cover == "" {
		a.keepCover(b, s)
	}
	return s
}

type keepJob struct{ path, cover, src, to string }

// keepCover copia a capa pra dentro da vault, em segundo plano, pra ela ir no backup junto com a nota.
func (a *App) keepCover(b *Book, src string) {
	if a.imgs == nil || a.keep == nil || b.Broken || !within(a.vault.BookDir(), b.Path) || a.kept[b.Path+src] {
		return
	}
	select {
	case a.keep <- keepJob{b.Path, b.Cover, src, filepath.Join(a.vault.BookDir(), "capas", a.coverName(b, src))}:
		a.kept[b.Path+src] = true
	default:
	}
}

// coverName é o arquivo da capa na vault; o fim muda com o link de origem.
func (a *App) coverName(b *Book, src string) string {
	h := sha1.Sum([]byte(src))
	return strings.TrimSuffix(filepath.Base(b.Path), filepath.Ext(b.Path)) + "-" + hex.EncodeToString(h[:2]) + ".jpg"
}

func (a *App) keeper() {
	for j := range a.keep {
		if a.imgs.Save(j.src, j.to) != nil {
			continue
		}
		a.events <- func() {
			b := a.book(j.path)
			if b == nil || b.Cover != j.cover || b.Broken { // trocou de ideia no meio do caminho
				return
			}
			rel, err := filepath.Rel(a.vault.Root, j.to)
			if err != nil {
				return
			}
			a.imgs.Alias(j.to, j.src)
			link := yamlStr("[[" + filepath.ToSlash(rel) + "]]")
			if a.vault.quiet(j.path, func(t string) string {
				if o, _ := parseBook(j.path, t); o == nil || o.Cover != j.cover { // versão guardada pro desfazer, com outra capa
					return t
				}
				return setKeys(t, KV{"capa", link})
			}) == nil {
				a.rescan()
			}
		}
		time.Sleep(150 * time.Millisecond) // sem pressa, é faxina
	}
}

func (a *App) undo() {
	what, err := a.vault.Undo()
	if err != nil {
		a.say("%s", err.Error())
		return
	}
	a.rescan()
	a.say("desfeito: %s", what)
}

var filters = []string{"", Lendo, Quero, Pausa, Lido, Largou}

const byColor = 5

var sorts = []string{"título", "autor", "nota", "progresso", "mexido por último", "cor"}

// shelf é chamada várias vezes por quadro; só refaz a conta se algo mudou.
func (a *App) shelf() []*Book {
	k := fmt.Sprintf("ok|%s|%d|%v|%s", a.filter, a.sortBy, a.spines, a.query.String())
	if a.sortBy == byColor && a.imgs != nil {
		k += fmt.Sprint(a.imgs.Colors()) // chegou cor nova, arruma de novo
	}
	if a.shelfFor != k {
		l := a.makeShelf()
		if a.spines {
			a.arrange(l)
		}
		if old := a.shelfList; a.sortBy == byColor && a.sel > 0 && a.sel < len(old) && len(old) == len(l) { // a ordem mudou sozinha: segue o livro
			for i, b := range l {
				if b.Path == old[a.sel].Path {
					a.sel = i
				}
			}
		}
		a.shelfList, a.shelfFor = l, k
	}
	return a.shelfList
}

func (a *App) makeShelf() []*Book {
	q := tokens(a.query.String())
	var out []*Book
	hit := map[*Book]float64{}
	for _, b := range a.books {
		if a.filter != "" && b.Status != a.filter {
			continue
		}
		if a.filter == "" && b.Status == Nunca && len(q) == 0 { // só aparece no X ou se você procurar
			continue
		}
		if len(q) > 0 {
			s, ok := matchAll(q, b.Title+" "+b.Author+" "+strings.Join(b.Genres, " "))
			if !ok {
				continue
			}
			hit[b] = s
		}
		out = append(out, b)
	}
	if len(q) > 0 {
		sort.SliceStable(out, func(i, j int) bool { return hit[out[i]] > hit[out[j]] })
		return out
	}
	less := func(x, y *Book) bool { return false } // já vem por título
	switch a.sortBy {
	case 1:
		less = func(x, y *Book) bool { return fold(x.Author) < fold(y.Author) }
	case 2:
		less = func(x, y *Book) bool { return x.Rating > y.Rating }
	case 3:
		less = func(x, y *Book) bool { return x.Pct() > y.Pct() }
	case 4:
		less = func(x, y *Book) bool { return x.Mtime.After(y.Mtime) }
	case byColor:
		key := map[*Book]float64{}
		for _, b := range out {
			key[b] = hueKey(a.spineColor(b))
		}
		less = func(x, y *Book) bool { return key[x] < key[y] }
	}
	sort.SliceStable(out, func(i, j int) bool { return less(out[i], out[j]) })
	return out
}

// focus é o livro que as teclas de ação atingem na tela atual.
func (a *App) focus() *Book {
	if a.detail != "" {
		return a.book(a.detail)
	}
	if a.view == vHoje {
		return a.current()
	}
	if a.view == vEstante {
		if l := a.shelf(); a.sel < len(l) {
			return l[a.sel]
		}
	}
	return nil
}

func (a *App) busy() bool { return a.finding && a.finBusy || a.pick != "" && a.pickBusy }

func (a *App) open(b *Book) { a.detail, a.scroll = b.Path, 0 }

// ---- ações ----

func (a *App) askPage(b *Book, minutes int) {
	hint := fmt.Sprintf("parou em qual página? tava na %d", b.Page)
	if b.Pages > 0 {
		hint += fmt.Sprintf(" de %d", b.Pages)
	}
	a.modal = &Modal{title: b.Title, hint: hint + ". vale +12 e 40% também", input: true, ok: func(t string) {
		p, ok := parsePage(t, b)
		if !ok {
			a.say("isso aí não é página nem aqui nem na china")
			a.askPage(b, minutes)
			return
		}
		a.mark(b, p, minutes)
	}, cancel: func() {
		if minutes > 0 {
			a.mark(b, b.Page, minutes)
		}
	}}
}

func parsePage(t string, b *Book) (int, bool) {
	t = strings.TrimSpace(t)
	rel := strings.HasPrefix(t, "+")
	pct := strings.HasSuffix(t, "%")
	n, err := strconv.Atoi(strings.TrimSpace(strings.Trim(t, "+%")))
	if err != nil || n < 0 {
		return 0, false
	}
	if pct {
		if b.Pages == 0 || n > 100 {
			return 0, false
		}
		return b.Pages * n / 100, true
	}
	if rel {
		n += b.Page
	}
	if n > 99999 {
		return 0, false
	}
	return n, true
}

func (a *App) mark(b *Book, page, minutes int) {
	before := a.st.Pages[today()]
	old := b.Page
	done, err := a.vault.MarkPage(b, page, minutes)
	if err != nil {
		a.fail(err)
		return
	}
	a.rescan()
	got := a.st.Pages[today()]
	switch {
	case done:
		a.say("ACABOU, PORRA! mais um pra estante. quantas estrelas? (errou a página? esc e depois u)")
		if nb := a.book(b.Path); nb != nil {
			a.askRating(nb)
		}
	case before < a.cfg.MetaDia && got >= a.cfg.MetaDia:
		a.say("meta do dia batida, sua gostosa. %d páginas", got)
	case page > old:
		a.say("+%d páginas. tá lida demais", page-old)
	case page < old:
		a.say("corrigido pra página %d", page)
	default:
		a.say("anotado")
	}
}

func (a *App) do(err error, ok string) {
	if err != nil {
		a.fail(err)
		return
	}
	a.rescan()
	a.say("%s", ok)
}

func (a *App) askStatus(b *Book) {
	m := &Modal{title: "como tá a situação com esse?"}
	for i, s := range statusOrder {
		s := s
		if s == b.Status {
			m.sel = i
		}
		m.items = append(m.items, item{statusLabel[s], func() {
			if s == b.Status {
				return
			}
			a.do(a.vault.SetStatus(b, s), map[string]string{Lendo: "bora, abre essa porra", Quero: "guardado pra depois",
				Pausa: "um tempo, né. acontece", Lido: "lidíssimo", Largou: "largou e fez bem, a vida é curta", Nunca: "escondido. X mostra os que você não vai ler"}[s])
			if nb := a.book(b.Path); s == Lido && nb != nil && nb.Rating == 0 {
				a.askRating(nb)
			}
		}})
	}
	a.modal = m
}

// hide esconde o livro que você tem mas não vai ler, ou traz de volta pra fila.
func (a *App) hide(b *Book) {
	switch b.Status {
	case Lido:
		a.say("esse você já leu, amor")
	case Nunca:
		a.do(a.vault.SetStatus(b, Quero), "voltou pra fila. mudou de ideia, né")
	default:
		a.do(a.vault.SetStatus(b, Nunca), "escondido. x no próximo, u desfaz")
	}
}

func (a *App) askRating(b *Book) {
	m := &Modal{title: "nota pra " + b.Title, sel: 4 - max(0, min(4, int(b.Rating)-1))}
	if b.Rating == 0 {
		m.sel = 1
	}
	for i, t := range []string{"mudou minha vida", "muito bom, amiga", "ok, valeu", "meh", "que merda foi essa"} {
		n := 5 - i
		m.items = append(m.items, item{stars(float64(n)) + "  " + t, func() {
			a.do(a.vault.Set(b, KV{"nota", strconv.Itoa(n)}), "nota anotada")
		}})
	}
	a.modal = m
}

func (a *App) askQuote(b *Book) {
	a.modal = &Modal{title: "citação de " + b.Title, hint: "cola ou digita a frase, dá pra pôr (p. 34) no fim", input: true, ok: func(t string) {
		if t != "" {
			a.do(a.vault.AddQuote(b, t), "frase guardada. chique")
		}
	}}
}

func (a *App) askPages(b *Book) {
	a.modal = &Modal{title: b.Title, hint: "quantas páginas tem a sua edição?", input: true, ok: func(t string) {
		if n, err := strconv.Atoi(t); err == nil && n > 0 && n < 100000 {
			a.do(a.vault.Set(b, KV{"paginas", strconv.Itoa(n)}), "total corrigido")
		} else {
			a.say("precisa ser um número, linda")
		}
	}}
}

type coversEvent struct {
	path string
	l    []Cover
	err  error
}

func (a *App) pickCover(b *Book) {
	a.pick, a.pickL, a.pickSel, a.pickBusy, a.pickErr = b.Path, nil, 0, true, false
	c := *b
	go func() {
		l, err := findCovers(c)
		a.events <- coversEvent{c.Path, l, err}
	}()
}

func (a *App) pickKey(k Key) {
	b := a.book(a.pick)
	if b == nil {
		a.pick = ""
		return
	}
	set := func(u string) {
		a.pick = ""
		a.do(a.vault.Set(b, KV{"capa", yamlStr(u)}), "capa trocada")
	}
	n := len(a.pickL)
	switch k.Name {
	case "esc", "q":
		a.pick = ""
	case "left", "h", "backtab":
		a.pickSel--
	case "right", "l", "tab":
		a.pickSel++
	case "up", "k":
		a.pickSel -= max(1, a.pickPer)
	case "down", "j":
		a.pickSel += max(1, a.pickPer)
	case "enter":
		if a.pickSel < n {
			set(a.pickL[a.pickSel].URL)
		}
	case "u":
		a.modal = &Modal{title: "capa na mão", hint: "link da imagem ou da página do livro (Amazon, Bertrand…), ou [[arquivo.jpg]] da sua vault", input: true, ok: func(t string) {
			if t == "" {
				return
			}
			if !isLink(t) {
				set(t)
				return
			}
			a.say("pegando a capa")
			go func() {
				u, err := coverFrom(t)
				a.events <- func() {
					if nb := a.book(b.Path); err != nil {
						a.fail(err)
					} else if nb != nil {
						b = nb
						set(u)
					}
				}
			}()
		}}
	}
	a.pickSel = max(0, min(n-1, a.pickSel))
}

func (a *App) startSearch(q string) {
	a.finding, a.finRes, a.finSel, a.finErr = true, nil, 0, ""
	a.fin.Set(q)
	a.finq, a.finBusy = "", false
	if q != "" {
		a.lookup()
	}
}

func (a *App) lookup() {
	q := strings.TrimSpace(a.fin.String())
	if q == a.finq {
		return
	}
	a.finq = q
	if len([]rune(q)) < 3 {
		a.finBusy, a.finRes, a.finErr = false, nil, ""
		return
	}
	a.finBusy = true
	a.want.Store(q)
	go func() {
		var r []Book
		var err error
		if _, ok := cleanISBN(q); ok || isLink(q) {
			r, err = searchBooks(q)
		} else {
			r, err = findBooks(q, func(l []Book) { a.events <- foundEvent{q: q, res: l, more: true} },
				func() bool { return a.want.Load() == q })
		}
		a.events <- foundEvent{q: q, res: r, err: err}
	}()
}

func (a *App) addBook(b Book) {
	for _, o := range a.books {
		if sameKey(*o) == sameKey(b) {
			a.finding = false
			a.open(o)
			a.say("esse você já tem, olha ele aqui")
			return
		}
	}
	m := &Modal{title: b.Title}
	add := func(st, msg string) func() {
		return func() {
			b.Status = st
			if st == Lendo {
				b.Start = today()
			}
			if st == Lido {
				b.Page = b.Pages
			}
			p, err := a.vault.Add(b)
			if err != nil {
				a.fail(err)
				return
			}
			a.finding = false
			a.rescan()
			nb := a.book(p)
			if nb == nil {
				return
			}
			a.open(nb)
			a.say("%s", msg)
			if st == Lendo && b.Pages == 0 {
				a.askPages(nb)
			}
			if st == Lido {
				a.askRating(nb)
			}
		}
	}
	m.items = []item{
		{"começar agora", add(Lendo, "criei a nota. agora larga o celular e vai")},
		{"quero ler depois", add(Quero, "na fila, linda")},
		{"já li", add(Lido, "culta ela")},
		{"tenho, mas não vou ler", add(Nunca, "catalogado e escondido. X mostra")},
	}
	a.modal = m
}

func (a *App) toggleTimer() {
	if a.tPaused {
		a.tStart, a.tPaused = time.Now(), false
	} else {
		a.tAcc, a.tPaused = a.tAcc+time.Since(a.tStart), true
	}
}

func (a *App) elapsed() time.Duration {
	if a.tPaused {
		return a.tAcc
	}
	return a.tAcc + time.Since(a.tStart)
}

func (a *App) openNote(b *Book) {
	if a.demo {
		a.say("na demo não tem Obsidian, boba")
		return
	}
	if err := openURI("obsidian://open?path=" + escapeURI(b.Path)); err != nil {
		a.fail(err)
		return
	}
	a.say("abrindo no Obsidian")
}

func (a *App) save() {
	if a.demo {
		return
	}
	if err := a.cfg.Save(); err != nil {
		a.fail(err)
	}
}

func (a *App) settings() {
	c := &a.cfg
	ask := func(title, hint, val string, ok func(string) bool) func() {
		return func() {
			m := &Modal{title: title, hint: hint, input: true, ok: func(t string) {
				if ok(t) {
					a.save()
				}
				a.settings()
			}, cancel: a.settings}
			m.in.Set(val)
			a.modal = m
		}
	}
	setNum := func(p *int) func(string) bool {
		return func(t string) bool {
			n, err := strconv.Atoi(t)
			if err != nil || n < 1 || n > 9999 {
				a.say("isso não é um número que preste")
				return false
			}
			*p = n
			return true
		}
	}
	img := c.Imagem
	if img == "auto" {
		img += " (" + a.proto() + ")"
	}
	a.modal = &Modal{title: "ajustes", hints: []string{fmt.Sprintf("%d páginas", c.MetaDia), fmt.Sprintf("%d livros", c.MetaAno), a.th.Name, img, c.Pasta}, items: []item{
		{"meta por dia", ask("meta por dia", "páginas. começa baixo, 10 já é ótimo", strconv.Itoa(c.MetaDia), setNum(&c.MetaDia))},
		{"meta por ano", ask("meta por ano", "livros em 12 meses", strconv.Itoa(c.MetaAno), setNum(&c.MetaAno))},
		{"tema", func() { a.pickTheme(a.settings) }},
		{"modo das capas", func() { a.nextProto(); a.settings() }},
		{"pasta dos livros", func() {
			if a.demo {
				a.settings()
				return
			}
			a.askFolder(a.settings)
		}},
	}}
}

// pickTheme mostra o tema na hora em que a seleção passa por ele; esc devolve o antigo.
func (a *App) pickTheme(back func()) {
	old := a.th.Name
	m := &Modal{title: "tema", move: func(i int) { a.setTheme(themes[i].Name) }}
	m.cancel = func() {
		a.setTheme(old)
		if back != nil {
			back()
		}
	}
	for i, t := range themes {
		if t.Name == old {
			m.sel = i
		}
		kind := "claro"
		if t.Dark {
			kind = "escuro"
		}
		m.hints = append(m.hints, kind)
		m.items = append(m.items, item{t.Name, func() {
			a.setTheme(t.Name)
			a.save()
			if back != nil {
				back()
			}
		}})
	}
	a.modal = m
}

func (m *Modal) visible() []int {
	words := strings.Fields(fold(m.in.String()))
	var out []int
next:
	for i, it := range m.items {
		if m.find && len(words) == 0 && m.late > 0 && i >= m.late {
			break
		}
		if m.find {
			hay := it.label
			if i >= m.late && i < len(m.hints) { // livro também se acha pelo autor
				hay += " " + m.hints[i]
			}
			hay = " " + fold(hay)
			for _, w := range words { // só vale começo de palavra
				if !strings.Contains(hay, " "+w) {
					continue next
				}
			}
		}
		out = append(out, i)
	}
	if len(out) == 0 && m.find {
		q := tokens(m.in.String())
		for i, it := range m.items {
			t := it.label
			if i >= m.late && i < len(m.hints) {
				t += " " + m.hints[i]
			}
			if _, ok := matchAll(q, t); ok && len(q) > 0 {
				out = append(out, i)
			}
		}
	}
	return out
}

// palette: tudo que dá pra fazer, e todo livro da estante, num lugar só.
func (a *App) palette() {
	m := &Modal{title: "comandos", find: true}
	add := func(group, label, key string, fn func()) {
		m.groups = append(m.groups, group)
		m.hints = append(m.hints, key)
		m.items = append(m.items, item{label, fn})
	}
	press := func(k string) func() {
		return func() {
			a.finding = false
			a.mainKey(Key{Name: k})
		}
	}
	if b := a.focus(); b != nil && !a.finding && a.pick == "" {
		g := trunc(b.Title, 40)
		for _, c := range [][2]string{{"p", "marcar página"}, {"t", "começar sessão de leitura"}, {"s", "mudar status"}, {"n", "dar nota"},
			{"c", "guardar citação"}, {"b", "trocar capa"}, {"l", "foto da lombada"}, {"g", "corrigir total de páginas"}, {"o", "abrir no Obsidian"}} {
			add(g, c[1], c[0], press(c[0]))
		}
	}
	add("estante", "desfazer última ação", "u", press("u"))
	add("estante", "adicionar livro", "a", press("a"))
	add("estante", "o que eu leio agora? (sorteia da fila)", "z", press("z"))
	add("estante", "fotografar lombadas com o celular", "C", press("C"))
	add("estante", "importar CSV do Goodreads ou Libib", "i", press("i"))
	add("estante", "ver os que não vou ler (ocultos)", "X", press("X"))
	add("estante", "trocar capas pelas da Amazon", "", a.amazonAll)
	add("estante", "buscar na estante", "/", press("/"))
	shelf := func(k string) func() {
		return func() { a.finding, a.detail, a.view = false, "", vEstante; a.mainKey(Key{Name: k}) }
	}
	add("estante", "mudar ordem", "e", shelf("e"))
	add("estante", "alternar capas e lombadas", "v", shelf("v"))
	add("ir para", "hoje", "1", press("1"))
	add("ir para", "estante", "2", press("2"))
	add("ir para", "números", "3", press("3"))
	add("app", "tema", "T", press("T"))
	add("app", "modo das capas", "I", press("I"))
	add("app", "ajustes e metas", ",", press(","))
	add("app", "todas as teclas", "?", press("?"))
	add("app", "sair", "ctrl+c", func() { a.quit = true })
	m.late = len(m.items)
	for _, b := range a.books {
		b := b
		add("livros", b.Title, b.Author, func() { a.finding = false; a.open(b) })
	}
	a.modal = m
}

func (a *App) nextProto() {
	l := []string{"auto", "sixel", "kitty", "blocos", "nada"}
	for i, t := range l {
		if t == a.cfg.Imagem {
			a.cfg.Imagem = l[(i+1)%len(l)]
			break
		}
	}
	a.s.full = true
	a.save()
	a.say("capas: %s", a.cfg.Imagem)
}

// ---- primeira vez ----

func (a *App) setup() {
	vs := findVaults()
	m := &Modal{title: "qual é a sua vault?", cancel: func() { a.quit = true }}
	for _, v := range vs {
		v := v
		m.items = append(m.items, item{v, func() { a.pickVault(v) }})
	}
	m.items = append(m.items, item{"outra pasta…", a.askVault})
	a.modal = m
}

func (a *App) askVault() {
	a.modal = &Modal{title: "caminho da vault", hint: "cola o caminho completo da pasta", input: true, ok: func(t string) {
		t = cleanPath(t)
		if st, err := os.Stat(t); err != nil || !st.IsDir() {
			a.say("não achei essa pasta não")
			a.askVault()
			return
		}
		a.pickVault(t)
	}, cancel: a.setup}
}

func (a *App) pickVault(v string) {
	a.cfg.Vault = v
	a.cfg.Pasta = guessFolder(v)
	a.askFolder(func() { a.setup() })
}

func (a *App) askFolder(back func()) {
	m := &Modal{title: "em que pasta ficam os livros?", hint: "dentro da vault. se não existir eu crio quando você adicionar o primeiro", input: true, cancel: back}
	m.in.Set(a.cfg.Pasta)
	m.ok = func(t string) {
		t, ok := cleanFolder(t)
		if !ok {
			a.say("tem que ser uma pasta dentro da vault")
			a.askFolder(back)
			return
		}
		a.cfg.Pasta = t
		a.save()
		a.openVault()
	}
	a.modal = m
}

// ---- teclado ----

func (a *App) key(k Key) {
	switch k.Name {
	case "da1":
		for _, p := range strings.Split(k.Text, ";")[1:] {
			if p == "4" && !a.hasSixel {
				a.hasSixel, a.s.full = true, true
			}
		}
		return
	case "kitty":
		a.hasKitty, a.s.full = true, true
		return
	case "cell":
		if k.X >= 4 && k.Y >= 8 && k.X <= 64 && k.Y <= 128 {
			a.cw, a.ch = k.X, k.Y
		}
		return
	case "ctrl+c", "eof":
		a.quit = true
		return
	case "ctrl+l":
		a.s.full = true
		return
	case "click":
		for i := len(a.hits) - 1; i >= 0; i-- {
			h := a.hits[i]
			if k.X >= h.x && k.X < h.x+h.w && k.Y >= h.y && k.Y < h.y+h.h {
				h.fn()
				return
			}
		}
		return
	case "wheelup":
		k.Name = "up"
	case "wheeldown":
		k.Name = "down"
	}
	a.toast = ""
	if k.Name == "ctrl+p" && a.modal == nil && a.vault != nil && a.timing == "" && a.cam == nil {
		a.palette()
		return
	}
	switch {
	case a.modal != nil:
		a.modalKey(k)
	case a.vault == nil:
	case a.timing != "":
		a.timerKey(k)
	case a.cam != nil:
		a.camKey(k)
	case a.pick != "":
		a.pickKey(k)
	case a.finding:
		a.searchKey(k)
	default:
		a.mainKey(k)
	}
}

func (a *App) modalKey(k Key) {
	m := a.modal
	close := func(f func()) {
		a.modal = nil
		if f != nil {
			f()
		}
	}
	if k.Name == "esc" {
		close(m.cancel)
		return
	}
	if m.help {
		a.modal = nil
		return
	}
	if m.input {
		if k.Name == "enter" {
			t := strings.TrimSpace(m.in.String())
			close(func() { m.ok(t) })
			return
		}
		m.in.Key(k)
		return
	}
	vis := m.visible()
	n := len(vis)
	step := func(d int) {
		at := 0
		for i, v := range vis {
			if v == m.sel {
				at = i
			}
		}
		if n > 0 {
			m.sel = vis[(at+d+n)%n]
			if m.move != nil {
				m.move(m.sel)
			}
		}
	}
	if m.find {
		switch k.Name {
		case "up", "backtab":
			step(-1)
		case "down", "tab":
			step(1)
		case "enter":
			if n > 0 {
				close(m.items[m.sel].fn)
			}
		default:
			if m.in.Key(k) {
				if vis = m.visible(); len(vis) > 0 {
					m.sel = vis[0]
				}
			}
		}
		return
	}
	switch k.Name {
	case "up", "k", "backtab":
		step(-1)
	case "down", "j", "tab":
		step(1)
	case "enter", " ":
		close(m.items[m.sel].fn)
	case "q":
		close(m.cancel)
	default:
		if i, err := strconv.Atoi(k.Name); err == nil && i >= 1 && i <= n {
			close(m.items[i-1].fn)
		}
	}
}

func (a *App) timerKey(k Key) {
	b := a.book(a.timing)
	if b == nil {
		a.timing = ""
		return
	}
	switch k.Name {
	case " ":
		a.toggleTimer()
	case "enter", "p":
		mins := int(a.elapsed().Minutes() + 0.5)
		a.timing = ""
		a.askPage(b, mins)
	case "esc", "q":
		if a.elapsed() < time.Minute {
			a.timing = ""
			return
		}
		a.modal = &Modal{title: "jogar essa sessão fora?", items: []item{
			{"não, continuar lendo", func() {}},
			{"sim, joga no lixo", func() { a.timing = "" }}}}
	}
}

func (a *App) searchKey(k Key) {
	n := len(a.finRes)
	idle := strings.TrimSpace(a.fin.String()) == ""
	if idle {
		n = len(starters)
	}
	switch k.Name {
	case "esc":
		a.finding = false
	case "up", "backtab":
		a.finSel = max(0, a.finSel-1)
	case "down", "tab":
		a.finSel = min(max(0, n-1), a.finSel+1)
	case "ctrl+n":
		if t := strings.TrimSpace(a.fin.String()); t != "" {
			a.manual(t)
		}
	case "enter":
		if idle {
			s := starters[a.finSel]
			a.fin.Set(s.title + " " + s.author)
			a.finSel = 0
			a.lookup()
		} else if a.finSel < n && a.finGot == strings.TrimSpace(a.fin.String()) {
			a.addBook(a.finRes[a.finSel])
		}
	default:
		if a.fin.Key(k) {
			a.finSel = 0
			if a.finTimer != nil {
				a.finTimer.Stop()
			}
			a.finTimer = time.AfterFunc(320*time.Millisecond, func() { a.events <- func() { a.lookup() } })
		}
	}
}

func (a *App) manual(title string) {
	isbn := ""
	if n, ok := cleanISBN(title); ok {
		isbn, title = n, ""
	} else if isLink(title) {
		title = ""
	}
	m := &Modal{title: "na mão então", hint: "título", input: true}
	m.in.Set(title)
	m.ok = func(t string) {
		if t == "" {
			return
		}
		a.modal = &Modal{title: t, hint: "quem escreveu?", input: true, ok: func(au string) {
			a.modal = &Modal{title: t, hint: "quantas páginas? pode deixar vazio", input: true, ok: func(p string) {
				n, _ := strconv.Atoi(p)
				a.addBook(Book{Title: t, Author: au, Pages: max(0, min(n, 99999)), ISBN: isbn})
			}}
		}}
	}
	a.modal = m
}

func (a *App) mainKey(k Key) {
	if a.typing {
		switch k.Name {
		case "esc":
			a.typing = false
			a.query.Set("")
		case "enter", "down":
			a.typing = false
		default:
			if a.query.Key(k) {
				a.sel, a.top = 0, 0
			}
		}
		return
	}
	switch k.Name { // vale em qualquer tela
	case "q":
		if a.detail != "" {
			a.detail = ""
		} else {
			a.quit = true
		}
		return
	case "1", "2", "3":
		a.view, a.detail = int(k.Name[0]-'1'), ""
		return
	case "a":
		a.startSearch("")
		return
	case "?":
		a.modal = &Modal{title: "teclas", help: true}
		return
	case ",":
		a.settings()
		return
	case "T":
		a.pickTheme(nil)
		return
	case "I":
		a.nextProto()
		return
	case "/":
		a.view, a.detail, a.typing = vEstante, "", true
		return
	case "u":
		a.undo()
		return
	case "i":
		a.askImport()
		return
	case "z":
		a.askDraw(false)
		return
	case "C":
		a.openCamera(nil)
		return
	case "X":
		a.view, a.detail = vEstante, ""
		a.query.Set("")
		if a.filter == Nunca {
			a.setFilter("")
		} else {
			a.setFilter(Nunca)
		}
		return
	case "r":
		a.imgs.Refresh()
		a.rescan()
		a.s.full = true
		a.say("reli tudo")
		return
	}
	if b := a.focus(); b != nil {
		switch k.Name {
		case "p":
			a.askPage(b, 0)
			return
		case "t":
			a.timing, a.tStart, a.tAcc, a.tPaused = b.Path, time.Now(), 0, false
			return
		case "s":
			a.askStatus(b)
			return
		case "n":
			a.askRating(b)
			return
		case "c":
			a.askQuote(b)
			return
		case "g":
			a.askPages(b)
			return
		case "b":
			a.pickCover(b)
			return
		case "l", "L":
			a.askSpine(b)
			return
		case "x":
			if a.detail != "" || a.view == vEstante { // na Hoje seria fácil esconder sem querer
				a.hide(b)
			}
			return
		case "o":
			a.openNote(b)
			return
		}
	}
	if a.detail != "" {
		switch k.Name {
		case "esc", "backspace":
			a.detail = ""
		case "up", "k":
			a.scroll = max(0, a.scroll-1)
		case "down", "j":
			a.scroll++
		case "pgdown", " ":
			a.scroll += 8
		case "pgup":
			a.scroll = max(0, a.scroll-8)
		case "left", "right":
			l := a.shelf()
			for i, b := range l {
				if b.Path == a.detail && a.view == vEstante {
					d := 1
					if k.Name == "left" {
						d = -1
					}
					a.sel = max(0, min(len(l)-1, i+d))
					a.open(l[a.sel])
					break
				}
			}
		}
		return
	}
	switch k.Name {
	case "tab":
		a.view = (a.view + 1) % 3
		return
	case "backtab":
		a.view = (a.view + 2) % 3
		return
	}
	switch a.view {
	case vHoje:
		switch k.Name {
		case "left", "h", "up":
			a.nowIdx--
		case "right", "down":
			a.nowIdx++
		case "enter":
			if b := a.current(); b != nil {
				a.open(b)
			} else {
				a.startSearch("")
			}
		case "f":
			a.seed++
		}
	case vEstante:
		l := a.shelf()
		n, per := len(l), max(1, a.perRow)
		switch k.Name {
		case "left", "h":
			a.sel--
		case "right":
			a.sel++
		case "up", "k":
			if a.spines {
				a.moveRow(-1)
			} else if a.sel >= per {
				a.sel -= per
			}
		case "down", "j":
			if a.spines {
				a.moveRow(1)
			} else if a.sel/per < (n-1)/per {
				a.sel += per
			}
		case "pgdown":
			a.sel += max(per, a.perPage)
		case "pgup":
			a.sel -= max(per, a.perPage)
		case "home":
			a.sel = 0
		case "end":
			a.sel = n - 1
		case "f", "F":
			d := 1
			if k.Name == "F" {
				d = len(filters) - 1
			}
			if a.filter == Nunca {
				a.setFilter("")
				return
			}
			for i, f := range filters {
				if f == a.filter {
					a.setFilter(filters[(i+d)%len(filters)])
					break
				}
			}
			return
		case "e":
			a.sortBy, a.sorted = (a.sortBy+1)%len(sorts), true
			a.sel, a.top = 0, 0
			a.say("em ordem de %s", sorts[a.sortBy])
			return
		case "v":
			a.spines, a.sel, a.top = !a.spines, 0, 0
			if !a.sorted { // lombada pede ordem de cor; capa, de título. se você escolheu, vale a sua
				a.sortBy = 0
				if a.spines {
					a.sortBy = byColor
				}
			}
			a.cfg.Lombadas = a.spines
			a.save()
		case "esc":
			a.query.Set("")
			a.setFilter("")
			return
		case "enter":
			if a.sel < n {
				a.open(l[a.sel])
			}
		}
		a.sel = max(0, min(n-1, a.sel))
	}
}

func (a *App) setFilter(f string) { a.filter, a.sel, a.top = f, 0, 0 }

func (a *App) handle(e any) {
	switch e := e.(type) {
	case Key:
		a.key(e)
	case resizeEvent:
		a.s.Resize(e.w, e.h)
	case scanEvent:
		if e.gen == a.gen {
			a.apply(e.books)
		} else if a.vault != nil { // chegou atrasado: relê
			a.rescan()
		}
	case coversEvent:
		if e.path == a.pick {
			a.pickL, a.pickErr, a.pickBusy = e.l, e.err != nil, false
		}
	case foundEvent:
		if e.q == a.finq {
			if a.finSel > 0 && a.finSel < len(a.finRes) && a.finGot == e.q { // a lista cresceu: segura quem tava selecionado
				k := sameKey(a.finRes[a.finSel])
				for i, b := range e.res {
					if sameKey(b) == k {
						a.finSel = i
						break
					}
				}
			}
			a.finBusy, a.finRes, a.finErr, a.finGot = e.more, e.res, "", e.q
			a.finSel = max(0, min(a.finSel, len(e.res)-1))
			if e.err != nil {
				a.finErr = "sem resposta dos catálogos. tá com internet?"
				if isLink(e.q) {
					a.finErr = "não rolou ler esse link: " + e.err.Error() + "."
				}
			}
		}
	case func():
		e()
	}
}

func newApp(cfg Config) *App {
	a := &App{cfg: cfg, events: make(chan any, 256), kept: map[string]bool{}, cw: 10, ch: 20, seed: rand.Intn(1000)}
	a.setTheme(cfg.Tema)
	if a.spines = cfg.Lombadas; a.spines {
		a.sortBy = byColor
	}
	return a
}
