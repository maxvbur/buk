package main

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

var weekdays = []string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"}
var months = []string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}

func shortDate(t time.Time) string {
	s := fmt.Sprintf("%d de %s", t.Day(), months[t.Month()-1])
	if t.Year() != now().Year() {
		s += fmt.Sprintf(" de %d", t.Year())
	}
	return s
}

func niceDay(d string) string {
	t, err := time.ParseInLocation("2006-01-02", d, time.Local)
	if err != nil {
		return d
	}
	switch d {
	case today():
		return "hoje"
	case daysAgo(1):
		return "ontem"
	}
	return shortDate(t)
}

func (a *App) hitAt(x, y, w, h int, fn func()) { a.hits = append(a.hits, hit{x, y, w, h, fn}) }

func (a *App) draw() {
	s, th := a.s, a.th
	a.hits = a.hits[:0]
	s.Begin(Style{th.Ink, th.Bg, 0})
	if s.W < 64 || s.H < 20 {
		s.Center(0, s.H/2, s.W, "aumenta essa janela, amor", Style{th.Accent, Keep, Bold})
		s.Center(0, s.H/2+1, s.W, fmt.Sprintf("tá %d×%d, preciso de 64×20", s.W, s.H), Style{th.Soft, Keep, 0})
		s.Flush()
		return
	}
	switch {
	case a.vault == nil:
		a.drawWelcome()
	case a.timing != "" && a.book(a.timing) != nil:
		a.drawTimer(a.book(a.timing))
	case a.cam != nil:
		a.drawCamera()
	case a.pick != "" && a.book(a.pick) != nil:
		a.drawPick(a.book(a.pick))
	case a.finding:
		a.drawSearch()
	default:
		a.drawTabs()
		if b := a.book(a.detail); b != nil {
			a.drawDetail(b)
		} else {
			switch a.view {
			case vHoje:
				a.drawHoje()
			case vEstante:
				a.drawEstante()
			case vNumeros:
				a.drawNumeros()
			}
		}
	}
	if a.modal != nil {
		a.drawModal()
	}
	a.drawToast()
	s.Flush()
}

const toastFor = 5 * time.Second

func (a *App) drawToast() {
	if a.toast == "" || time.Since(a.toastAt) >= toastFor {
		return
	}
	s, th := a.s, a.th
	lines := wrap(a.toast, min(46, s.W-14))
	w := 0
	for _, l := range lines {
		w = max(w, width(l))
	}
	w += 6
	x, h := s.W-w-2, len(lines)+2
	bar := th.Sat
	if a.bad {
		bar = th.Accent
	}
	s.Cover(x, 1, w, h)
	a.panel(x, 1, w, h, bar, th.Elem())
	for i, l := range lines {
		s.Text(x+3, 2+i, w-4, l, Style{th.Ink, Keep, 0})
	}
}

// footer: tecla clara, descrição apagada, paleta sempre no canto.
func (a *App) footer(pairs ...string) {
	s, th := a.s, a.th
	y := s.H - 1
	end := s.W - 3
	if a.vault != nil && a.timing == "" && a.cam == nil {
		s.Right(end, y, 20, "comandos", Style{th.Faint, Keep, 0})
		s.Right(end-9, y, 20, "ctrl+p", Style{th.Ink, Keep, 0})
		a.hitAt(end-15, y, 15, 1, a.palette)
		end -= 18
	}
	x := 3
	for i := 0; i+1 < len(pairs); i += 2 {
		k, d := pairs[i], pairs[i+1]
		need := width(k) + 1 + width(d)
		if x+need > end {
			break
		}
		x0 := x
		x += s.Text(x, y, 20, k, Style{th.Ink, Keep, 0}) + 1
		x += s.Text(x, y, 40, d, Style{th.Faint, Keep, 0}) + 3
		if len([]rune(k)) == 1 || k == "enter" || k == "esc" {
			a.hitAt(x0, y, need, 1, func() { a.key(Key{Name: k}) })
		}
	}
}

func (a *App) drawTabs() {
	s, th := a.s, a.th
	x := 3
	x += s.Text(x, 1, 20, "lombada", Style{th.Accent, Keep, Bold}) + 4
	for i, t := range []string{"hoje", "estante", "números"} {
		st := Style{th.Soft, Keep, 0}
		if i == a.view {
			st = Style{th.Ink, Keep, Bold}
		}
		x0 := x
		x += s.Text(x, 1, 2, fmt.Sprint(i+1), Style{th.Faint, Keep, 0}) + 1
		x1 := x
		x += s.Text(x, 1, 12, t, st)
		if i == a.view {
			s.Text(x1, 2, 12, strings.Repeat("▔", x-x1), Style{th.Accent, Keep, 0})
		}
		v := i
		a.hitAt(x0, 1, x-x0, 1, func() { a.view, a.detail = v, "" })
		x += 3
	}
	if a.demo {
		s.Right(s.W-3, 1, 30, "modo demo "+version, Style{th.Faint, Keep, 0})
	} else if s.W > 90 {
		s.Right(s.W-3, 1, 40, filepath.Base(a.cfg.Vault)+"/"+a.cfg.Pasta, Style{th.Faint, Keep, 0})
	}
}

// ---- hoje ----

func (a *App) drawCalendar(x, y int) {
	s, th := a.s, a.th
	const w, h = 24, 14
	t := now()
	c := th.Ink
	switch t.Weekday() { // folhinha: domingo vermelho, sábado azul
	case time.Sunday:
		c = th.Accent
	case time.Saturday:
		c = th.Sat
	}
	s.Fill(x, y, w, h, Style{th.Ink, th.Sheet, 0})
	s.Fill(x, y, w, 1, Style{th.OnAccent, th.Accent, 0})
	s.Center(x, y, w, fmt.Sprintf("%s %d", months[t.Month()-1], t.Year()), Style{th.OnAccent, th.Accent, Bold})
	d := fmt.Sprint(t.Day())
	a.big(x+(w-bigWidth(d))/2, y+2, d, c)
	s.Center(x, y+8, w, weekdays[t.Weekday()], Style{c, Keep, 0})
	got := a.st.Pages[today()]
	goal := max(1, a.cfg.MetaDia)
	a.bar(x+2, y+10, w-4, min(1, float64(got)/float64(goal)), th.Accent)
	s.Center(x, y+11, w, fmt.Sprintf("%d de %d páginas", got, goal), Style{th.Soft, Keep, 0})
	msg, st := "", Style{th.Soft, Keep, 0}
	switch n := a.st.Streak; {
	case n > 1:
		msg, st = fmt.Sprintf("%d dias seguidos", n), Style{th.Accent, Keep, Bold}
	case n == 1:
		msg = "1 dia. amanhã tem mais"
	default:
		msg = "a sequência começa já"
	}
	s.Center(x, y+12, w, msg, st)
}

// drawHome: estante vazia. Logo, campo e umas ideias, sem mais nada pra distrair.
func (a *App) drawHome() {
	s, th := a.s, a.th
	y := max(4, s.H/2-9)
	a.logo((s.W-logoW)/2, y)
	w := min(66, s.W-8)
	x := (s.W - w) / 2
	y += 6
	a.panel(x, y, w, 5, th.Accent, th.Sheet)
	s.put(x+3, y+1, " ", Style{th.Ink, th.Accent, 0})
	s.Text(x+4, y+1, w-6, "qual vai ser o primeiro livro?", Style{th.Faint, Keep, 0})
	n := s.Text(x+3, y+3, 20, "enter", Style{th.Ink, Keep, 0})
	s.Text(x+4+n, y+3, w-10, "procurar por título, autor ou ISBN", Style{th.Faint, Keep, 0})
	a.hitAt(x, y, w, 5, func() { a.startSearch("") })
	y += 7
	s.Text(x, y, w, "curtinhos pra pegar o ritmo", Style{th.Soft, Keep, 0})
	for i, st := range starters[:4] {
		if y+1+i >= s.H-2 {
			break
		}
		n := s.Text(x, y+1+i, w, st.title, Style{th.Ink, Keep, 0})
		s.Text(x+n+2, y+1+i, w-n-2, st.author, Style{th.Faint, Keep, 0})
		a.hitAt(x, y+1+i, w, 1, func() { a.startSearch(st.title + " " + st.author) })
	}
	a.footer("a", "adicionar livro", "T", "tema", ",", "ajustes", "q", "sair")
}

func (a *App) drawHoje() {
	s, th := a.s, a.th
	y := 4
	if len(a.books) == 0 {
		a.drawHome()
		return
	}
	a.drawCalendar(3, y)
	x := 29
	s.Fill(x, y, s.W-x-3, 14, Style{th.Ink, th.Sheet, 0})
	b := a.current()
	if b == nil {
		x += 3
		w := s.W - x - 6
		s.Text(x, y+2, w, "Nada aberto agora, bonita.", Style{th.Ink, Keep, Bold})
		if q := a.withStatus(Quero); len(q) > 0 {
			s.Text(x, y+4, w, "Tá na sua fila:", Style{th.Soft, Keep, 0})
			for i, b := range q[:min(4, len(q))] {
				n := s.Text(x, y+5+i, w, b.Title, Style{th.Ink, Keep, 0})
				s.Text(x+n+2, y+5+i, w-n-2, b.Author, Style{th.Faint, Keep, 0})
				a.hitAt(x, y+5+i, w, 1, func() { a.open(b) })
			}
			s.Text(x, y+10, w, "z sorteia um pra você, ou escolhe na estante (2) e aperta s", Style{th.Soft, Keep, 0})
		}
	} else {
		a.fitCover(b, a.cover(b), x, y, 19, 14, false)
		a.hitAt(x, y, 19, 14, func() { a.open(b) })
		tx := x + 22
		w := min(s.W-tx-5, 64)
		ty := y + 1
		tl := wrap(b.Title, w)
		if len(tl) > 2 {
			tl = []string{tl[0], trunc(strings.Join(tl[1:], " "), w)}
		}
		for _, l := range tl {
			s.Text(tx, ty, w, l, Style{th.Ink, Keep, Bold})
			ty++
		}
		s.Text(tx, ty, w, b.Author, Style{th.Soft, Keep, 0})
		ty += 2
		if b.Pages > 0 {
			bw := min(w-6, 44)
			a.bar(tx, ty, bw, b.Pct(), th.Accent)
			s.Text(tx+bw+1, ty, 5, fmt.Sprintf("%d%%", int(b.Pct()*100)), Style{th.Ink, Keep, Bold})
			ty++
			s.Text(tx, ty, w, pick(w >= 36, fmt.Sprintf("página %d de %d, faltam %d", b.Page, b.Pages, b.Pages-b.Page), fmt.Sprintf("página %d de %d", b.Page, b.Pages)), Style{th.Soft, Keep, 0})
			ty++
			if t, real, ok := eta(b, a.cfg.MetaDia); ok {
				m := "nesse ritmo você acaba "
				if !real {
					m = fmt.Sprintf("com %d por dia você acaba ", a.cfg.MetaDia)
				}
				d := niceDay(dayStr(t))
				if d != "hoje" {
					d = "em " + d
				}
				s.Text(tx, ty, w, pick(width(m+d) <= w, m+d, "acaba "+d), Style{th.Soft, Keep, 0})
			}
			ty++
		} else {
			s.Text(tx, ty, w, fmt.Sprintf("página %d. aperta g e me diz o total", b.Page), Style{th.Soft, Keep, 0})
			ty++
		}
		if r := a.reading(); len(r) > 1 {
			var o []string
			for _, x := range r {
				if x != b {
					o = append(o, x.Title)
				}
			}
			s.Text(tx, ty, w, "← → também aberto: "+strings.Join(o, ", "), Style{th.Faint, Keep, 0})
		}
		ty += 2
		if q, from := a.quote(); q != "" && y+13-ty >= 2 {
			room := y + 13 - ty
			ls := wrap(q, w-2)
			if len(ls) > room-1 {
				ls = ls[:room-1]
				ls[len(ls)-1] = trunc(ls[len(ls)-1]+" …", w-2)
			}
			for _, l := range ls {
				s.put(tx, ty, "┃", Style{th.Accent, Keep, 0})
				s.Text(tx+2, ty, w-2, l, Style{th.Ink, Keep, Italic})
				ty++
			}
			s.Text(tx+2, ty, w-2, from, Style{th.Faint, Keep, 0})
		}
	}
	yy := y + 15
	if s.H-1-yy >= 20 {
		a.drawHeat(3, yy, s.W-6)
		yy += 10
	}
	a.drawYearShelf(yy)
	if b != nil {
		a.footer("p", "marcar página", "t", "sessão", "c", "citação", "a", "adicionar", "q", "sair")
	} else {
		a.footer("a", "adicionar livro", "2", "estante", "q", "sair")
	}
}

func pick(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

func (a *App) quote() (string, string) {
	type qt struct{ q, t string }
	var all []qt
	for _, b := range a.books {
		for _, q := range b.Quotes {
			all = append(all, qt{q, b.Title})
		}
	}
	if len(all) == 0 {
		return "", ""
	}
	q := all[(now().YearDay()+a.seed)%len(all)]
	return q.q, q.t
}

func (a *App) heatColor(p int) Color {
	th := a.th
	if p <= 0 {
		return th.Line
	}
	r := float64(p) / float64(max(1, a.cfg.MetaDia))
	t := 0.35
	switch {
	case r >= 2:
		t = 1
	case r >= 1:
		t = 0.75
	case r >= 0.5:
		t = 0.55
	}
	return mix(th.Bg, th.Accent, t)
}

func (a *App) drawHeat(x, y, w int) {
	s, th := a.s, a.th
	weeks := min((w-5)/2, 53)
	t := now()
	start := t.AddDate(0, 0, -int(t.Weekday())-7*(weeks-1))
	total, days := 0, 0
	last, lastX := -1, -10
	for i := 0; i < weeks; i++ {
		d := start.AddDate(0, 0, i*7)
		cx := x + 5 + i*2
		if m := int(d.Month()); m != last {
			if cx-lastX >= 4 && cx+3 <= x+w && (i > 0 || d.Day() < 20) {
				s.Text(cx, y, 3, months[m-1][:3], Style{th.Faint, Keep, 0})
				lastX = cx
			}
			last = m
		}
		for j := 0; j < 7; j++ {
			dd := d.AddDate(0, 0, j)
			if dayStr(dd) > today() {
				break
			}
			p := a.st.Pages[dayStr(dd)]
			if p > 0 {
				total += p
				days++
			}
			s.put(cx, y+1+j, "■", Style{a.heatColor(p), Keep, 0})
		}
	}
	for j, l := range []string{"", "seg", "", "qua", "", "sex", ""} {
		s.Text(x, y+1+j, 3, l, Style{th.Faint, Keep, 0})
	}
	if tx := x + 5 + weeks*2 + 3; x+w-tx > 16 {
		s.Text(tx, y+3, 24, plural(total, "página", "páginas"), Style{th.Ink, Keep, Bold})
		s.Text(tx, y+4, 24, "em "+plural(days, "dia de leitura", "dias de leitura"), Style{th.Soft, Keep, 0})
	}
}

// drawYearShelf: os lidos dos últimos 12 meses, o que tá aberto enchendo aos poucos, e o buraco da meta.
func (a *App) drawYearShelf(y int) {
	s, th := a.s, a.th
	mini := s.H-3-y < 5
	if mini && s.H < 23 {
		return
	}
	n, g := len(a.st.Shelf), a.cfg.MetaAno
	count := fmt.Sprintf("%d de %d livros", n, g)
	if !mini {
		s.Text(3, y, 50, "seus últimos 12 meses", Style{th.Ink, Keep, Bold})
		s.Right(s.W-3, y, 40, count, Style{th.Soft, Keep, 0})
	}
	yb := s.H - 4
	if yb-y > 14 {
		yb = y + 14
	}
	hm := yb - y - 1
	x, end := 4, s.W-4
	if mini { // janela baixa: só um friso de lombadas, sem título
		hm = 2
		end -= s.Right(s.W-3, yb, 40, count, Style{th.Soft, Keep, 0}) + 2
	}
	rd := a.reading()
	list := append(append([]*Book{}, a.st.Shelf...), rd...)
	size := func(b *Book) int { return a.spineCells(b, hm) + spacing(b) }
	tot := 0
	for _, b := range list {
		tot += size(b)
	}
	for len(list) > 1 && tot > end-x { // não coube: some o mais antigo
		tot -= size(list[0])
		list = list[1:]
	}
	slots := max(0, g-n-len(rd))
	fat := 0
	if tot+len(list)+slots*5 <= end-x { // sobrou parede
		fat = 1
	}
	for _, b := range list {
		b := b
		w := a.spineCells(b, hm)
		if _, photo := a.pics[b.Path]; !photo {
			w += fat
		}
		if x+w > end {
			break
		}
		a.drawSpine(b, x, yb, w, hm, false)
		a.hitAt(x, yb-hm, w, hm+1, func() { a.open(b) })
		x += w + spacing(b)
	}
	for i := 0; i < slots && x+4+fat <= end; i++ {
		x++
		w := 3 + fat
		if mini {
			s.Text(x, yb, w, strings.Repeat("┄", w), Style{th.Line, Keep, 0})
			x += w
			continue
		}
		for j := 0; j < hm-2; j++ {
			s.put(x, yb-j, "┊", Style{th.Line, Keep, 0})
			s.put(x+w-1, yb-j, "┊", Style{th.Line, Keep, 0})
		}
		s.Text(x, yb-hm+2, w, "┌"+strings.Repeat("┄", w-2)+"┐", Style{th.Line, Keep, 0})
		x += w
	}
	a.board(3, yb+1, s.W-6)
}

// ---- estante ----

func (a *App) drawEstante() {
	s, th := a.s, a.th
	x := 3
	cnt := map[string]int{"": len(a.books)}
	for _, b := range a.books {
		cnt[b.Status]++
	}
	cnt[""] -= cnt[Nunca]
	tabs := filters
	if a.filter == Nunca {
		tabs = append(slices.Clone(filters), Nunca)
	}
	for _, f := range tabs {
		if f != "" && cnt[f] == 0 && f != a.filter {
			continue
		}
		l := statusLabel[f]
		if f == "" {
			l = "tudo"
		}
		t := fmt.Sprintf(" %s %d ", l, cnt[f])
		st := Style{th.Soft, Keep, 0}
		if f == a.filter {
			st = Style{th.Bg, th.Ink, Bold}
		}
		if x+width(t) > s.W-3 {
			break
		}
		ff := f
		a.hitAt(x, 4, width(t), 1, func() { a.setFilter(ff) })
		x += s.Text(x, 4, 40, t, st) + 1
	}
	if a.typing || a.query.String() != "" {
		w := min(34, s.W-x-6)
		if w > 8 {
			s.Fill(s.W-3-w, 4, w, 1, Style{th.Ink, th.Sheet, 0})
			s.Text(s.W-2-w, 4, 1, "/", Style{th.Accent, Keep, Bold})
			if a.typing {
				a.drawInput(s.W-w, 4, w-4, &a.query, "título, autor, gênero")
			} else {
				s.Text(s.W-w, 4, w-4, a.query.String(), Style{th.Ink, Keep, 0})
			}
		}
	} else if s.W-x > 30 {
		s.Right(s.W-3, 4, 30, "ordem: "+sorts[a.sortBy], Style{th.Faint, Keep, 0})
	}
	l := a.shelf()
	a.sel = max(0, min(len(l)-1, a.sel))
	if len(l) == 0 {
		m := "Nada aqui, gata. Aperta a e enche essa estante."
		if a.filter == Nunca {
			m = "Nenhum escondido. Aperta x num livro que você não vai ler."
		} else if len(a.books) > 0 && a.filter == "" && a.query.String() == "" {
			m = "Tá tudo escondido. X mostra."
		} else if len(a.books) > 0 {
			m = "Nada com esse filtro. esc limpa tudo."
		}
		s.Center(0, s.H/2, s.W, m, Style{th.Soft, Keep, 0})
	} else if a.spines {
		a.drawSpines(l)
	} else {
		a.drawGrid(l)
	}
	if a.typing {
		a.footer("enter", "ver resultados", "esc", "limpar")
	} else {
		v := "ver lombadas"
		if a.spines {
			v = "ver capas"
		}
		if a.filter == Nunca {
			a.footer("enter", "abrir", "x", "trazer de volta", "X", "voltar pra estante", "/", "buscar", "v", v)
			return
		}
		a.footer("enter", "abrir", "p", "página", "s", "status", "l", "lombada", "x", "esconder", "/", "buscar", "v", v, "z", "sortear", "f", "filtrar", "e", "ordem", "a", "adicionar")
	}
}

func (a *App) drawGrid(l []*Book) {
	s, th := a.s, a.th
	avail := s.H - 7
	cw, ch := 12, 9
	for _, z := range [][2]int{{24, 18}, {20, 15}, {16, 12}} {
		if avail/(z[1]+3) >= 2 {
			cw, ch = z[0], z[1]
			break
		}
	}
	gap := 4
	cols := max(1, (s.W-6+gap)/(cw+gap))
	if cols > 1 && len(l) >= cols { // espalha até a margem direita
		gap = min(9, (s.W-8-cols*cw)/(cols-1))
	}
	rows := max(1, (avail+1)/(ch+3))
	a.perRow, a.perPage = cols, cols*rows
	row := a.sel / cols
	a.top = max(0, min(a.top, row))
	if row >= a.top+rows {
		a.top = row - rows + 1
	}
	x0 := 4
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			i := (a.top+r)*cols + c
			if i >= len(l) {
				break
			}
			b := l[i]
			x, y := x0+c*(cw+gap), 6+r*(ch+3)
			px, py, pw, ph := a.fitCover(b, a.cover(b), x, y, cw, ch, true)
			ts, sub := Style{th.Ink, Keep, 0}, Style{th.Soft, Keep, 0}
			if i == a.sel {
				ts = Style{th.OnAccent, th.Accent, Bold}
				for j := 0; j < ph; j++ {
					s.put(px-1, py+j, "▐", Style{th.Accent, Keep, 0})
					s.put(px+pw, py+j, "▌", Style{th.Accent, Keep, 0})
				}
				s.Fill(x-1, y+ch, cw+2, 1, ts)
			}
			s.Text(x, y+ch, cw, b.Title, ts)
			switch {
			case b.Status == Lendo && b.Pages > 0:
				a.bar(x, y+ch+1, cw-5, b.Pct(), th.Accent)
				s.Right(x+cw, y+ch+1, 4, fmt.Sprintf("%d%%", int(b.Pct()*100)), sub)
			case b.Status == Lido && b.Rating > 0:
				s.Text(x, y+ch+1, cw, stars(b.Rating), Style{th.Accent, Keep, 0})
			case b.Status == Lido || b.Status == Quero:
				s.Text(x, y+ch+1, cw, b.Author, sub)
			default:
				s.Text(x, y+ch+1, cw, statusLabel[b.Status], sub)
			}
			i2 := i
			a.hitAt(x, y, cw, ch+2, func() {
				if a.sel == i2 {
					a.open(b)
				}
				a.sel = i2
			})
		}
	}
	if tot := (len(l) + cols - 1) / cols; tot > rows {
		h := avail
		n := max(1, h*rows/tot)
		p := (h - n) * a.top / (tot - rows)
		for j := 0; j < h; j++ {
			c := th.Line
			if j >= p && j < p+n {
				c = th.Faint
			}
			s.put(s.W-2, 6+j, "▕", Style{c, Keep, 0})
		}
	}
}

// ---- detalhe ----

func (a *App) drawDetail(b *Book) {
	s, th := a.s, a.th
	cw, ch := 20, 15
	for _, z := range [][2]int{{32, 24}, {28, 21}, {24, 18}} {
		if s.H-7 >= z[1] && s.W >= z[0]*3+10 {
			cw, ch = z[0], z[1]
			break
		}
	}
	y := 4
	s.Fill(3, y, s.W-6, s.H-6, Style{th.Ink, th.Sheet, 0})
	a.fitCover(b, a.cover(b), 3, y, cw, min(ch, s.H-6), false)
	y++
	x := 3 + cw + 3
	w := min(s.W-x-6, 84)
	for i, l := range wrap(b.Title, w) {
		if i > 1 {
			break
		}
		s.Text(x, y, w, l, Style{th.Ink, Keep, Bold})
		y++
	}
	yr := ""
	if b.Year > 0 {
		yr = fmt.Sprint(b.Year)
	}
	s.Text(x, y, w, meta(b.Author, yr, strings.Join(b.Genres, ", ")), Style{th.Soft, Keep, 0})
	y += 2
	st := " " + statusLabel[b.Status] + " "
	n := s.Text(x, y, 14, st, Style{th.OnAccent, th.Accent, Bold})
	a.hitAt(x, y, n, 1, func() { a.askStatus(b) })
	if b.Rating > 0 {
		s.Text(x+n+2, y, 10, stars(b.Rating), Style{th.Accent, Keep, 0})
	} else if b.Status == Lido {
		s.Text(x+n+2, y, 24, "aperta n pra dar nota", Style{th.Faint, Keep, 0})
	}
	y += 2
	if b.Pages > 0 {
		bw := min(w-6, 50)
		a.bar(x, y, bw, b.Pct(), th.Accent)
		s.Text(x+bw+1, y, 5, fmt.Sprintf("%d%%", int(b.Pct()*100)), Style{th.Ink, Keep, Bold})
		y++
	}
	var info []string
	switch {
	case b.Status == Lido && b.Pages > 0:
		info = append(info, plural(b.Pages, "página", "páginas"))
	case b.Pages > 0:
		info = append(info, fmt.Sprintf("página %d de %d", b.Page, b.Pages))
	case b.Page > 0:
		info = append(info, fmt.Sprintf("página %d", b.Page))
	}
	mins := 0
	for _, e := range b.Log {
		mins += e.Min
	}
	if mins > 0 {
		info = append(info, durText(mins)+" de sessão")
	}
	if b.Start != "" {
		info = append(info, "começou "+pre(niceDay(b.Start)))
	}
	if b.End != "" && b.Status == Lido {
		info = append(info, "terminou "+pre(niceDay(b.End)))
	}
	for _, l := range wrap(strings.Join(info, ", "), w) {
		s.Text(x, y, w, l, Style{th.Soft, Keep, 0})
		y++
	}
	y++

	type ln struct {
		t  string
		st Style
		q  bool
	}
	var out []ln
	head := func(t string) {
		if len(out) > 0 {
			out = append(out, ln{})
		}
		out = append(out, ln{t: t, st: Style{th.Accent, Keep, Bold}})
	}
	if b.Broken {
		head("ó, o frontmatter dessa nota tá quebrado")
		out = append(out, ln{t: "arruma no Obsidian (o) que eu volto a conseguir editar", st: Style{th.Soft, Keep, 0}})
	}
	if len(b.Quotes) > 0 {
		head("citações")
		for _, q := range b.Quotes {
			for _, l := range wrap(q, w-2) {
				out = append(out, ln{l, Style{th.Ink, Keep, Italic}, true})
			}
			out = append(out, ln{})
		}
		out = out[:len(out)-1]
	}
	if body := cleanBody(b.Body); body != "" {
		head("notas")
		for _, l := range wrap(body, w) {
			out = append(out, ln{t: l, st: Style{th.Ink, Keep, 0}})
		}
	}
	if len(b.Past) > 0 {
		head("leituras anteriores")
		for i := len(b.Past) - 1; i >= 0; i-- {
			r := b.Past[i]
			t := "sem data"
			if r.End != "" {
				t = "terminou " + pre(niceDay(r.End))
			}
			if r.Rating > 0 {
				t += "  " + stars(r.Rating)
			}
			out = append(out, ln{t: t, st: Style{th.Soft, Keep, 0}})
		}
	}
	if len(b.Log) > 0 {
		head("diário")
		for i := len(b.Log) - 1; i >= 0; i-- {
			e := b.Log[i]
			t := fmt.Sprintf("%-16s %4d → %-4d", niceDay(e.Day), e.From, e.To)
			if e.Min > 0 {
				t += "   " + durText(e.Min)
			}
			out = append(out, ln{t: t, st: Style{th.Soft, Keep, 0}})
		}
	}
	if len(out) == 0 {
		out = append(out, ln{t: "sem anotação ainda. c guarda uma citação, o abre no Obsidian", st: Style{th.Faint, Keep, 0}})
	}
	room := s.H - 4 - y
	a.scroll = max(0, min(a.scroll, len(out)-room))
	for i := 0; i < room && i+a.scroll < len(out); i++ {
		l := out[i+a.scroll]
		if l.q {
			s.put(x, y+i, "┃", Style{th.Accent, Keep, 0})
			s.Text(x+2, y+i, w-2, l.t, l.st)
		} else if l.t != "" {
			s.Text(x, y+i, w, l.t, l.st)
		}
	}
	if len(out) > room+a.scroll {
		s.Text(x, s.H-4, w, "↓ tem mais", Style{th.Faint, Keep, 0})
	}
	a.footer("p", "marcar página", "t", "sessão", "s", "status", "n", "nota", "c", "citação", "b", "trocar capa", "l", "lombada", "o", "Obsidian", "g", "total de páginas", "esc", "voltar")
}

func pre(d string) string {
	if d == "hoje" || d == "ontem" {
		return d
	}
	return "em " + d
}

// tira o que só faz sentido dentro do Obsidian (títulos vazios, #)
func cleanBody(t string) string {
	var out []string
	ls := strings.Split(t, "\n")
	for i, l := range ls {
		if strings.HasPrefix(l, "#") {
			empty := true
			for _, m := range ls[i+1:] {
				if strings.HasPrefix(m, "#") {
					break
				}
				if strings.TrimSpace(m) != "" {
					empty = false
				}
			}
			h := strings.TrimLeft(l, "# ")
			if empty || normKey(h) == "notas" {
				continue
			}
			l = h
		}
		out = append(out, l)
	}
	return unlinkKeep(strings.TrimSpace(strings.Join(out, "\n")))
}

func unlinkKeep(s string) string {
	return reLink.ReplaceAllStringFunc(s, unlink)
}

func durText(m int) string {
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%dh%02d", m/60, m%60)
}

// ---- números ----

func (a *App) drawNumeros() {
	s, th := a.s, a.th
	tot, mins, days := 0, 0, 0
	for _, p := range a.st.Pages {
		tot += p
		if p > 0 {
			days++
		}
	}
	for _, m := range a.st.Mins {
		mins += m
	}
	if tot == 0 && len(a.st.Shelf) == 0 {
		s.Center(0, s.H/2-1, s.W, "Ainda não tem número nenhum.", Style{th.Ink, Keep, Bold})
		s.Center(0, s.H/2, s.W, "Lê umas páginas, marca com p, e isso aqui vira gráfico.", Style{th.Soft, Keep, 0})
		a.footer("1", "hoje", "a", "adicionar", "?", "teclas")
		return
	}
	avg := 0
	if days > 0 {
		avg = int(math.Round(float64(tot) / float64(days)))
	}
	best := ""
	if a.st.Best != "" {
		best = fmt.Sprintf("recorde, %s", niceDay(a.st.Best))
	}
	x := 3
	cw := (s.W - 4) / 4 // cartão + 2 de respiro
	narrow := cw < 27
	for _, c := range [][2]string{
		{fmt.Sprint(tot), "páginas no total"},
		{fmt.Sprint(avg), "por dia que você leu"},
		{fmt.Sprint(a.st.Pages[a.st.Best]), best},
		{durText(mins), "em sessões"},
	} {
		pw := cw - 2
		if x+cw+cw > s.W { // o último encosta na margem
			pw = s.W - 3 - x
		}
		if narrow {
			c[1], _, _ = strings.Cut(c[1], ",")
			c[1] = strings.TrimSuffix(strings.TrimSuffix(c[1], " no total"), " que você leu")
		}
		a.panel(x, 4, pw, 4, th.Accent, th.Sheet)
		s.Text(x+3, 5, cw-5, c[0], Style{th.Ink, Keep, Bold})
		s.Text(x+3, 6, cw-5, c[1], Style{th.Faint, Keep, 0})
		x += cw
	}
	y := 9
	hh := 8
	if s.H-y >= 28 {
		a.drawHeat(3, y, s.W-6)
		y += 10
		hh = min(12, s.H-y-6)
	} else {
		hh = min(12, s.H-y-6)
	}
	// páginas por mês
	lw := 12*5 - 1
	two := s.W >= lw+40
	s.Text(3, y, 40, "páginas por mês", Style{th.Ink, Keep, Bold})
	t := now()
	first := time.Date(t.Year(), t.Month()-11, 1, 12, 0, 0, 0, time.Local)
	var v [12]int
	mx := 1
	for d, p := range a.st.Pages {
		for i := range v {
			if strings.HasPrefix(d, first.AddDate(0, i, 0).Format("2006-01")) {
				v[i] += p
			}
		}
	}
	for _, n := range v {
		mx = max(mx, n)
	}
	base := y + 2 + hh
	for i, n := range v {
		bx := 3 + i*5
		h8 := n * hh * 8 / mx
		if n > 0 {
			h8 = max(1, h8)
		}
		c := mix(th.Bg, th.Accent, 0.55)
		if i == 11 {
			c = th.Accent
		}
		for j := 0; j < hh; j++ {
			f := max(0, min(8, h8-j*8))
			if f > 0 {
				s.Text(bx, base-1-j, 4, strings.Repeat(string([]rune(" ▁▂▃▄▅▆▇█")[f]), 4), Style{c, Keep, 0})
			}
		}
		if n > 0 {
			s.Center(bx, base-1-(h8+7)/8, 4, fmt.Sprint(n), Style{th.Soft, Keep, 0})
		}
		s.Text(bx, base, 4, strings.Repeat("▔", 4), Style{th.Line, Keep, 0})
		s.Center(bx, base+1, 4, months[first.AddDate(0, i, 0).Month()-1][:3], Style{th.Faint, Keep, 0})
	}
	if two {
		gx := 3 + lw + 6
		gw := min(s.W-gx-3, 50)
		s.Text(gx, y, gw, "o que você lê", Style{th.Ink, Keep, Bold})
		cnt := map[string]int{}
		for _, b := range a.books {
			if b.Status == Lido || b.Status == Lendo {
				for _, g := range b.Genres {
					cnt[g]++
				}
			}
		}
		var gs []string
		for g := range cnt {
			gs = append(gs, g)
		}
		sort.Slice(gs, func(i, j int) bool {
			if cnt[gs[i]] != cnt[gs[j]] {
				return cnt[gs[i]] > cnt[gs[j]]
			}
			return gs[i] < gs[j]
		})
		if len(gs) == 0 {
			s.Text(gx, y+2, gw, "põe genero: nas notas e eu te conto", Style{th.Soft, Keep, 0})
		}
		lw := 18
		for i, g := range gs[:min(len(gs), hh)] {
			s.Text(gx, y+2+i, lw, g, Style{th.Soft, Keep, 0})
			a.bar(gx+lw+1, y+2+i, gw-lw-5, float64(cnt[g])/float64(cnt[gs[0]]), th.Accent)
			s.Right(gx+gw, y+2+i, 3, fmt.Sprint(cnt[g]), Style{th.Ink, Keep, Bold})
		}
	}
	a.footer("1", "hoje", "2", "estante", "T", "tema", "q", "sair")
}

// ---- busca ----

var starters = []struct{ title, author, why string }{
	{"A Metamorfose", "Franz Kafka", "curtinho. acorda inseto, igual segunda-feira"},
	{"O Alienista", "Machado de Assis", "médico surta e interna a cidade inteira"},
	{"A Hora da Estrela", "Clarice Lispector", "fininho e te destrói"},
	{"A Revolução dos Bichos", "George Orwell", "uma tarde e você nunca mais confia em porco"},
	{"E Não Sobrou Nenhum", "Agatha Christie", "impossível parar, ideal pra pegar o vício"},
	{"O Guia do Mochileiro das Galáxias", "Douglas Adams", "nerd, idiota e genial"},
	{"O Estrangeiro", "Albert Camus", "o calor faz a gente fazer merda"},
	{"A Canção de Aquiles", "Madeline Miller", "gregos gays. separa o lencinho"},
}

func (a *App) drawSearch() {
	s, th := a.s, a.th
	a.panel(3, 1, s.W-6, 5, th.Accent, th.Sheet)
	a.drawInput(6, 2, s.W-14, &a.fin, "título, autor, ISBN ou link de livraria")
	if a.finBusy {
		a.loader(6, 4)
		s.Text(16, 4, 40, "fuçando nas prateleiras", Style{th.Faint, Keep, 0})
	} else {
		n := s.Text(6, 4, 30, "adicionar livro", Style{th.Accent, Keep, 0})
		if c := len(a.finRes); c > 0 {
			s.Text(6+n+2, 4, 30, plural(c, "resultado", "resultados"), Style{th.Faint, Keep, 0})
		}
	}
	right := s.W >= 96
	lw := s.W - 6
	if right {
		lw = s.W - 6 - 32
	}
	y := 7
	if strings.TrimSpace(a.fin.String()) == "" {
		s.Text(6, 7, lw, "não sabe por onde começar? vai nesses:", Style{th.Soft, Keep, 0})
		y = 9
		for i, st := range starters {
			if y+i*2 >= s.H-2 {
				break
			}
			ts := Style{th.Ink, Keep, Bold}
			if i == a.finSel {
				a.panel(3, y+i*2, lw, 1, th.Accent, th.Elem())
			}
			n := s.Text(6, y+i*2, lw-4, st.title, ts)
			n += s.Text(6+n+2, y+i*2, lw-n-6, st.author, Style{th.Soft, Keep, 0}) + 2
			if lw-n-6 > 20 {
				s.Text(6+n+2, y+i*2, lw-n-6, st.why, Style{th.Faint, Keep, 0})
			}
			i := i
			a.hitAt(3, y+i*2, lw, 1, func() { a.finSel = i; a.searchKey(Key{Name: "enter"}) })
		}
		a.footer("↑↓", "escolher", "enter", "procurar esse", "esc", "voltar")
		return
	}
	switch {
	case a.finBusy:
	case a.finErr != "":
		s.Text(6, 7, lw-4, a.finErr+" ctrl+n adiciona na mão", Style{th.Accent, Keep, 0})
	case a.finGot == strings.TrimSpace(a.fin.String()) && len(a.finRes) == 0 && len([]rune(a.finq)) >= 3:
		for i, l := range wrap(notFound(a.finq), min(lw, 76)) {
			s.Text(6, 7+i, lw-4, l, Style{th.Soft, Keep, 0})
		}
	}
	if a.finErr != "" {
		y = 9
	}
	rows := (s.H - 2 - y) / 3
	off := max(0, a.finSel-rows+1)
	for r := 0; r < rows && r+off < len(a.finRes); r++ {
		i := r + off
		b := a.finRes[i]
		ts := Style{th.Ink, Keep, Bold}
		if i == a.finSel {
			a.panel(3, y+r*3, lw, 2, th.Accent, th.Elem())
		}
		s.Text(6, y+r*3, lw-5, b.Title, ts)
		yr, pg := "", ""
		if b.Year > 0 {
			yr = fmt.Sprint(b.Year)
		}
		if b.Pages > 0 {
			pg = plural(b.Pages, "página", "páginas")
		}
		s.Text(6, y+r*3+1, lw-5, meta(b.Author, yr, pg), Style{th.Soft, Keep, 0})
		a.hitAt(3, y+r*3, lw, 2, func() {
			if a.finSel == i {
				a.searchKey(Key{Name: "enter"})
			}
			a.finSel = i
		})
	}
	if right && a.finSel < len(a.finRes) {
		b := a.finRes[a.finSel]
		a.fitCover(&b, b.Cover, s.W-3-28, 7, 28, min(21, s.H-9), false)
	}
	a.footer("↑↓", "escolher", "enter", "adicionar", "ctrl+n", "pôr na mão", "esc", "voltar")
}

func notFound(q string) string {
	if n, ok := cleanISBN(q); ok {
		return "Nenhuma base conhece esse ISBN. Tenta pelo título, ou abre o livro no site de uma livraria (Wook, Bertrand, Amazon…), copia o link e cola aqui que eu leio a página. Ou ctrl+n pra pôr na mão."
	} else if n != "" {
		return "Esse ISBN tem algum número errado, a conta do último dígito não fecha. Confere aí no verso."
	}
	return "Não achei nem relevando erro de digitação. Tenta só o título, cola o link do livro numa livraria, ou ctrl+n pra pôr na mão."
}

func (a *App) drawPick(b *Book) {
	s, th := a.s, a.th
	s.Text(3, 1, s.W-6, b.Title, Style{th.Ink, Keep, Bold})
	s.Text(3, 2, s.W-6, meta(b.Author, "escolhe a capa da sua edição"), Style{th.Faint, Keep, 0})
	if a.pickBusy {
		a.loader(s.W/2-4, s.H/2-1)
	}
	msg := ""
	switch {
	case a.pickBusy:
		msg = "olhando nas bases de livros"
	case a.pickErr:
		msg = "nenhuma base respondeu. tá com internet?"
	case len(a.pickL) == 0:
		msg = "nenhuma base tem capa desse. aperta u e cola um link"
	}
	if msg != "" {
		s.Center(0, s.H/2+1, s.W, msg, Style{th.Soft, Keep, 0})
	}
	cw, ch := 16, 12
	if s.H < 38 {
		cw, ch = 12, 9
	}
	cols := max(1, (s.W-4)/(cw+4))
	rows := max(1, (s.H-6)/(ch+3))
	a.pickPer = cols
	top := max(0, a.pickSel/cols-rows+1)
	for i := top * cols; i < len(a.pickL) && i < (top+rows)*cols; i++ {
		c := a.pickL[i]
		x, y := 4+i%cols*(cw+4), 4+(i/cols-top)*(ch+3)
		px, py, pw, ph := a.fitCover(&Book{Title: c.Title, Author: c.Author}, c.URL, x, y, cw, ch, true)
		st := Style{th.Soft, Keep, 0}
		if i == a.pickSel {
			st = Style{th.OnAccent, th.Accent, Bold}
			for j := 0; j < ph; j++ {
				s.put(px-1, py+j, "▐", Style{th.Accent, Keep, 0})
				s.put(px+pw, py+j, "▌", Style{th.Accent, Keep, 0})
			}
			s.Fill(x-1, y+ch, cw+2, 1, st)
		}
		s.Text(x, y+ch, cw, c.From, st)
		i := i
		a.hitAt(x, y, cw, ch+1, func() {
			if a.pickSel == i {
				a.pickKey(Key{Name: "enter"})
			}
			a.pickSel = i
		})
	}
	a.footer("← →", "escolher", "enter", "usar essa", "u", "colar link", "esc", "voltar")
}

// ---- sessão ----

func (a *App) drawTimer(b *Book) {
	s, th := a.s, a.th
	d := a.elapsed()
	t := fmt.Sprintf("%02d:%02d", int(d.Minutes())%60, int(d.Seconds())%60)
	if d >= time.Hour {
		t = fmt.Sprintf("%d:%s", int(d.Hours()), t)
	}
	y := s.H/2 - 6
	c := th.Ink
	if a.tPaused {
		c = th.Faint
	}
	s.Center(0, y, s.W, b.Title, Style{th.Ink, Keep, Bold})
	s.Center(0, y+1, s.W, fmt.Sprintf("a partir da página %d", b.Page), Style{th.Soft, Keep, 0})
	a.big((s.W-bigWidth(t))/2, y+4, t, c)
	m := "larga esse terminal e lê"
	if a.tPaused {
		m = "pausado"
	}
	s.Center(0, y+11, s.W, m, Style{th.Soft, Keep, 0})
	p := "pausar"
	if a.tPaused {
		p = "voltar"
	}
	a.footer("espaço", p, "enter", "terminei, marcar página", "esc", "cancelar")
}

// ---- primeira vez e modais ----

func (a *App) drawWelcome() {
	s, th := a.s, a.th
	a.logo((s.W-logoW)/2, 2)
	s.Center(0, 7, s.W, "sua estante, dentro do Obsidian", Style{th.Soft, Keep, 0})
	x := s.W/2 - 20
	yb := s.H - 4
	if s.H >= 28 {
		for i, st := range starters {
			b := &Book{Title: st.title, Author: st.author, Status: Lido, Pages: 150 + i%3*200}
			x += a.drawSpine(b, x, yb, spineW(b), 7, false)
		}
		a.board(s.W/2-22, yb+1, 44)
	}
}

// drawModal: o fundo apaga e o diálogo flutua, sem borda. Selecionado ocupa a linha toda.
func (a *App) drawModal() {
	s, th, m := a.s, a.th, a.modal
	if m.move == nil { // no seletor de tema o fundo fica aceso, pra ver o tema
		to, t := Color(0x000000), 0.55
		if !th.Dark {
			to, t = 0x4A3A26, 0.42
		}
		s.Dim(to, t)
	}
	w := min(62, s.W-6)
	if m.move != nil {
		w = min(38, s.W-6)
	}
	type row struct {
		item  int
		group string
	}
	var rows []row
	selRow := 0
	vis := m.visible()
	last := ""
	for _, i := range vis {
		if g := ""; i < len(m.groups) {
			if g = m.groups[i]; g != last {
				if len(rows) > 0 {
					rows = append(rows, row{-1, ""})
				}
				rows = append(rows, row{-1, g})
				last = g
			}
		}
		if i == m.sel {
			selRow = len(rows)
		}
		rows = append(rows, row{i, ""})
	}
	var lines []string
	if m.hint != "" {
		lines = wrap(m.hint, w-6)
	}
	h := 3 + len(lines)
	if len(lines) > 0 {
		h++
	}
	switch {
	case m.help:
		h += len(helpKeys) + 1
	case m.input:
		h += 4
	case m.find:
		h += 2 + min(max(1, len(rows)), max(6, s.H*3/5-6)) + 1
	default:
		h += len(rows) + 1
	}
	h = min(h, s.H-2)
	x, y := (s.W-w)/2, max(1, (s.H-h)/2)
	if m.find { // topo fixo: não pula enquanto você digita
		full := min(s.H-2, 6+max(6, s.H*3/5-6))
		y = max(1, (s.H-full)/2)
	}
	if m.move != nil {
		x = s.W - w - 3
	}
	s.Cover(x, y, w, h)
	a.hits = a.hits[:0]
	a.hitAt(0, 0, s.W, s.H, func() { a.modalKey(Key{Name: "esc"}) })
	a.hitAt(x, y, w, h, func() {})
	s.Fill(x, y, w, h, Style{th.Ink, th.Sheet, 0})
	s.Text(x+3, y+1, w-11, m.title, Style{th.Ink, Keep, Bold})
	s.Right(x+w-3, y+1, 3, "esc", Style{th.Faint, Keep, 0})
	a.hitAt(x+w-7, y+1, 5, 1, func() { a.modalKey(Key{Name: "esc"}) })
	yy := y + 3
	for _, l := range lines {
		s.Text(x+3, yy, w-6, l, Style{th.Soft, Keep, 0})
		yy++
	}
	if len(lines) > 0 {
		yy++
	}
	switch {
	case m.help:
		for i, k := range helpKeys {
			if yy+i >= y+h-1 {
				break
			}
			s.Text(x+3, yy+i, w-22, k[1], Style{th.Ink, Keep, 0})
			s.Right(x+w-3, yy+i, 18, k[0], Style{th.Faint, Keep, 0})
		}
		return
	case m.input:
		a.panel(x+3, yy, w-6, 1, th.Accent, th.Elem())
		a.drawInput(x+5, yy, w-9, &m.in, "")
		n := s.Text(x+3, yy+2, 8, "enter", Style{th.Ink, Keep, 0})
		s.Text(x+4+n, yy+2, 20, "confirma", Style{th.Faint, Keep, 0})
		return
	case m.find:
		a.drawInput(x+3, yy, w-6, &m.in, "busca um comando ou um livro")
		yy += 2
		if len(rows) == 0 {
			s.Text(x+3, yy, w-6, "nada com esse nome", Style{th.Faint, Keep, 0})
		}
	}
	room := y + h - 1 - yy
	off := max(0, min(selRow-room/2, len(rows)-room))
	for r := 0; r < room && r+off < len(rows); r++ {
		q := rows[r+off]
		if q.item < 0 {
			s.Text(x+3, yy+r, w-6, q.group, Style{th.Accent, Keep, Bold})
			continue
		}
		i := q.item
		st, hs := Style{th.Ink, Keep, 0}, Style{th.Faint, Keep, 0}
		if i == m.sel {
			st, hs = Style{th.OnAccent, th.Accent, Bold}, Style{mix(th.OnAccent, th.Accent, 0.25), th.Accent, 0}
			s.Fill(x+1, yy+r, w-2, 1, st)
		}
		hn := 0
		if i < len(m.hints) && m.hints[i] != "" {
			hn = s.Right(x+w-3, yy+r, w/2, m.hints[i], hs) + 2
		}
		s.Text(x+3, yy+r, w-6-hn, m.items[i].label, st)
		a.hitAt(x+1, yy+r, w-2, 1, func() { m.sel = i; a.modalKey(Key{Name: "enter"}) })
	}
}

var helpKeys = [][2]string{
	{"ctrl+p", "comandos, e pular pra qualquer livro"},
	{"1 2 3 tab", "trocar de tela"},
	{"a", "adicionar livro"},
	{"p", "marcar página (120, +15 ou 40%)"},
	{"t", "sessão de leitura cronometrada"},
	{"s", "mudar status"},
	{"n", "dar nota"},
	{"c", "guardar citação"},
	{"g", "corrigir total de páginas"},
	{"b", "escolher outra capa"},
	{"l", "foto da lombada desse livro"},
	{"x", "não vou ler: esconde (ou traz de volta)"},
	{"X", "ver os escondidos"},
	{"o", "abrir a nota no Obsidian"},
	{"z", "o que eu leio agora? sorteia 3 da fila"},
	{"C", "fotografar lombadas com o celular"},
	{"i", "importar do Goodreads ou Libib"},
	{"u", "desfazer"},
	{"/", "buscar na estante"},
	{"f F  e  v", "filtro, ordem, capas ou lombadas"},
	{"T  I", "trocar tema, trocar modo das capas"},
	{",", "ajustes"},
	{"q  esc", "sair, voltar"},
}
