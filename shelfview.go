package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ---- fotos de lombada: arquivos em Livros/lombadas com o nome do livro ----

type pic struct {
	path string
	mt   int64
}

func (v *Vault) PicDir() string { return filepath.Join(v.BookDir(), "lombadas") }

func isPicture(n string) bool {
	switch strings.ToLower(filepath.Ext(n)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return !strings.HasPrefix(n, ".")
	}
	return false
}

// Pics casa cada foto com um livro: nome igual, ISBN no nome, ou nome parecido.
func (v *Vault) Pics(books []*Book) map[string]pic {
	es, err := os.ReadDir(v.PicDir())
	if err != nil {
		return nil
	}
	out := map[string]pic{}
	var loose []os.DirEntry
	mk := func(e os.DirEntry) (pic, bool) {
		i, err := e.Info()
		if err != nil || i.Size() == 0 {
			return pic{}, false
		}
		return pic{filepath.Join(v.PicDir(), e.Name()), i.ModTime().UnixNano()}, true
	}
	name := map[string]*Book{}
	for _, b := range books {
		name[normKey(b.Title)] = b
		if n, ok := cleanISBN(b.ISBN); ok {
			name[n] = b
		}
	}
	for _, b := range books {
		name[normKey(strings.TrimSuffix(filepath.Base(b.Path), filepath.Ext(b.Path)))] = b
	}
	for _, e := range es {
		if e.IsDir() || !isPicture(e.Name()) {
			continue
		}
		base := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		b := name[normKey(base)]
		if b == nil {
			if n, ok := cleanISBN(base); ok {
				b = name[n]
			}
		}
		if b == nil {
			loose = append(loose, e)
			continue
		}
		if p, ok := mk(e); ok {
			out[b.Path] = p
		}
	}
	for _, e := range loose {
		q := tokens(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if len(q) == 0 {
			continue
		}
		var hit *Book
		best := 0.8
		for _, b := range books {
			if _, taken := out[b.Path]; taken {
				continue
			}
			if m, ok := matchAll(q, b.Title+" "+b.Author); ok && m > best {
				hit, best = b, m
			}
		}
		if hit != nil {
			if p, ok := mk(e); ok {
				out[hit.Path] = p
			}
		}
	}
	return out
}

// picStamp muda quando entra ou sai foto da pasta.
func (v *Vault) picStamp() int64 {
	if i, err := os.Stat(v.PicDir()); err == nil {
		return i.ModTime().UnixNano()
	}
	return 0
}

// upright deixa a foto em pé: foto de lombada tirada com o livro deitado vira 90°.
func upright(m *image.RGBA) *image.RGBA {
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	if w <= h {
		return m
	}
	return turn(m, 6)
}

// turn aplica a orientação EXIF (3, 6 ou 8; as espelhadas não acontecem em câmera).
func turn(m *image.RGBA, o int) *image.RGBA {
	b := m.Bounds()
	w, h := b.Dx(), b.Dy()
	W, H := w, h
	if o == 6 || o == 8 {
		W, H = h, w
	} else if o != 3 {
		return m
	}
	out := image.NewRGBA(image.Rect(0, 0, W, H))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			X, Y := w-1-x, h-1-y
			switch o {
			case 6:
				X, Y = h-1-y, x
			case 8:
				X, Y = y, w-1-x
			}
			copy(out.Pix[out.PixOffset(X, Y):][:4], m.Pix[m.PixOffset(b.Min.X+x, b.Min.Y+y):][:4])
		}
	}
	return out
}

// orientation lê a etiqueta EXIF do JPEG: celular grava a foto deitada e só avisa.
func orientation(d []byte) int {
	if len(d) < 4 || d[0] != 0xFF || d[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 < len(d) && d[i] == 0xFF; {
		n := int(d[i+2])<<8 | int(d[i+3])
		if n < 2 || i+2+n > len(d) {
			return 1
		}
		if s := d[i+4 : i+2+n]; d[i+1] == 0xE1 && len(s) > 14 && string(s[:6]) == "Exif\x00\x00" {
			t := s[6:]
			u16 := func(o int) int {
				if o < 0 || o+2 > len(t) {
					return 0
				}
				if t[0] == 'I' {
					return int(t[o]) | int(t[o+1])<<8
				}
				return int(t[o])<<8 | int(t[o+1])
			}
			at := u16(6) | u16(4)<<16
			if t[0] == 'I' {
				at = u16(4) | u16(6)<<16
			}
			if at < 8 || at > len(t) {
				return 1
			}
			for k := 0; k < u16(at); k++ {
				if e := at + 2 + k*12; u16(e) == 0x0112 {
					return u16(e + 8)
				}
			}
			return 1
		} else if d[i+1] == 0xDA {
			return 1
		}
		i += 2 + n
	}
	return 1
}

// ---- medidas ----

// spineH: altura em linhas. Livro quadrado é mais baixo, livro comprido é mais alto;
// os comuns variam um tiquinho pra parecer estante de gente.
func (a *App) spineH(b *Book, hmax int) int {
	if hmax < 6 {
		return hmax
	}
	n := 3
	if hmax < 10 {
		n = 2
	}
	if r, ok := coverShape(a.imgs.Aspect(a.cover(b))); ok {
		if r < 0.6 || r > 0.75 {
			return a.bookH(r, hmax)
		}
		return a.bookH(r, hmax) - (int(imgID(b.Title))>>3)%2
	}
	return hmax - (int(imgID(b.Title))>>3)%n
}

// bookH mantém o tamanho do livro: o que ganha de largura perde de altura.
func (a *App) bookH(r float64, hmax int) int {
	return max(4, min(hmax, int(math.Round(float64(hmax)*math.Sqrt(book/r)))))
}

// faceSize: livro de frente, na forma da capa dele.
func (a *App) faceSize(b *Book, hmax int) (w, h int) {
	r, ok := coverShape(a.imgs.Aspect(a.cover(b)))
	h = hmax
	if !ok {
		r = book
	} else {
		h = a.bookH(r, hmax)
	}
	return max(6, int(math.Round(float64(h*a.ch)*r/float64(a.cw)))), h
}

// spineCells: grossura em colunas. Com foto, a proporção é a do livro de verdade.
func (a *App) spineCells(b *Book, h int) int {
	if p, ok := a.pics[b.Path]; ok {
		if r := a.imgs.Ratio(p); r > 0 {
			return max(2, min(9, int(math.Round(r*float64(h*a.ch)/float64(a.cw)))))
		}
	}
	return spineW(b)
}

// spacing solta uns respiros entre os livros, sempre nos mesmos lugares.
func spacing(b *Book) int {
	switch imgID("vão|"+b.Title) >> 4 % 9 {
	case 0, 1:
		return 1
	case 2:
		return 2
	case 3:
		return 3
	}
	return 0
}

// hueKey ordena como estante arrumada por cor: pretos, vermelho → violeta, brancos.
func hueKey(c Color) float64 {
	r, g, b := rgb(c)
	mx, mn := float64(max(r, g, b)), float64(min(r, g, b))
	l := luma(c)
	sat := 0.0
	if mx > 0 {
		sat = (mx - mn) / mx
	}
	switch {
	case l < 0.14 || sat < 0.22 && l < 0.4:
		return l
	case sat < 0.22:
		return 10 + l
	}
	d, h := mx-mn, 0.0
	switch mx {
	case float64(r):
		h = math.Mod((float64(g)-float64(b))/d+6, 6)
	case float64(g):
		h = (float64(b)-float64(r))/d + 2
	default:
		h = (float64(r)-float64(g))/d + 4
	}
	return 1 + math.Mod(h/6+0.05, 1)
}

// faceOut: favorito e livro aberto ficam de frente, mostrando a capa.
func (a *App) faceOut(b *Book) bool {
	if _, photo := a.pics[b.Path]; photo { // deu o trabalho de fotografar, então mostra
		return false
	}
	return b.Rating >= 5 || b.Status == Lendo
}

type slot struct{ i, x, w int }

func (a *App) layout(l []*Book, h, x0, end int) (rows [][]slot, height []int) {
	var row []slot
	x := x0
	for i, b := range l {
		w, gap := a.spineCells(b, a.spineH(b, h)), spacing(b)
		if a.faceOut(b) {
			w, _ = a.faceSize(b, h-1)
			gap = 2
			if i > 0 && !a.faceOut(l[i-1]) {
				x += 2
			}
		}
		if x+w > end && len(row) > 0 {
			rows = append(rows, row)
			row, x = nil, x0
		}
		row = append(row, slot{i, x, w})
		x += w + gap
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return rows, nil
}

func (a *App) drawSpines(l []*Book) {
	s, th := a.s, a.th
	avail := s.H - 10
	rows := max(1, avail/13)
	h := min(14, avail/rows-3)
	lines, _ := a.layout(l, h, 5, s.W-5)
	a.lay = lines
	cur := 0
	for r, ln := range lines {
		if a.sel >= ln[0].i {
			cur = r
		}
	}
	a.perRow = max(1, len(lines[0]))
	a.perPage = a.perRow * rows
	a.top = max(0, min(a.top, cur, max(0, len(lines)-rows)))
	if cur >= a.top+rows {
		a.top = cur - rows + 1
	}
	for r := 0; r < rows && a.top+r < len(lines); r++ {
		yb := 6 + r*(h+3) + h
		for _, t := range lines[a.top+r] {
			b, i := l[t.i], t.i
			if a.faceOut(b) {
				_, fh := a.faceSize(b, h-1)
				a.drawFace(b, t.x, yb, t.w, fh, i == a.sel)
			} else {
				a.drawSpine(b, t.x, yb, t.w, h, i == a.sel)
			}
			a.hitAt(t.x, yb-h, t.w, h+1, func() {
				if a.sel == i {
					a.open(b)
				}
				a.sel = i
			})
		}
		a.board(3, yb+1, s.W-6)
	}
	b := l[a.sel]
	y := s.H - 3
	n := s.Text(4, y, s.W/2, b.Title, Style{th.Ink, Keep, Bold})
	info := statusLabel[b.Status]
	if b.Status == Lendo && b.Pages > 0 {
		info = fmt.Sprintf("página %d de %d", b.Page, b.Pages)
	} else if b.Rating > 0 {
		info = stars(b.Rating)
	}
	s.Text(4+n+2, y, s.W-n-10, meta(b.Author, info), Style{th.Soft, Keep, 0})
	if len(lines) > rows {
		s.Right(s.W-3, y, 20, fmt.Sprintf("prateleira %d de %d", cur+1, len(lines)), Style{th.Faint, Keep, 0})
	}
}

// drawFace põe o livro de frente na prateleira.
func (a *App) drawFace(b *Book, x, yb, w, h int, sel bool) {
	if sel {
		yb--
		a.lifted(x, yb+1, w)
	}
	a.drawCover(b, a.cover(b), x, yb-h+1, w, h)
}

// lifted: sombra e filete embaixo do livro que saiu do lugar.
func (a *App) lifted(x, y, w int) {
	for i := 0; i < w; i++ {
		a.s.put(x+i, y, "▄", Style{a.th.Accent, mix(a.th.Bg, 0, 0.16), 0})
	}
}

// moveRow sobe ou desce de prateleira, caindo no livro mais perto na vertical.
func (a *App) moveRow(d int) {
	for r, ln := range a.lay {
		for _, t := range ln {
			if t.i != a.sel {
				continue
			}
			if r+d < 0 || r+d >= len(a.lay) {
				return
			}
			c, best := t.x*2+t.w, 1<<30
			for _, u := range a.lay[r+d] {
				if q := u.x*2 + u.w - c; max(q, -q) < best {
					best, a.sel = max(q, -q), u.i
				}
			}
			return
		}
	}
}

// board: tábua fina e escura com dois suportes.
func (a *App) board(x, y, w int) {
	wood := Color(0x3A2417)
	if a.th.Dark {
		wood = mix(a.th.Bg, 0x9A6A44, 0.55)
	}
	a.s.Text(x, y, w, strings.Repeat("▀", w), Style{wood, mix(a.th.Bg, 0, 0.07), 0})
	if y+1 < a.s.H-1 && w > 30 { // mão-francesa em degraus, colada na tábua
		for _, q := range [][2]int{{x + w/12, 1}, {x + w - 1 - w/12, -1}} {
			for i := 0; i < 3; i++ {
				a.s.put(q[0]+i*q[1], y, "█", Style{wood, wood, 0})
			}
			a.s.put(q[0]+q[1], y+1, "▀", Style{wood, Keep, 0})
			a.s.put(q[0]+2*q[1], y+1, "█", Style{wood, Keep, 0})
		}
	}
}

// arrange é a ordem da vista de lombadas: as de lado primeiro, as de frente no fim.
func (a *App) arrange(l []*Book) {
	sort.SliceStable(l, func(i, j int) bool { return !a.faceOut(l[i]) && a.faceOut(l[j]) })
}

// askSpine: a foto da lombada desse livro, pelo celular ou de um arquivo.
func (a *App) askSpine(b *Book) {
	a.modal = &Modal{title: "lombada de " + b.Title, items: []item{
		{"fotografar com o celular", func() { a.openCamera(b) }},
		{"usar foto que já tá no PC (caminho ou link)", func() { a.askSpineFile(b) }},
	}}
	if p, ok := a.pics[b.Path]; ok {
		a.modal.items[0].label = "refazer com o celular"
		a.modal.items = append(a.modal.items, item{"tirar a foto e voltar pra desenhada", func() {
			a.do(a.vault.PutPic(b, p.path, "", nil), "tirei. u traz de volta")
		}})
	}
}

func (a *App) askSpineFile(b *Book) {
	a.modal = &Modal{title: "foto da lombada de " + b.Title, hint: "caminho ou link da foto, já recortada na lombada. também dá pra jogar a foto em " + a.cfg.Pasta + "/lombadas com o nome do livro", input: true, ok: func(t string) {
		if t == "" {
			return
		}
		src := t
		if !isLink(t) {
			c := *b
			c.Cover = strings.Trim(t, `"'`)
			if src = a.vault.coverSrc(&c); src == "" {
				src = cleanPath(t)
			}
		}
		a.say("pegando a foto")
		go func() {
			d, err := a.imgs.JPEG(src)
			a.events <- func() {
				if err != nil {
					a.fail(err)
					return
				}
				if err := a.savePic(b, d); err != nil {
					a.fail(err)
					return
				}
				a.say("lombada de verdade, que chique")
			}
		}()
	}}
}
