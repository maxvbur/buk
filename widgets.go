package main

import (
	"fmt"
	"math"
	"strings"
	"unicode"
)

type Input struct {
	r   []rune
	cur int
}

func (i *Input) String() string { return string(i.r) }
func (i *Input) Set(s string)   { i.r = []rune(s); i.cur = len(i.r) }

// Key devolve true se o texto mudou.
func (i *Input) Key(k Key) bool {
	switch k.Name {
	case "left":
		i.cur = max(0, i.cur-1)
	case "right":
		i.cur = min(len(i.r), i.cur+1)
	case "home", "ctrl+a":
		i.cur = 0
	case "end", "ctrl+e":
		i.cur = len(i.r)
	case "backspace":
		if i.cur > 0 {
			i.r = append(i.r[:i.cur-1:i.cur-1], i.r[i.cur:]...)
			i.cur--
			return true
		}
	case "delete":
		if i.cur < len(i.r) {
			i.r = append(i.r[:i.cur:i.cur], i.r[i.cur+1:]...)
			return true
		}
	case "ctrl+u":
		i.Set("")
		return true
	case "ctrl+w":
		j := i.cur
		for j > 0 && i.r[j-1] == ' ' {
			j--
		}
		for j > 0 && i.r[j-1] != ' ' {
			j--
		}
		i.r = append(i.r[:j:j], i.r[i.cur:]...)
		i.cur = j
		return true
	default:
		if k.Text == "" {
			return false
		}
		var t []rune
		for _, r := range k.Text {
			if r == '\n' || r == '\r' || r == '\t' {
				r = ' '
			}
			if !unicode.IsControl(r) {
				t = append(t, r)
			}
		}
		i.r = append(append(append([]rune{}, i.r[:i.cur]...), t...), i.r[i.cur:]...)
		i.cur += len(t)
		return len(t) > 0
	}
	return false
}

func (a *App) drawInput(x, y, w int, in *Input, ghost string) {
	th, s := a.th, a.s
	s.Fill(x, y, w, 1, Style{th.Ink, Keep, 0})
	start := 0
	for start < in.cur && width(string(in.r[start:in.cur])) > w-2 {
		start++
	}
	if len(in.r) == 0 {
		s.Text(x+1, y, w-1, ghost, Style{th.Faint, Keep, 0})
	}
	n := 0
	for i := start; i <= len(in.r); i++ {
		c := " "
		if i < len(in.r) {
			c = string(in.r[i])
		}
		cw := width(c)
		if n+cw > w {
			break
		}
		if i == in.cur {
			if len(in.r) == 0 {
				s.put(x, y, " ", Style{th.Bg, th.Accent, 0})
				break
			}
			s.Text(x+n, y, cw, c, Style{th.OnAccent, th.Accent, 0})
		} else if i < len(in.r) {
			s.Text(x+n, y, cw, c, Style{th.Ink, Keep, 0})
		}
		n += cw
	}
}

// ---- números grandes em meio-bloco, igual folhinha ----

var bigFont = map[rune][]string{
	'0': {".####.", "######", "##..##", "##..##", "##..##", "##..##", "##..##", "##..##", "######", ".####."},
	'1': {"..##..", ".###..", "####..", "..##..", "..##..", "..##..", "..##..", "..##..", "######", "######"},
	'2': {".####.", "######", "##..##", "....##", "...###", "..###.", ".###..", "###...", "######", "######"},
	'3': {"#####.", "######", "....##", "....##", ".####.", ".#####", "....##", "....##", "######", "#####."},
	'4': {"...###", "..####", ".##.##", "##..##", "##..##", "######", "######", "....##", "....##", "....##"},
	'5': {"######", "######", "##....", "##....", "#####.", "######", "....##", "##..##", "######", ".####."},
	'6': {"..###.", ".####.", "###...", "##....", "#####.", "######", "##..##", "##..##", "######", ".####."},
	'7': {"######", "######", "....##", "....##", "...##.", "...##.", "..##..", "..##..", ".##...", ".##..."},
	'8': {".####.", "######", "##..##", "##..##", ".####.", "######", "##..##", "##..##", "######", ".####."},
	'9': {".####.", "######", "##..##", "##..##", "######", ".#####", "....##", "...###", ".####.", ".###.."},
	':': {"..", "..", "##", "##", "..", "..", "##", "##", "..", ".."},
}

var logoFont = map[rune][]string{
	'l': {"##", "##", "##", "##", "##", "##", "##", "##"},
	'o': {"......", "......", "######", "##..##", "##..##", "##..##", "##..##", "######"},
	'm': {"..........", "..........", "##########", "##..##..##", "##..##..##", "##..##..##", "##..##..##", "##..##..##"},
	'b': {"##....", "##....", "######", "##..##", "##..##", "##..##", "##..##", "######"},
	'a': {"......", "......", "######", "....##", "######", "##..##", "##..##", "######"},
	'd': {"....##", "....##", "######", "##..##", "##..##", "##..##", "##..##", "######"},
}

const logoW = 2 + 6 + 10 + 6 + 6 + 6 + 6 + 6*2

// logo ocupa 4 linhas; as três primeiras letras ficam mais apagadas.
func (a *App) logo(x, y int) {
	for i, r := range "lombada" {
		g := logoFont[r]
		c := a.th.Ink
		if i < 3 {
			c = a.th.Faint
		}
		for j := 0; j < 8; j += 2 {
			for k := range g[j] {
				switch up, dn := g[j][k] == '#', g[j+1][k] == '#'; {
				case up && dn:
					a.s.put(x+k, y+j/2, "█", Style{c, Keep, 0})
				case up:
					a.s.put(x+k, y+j/2, "▀", Style{c, Keep, 0})
				case dn:
					a.s.put(x+k, y+j/2, "▄", Style{c, Keep, 0})
				}
			}
		}
		x += len(g[0]) + 2
	}
}

// panel: superfície com barra colorida na esquerda.
func (a *App) panel(x, y, w, h int, bar, bg Color) {
	a.s.Fill(x, y, w, h, Style{a.th.Ink, bg, 0})
	for j := 0; j < h; j++ {
		a.s.put(x, y+j, "┃", Style{bar, bg, 0})
	}
}

// loader: um brilho correndo por oito quadradinhos, ida e volta.
func (a *App) loader(x, y int) {
	const n = 8
	p := a.frame % (2*n - 2)
	dir := 1
	if p >= n {
		p, dir = 2*n-2-p, -1
	}
	for i := 0; i < n; i++ {
		d := (p - i) * dir
		t := 0.0
		if d >= 0 && d < 5 {
			t = 1 - float64(d)*0.2
		}
		a.s.put(x+i, y, "■", Style{mix(a.th.Line, a.th.Accent, t), Keep, 0})
	}
}

func bigWidth(t string) int {
	n := 0
	for _, r := range t {
		n += len(bigFont[r][0]) + 2
	}
	return n - 2
}

func (a *App) big(x, y int, t string, c Color) {
	for _, r := range t {
		g := bigFont[r]
		for j := 0; j < 10; j += 2 {
			for i := range g[j] {
				ch := ""
				switch up, dn := g[j][i] == '#', g[j+1][i] == '#'; {
				case up && dn:
					ch = "█"
				case up:
					ch = "▀"
				case dn:
					ch = "▄"
				}
				if ch != "" {
					a.s.put(x+i, y+j/2, ch, Style{c, Keep, 0})
				}
			}
		}
		x += len(g[0]) + 2
	}
}

// bar: linha grossa, com precisão de meia célula.
func (a *App) bar(x, y, w int, pct float64, c Color) {
	th := a.th
	n := int(pct*float64(w)*2 + 0.5)
	if pct > 0 && n == 0 {
		n = 1
	}
	for i := 0; i < w; i++ {
		switch f := n - i*2; {
		case f >= 2:
			a.s.put(x+i, y, "━", Style{c, Keep, 0})
		case f == 1:
			a.s.put(x+i, y, "╸", Style{c, Keep, 0})
		default:
			a.s.put(x+i, y, "━", Style{th.Line, Keep, 0})
		}
	}
}

func stars(r float64) string {
	n := int(r + 0.5)
	return strings.Repeat("★", n) + strings.Repeat("☆", 5-n)
}

func meta(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "  ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// drawCover: imagem de verdade, ou capa de tecido com o título se não tiver.
const book = 2.0 / 3 // forma de capa comum

// coverShape é a forma da capa dentro de um limite são; ok é falso enquanto não se sabe.
func coverShape(r float64) (float64, bool) { return max(0.45, min(1.6, r)), r > 0 }

// fitCover desenha a capa inteira dentro do espaço w×h, na forma dela. Com stand ela fica em pé
// no fundo do espaço; sem, encosta em cima. Devolve onde ela ficou.
func (a *App) fitCover(b *Book, src string, x, y, w, h int, stand bool) (int, int, int, int) {
	if a.proto() != "nada" {
		if r, ok := coverShape(a.imgs.Aspect(src)); ok {
			W, H := w, h
			if r*float64(h*a.ch) > float64(w*a.cw) {
				h = max(3, min(H, int(math.Round(float64(w*a.cw)/r/float64(a.ch)))))
			} else {
				w = max(6, min(W, int(math.Round(float64(h*a.ch)*r/float64(a.cw)))))
			}
			if stand {
				x, y = x+(W-w)/2, y+H-h
			}
		}
	}
	a.drawCover(b, src, x, y, w, h)
	return x, y, w, h
}

func (a *App) drawCover(b *Book, src string, x, y, w, h int) {
	s := a.s
	var r *Rendered
	id := ""
	if a.imgs.Aspect(src) > 0 { // antes de saber a forma nem pede, senão renderiza duas vezes
		r, id = a.imgs.Get(src, w, h, a.cw, a.ch, a.proto())
	}
	if r != nil {
		for j := 0; j < h; j++ {
			for i := 0; i < w; i++ {
				s.put(x+i, y+j, "▀", Style{r.half[j*2*w+i], r.half[(j*2+1)*w+i], 0})
			}
		}
		s.Image(id, x, y, w, h, r.seq)
		return
	}
	// sem capa é sem capa: ficha em branco com o título, nada inventado
	th := a.th
	line := Style{th.Faint, Keep, 0}
	s.Fill(x, y, w, h, Style{th.Ink, th.Sheet, 0})
	for i := 0; i < w; i++ {
		s.put(x+i, y, "─", line)
		s.put(x+i, y+h-1, "─", line)
	}
	for j := 0; j < h; j++ {
		s.put(x, y+j, "│", line)
		s.put(x+w-1, y+j, "│", line)
	}
	s.put(x, y, "┌", line)
	s.put(x+w-1, y, "┐", line)
	s.put(x, y+h-1, "└", line)
	s.put(x+w-1, y+h-1, "┘", line)
	in := w - 4
	lines := wrap(b.Title, in)
	if room := max(1, h-5); len(lines) > room {
		lines = append(lines[:room-1:room-1], trunc(strings.Join(lines[room-1:], " "), in))
	}
	for i, l := range lines {
		s.Text(x+2, y+1+i, in, l, Style{th.Ink, Keep, Bold})
	}
	msg := "sem capa"
	if src != "" && !a.imgs.Failed(src) || src == "" && a.auto != nil && a.auto.Pending(b) {
		msg = "buscando…"
	}
	s.Text(x+2, y+h-2, in, msg, Style{th.Faint, Keep, 0})
}

func (a *App) spineColor(b *Book) Color {
	src := a.cover(b)
	if p, ok := a.pics[b.Path]; ok {
		src = p.path
	}
	if c, ok := a.imgs.Tint(src); ok {
		return c
	}
	return clothFor(b.Key())
}

func spineW(b *Book) int {
	switch p := b.Pages; {
	case p > 700:
		return 6
	case p > 450:
		return 5
	case p > 240:
		return 4
	}
	return 3
}

var articles = map[string]bool{"o": true, "a": true, "os": true, "as": true, "um": true, "uma": true, "the": true, "der": true, "die": true, "das": true, "el": true, "la": true}

var small = map[string]bool{"de": true, "da": true, "do": true, "das": true, "dos": true, "e": true, "sobre": true, "of": true,
	"nao": true, "o": true, "a": true, "os": true, "as": true, "the": true, "and": true, "und": true, "em": true, "no": true, "na": true}

// drawSpine desenha a lombada com a base em yb. Livro aberto enche de baixo pra cima; selecionado salta da prateleira.
func (a *App) drawSpine(b *Book, x, yb, w, hmax int, sel bool) int {
	th := a.th
	id := int(imgID(b.Title))
	h := a.spineH(b, hmax)
	c := a.spineColor(b)
	s := spineSpec{title: b.Title, author: b.Author, tint: c, bg: th.Bg, accent: th.Accent, w: w, h: h, cw: a.cw, ch: a.ch, fill: -1}
	if b.Cover != "" || a.auto != nil {
		if src := a.cover(b); src != "" && !a.imgs.Failed(src) {
			s.cover = src
		}
	}
	if p, ok := a.pics[b.Path]; ok {
		s.photo, s.photoAt, s.cover = p.path, p.mt, ""
	}
	if h > 4 && s.photo == "" {
		s.drop = (id >> 9) % max(1, a.ch*3/4)
	}
	switch b.Status {
	case Lendo, Pausa:
		s.fill = int(b.Pct()*float64(h*2) + 0.5)
		if b.Page > 0 {
			s.fill = max(1, s.fill)
		}
	case Quero:
		s.fade = 18
	case Largou:
		s.fade = 50
	case Nunca:
		if a.filter != Nunca {
			s.fade = 50
		}
	}
	if sel {
		yb--
	}
	top := yb - h + 1
	r := a.imgs.Spine(s, a.proto())
	cell := func(i, half int) Color {
		if r != nil {
			return r.half[half*w+i]
		}
		k := c
		if s.fill >= 0 && h*2-half > s.fill {
			k = mix(k, th.Bg, 0.62)
		}
		k = mix(k, th.Bg, float64(s.fade)/100)
		switch i {
		case 0:
			return mix(k, 0, 0.2)
		case w - 1:
			return mix(k, 0, 0.3)
		case 1:
			return mix(k, 0xFFFFFF, 0.06)
		}
		return k
	}
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			a.s.put(x+i, top+j, "▀", Style{cell(i, j*2), cell(i, j*2+1), 0})
		}
	}
	if r != nil && r.seq != "" {
		a.s.Image(r.id, x, top, w, h, r.seq)
	}
	if h >= 5 { // letras em pé: é o que aparece sem gráfico, ou com o fundo apagado
		a.standing(b.Title, x+w/2, top, h, func(j int) Color { return cell(w/2, j*2+1) })
	}
	if sel {
		a.lifted(x, yb+1, w)
	}
	return w
}

func (a *App) standing(title string, x, top, h int, at func(int) Color) {
	words := strings.Fields(title)
	for len(words) > 1 && (articles[fold(words[0])] || small[fold(words[0])]) {
		words = words[1:]
	}
	room := h - 2
	for len(words) > 1 && len([]rune(strings.Join(words, " "))) > room { // corta em palavra inteira
		words = words[:len(words)-1]
	}
	for len(words) > 1 && small[fold(words[len(words)-1])] {
		words = words[:len(words)-1]
	}
	t := []rune(strings.ToUpper(strings.Join(words, " ")))
	t = t[:min(len(t), room)]
	for i, r := range t {
		if r != ' ' && width(string(r)) == 1 {
			bg := at(1 + i)
			a.s.put(x, top+1+i, string(r), Style{inkOn(bg), bg, Bold})
		}
	}
}
