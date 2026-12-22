// buk: estante de livros no terminal, com as notas morando na vault do Obsidian.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"
)

const usage = `buk: sua estante no terminal, guardada na vault do Obsidian

  buk                    abre a estante
  buk add "dom casmurro" abre já procurando
  buk p 78               marca a página do que você tá lendo (+15 e 40%% também)
  buk status             uma linha, boa pra pôr no prompt
  buk instala            guarda o programa num canto fixo, aí é só digitar buk 
  buk atualiza           baixa a última versão do GitHub
  buk fotos              vira scanner: fotografa as lombadas com o celular
  buk importa [arq.csv]  traz a estante do Goodreads ou Libib (sem arquivo, procura em Downloads)
  buk testa 978...       mostra o que cada base de livros respondeu
  buk json               tudo em JSON, pra outros projetos
  buk demo               passeio com livros de mentirinha, não toca na vault

  config: %s
`

func main() {
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 {
		cmd = strings.TrimLeft(args[0], "-")
	}
	if os.Getenv("BUK_CONFIG") == "" {
		if d := confDir(); filepath.Base(d) == "buk" {
			moveIn(filepath.Join(filepath.Dir(d), "lombada"), d)
		}
		if d := cacheDir(); filepath.Base(d) == "buk" {
			moveIn(filepath.Join(filepath.Dir(d), "lombada"), d)
		}
	}
	cfg := loadConfig()
	var err error
	switch cmd {
	case "instala", "install":
		err = cmdInstall()
	case "atualiza", "update":
		err = cmdUpdate()
	case "", "add", "demo", "fotos":
		err = tui(cfg, cmd, strings.Join(args[min(1, len(args)):], " "))
	case "p", "status", "json":
		err = quick(cfg, cmd, args[1:])
	case "importa", "import", "importar":
		err = importCmd(cfg, args[1:])
	case "testa", "diag":
		diag(strings.Join(args[1:], " "))
	case "version", "v":
		fmt.Println("buk", version)
	case "help", "h", "ajuda":
		fmt.Printf(usage, filepath.Join(confDir(), "config.json"))
	default:
		fmt.Fprintf(os.Stderr, "não conheço %q\n\n", args[0])
		fmt.Fprintf(os.Stderr, usage, filepath.Join(confDir(), "config.json"))
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "buk:", err)
		os.Exit(1)
	}
}

// moveIn traz ajustes e cache de quando o app se chamava lombada.
func moveIn(old, now string) {
	if _, err := os.Stat(now); err == nil {
		return
	}
	if _, err := os.Stat(old); err != nil || os.Rename(old, now) == nil {
		return
	}
	if d, err := os.ReadFile(filepath.Join(old, "config.json")); err == nil { // pasta em uso: leva só o que importa
		if os.MkdirAll(now, 0o755) == nil {
			writeAtomic(filepath.Join(now, "config.json"), d)
		}
	}
}

func quick(cfg Config, cmd string, args []string) error {
	if cfg.Vault == "" {
		return fmt.Errorf("abre o buk uma vez sem argumento pra escolher a vault")
	}
	a := newApp(cfg)
	a.vault = NewVault(cfg.Vault, cfg.Pasta)
	a.vault.UseIndex(cacheDir())
	books, _, err := a.vault.Scan(true)
	if err != nil {
		return err
	}
	a.apply(books)
	b := a.current()
	switch cmd {
	case "json":
		type out struct {
			Titulo, Autor, Status, Capa, Nota string
			Pagina, Paginas                   int
			Estrelas                          float64
		}
		l := []out{}
		for _, b := range a.books {
			l = append(l, out{b.Title, b.Author, b.Status, a.vault.CoverSrc(b), b.Path, b.Page, b.Pages, b.Rating})
		}
		var cur *string
		if b != nil {
			cur = &b.Title
		}
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		e.SetEscapeHTML(false)
		return e.Encode(map[string]any{"lendo": cur, "hoje": a.st.Pages[today()], "meta": cfg.MetaDia,
			"sequencia": a.st.Streak, "lidos_12_meses": len(a.st.Shelf), "livros": l})
	case "p":
		if b == nil {
			return fmt.Errorf("você não tá lendo nada agora")
		}
		if len(args) == 0 {
			return fmt.Errorf("faltou a página: buk p 78")
		}
		p, ok := parsePage(args[0], b)
		if !ok {
			return fmt.Errorf("%q não é página", args[0])
		}
		done, err := a.vault.MarkPage(b, p, 0)
		if err != nil {
			return err
		}
		if done {
			fmt.Printf("ACABOU %s! abre o buk e dá uma nota\n", b.Title)
			return nil
		}
		books, _, _ = a.vault.Scan(false)
		a.apply(books)
		b = a.book(b.Path)
	}
	if b == nil {
		fmt.Println("nada aberto agora")
		return nil
	}
	pg := fmt.Sprintf("p. %d", b.Page)
	if b.Pages > 0 {
		pg = fmt.Sprintf("%d/%d (%d%%)", b.Page, b.Pages, int(b.Pct()*100))
	}
	fmt.Printf("%s %s, hoje %d/%d\n", b.Title, pg, a.st.Pages[today()], cfg.MetaDia)
	return nil
}

func tui(cfg Config, cmd, arg string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("isso aqui precisa de um terminal de verdade")
	}
	a := newApp(cfg)
	if cmd == "demo" {
		dir, err := makeDemo()
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		a.demo = true
		a.cfg.Vault, a.cfg.Pasta = dir, "Livros"
	}
	wake := func() { a.post(imgEvent{}) }
	a.imgs = NewImages(filepath.Join(cacheDir(), "capas"), wake)
	a.auto = NewAutoCover(cacheDir(), wake)
	a.keep = make(chan keepJob, 1024)
	go a.keeper()
	a.s = NewScreen(func(b []byte) { os.Stdout.Write(b) })

	restore, err := enterRaw()
	if err != nil {
		return err
	}
	os.Stdout.WriteString("\x1b[?1049h\x1b[?25l\x1b[?2004h\x1b[?1000h\x1b[?1006h\x1b]0;buk\x07" +
		"\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[16t\x1b[c")
	leave := func() {
		if a.s.proto == "kitty" {
			os.Stdout.WriteString("\x1b_Ga=d,d=A,q=2\x1b\\")
		}
		os.Stdout.WriteString("\x1b[0m\x1b[?1006l\x1b[?1000l\x1b[?2004l\x1b[?25h\x1b[?1049l")
		restore()
	}
	defer func() { // pânico nenhum deixa o terminal cagado
		leave()
		if r := recover(); r != nil {
			panic(r)
		}
	}()

	size := func() (int, int) {
		w, h, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil || w <= 0 || h <= 0 {
			return 80, 24
		}
		return w, h
	}
	w, h := size()
	a.s.Resize(w, h)
	if a.cfg.Vault != "" {
		if _, err := os.Stat(a.cfg.Vault); err != nil {
			a.say("a vault sumiu de %s", a.cfg.Vault)
			a.setup()
		} else {
			a.openVault()
			if cmd == "add" {
				a.startSearch(arg)
			}
			if cmd == "fotos" {
				a.openCamera(nil)
			}
		}
	} else {
		a.setup()
	}
	go readKeys(os.Stdin.Read, a.events)
	go a.watch()
	go func() { // funciona igual no Windows e no Linux, sem sinal
		for {
			time.Sleep(200 * time.Millisecond)
			if nw, nh := size(); nw != w || nh != h {
				w, h = nw, nh
				a.events <- resizeEvent{w, h}
			}
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	day := today()
	for !a.quit {
		a.s.proto = a.proto()
		a.draw()
		lit := a.toast != "" // tem aviso na tela pra apagar depois
		for waiting := true; waiting; {
			var spin <-chan time.Time
			if a.busy() {
				spin = time.After(90 * time.Millisecond)
			}
			waiting = false
			select {
			case e := <-a.events:
				a.handle(e)
			case <-spin:
				a.frame++
			case <-tick.C: // parado, não desenha nada
				gone := lit && time.Since(a.toastAt) >= toastFor
				waiting = a.timing == "" && !gone && day == today()
				day = today()
			}
		}
		for more := true; more && !a.quit; { // junta o que acumulou num quadro só
			select {
			case e := <-a.events:
				a.handle(e)
			default:
				more = false
			}
		}
	}
	return nil
}
