package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Rendered é uma capa pronta num tamanho: meio-blocos sempre, sequência gráfica se o terminal aguentar.
type Rendered struct {
	half []Color // w * (h*2)
	seq  string
	tint Color
	id   string
}

type imgEvent struct{}

// Images carrega, reduz e codifica capas fora da thread da interface.
type Images struct {
	mu      sync.Mutex
	dir     string
	vars    map[varKey]*Rendered
	order   []varKey
	pending map[string]bool
	failed  map[string]time.Time
	tint    map[string]Color
	same    map[string]string // capa salva na vault -> link de onde ela veio
	disk    string
	ratio   map[pic]float64
	aspect  map[string]float64 // largura/altura de cada capa
	base    map[string]*image.RGBA
	baseOrd []string
	jobs    chan func()
	notify  func()
}

func NewImages(dir string, notify func()) *Images {
	os.MkdirAll(dir, 0o755)
	im := &Images{dir: dir, vars: map[varKey]*Rendered{}, pending: map[string]bool{}, failed: map[string]time.Time{},
		tint: map[string]Color{}, same: map[string]string{}, ratio: map[pic]float64{}, aspect: map[string]float64{}, disk: filepath.Join(filepath.Dir(dir), "prontas"), base: map[string]*image.RGBA{}, jobs: make(chan func(), 4096), notify: notify}
	os.MkdirAll(im.disk, 0o755)
	go im.prune()
	for i := 0; i < max(2, min(6, runtime.NumCPU()-1)); i++ {
		go func() {
			for f := range im.jobs {
				f()
			}
		}()
	}
	return im
}

func (im *Images) submit(id string, f func() error, src string) {
	if im.pending[id] {
		return
	}
	if t, bad := im.failed[src]; bad && time.Since(t) < 2*time.Minute {
		return
	}
	job := func() {
		err := func() (err error) {
			defer func() { // imagem corrompida não pode derrubar o app
				if r := recover(); r != nil {
					err = fmt.Errorf("capa quebrada: %v", r)
				}
			}()
			return f()
		}()
		im.mu.Lock()
		delete(im.pending, id)
		if err != nil {
			im.failed[src] = time.Now()
		}
		im.mu.Unlock()
		im.notify()
	}
	select {
	case im.jobs <- job:
		im.pending[id] = true
	default:
	}
}

// Alias diz que a cópia salva na vault é a mesma imagem do link: nada pisca na troca.
func (im *Images) Alias(local, from string) {
	im.mu.Lock()
	im.same[local] = from
	im.mu.Unlock()
}

func (im *Images) real(src string) string {
	if s, ok := im.same[src]; ok {
		return s
	}
	return src
}

// Get devolve a capa se já estiver pronta; senão pede e devolve nil.
func (im *Images) Get(src string, w, h, cw, ch int, proto string) (*Rendered, string) {
	if src == "" || proto == "nada" {
		return nil, ""
	}
	im.mu.Lock()
	defer im.mu.Unlock()
	src = im.real(src)
	size := [4]int{w, h, cw, ch}
	k := varKey{src, size, proto}
	if v := im.vars[k]; v != nil {
		return v, v.id
	}
	im.submit(k.String(), func() error {
		r := im.stored(k)
		if r == nil {
			img, err := im.load(src)
			if err != nil {
				return err
			}
			r = render(img, w, h, cw, ch, proto)
			im.mu.Lock()
			r.tint = im.tint[src]
			im.mu.Unlock()
			im.store(k, r)
		}
		r.id = k.String()
		im.mu.Lock()
		im.tint[src] = r.tint
		im.mu.Unlock()
		im.keepVar(k, r)
		return nil
	}, src)
	return nil, ""
}

func (im *Images) keepVar(k varKey, r *Rendered) {
	im.mu.Lock()
	defer im.mu.Unlock()
	im.vars[k] = r
	im.order = append(im.order, k)
	if len(im.order) > 480 {
		delete(im.vars, im.order[0])
		im.order = im.order[1:]
	}
}

type varKey struct {
	src   string
	size  [4]int
	proto string
}

func (k varKey) String() string {
	return fmt.Sprintf("%s|%v|%s", k.src, k.size, k.proto)
}

// Ratio é largura/altura da foto em pé. Lê só o cabeçalho, uma vez por versão do arquivo.
func (im *Images) Ratio(p pic) float64 {
	im.mu.Lock()
	defer im.mu.Unlock()
	if r, ok := im.ratio[p]; ok {
		return r
	}
	r := 0.0
	if d, err := readCapped(p.path); err == nil {
		if c, _, err := image.DecodeConfig(bytes.NewReader(d)); err == nil && c.Width > 0 && c.Height > 0 {
			r = float64(min(c.Width, c.Height)) / float64(max(c.Width, c.Height))
		}
	}
	im.ratio[p] = r
	return r
}

// Aspect é largura/altura da capa, ou 0 enquanto não sabe. Do que já tá em disco lê só o cabeçalho.
func (im *Images) Aspect(src string) float64 {
	if src == "" {
		return 0
	}
	im.mu.Lock()
	defer im.mu.Unlock()
	src = im.real(src)
	if r, ok := im.aspect[src]; ok {
		return r
	}
	im.submit("forma|"+src, func() error {
		r := headAspect(im.local(src))
		if r == 0 {
			_, err := im.load(src) // já anota a forma
			return err
		}
		im.mu.Lock()
		im.aspect[src] = r
		im.mu.Unlock()
		return nil
	}, src)
	return 0
}

func headAspect(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	d, _ := io.ReadAll(io.LimitReader(f, 128<<10))
	c, _, err := image.DecodeConfig(bytes.NewReader(d))
	if err != nil || c.Width < 20 || c.Height < 20 {
		return 0
	}
	if o := orientation(d); o == 6 || o == 8 {
		c.Width, c.Height = c.Height, c.Width
	}
	return float64(c.Width) / float64(c.Height)
}

// local é onde a imagem mora no disco: ela mesma, ou a cópia do link.
func (im *Images) local(src string) string {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		h := sha1.Sum([]byte(src))
		return filepath.Join(im.dir, hex.EncodeToString(h[:])+".jpg")
	}
	return src
}

// Forget esquece uma imagem que foi trocada no disco.
func (im *Images) Forget(path string) {
	im.mu.Lock()
	defer im.mu.Unlock()
	delete(im.base, path)
	delete(im.tint, path)
	delete(im.aspect, path)
	delete(im.failed, path)
}

// Refresh esquece o que veio de arquivo da vault, pra pegar capa trocada por fora.
func (im *Images) Refresh() {
	im.mu.Lock()
	defer im.mu.Unlock()
	clear(im.same)
	for k := range im.aspect {
		if !isLink(k) {
			delete(im.aspect, k)
			delete(im.base, k)
			delete(im.tint, k)
		}
	}
	for k := range im.vars {
		if !isLink(k.src) {
			delete(im.vars, k)
		}
	}
	clear(im.failed)
}

// Colors conta quantas cores já se sabe, pra ordenação por cor se refazer quando chega mais.
func (im *Images) Colors() int {
	im.mu.Lock()
	defer im.mu.Unlock()
	return len(im.tint)
}

// ---- capas prontas em disco: abrir o app de novo não recalcula nada ----

const storeMagic = "LMB3"

func (im *Images) file(k varKey) string {
	id := k.String()
	if !isLink(k.src) {
		if st, err := os.Stat(k.src); err == nil {
			id += fmt.Sprintf("|%d|%d", st.ModTime().UnixNano(), st.Size())
		}
	}
	h := sha1.Sum([]byte(id))
	return filepath.Join(im.disk, hex.EncodeToString(h[:12]))
}

func (im *Images) store(k varKey, r *Rendered) {
	b := make([]byte, 0, 16+len(r.half)*3+len(r.seq))
	b = append(b, storeMagic...)
	b = binary.LittleEndian.AppendUint32(b, uint32(r.tint))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(r.half)))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(r.seq)))
	for _, c := range r.half {
		b = append(b, byte(c>>16), byte(c>>8), byte(c))
	}
	b = append(b, r.seq...)
	writeAtomic(im.file(k), b)
}

func (im *Images) stored(k varKey) *Rendered {
	b, err := os.ReadFile(im.file(k))
	if err != nil || len(b) < 16 || string(b[:4]) != storeMagic {
		return nil
	}
	u := func(i int) int { return int(binary.LittleEndian.Uint32(b[i:])) }
	n, m := u(8), u(12)
	if n != k.size[0]*k.size[1]*2 || len(b) != 16+n*3+m {
		return nil
	}
	r := &Rendered{tint: Color(u(4)), half: make([]Color, n), seq: string(b[16+n*3:])}
	for i := range r.half {
		p := b[16+i*3:]
		r.half[i] = mk(int(p[0]), int(p[1]), int(p[2]))
	}
	return r
}

// prune segura o cache em uns 60 MB, jogando fora o mais velho.
func (im *Images) prune() {
	es, _ := os.ReadDir(im.disk)
	type f struct {
		p string
		t time.Time
		n int64
	}
	var l []f
	tot := int64(0)
	for _, e := range es {
		if i, err := e.Info(); err == nil && !e.IsDir() {
			l = append(l, f{filepath.Join(im.disk, e.Name()), i.ModTime(), i.Size()})
			tot += i.Size()
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].t.Before(l[j].t) })
	for _, x := range l {
		if tot < 60<<20 {
			break
		}
		os.Remove(x.p)
		tot -= x.n
	}
}

func (im *Images) Failed(src string) bool {
	im.mu.Lock()
	defer im.mu.Unlock()
	_, bad := im.failed[im.real(src)]
	return bad
}

// Tint é a cor da lombada, tirada da capa.
func (im *Images) Tint(src string) (Color, bool) {
	if src == "" {
		return 0, false
	}
	im.mu.Lock()
	defer im.mu.Unlock()
	src = im.real(src)
	if c, ok := im.tint[src]; ok {
		return c, true
	}
	im.submit("tint|"+src, func() error {
		k := varKey{src: src, proto: "cor"}
		if r := im.stored(k); r != nil {
			im.mu.Lock()
			im.tint[src] = r.tint
			im.mu.Unlock()
			return nil
		}
		if _, err := im.load(src); err != nil {
			return err
		}
		im.mu.Lock()
		t := im.tint[src]
		im.mu.Unlock()
		im.store(k, &Rendered{tint: t})
		return nil
	}, src)
	return 0, false
}

// Save grava uma cópia leve da capa, pra ir no backup da vault.
func (im *Images) Save(src, to string) error {
	d, err := im.JPEG(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return writeAtomic(to, d)
}

func (im *Images) JPEG(src string) ([]byte, error) {
	img, err := im.load(src)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 88})
	return b.Bytes(), err
}

const maxImageBytes = 15 << 20

func (im *Images) load(src string) (*image.RGBA, error) {
	im.mu.Lock()
	if b := im.base[src]; b != nil {
		im.mu.Unlock()
		return b, nil
	}
	im.mu.Unlock()
	remote := strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://")
	path := im.local(src)
	data, err := readCapped(path)
	fresh := false
	if err != nil && remote {
		data, err = fetchImage(src)
		fresh = true
	}
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 20 || cfg.Height < 20 { // o Open Library devolve 1x1 quando não tem capa
		return nil, errors.New("sem capa")
	}
	if cfg.Width*cfg.Height > 60_000_000 {
		return nil, errors.New("capa gigante demais")
	}
	raw, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := raw.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > 480 {
		w, h = 480, max(1, h*480/w)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(img, img.Bounds(), raw, b, draw.Over, nil)
	if fresh {
		var out bytes.Buffer
		if jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}) == nil {
			writeAtomic(path, out.Bytes())
		}
	}
	if o := orientation(data); o > 1 {
		img = turn(img, o)
	}
	t := tintOf(img)
	im.mu.Lock()
	im.tint[src] = t
	im.aspect[src] = float64(img.Bounds().Dx()) / float64(img.Bounds().Dy())
	im.base[src] = img
	im.baseOrd = append(im.baseOrd, src)
	if len(im.baseOrd) > 32 {
		delete(im.base, im.baseOrd[0])
		im.baseOrd = im.baseOrd[1:]
	}
	im.mu.Unlock()
	return img, nil
}

func readCapped(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxImageBytes))
}

func fetchImage(u string) ([]byte, error) {
	d, err := getImage(u)
	if err != nil && strings.Contains(u, "/600x600") { // tamanho original que a Apple anuncia
		return getImage(strings.Replace(u, "/600x600", "/100x100", 1))
	}
	return d, err
}

func getImage(u string) ([]byte, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("http %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, maxImageBytes))
}

// tintOf acha a cor de fundo da capa, que é a cor que a lombada teria.
func tintOf(m *image.RGBA) Color {
	type acc struct{ r, g, b, w float64 }
	bins := map[int]*acc{}
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 4 {
		for x := b.Min.X; x < b.Max.X; x += 4 {
			i := m.PixOffset(x, y)
			r, g, bl := float64(m.Pix[i]), float64(m.Pix[i+1]), float64(m.Pix[i+2])
			mx, mn := max(r, g, bl), min(r, g, bl)
			w := 0.55 + 0.6*(mx-mn)/255 // a cor que mais ocupa a capa, com um empurrão pras vivas
			k := int(r)/52*100 + int(g)/52*10 + int(bl)/52
			a := bins[k]
			if a == nil {
				a = &acc{}
				bins[k] = a
			}
			a.r += r * w
			a.g += g * w
			a.b += bl * w
			a.w += w
		}
	}
	best := &acc{w: 0}
	bk := -1
	for k, a := range bins {
		if a.w > best.w || a.w == best.w && k < bk {
			best, bk = a, k
		}
	}
	if best.w == 0 {
		return 0x808080
	}
	return mk(int(best.r/best.w), int(best.g/best.w), int(best.b/best.w))
}

// fit corta no centro pra preencher w×h.
func fit(m *image.RGBA, w, h int) *image.RGBA {
	b := m.Bounds()
	sw, sh := b.Dx(), b.Dy()
	r := b
	if sw*h > sh*w {
		nw := max(1, sh*w/h)
		r.Min.X += (sw - nw) / 2
		r.Max.X = r.Min.X + nw
	} else {
		nh := max(1, sw*h/w)
		r.Min.Y += (sh - nh) / 2
		r.Max.Y = r.Min.Y + nh
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), m, r, draw.Src, nil)
	return out
}

func render(m *image.RGBA, w, h, cw, ch int, proto string) *Rendered {
	small := fit(m, w, h*2)
	r := &Rendered{half: make([]Color, w*h*2)}
	for i := range r.half {
		p := small.Pix[i*4:]
		r.half[i] = mk(int(p[0]), int(p[1]), int(p[2]))
	}
	switch proto {
	case "sixel":
		full := fit(m, w*cw, h*ch)
		r.seq = sixel(full, h*ch/6*6)
	case "kitty":
		r.seq = kittySeq(fit(m, w*cw, h*ch), w, h)
	}
	return r
}

func kittySeq(m *image.RGBA, cols, rows int) string {
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	raw := make([]byte, 0, w*h*3)
	for i := 0; i < len(m.Pix); i += 4 {
		raw = append(raw, m.Pix[i], m.Pix[i+1], m.Pix[i+2])
	}
	data := base64.StdEncoding.EncodeToString(raw)
	var b strings.Builder
	for first := true; len(data) > 0; first = false {
		n := min(4096, len(data))
		more := 0
		if n < len(data) {
			more = 1
		}
		if first {
			fmt.Fprintf(&b, "\x1b_Ga=T,f=24,i=0,s=%d,v=%d,c=%d,r=%d,C=1,q=2,m=%d;", w, h, cols, rows, more)
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d,q=2;", more)
		}
		b.WriteString(data[:n])
		b.WriteString("\x1b\\")
		data = data[n:]
	}
	return b.String()
}

// ---- sixel ----

type box struct {
	idx    []int
	n      int
	lo, hi [3]int
}

// palette: corte mediano num histograma de 15 bits.
func palette(m *image.RGBA, h, want int) ([][3]int, []uint8) {
	hist := make([]int, 1<<15)
	w := m.Bounds().Dx()
	for i := 0; i < w*h*4; i += 4 {
		hist[int(m.Pix[i])>>3<<10|int(m.Pix[i+1])>>3<<5|int(m.Pix[i+2])>>3]++
	}
	ch := func(c, k int) int { return c >> (10 - 5*k) & 31 }
	mkbox := func(idx []int) box {
		b := box{idx: idx, lo: [3]int{31, 31, 31}}
		for _, c := range idx {
			b.n += hist[c]
			for k := 0; k < 3; k++ {
				b.lo[k], b.hi[k] = min(b.lo[k], ch(c, k)), max(b.hi[k], ch(c, k))
			}
		}
		return b
	}
	var all []int
	for c, n := range hist {
		if n > 0 {
			all = append(all, c)
		}
	}
	boxes := []box{mkbox(all)}
	for len(boxes) < want {
		bi, bs, bk := -1, 0.0, 0
		for i, b := range boxes {
			for k := 0; k < 3; k++ {
				if d := b.hi[k] - b.lo[k]; d > 0 {
					if sc := float64(d*d) * float64(b.n); sc > bs {
						bi, bs, bk = i, sc, k
					}
				}
			}
		}
		if bi < 0 {
			break
		}
		b := boxes[bi]
		sort.Slice(b.idx, func(i, j int) bool { return ch(b.idx[i], bk) < ch(b.idx[j], bk) })
		acc, cut := 0, 1
		for i, c := range b.idx[:len(b.idx)-1] {
			acc += hist[c]
			cut = i + 1
			if acc*2 >= b.n {
				break
			}
		}
		boxes[bi] = mkbox(b.idx[:cut])
		boxes = append(boxes, mkbox(b.idx[cut:]))
	}
	pal := make([][3]int, len(boxes))
	for i, b := range boxes {
		for _, c := range b.idx {
			for k := 0; k < 3; k++ {
				pal[i][k] += (ch(c, k)*8 + 4) * hist[c]
			}
		}
		for k := 0; k < 3; k++ {
			pal[i][k] /= max(1, b.n)
		}
	}
	return pal, nil
}

func sixel(m *image.RGBA, h int) string {
	w := m.Bounds().Dx()
	pal, _ := palette(m, h, 255)
	lut := make([]int16, 1<<15)
	for i := range lut {
		lut[i] = -1
	}
	near := func(r, g, b int) int {
		k := r>>3<<10 | g>>3<<5 | b>>3
		if lut[k] >= 0 {
			return int(lut[k])
		}
		best, bd := 0, 1<<30
		for i, p := range pal {
			dr, dg, db := p[0]-r, p[1]-g, p[2]-b
			if d := 2*dr*dr + 4*dg*dg + 3*db*db; d < bd {
				best, bd = i, d
			}
		}
		lut[k] = int16(best)
		return best
	}
	// Floyd–Steinberg a 3/4 da força: tira o banding sem virar areia
	px := make([]uint8, w*h)
	errs := [2][]int{make([]int, (w+2)*3), make([]int, (w+2)*3)}
	clamp := func(v int) int { return max(0, min(255, v)) }
	for y := 0; y < h; y++ {
		cur, nxt := errs[y&1], errs[1-y&1]
		clear(nxt)
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			e := (x + 1) * 3
			var v [3]int
			for k := 0; k < 3; k++ {
				v[k] = clamp(int(m.Pix[i+k]) + cur[e+k]*3/64)
			}
			c := near(v[0], v[1], v[2])
			px[y*w+x] = uint8(c)
			for k := 0; k < 3; k++ {
				d := v[k] - pal[c][k]
				cur[e+3+k] += d * 7
				nxt[e-3+k] += d * 3
				nxt[e+k] += d * 5
				nxt[e+3+k] += d
			}
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "\x1bP0;1;0q\"1;1;%d;%d", w, h)
	for i, p := range pal {
		fmt.Fprintf(&b, "#%d;2;%d;%d;%d", i, (p[0]*100+127)/255, (p[1]*100+127)/255, (p[2]*100+127)/255)
	}
	rows := make([][]uint8, len(pal))
	for y := 0; y < h; y += 6 {
		var used []int
		for dy := 0; dy < 6 && y+dy < h; dy++ {
			for x := 0; x < w; x++ {
				c := px[(y+dy)*w+x]
				if rows[c] == nil {
					rows[c] = make([]uint8, w)
					used = append(used, int(c))
				}
				rows[c][x] |= 1 << dy
			}
		}
		for n, c := range used {
			if n > 0 {
				b.WriteByte('$')
			}
			fmt.Fprintf(&b, "#%d", c)
			row := rows[c]
			end := w
			for end > 0 && row[end-1] == 0 {
				end--
			}
			for x := 0; x < end; {
				run := 1
				for x+run < end && row[x+run] == row[x] {
					run++
				}
				if run > 3 {
					fmt.Fprintf(&b, "!%d%c", run, row[x]+63)
				} else {
					for k := 0; k < run; k++ {
						b.WriteByte(row[x] + 63)
					}
				}
				x += run
			}
			rows[c] = nil
		}
		b.WriteByte('-')
	}
	b.WriteString("\x1b\\")
	return b.String()
}
