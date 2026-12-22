package main

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"os"
	"strings"

	"github.com/rivo/uniseg"
)

const (
	Bold = 1 << iota
	Dim
	Italic
	Under
)

type Style struct {
	Fg, Bg Color
	At     uint8
}

type cell struct {
	s string // "" = continuação de um caractere largo
	Style
}

type placed struct {
	key        string
	x, y, w, h int
	seq        string
}

// Screen guarda o quadro atual e o anterior e só manda pro terminal o que mudou.
type Screen struct {
	W, H      int
	cur, prev []cell
	imgs      []placed
	shown     map[string]placed
	proto     string // "kitty", "sixel", "blocos", "nada"
	full      bool
	out       func([]byte)
	konsole   bool
}

func NewScreen(out func([]byte)) *Screen {
	return &Screen{shown: map[string]placed{}, proto: "blocos", out: out, konsole: os.Getenv("KONSOLE_VERSION") != ""}
}

func (s *Screen) Resize(w, h int) {
	s.W, s.H = w, h
	s.cur, s.prev = make([]cell, w*h), make([]cell, w*h)
	s.full = true
}

func (s *Screen) Begin(st Style) {
	for i := range s.cur {
		s.cur[i] = cell{" ", st}
	}
	s.imgs = s.imgs[:0]
}

func (s *Screen) put(x, y int, g string, st Style) {
	if x < 0 || y < 0 || x >= s.W || y >= s.H {
		return
	}
	c := &s.cur[y*s.W+x]
	if st.Bg == Keep {
		st.Bg = c.Bg
	}
	*c = cell{g, st}
}

func (s *Screen) Fill(x, y, w, h int, st Style) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			s.put(i, j, " ", st)
		}
	}
}

func width(t string) int { return uniseg.StringWidth(t) }

// Text escreve t em no máximo max colunas (com … se cortar) e devolve quantas usou.
func (s *Screen) Text(x, y, max int, t string, st Style) int {
	if max <= 0 {
		return 0
	}
	t = trunc(t, max)
	n := 0
	g := uniseg.NewGraphemes(t)
	for g.Next() {
		c := g.Str()
		if c[0] < 0x20 {
			c = " "
		}
		w := width(c)
		if w == 0 {
			continue
		}
		s.put(x+n, y, c, st)
		for i := 1; i < w; i++ {
			s.put(x+n+i, y, "", st)
		}
		n += w
	}
	return n
}

func (s *Screen) Center(x, y, w int, t string, st Style) {
	t = trunc(t, w)
	s.Text(x+(w-width(t))/2, y, w, t, st)
}

func (s *Screen) Right(xEnd, y, max int, t string, st Style) int {
	t = trunc(t, max)
	n := width(t)
	s.Text(xEnd-n, y, max, t, st)
	return n
}

func trunc(t string, max int) string {
	if width(t) <= max {
		return t
	}
	if max <= 1 {
		return "…"
	}
	var b strings.Builder
	n := 0
	g := uniseg.NewGraphemes(t)
	for g.Next() {
		w := width(g.Str())
		if n+w > max-1 {
			break
		}
		b.WriteString(g.Str())
		n += w
	}
	return strings.TrimRight(b.String(), " ") + "…"
}

func wrap(t string, w int) []string {
	var out []string
	if w < 1 {
		return nil
	}
	for _, para := range strings.Split(t, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for width(word) > w { // palavra maior que a linha: quebra na marra
				if line != "" {
					out = append(out, line)
					line = ""
				}
				cut, n := 0, 0
				for i, r := range word {
					rw := width(string(r))
					if n+rw > w {
						break
					}
					n += rw
					cut = i + len(string(r))
				}
				if cut == 0 {
					break
				}
				out = append(out, word[:cut])
				word = word[cut:]
			}
			switch {
			case line == "":
				line = word
			case width(line)+1+width(word) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	return out
}

// Image registra uma imagem de verdade por cima das células já desenhadas.
func (s *Screen) Image(key string, x, y, w, h int, seq string) {
	if seq == "" || x < 0 || y < 0 || x+w > s.W || y+h > s.H-1 {
		return
	}
	s.imgs = append(s.imgs, placed{fmt.Sprintf("%s@%d,%d", key, x, y), x, y, w, h, seq})
}

// Cover tira do caminho as imagens embaixo de um retângulo (modal).
func (s *Screen) Cover(x, y, w, h int) {
	keep := s.imgs[:0]
	for _, p := range s.imgs {
		if p.x < x+w && x < p.x+p.w && p.y < y+h && y < p.y+p.h {
			continue
		}
		keep = append(keep, p)
	}
	s.imgs = keep
}

// Dim apaga o quadro inteiro pra um diálogo flutuar por cima. As imagens caem pra bloco, que dá pra escurecer.
func (s *Screen) Dim(to Color, t float64) {
	for i := range s.cur {
		c := &s.cur[i]
		c.Fg, c.Bg = mix(c.Fg, to, t), mix(c.Bg, to, t)
	}
	s.imgs = s.imgs[:0]
}

func imgID(key string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(key))
	return h.Sum32()&0xFFFFFF | 1
}

func (s *Screen) Flush() {
	var b bytes.Buffer
	b.WriteString("\x1b[?2026h")
	kitty := s.proto == "kitty"
	if s.full {
		b.WriteString("\x1b[0m\x1b[2J")
		if kitty {
			b.WriteString("\x1b_Ga=d,d=A,q=2\x1b\\")
		}
		s.shown = map[string]placed{}
		for i := range s.prev {
			s.prev[i] = cell{s: "\x00"}
		}
		s.full = false
	}
	now := make(map[string]placed, len(s.imgs))
	for _, p := range s.imgs {
		now[p.key] = p
	}
	wipe := false
	for k, p := range s.shown {
		if q, ok := now[k]; ok && q.seq == p.seq {
			continue
		}
		delete(s.shown, k)
		for j := p.y; j < p.y+p.h && j < s.H; j++ {
			for i := p.x; i <= p.x+p.w && i < s.W; i++ { // +1: célula fracionada deixa a imagem vazar uma coluna
				s.prev[j*s.W+i] = cell{s: "\x00"}
			}
		}
		if kitty && !s.konsole {
			fmt.Fprintf(&b, "\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", imgID(k))
		}
		wipe = kitty && s.konsole
	}
	if wipe { // o Konsole só garante o "apaga tudo"
		b.WriteString("\x1b_Ga=d,d=A,q=2\x1b\\")
		s.shown = map[string]placed{}
	}
	dirty := map[string]bool{}
	var st Style
	have := false
	for y := 0; y < s.H; y++ {
		cx := -1
		for x := 0; x < s.W; x++ {
			i := y*s.W + x
			c := s.cur[i]
			if c == s.prev[i] {
				continue
			}
			s.prev[i] = c
			if c.s == "" {
				continue
			}
			if !kitty {
				for k, p := range s.shown {
					if x >= p.x && x < p.x+p.w && y >= p.y && y < p.y+p.h {
						dirty[k] = true
					}
				}
			}
			if cx != x {
				fmt.Fprintf(&b, "\x1b[%d;%dH", y+1, x+1)
			}
			if !have || c.Style != st {
				writeStyle(&b, c.Style)
				st, have = c.Style, true
			}
			b.WriteString(c.s)
			cx = x + width(c.s)
		}
	}
	for _, p := range s.imgs {
		if _, ok := s.shown[p.key]; ok && !dirty[p.key] {
			continue
		}
		fmt.Fprintf(&b, "\x1b[%d;%dH", p.y+1, p.x+1)
		if kitty {
			b.WriteString(strings.Replace(p.seq, "i=0", fmt.Sprintf("i=%d", imgID(p.key)), 1))
		} else {
			b.WriteString(p.seq)
		}
		s.shown[p.key] = p
	}
	if b.Len() == len("\x1b[?2026h") {
		return
	}
	b.WriteString("\x1b[?2026l")
	s.out(b.Bytes())
}

func writeStyle(b *bytes.Buffer, st Style) {
	b.WriteString("\x1b[0")
	for i, c := range []string{";1", ";2", ";3", ";4"} {
		if st.At&(1<<i) != 0 {
			b.WriteString(c)
		}
	}
	r, g, bl := rgb(st.Fg)
	fmt.Fprintf(b, ";38;2;%d;%d;%d", r, g, bl)
	r, g, bl = rgb(st.Bg)
	fmt.Fprintf(b, ";48;2;%d;%d;%dm", r, g, bl)
}
