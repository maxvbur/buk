package main

import (
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Fontes livres (SIL OFL), licenças em fonts/.
var (
	//go:embed fonts/playfair.ttf
	ttfPlayfair []byte
	//go:embed fonts/garamond.ttf
	ttfGaramond []byte
	//go:embed fonts/oswald.ttf
	ttfOswald []byte
	//go:embed fonts/josefin.ttf
	ttfJosefin []byte
	//go:embed fonts/archivo.ttf
	ttfArchivo []byte
	//go:embed fonts/abril.ttf
	ttfAbril []byte
)

type typeface struct {
	once sync.Once
	raw  []byte
	f    *opentype.Font
}

func (t *typeface) get() *opentype.Font {
	t.once.Do(func() { t.f, _ = opentype.Parse(t.raw) })
	return t.f
}

var (
	fPlayfair = &typeface{raw: ttfPlayfair}
	fGaramond = &typeface{raw: ttfGaramond}
	fOswald   = &typeface{raw: ttfOswald}
	fJosefin  = &typeface{raw: ttfJosefin}
	fArchivo  = &typeface{raw: ttfArchivo}
	fAbril    = &typeface{raw: ttfAbril}
	fBackup   = &typeface{raw: gobold.TTF} // grego, cirílico e afins
)

// spineSpec é tudo que decide a cara de uma lombada.
type spineSpec struct {
	title, author, cover string
	photo                string // lombada fotografada ganha de qualquer desenho
	photoAt              int64
	tint, bg, accent     Color
	w, h, cw, ch         int
	fill                 int // quanto já foi lido, em meias células a partir do chão; -1 = inteiro
	fade                 int // % desbotado: livro que ainda não foi lido
	drop                 int // px a menos no topo, pra altura não ficar em degrau de célula
}

func (s spineSpec) id() string {
	return fmt.Sprintf("lombada3|%s|%s|%s|%s|%d|%x|%x|%x|%d|%d|%d", s.title, s.author, s.cover, s.photo, s.photoAt, s.tint, s.bg, s.accent, s.fill, s.fade, s.drop)
}

type rgbf [3]float64

func toF(c Color) rgbf {
	r, g, b := rgb(c)
	return rgbf{float64(r), float64(g), float64(b)}
}

func (a rgbf) mix(b rgbf, t float64) rgbf {
	return rgbf{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}
func (a rgbf) mul(k float64) rgbf { return rgbf{a[0] * k, a[1] * k, a[2] * k} }

type canvas struct {
	w, h int
	px   []rgbf
}

func (c *canvas) rect(x0, y0, x1, y1 int, col rgbf, a float64) {
	for y := max(0, y0); y < min(c.h, y1); y++ {
		for x := max(0, x0); x < min(c.w, x1); x++ {
			c.px[y*c.w+x] = c.px[y*c.w+x].mix(col, a)
		}
	}
}

// shape rende uma linha de texto deitada e devolve a cobertura, já virada: lê de cima pra baixo.
func shape(tf *typeface, t string, size, track float64) *image.Alpha {
	f := tf.get()
	var sb sfnt.Buffer
	for _, r := range t {
		if f == nil {
			break
		}
		if i, err := f.GlyphIndex(&sb, r); err != nil || i == 0 && r != ' ' {
			f = nil
		}
	}
	if f == nil {
		f = fBackup.get()
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	defer face.Close()
	adv, prev := fixed.Int26_6(0), rune(-1)
	tr := fixed.Int26_6(track * 64)
	for _, r := range t {
		if prev >= 0 {
			adv += face.Kern(prev, r) + tr
		}
		a, _ := face.GlyphAdvance(r)
		adv += a
		prev = r
	}
	b, _ := font.BoundString(face, t)
	asc, desc := -b.Min.Y.Floor(), b.Max.Y.Ceil()
	w, h := adv.Ceil()+2, asc+desc
	if w <= 2 || h <= 0 {
		return nil
	}
	flat := image.NewAlpha(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: flat, Src: image.Opaque, Face: face, Dot: fixed.P(1, asc)}
	prev = -1
	for _, r := range t {
		if prev >= 0 {
			d.Dot.X += face.Kern(prev, r) + tr
		}
		d.DrawString(string(r))
		prev = r
	}
	out := image.NewAlpha(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetAlpha(h-1-y, x, color.Alpha{A: flat.AlphaAt(x, y).A})
		}
	}
	return out
}

// fitText acha o maior corpo que cabe em span×thick, quebrando em duas linhas quando a lombada é gorda.
func fitText(tf *typeface, t string, span, thick int, big, small, track float64, whole bool) []*image.Alpha {
	try := func(lines []string, limit float64) []*image.Alpha {
		size := min(big, limit)
		for ; size >= small; size *= 0.94 {
			var out []*image.Alpha
			sum := 0
			ok := true
			for _, l := range lines {
				g := shape(tf, l, size, track*size)
				if g == nil || g.Bounds().Dy() > span {
					ok = false
					break
				}
				sum += g.Bounds().Dx()
				out = append(out, g)
			}
			if ok && sum+(len(lines)-1)*int(size*0.22) <= thick {
				return out
			}
		}
		return nil
	}
	one := try([]string{t}, 999)
	if one != nil && one[0].Bounds().Dx()*2 >= thick { // já encheu bem a largura
		return one
	}
	if head, _, ok := strings.Cut(t, ":"); ok && len([]rune(head)) > 3 { // subtítulo é o primeiro a sair
		if g := fitText(tf, strings.TrimSpace(head), span, thick, big, small, track, whole); g != nil {
			return g
		}
	}
	words := strings.Fields(t)
	if len(words) > 1 && thick >= 24 { // duas linhas, na quebra mais equilibrada
		best, cut := 1<<30, 0
		for i := 1; i < len(words); i++ {
			a, b := len([]rune(strings.Join(words[:i], " "))), len([]rune(strings.Join(words[i:], " ")))
			if m := max(a, b); m < best && a > 3 && b > 3 {
				best, cut = m, i
			}
		}
		if cut > 0 {
			two := try([]string{strings.Join(words[:cut], " "), strings.Join(words[cut:], " ")}, float64(thick)*0.52)
			if two != nil && (one == nil || two[0].Bounds().Dx()*20 > one[0].Bounds().Dx()*21) {
				return two
			}
		}
	}
	if one != nil {
		return one
	}
	if whole {
		return nil
	}
	for n := len(words) - 1; n > 0; n-- { // não coube: corta em palavra inteira
		w := words[:n]
		for len(w) > 1 && small_(w[len(w)-1]) {
			w = w[:len(w)-1]
		}
		if j := strings.Join(w, " "); len([]rune(j)) > 3 {
			if g := try([]string{j}, 999); g != nil {
				return g
			}
		}
	}
	r := []rune(t)
	for n := len(r) - 1; n > 2; n-- {
		if g := try([]string{string(r[:n]) + "…"}, 999); g != nil {
			return g
		}
	}
	return nil
}

func small_(w string) bool { return small[fold(w)] }

// text centraliza as linhas na largura; along diz onde fica no comprimento (0 topo, .5 meio, 1 base).
func (c *canvas) text(ls []*image.Alpha, x0, x1, y0, y1 int, along float64, col rgbf, a float64) {
	if len(ls) == 0 {
		return
	}
	gap, sum := 0, 0
	if len(ls) > 1 {
		gap = max(2, ls[0].Bounds().Dx()/5)
	}
	for _, l := range ls {
		sum += l.Bounds().Dx()
	}
	sum += gap * (len(ls) - 1)
	x := x0 + (x1-x0+sum)/2 // girado: a primeira linha é a da direita
	for _, l := range ls {
		w, h := l.Bounds().Dx(), l.Bounds().Dy()
		x -= w
		y := y0 + int(float64(y1-y0-h)*along)
		for j := 0; j < h; j++ {
			for i := 0; i < w; i++ {
				if v := l.AlphaAt(i, j).A; v > 0 && x+i >= 0 && x+i < c.w && y+j >= 0 && y+j < c.h {
					p := &c.px[(y+j)*c.w+x+i]
					*p = p.mix(col, a*float64(v)/255)
				}
			}
		}
		x -= gap
	}
}

func lumaF(c rgbf) float64 { return (0.299*c[0] + 0.587*c[1] + 0.114*c[2]) / 255 }

func (c *canvas) avg(y0, y1 int) rgbf {
	var s rgbf
	n := 0.0
	for y := max(0, y0); y < min(c.h, y1); y += 3 {
		for x := 1; x < c.w; x += 2 {
			p := c.px[y*c.w+x]
			s = rgbf{s[0] + p[0], s[1] + p[1], s[2] + p[2]}
			n++
		}
	}
	if n == 0 {
		return s
	}
	return s.mul(1 / n)
}

var cream, night, gold = rgbf{250, 243, 226}, rgbf{30, 24, 19}, rgbf{226, 190, 118}

func inkFor(bg rgbf) rgbf {
	if lumaF(bg) > 0.55 {
		return night
	}
	return cream
}

// coverInk escolhe na própria capa a cor que contrasta com o fundo, como um capista faria.
func coverInk(m *image.RGBA, base rgbf) (rgbf, bool) {
	type bin struct {
		c rgbf
		n float64
	}
	bins := map[int]*bin{}
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 5 {
		for x := b.Min.X; x < b.Max.X; x += 5 {
			p := m.Pix[m.PixOffset(x, y):]
			k := int(p[0])/43*36 + int(p[1])/43*6 + int(p[2])/43
			q := bins[k]
			if q == nil {
				q = &bin{}
				bins[k] = q
			}
			q.c = rgbf{q.c[0] + float64(p[0]), q.c[1] + float64(p[1]), q.c[2] + float64(p[2])}
			q.n++
		}
	}
	best, bk, out := 0.0, -1, rgbf{}
	lb := lumaF(base)
	for k, q := range bins {
		c := q.c.mul(1 / q.n)
		d := math.Abs(lumaF(c) - lb)
		if d < 0.38 {
			continue
		}
		sat := (max(c[0], c[1], c[2]) - min(c[0], c[1], c[2])) / 255
		if v := math.Sqrt(q.n) * d * (1 + sat); v > best || v == best && k < bk {
			best, bk, out = v, k, c
		}
	}
	return out, bk >= 0
}

// bind faz a lombada de uma brochura: chapada, tipografia grande deitada, selo no pé.
// Devolve ela pronta e a mesma sem letras, que serve de base pro modo texto.
func bind(s spineSpec, cover *image.RGBA) (full, plain *image.RGBA) {
	real := s.photo != "" && cover != nil
	W, H := s.w*s.cw, s.h*s.ch-s.drop
	c := &canvas{w: W, h: H, px: make([]rgbf, W*H)}
	seed := int(imgID(s.title + "|" + s.author))
	base := toF(s.tint)
	for i := range c.px {
		c.px[i] = base
	}
	ink := inkFor(base)
	pop := ink // segunda cor
	if real {
		up := upright(cover) // estica um tiquinho em vez de cortar a ponta do título
		m := image.NewRGBA(image.Rect(0, 0, W, H))
		draw.CatmullRom.Scale(m, m.Bounds(), up, up.Bounds(), draw.Src, nil)
		for i := range c.px {
			p := m.Pix[i*4:]
			c.px[i] = rgbf{float64(p[0]), float64(p[1]), float64(p[2])}
		}
	} else if cover != nil {
		if k, ok := coverInk(cover, base); ok {
			pop = k
			if seed>>4&1 == 0 {
				ink = k
			}
		}
		b := cover.Bounds() // um eco da arte da capa, bem de leve
		for y := 0; y < H; y++ {
			var m rgbf
			n := 0.0
			for dy := -8; dy <= 8; dy += 4 {
				yy := max(b.Min.Y, min(b.Max.Y-1, b.Min.Y+y*b.Dy()/H+dy))
				for x := 2; x < 2+max(2, b.Dx()/16); x += 3 {
					p := cover.Pix[cover.PixOffset(b.Min.X+min(x, b.Dx()-1), yy):]
					m = rgbf{m[0] + float64(p[0]), m[1] + float64(p[1]), m[2] + float64(p[2])}
					n++
				}
			}
			m = base.mix(m.mul(1/n), 0.35)
			if math.Abs(lumaF(m)-lumaF(ink)) < 0.35 { // nunca às custas da leitura
				m = base
			}
			for x := 0; x < W; x++ {
				c.px[y*W+x] = m
			}
		}
	} else if seed>>4&1 == 0 && lumaF(base) < 0.55 {
		pop = gold
	}
	u := func(f float64) int { return int(f * float64(H)) }
	var labels []func()
	put := func(tf *typeface, t string, y0, y1, pad int, big, track, along float64, col rgbf, a float64) {
		if y1-y0 < 20 || t == "" {
			return
		}
		var ls []*image.Alpha
		opts := []string{t}
		if f := strings.Fields(t); strings.EqualFold(t, s.author) || len(f) == 2 && strings.HasPrefix(strings.ToUpper(s.author), strings.ToUpper(f[0])) && len(f) > 1 {
			opts = append(opts, f[len(f)-1]) // autor apertado vira só o sobrenome
		}
		for i := 0; i < len(opts) && ls == nil; i++ {
			ls = fitText(tf, opts[i], y1-y0, W-2*pad, min(big, float64(s.ch)*1.9), float64(s.ch)*0.40, track, true)
		}
		if ls == nil {
			ls = fitText(tf, opts[len(opts)-1], y1-y0, W-2*pad, min(big, float64(s.ch)*1.9), float64(s.ch)*0.36, track, false)
		}
		labels = append(labels, func() { c.text(ls, pad, W-pad, y0, y1, along, col, a) })
	}
	pad, wide := max(3, W/9), float64(W)
	tiny := H < s.ch*4 // friso: só cor
	faces := []*typeface{fOswald, fArchivo, fJosefin, fGaramond, fPlayfair, fAbril, fOswald, fArchivo}
	tf := faces[seed>>6&7]
	af := tf
	if tf == fAbril || tf == fPlayfair {
		af = fJosefin
	}
	title, author := s.title, s.author
	if f := strings.Fields(author); len(f) > 3 {
		author = f[0] + " " + f[len(f)-1]
	}
	if seed>>9&1 == 0 && (tf == fOswald || tf == fArchivo || tf == fJosefin) {
		title = strings.ToUpper(title)
	}
	if seed>>10&1 == 0 {
		author = strings.ToUpper(author)
	}
	mark := func(col rgbf) { // selo inventado, um por "editora"
		r := min(wide*0.17, float64(s.ch)*0.32)
		cx, cy := wide/2-0.5, float64(H)-r-float64(max(5, s.ch*2/5))
		kind := seed >> 12 & 3
		for y := int(cy - r - 1); y <= int(cy+r+1); y++ {
			for x := int(cx - r - 1); x <= int(cx+r+1); x++ {
				if x < 0 || x >= W || y < 0 || y >= H {
					continue
				}
				dx, dy := math.Abs(float64(x)-cx), math.Abs(float64(y)-cy)
				d := r + 0.5 - math.Hypot(dx, dy)
				switch kind {
				case 1: // anel
					d = min(d, math.Hypot(dx, dy)-r*0.5)
				case 2: // losango
					d = (r - dx - dy) + 0.5
				case 3: // livrinho aberto
					d = min(r-dx, r*0.62-math.Abs(dy-dx*0.25)) + 0.3
					if dx < 0.8 {
						d = 0
					}
				}
				p := &c.px[y*W+x]
				*p = p.mix(col, 0.9*max(0, min(1, d)))
			}
		}
	}
	foot := 1 - float64(s.ch)*1.25/float64(H) // onde o texto para, pra não pisar no selo
	if !tiny && !real {
		switch seed >> 14 & 3 {
		case 0: // autor em cima, título dono do resto
			put(af, author, u(0.045), u(0.30), pad, wide*0.40, 0.03, 0, pop, 0.95)
			put(tf, title, u(0.34), u(foot), pad, wide*0.74, 0.01, 0.35, ink, 1)
			mark(pop)
		case 1: // título em cima, autor no pé
			put(tf, title, u(0.045), u(0.64), pad, wide*0.74, 0.01, 0, ink, 1)
			put(af, author, u(0.67), u(foot), pad, wide*0.40, 0.03, 1, pop, 0.95)
			mark(pop)
		case 2: // cabeça em bloco com o autor
			block := pop
			if math.Abs(lumaF(block)-lumaF(base)) < 0.25 {
				block = ink
			}
			c.rect(0, 0, W, u(0.27), block, 1)
			put(af, author, u(0.03), u(0.25), pad, wide*0.42, 0.02, 0.5, inkFor(block), 1)
			put(tf, title, u(0.31), u(foot), pad, wide*0.74, 0.01, 0.3, ink, 1)
			mark(ink)
		case 3: // título no meio, filetes
			t := max(1, s.ch/12)
			for _, f := range []float64{0.035, foot + 0.015} {
				c.rect(pad, u(f), W-pad, u(f)+t, pop, 0.8)
			}
			put(tf, title, u(0.07), u(0.66), pad, wide*0.74, 0.01, 0.5, ink, 1)
			put(af, author, u(0.68), u(foot-0.01), pad, wide*0.38, 0.03, 0.5, pop, 0.95)
			mark(ink)
		}
	}
	finish := func() *image.RGBA {
		out := image.NewRGBA(image.Rect(0, 0, W, s.h*s.ch))
		bg, ac := toF(s.bg), toF(s.accent)
		level := -1
		if s.fill >= 0 {
			level = max(0, s.h*s.ch-s.fill*s.ch/2-s.drop) // linha d'água da leitura
		}
		for y := 0; y < s.h*s.ch; y++ {
			for x := 0; x < W; x++ {
				p := bg
				if yy := y - s.drop; yy >= 0 {
					p = c.px[yy*W+x]
					// volume: luz a 30% da largura, cai pros lados
					f := (float64(x) + 0.5) / float64(W)
					k := 1.02 - 0.16*math.Pow(math.Abs(f-0.4), 1.6) // quase chapada, só um respiro de volume
					switch {
					case x == 0:
						k *= 0.86
					case x == 1:
						k *= 1.05
					case x == W-2:
						k *= 0.90
					case x == W-1:
						k *= 0.74
					}
					if yy == 0 {
						k *= 0.88
					}
					if yy > H-3 {
						k *= 0.85
					}
					p = p.mul(k)
					if s.fade > 0 {
						p = p.mix(bg, float64(s.fade)/100)
					}
					if level >= 0 && yy < level {
						p = p.mix(bg, 0.6)
					}
					if level > 0 && yy >= level && yy < level+max(2, s.ch/9) {
						p = ac
					}
					if edge := min(x, W-1-x); edge+yy < 1 { // cantinho
						p = bg
					}
				}
				i := (y*W + x) * 4
				for q := 0; q < 3; q++ {
					out.Pix[i+q] = uint8(max(0, min(255, p[q]+0.5)))
				}
				out.Pix[i+3] = 255
			}
		}
		return out
	}
	plain = finish()
	for _, f := range labels {
		f()
	}
	return finish(), plain
}

// Spine devolve a lombada pronta, ou nil enquanto ela tá na oficina.
func (im *Images) Spine(s spineSpec, proto string) *Rendered {
	if proto == "nada" {
		return nil
	}
	im.mu.Lock()
	defer im.mu.Unlock()
	s.cover = im.real(s.cover)
	k := varKey{s.id(), [4]int{s.w, s.h, s.cw, s.ch}, proto}
	if r := im.vars[k]; r != nil {
		return r
	}
	im.submit(k.String(), func() error {
		r := im.stored(k)
		if r == nil {
			var cover *image.RGBA
			if s.photo != "" {
				cover, _ = im.load(s.photo)
			} else if s.cover != "" {
				cover, _ = im.load(s.cover)
			}
			full, plain := bind(s, cover)
			r = &Rendered{half: make([]Color, s.w*s.h*2), tint: s.tint}
			small := fit(plain, s.w, s.h*2)
			for i := range r.half {
				p := small.Pix[i*4:]
				r.half[i] = mk(int(p[0]), int(p[1]), int(p[2]))
			}
			switch proto {
			case "sixel":
				r.seq = sixel(full, full.Bounds().Dy())
			case "kitty":
				r.seq = kittySeq(full, s.w, s.h)
			}
			im.store(k, r)
		}
		r.id = k.String()
		im.keepVar(k, r)
		return nil
	}, k.src)
	return nil
}

func toRGBA(c Color) color.RGBA {
	r, g, b := rgb(c)
	return color.RGBA{uint8(r), uint8(g), uint8(b), 255}
}
