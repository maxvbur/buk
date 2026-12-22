package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/image/draw"
)

//go:embed camera.html
var cameraPage []byte

// camera é um servidorzinho que só existe enquanto a tela da câmera tá aberta.
// Só responde na rede de casa e só pra quem tem o endereço secreto do QR.
type camera struct {
	srv   *http.Server
	port  int
	token string
	ips   []string
	ip    int
	qr    [][]bool
	got   []string
}

type camBook struct {
	ID    string `json:"id"`
	Title string `json:"t"`
	By    string `json:"a"`
	OK    bool   `json:"ok"`
	Now   bool   `json:"now,omitempty"` // a página abre nesse
}

func camID(p string) string { return fmt.Sprintf("%06x%04x", imgID(p), len(p)) }

func (c *camera) url() string {
	return fmt.Sprintf("http://%s:%d/%s/", c.ips[c.ip], c.port, c.token)
}

func (c *camera) aim(i int) {
	c.ip = i % len(c.ips)
	c.qr = nil
	if q, err := qrcode.New(c.url(), qrcode.Low); err == nil {
		q.DisableBorder = true
		c.qr = q.Bitmap()
	}
}

// homeIPs lista os endereços deste PC na rede local, o mais provável primeiro.
func homeIPs() []string {
	if v := os.Getenv("LOMBADA_IP"); v != "" { // só pra teste
		return strings.Split(v, ",")
	}
	main := ""
	if c, err := net.Dial("udp", "192.0.2.1:9"); err == nil { // UDP não manda nada, só revela a rota
		main = c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
	}
	type ip struct {
		s     string
		score int
	}
	var l []ip
	ifs, _ := net.Interfaces()
	for _, f := range ifs {
		if f.Flags&net.FlagUp == 0 || f.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := f.Addrs()
		for _, a := range as {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			s := 0
			if n.IP.String() == main {
				s += 4
			}
			if strings.HasPrefix(n.IP.String(), "192.168.") {
				s += 2
			}
			for _, v := range []string{"vethernet", "wsl", "docker", "virtualbox", "vmware", "hyper-v", "tailscale", "zerotier", "vpn", "tun", "br-"} {
				if strings.Contains(strings.ToLower(f.Name), v) {
					s -= 5
				}
			}
			l = append(l, ip{n.IP.String(), s})
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].score > l[j].score })
	var out []string
	for _, x := range l {
		out = append(out, x.s)
	}
	return out
}

// startCamera sobe o servidor. ask roda na thread da interface e devolve a lista; save grava a foto.
func startCamera(list func() []camBook, save func(id string, img []byte) error) (*camera, error) {
	c := &camera{ips: homeIPs()}
	if len(c.ips) == 0 {
		return nil, errors.New("esse PC não tá em rede nenhuma")
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	c.token = hex.EncodeToString(b)
	ln, err := net.Listen("tcp4", ":4877") // porta fixa: o firewall pergunta uma vez só
	if err != nil {
		if ln, err = net.Listen("tcp4", ":0"); err != nil {
			return nil, err
		}
	}
	c.port = ln.Addr().(*net.TCPAddr).Port
	c.srv = &http.Server{Handler: c.handler(list, save), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	go c.srv.Serve(ln)
	c.aim(0)
	return c, nil
}

const maxPhoto = 16 << 20

func (c *camera) handler(list func() []camBook, save func(string, []byte) error) http.Handler {
	m := http.NewServeMux()
	at := "/" + c.token + "/"
	m.HandleFunc("GET "+at+"{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(cameraPage)
	})
	m.HandleFunc("GET "+at+"livros", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		l := list()
		if l == nil {
			l = []camBook{}
		}
		json.NewEncoder(w).Encode(l)
	})
	m.HandleFunc("POST "+at+"foto", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "image/jpeg" { // barra formulário de outro site
			http.Error(w, "só aceito jpeg", http.StatusUnsupportedMediaType)
			return
		}
		d, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPhoto))
		if err != nil {
			http.Error(w, "foto grande demais", http.StatusRequestEntityTooLarge)
			return
		}
		if err := save(r.URL.Query().Get("id"), d); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; img-src blob: data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
		m.ServeHTTP(w, r)
	})
}

func (c *camera) stop() {
	x, done := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer done()
	if c.srv.Shutdown(x) != nil {
		c.srv.Close()
	}
}

// tidyPhoto confere que é imagem mesmo e devolve um JPEG de tamanho decente.
func tidyPhoto(d []byte) ([]byte, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(d))
	if err != nil || c.Width < 6 || c.Height < 30 || c.Width*c.Height > 40_000_000 {
		return nil, errors.New("isso não parece foto de lombada")
	}
	m, _, err := image.Decode(bytes.NewReader(d))
	if err != nil {
		return nil, errors.New("a foto chegou quebrada")
	}
	b := m.Bounds()
	h := min(1400, b.Dy())
	out := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*h/b.Dy()), h))
	draw.CatmullRom.Scale(out, out.Bounds(), m, b, draw.Src, nil)
	var w bytes.Buffer
	err = jpeg.Encode(&w, out, &jpeg.Options{Quality: 88})
	return w.Bytes(), err
}

// ask roda f na thread da interface e espera.
func (a *App) ask(f func()) bool {
	done := make(chan bool)
	select {
	case a.events <- func() { f(); close(done) }:
	case <-time.After(3 * time.Second):
		return false
	}
	select {
	case <-done:
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

// openCamera abre o modo câmera; com b, o celular já começa nesse livro.
func (a *App) openCamera(b *Book) {
	first := ""
	if b != nil {
		first = b.Path
	}
	list := func() (l []camBook) {
		var hid []camBook
		a.ask(func() {
			for _, b := range a.books {
				_, ok := a.pics[b.Path]
				c := camBook{camID(b.Path), b.Title, b.Author, ok, b.Path == first}
				if b.Status == Nunca {
					hid = append(hid, c)
				} else {
					l = append(l, c)
				}
			}
			l = append(l, hid...) // os que você não vai ler ficam pro fim da fila
		})
		return
	}
	save := func(id string, d []byte) error {
		jpg, err := tidyPhoto(d)
		if err != nil {
			return err
		}
		err = errors.New("o lombada não respondeu")
		a.ask(func() {
			for _, b := range a.books {
				if camID(b.Path) == id {
					if err = a.savePic(b, jpg); err == nil && a.cam != nil {
						a.cam.got = append(a.cam.got, b.Title)
					}
					return
				}
			}
			err = errors.New("esse livro sumiu da estante")
		})
		return err
	}
	c, err := startCamera(list, save)
	if err != nil {
		a.fail(err)
		return
	}
	a.cam = c
}

func (a *App) picPath(b *Book) string {
	return filepath.Join(a.vault.PicDir(), strings.TrimSuffix(filepath.Base(b.Path), filepath.Ext(b.Path))+".jpg")
}

// savePic guarda a foto da lombada; a antiga, se tinha, vai pra lixeira da vault.
func (a *App) savePic(b *Book, jpg []byte) error {
	to := a.picPath(b)
	if err := a.vault.PutPic(b, a.pics[b.Path].path, to, jpg); err != nil {
		return err
	}
	a.imgs.Forget(to)
	a.rescan()
	return nil
}

func (a *App) camKey(k Key) {
	switch k.Name {
	case "esc", "q", "enter":
		n := len(a.cam.got)
		go a.cam.stop()
		a.cam = nil
		if n > 0 {
			a.view, a.detail = vEstante, ""
			if !a.spines {
				a.mainKey(Key{Name: "v"})
			}
			a.say("%s", plural(n, "lombada de verdade na estante", "lombadas de verdade na estante"))
		}
	case "n":
		a.cam.aim(a.cam.ip + 1)
	}
}

func (a *App) drawCamera() {
	s, th, c := a.s, a.th, a.cam
	n := len(c.qr)
	w, h := n+4, (n+4+1)/2
	x, y := 4, max(1, (s.H-h)/2)
	if h > s.H-2 {
		s.Center(0, s.H/2, s.W, "aumenta a janela pra caber o QR", Style{th.Ink, Keep, Bold})
		s.Center(0, s.H/2+1, s.W, c.url(), Style{th.Soft, Keep, 0})
		a.footer("esc", "fechar")
		return
	}
	on := func(i, j int) Color { // sempre preto no branco: câmera não gosta de tema
		if i >= 2 && j >= 2 && i < n+2 && j < n+2 && c.qr[j-2][i-2] {
			return 0x000000
		}
		return 0xFFFFFF
	}
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			s.put(x+i, y+j, "▀", Style{on(i, j*2), on(i, j*2+1), 0})
		}
	}
	tx := x + w + 4
	tw := s.W - tx - 3
	if tw < 20 {
		a.footer("esc", "fechar")
		return
	}
	s.Text(tx, y+1, tw, "aponta a câmera do celular", Style{th.Ink, Keep, Bold})
	yy := y + 3
	for _, l := range wrap("Abre o link e vai fotografando. O celular acha a lombada, você ajusta os cantos se precisar, e ela cai aqui na hora.", tw) {
		s.Text(tx, yy, tw, l, Style{th.Soft, Keep, 0})
		yy++
	}
	yy++
	s.Text(tx, yy, tw, c.url(), Style{th.Faint, Keep, 0})
	yy += 2
	if len(c.got) == 0 {
		for _, l := range wrap("Mesmo Wi-Fi nos dois. Se o Windows perguntar do firewall, libera só em redes privadas. Fechou essa tela, o link morre.", tw) {
			s.Text(tx, yy, tw, l, Style{th.Faint, Keep, 0})
			yy++
		}
	} else {
		s.Text(tx, yy, tw, plural(len(c.got), "chegou", "chegaram"), Style{th.Accent, Keep, Bold})
		for i := len(c.got) - 1; i >= 0 && yy+1 < s.H-2; i-- {
			yy++
			s.Text(tx, yy, tw, c.got[i], Style{th.Ink, Keep, 0})
		}
	}
	if len(c.ips) > 1 {
		a.footer("esc", "terminei", "n", fmt.Sprintf("não abriu? outra rede (%d de %d)", c.ip+1, len(c.ips)))
	} else {
		a.footer("esc", "terminei")
	}
}
