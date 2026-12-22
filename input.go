package main

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Key é uma tecla (ou evento de mouse/resposta do terminal) já decodificada.
type Key struct {
	Name string // "up", "enter", "ctrl+c", "a", "click", "wheelup", "paste", "da1", "cell", "kitty"
	Text string
	X, Y int
}

var csiKeys = map[string]string{
	"A": "up", "B": "down", "C": "right", "D": "left", "H": "home", "F": "end", "Z": "backtab",
	"1~": "home", "4~": "end", "7~": "home", "8~": "end", "5~": "pgup", "6~": "pgdown", "3~": "delete",
}

// parseKeys consome o que der de b. O que sobra é uma sequência incompleta.
// final=true significa que não vem mais nada (ESC solto vira a tecla esc).
func parseKeys(b []byte, final bool) (out []Key, rest []byte) {
	for len(b) > 0 {
		c := b[0]
		if c == 0x1b {
			if len(b) == 1 {
				if !final {
					return out, b
				}
				return append(out, Key{Name: "esc"}), nil
			}
			switch b[1] {
			case '[':
				end := -1
				for i := 2; i < len(b); i++ {
					if b[i] >= 0x40 && b[i] <= 0x7e {
						end = i
						break
					}
				}
				if end < 0 {
					if !final {
						return out, b
					}
					return out, nil
				}
				seq := string(b[2 : end+1])
				if seq == "200~" { // paste
					i := strings.Index(string(b[end+1:]), "\x1b[201~")
					if i < 0 {
						if !final {
							return out, b
						}
						return out, nil
					}
					out = append(out, Key{Name: "paste", Text: string(b[end+1 : end+1+i])})
					b = b[end+1+i+6:]
					continue
				}
				if k, ok := parseCSI(seq); ok {
					out = append(out, k)
				}
				b = b[end+1:]
				continue
			case 'O':
				if len(b) < 3 {
					if !final {
						return out, b
					}
					return out, nil
				}
				if n, ok := csiKeys[string(b[2:3])]; ok {
					out = append(out, Key{Name: n})
				} else if b[2] == 'M' {
					out = append(out, Key{Name: "enter"})
				}
				b = b[3:]
				continue
			case '_', 'P', ']', '^': // APC, DCS, OSC: respostas do terminal
				s := string(b)
				end, n := strings.Index(s, "\x1b\\"), 2
				if j := strings.IndexByte(s, 7); j >= 0 && (end < 0 || j < end) {
					end, n = j, 1
				}
				if end < 0 {
					if !final {
						return out, b
					}
					return out, nil
				}
				if b[1] == '_' && strings.Contains(s[:end], "i=31") && strings.HasSuffix(s[:end], ";OK") {
					out = append(out, Key{Name: "kitty"})
				}
				b = b[end+n:]
				continue
			case 0x1b:
				out = append(out, Key{Name: "esc"})
				b = b[1:]
				continue
			default: // alt+tecla: ignora o alt
				b = b[1:]
				continue
			}
		}
		switch {
		case c == '\r' || c == '\n':
			out = append(out, Key{Name: "enter"})
		case c == '\t':
			out = append(out, Key{Name: "tab"})
		case c == 0x7f || c == 8:
			out = append(out, Key{Name: "backspace"})
		case c < 0x20:
			if c > 0 && c <= 26 {
				out = append(out, Key{Name: "ctrl+" + string(rune('a'+c-1))})
			}
		default:
			if !utf8.FullRune(b) && !final {
				return out, b
			}
			r, n := utf8.DecodeRune(b)
			if r != utf8.RuneError {
				out = append(out, Key{Name: string(r), Text: string(r)})
			}
			b = b[n:]
			continue
		}
		b = b[1:]
	}
	return out, nil
}

func parseCSI(seq string) (Key, bool) {
	last := seq[len(seq)-1]
	if seq[0] == '<' && (last == 'M' || last == 'm') { // mouse SGR
		p := strings.Split(seq[1:len(seq)-1], ";")
		if len(p) != 3 {
			return Key{}, false
		}
		btn, _ := strconv.Atoi(p[0])
		x, _ := strconv.Atoi(p[1])
		y, _ := strconv.Atoi(p[2])
		k := Key{X: x - 1, Y: y - 1}
		switch {
		case btn == 64:
			k.Name = "wheelup"
		case btn == 65:
			k.Name = "wheeldown"
		case btn == 0 && last == 'M':
			k.Name = "click"
		default:
			return Key{}, false
		}
		return k, true
	}
	if last == 'c' && seq[0] == '?' {
		return Key{Name: "da1", Text: seq[1 : len(seq)-1]}, true
	}
	if last == 't' {
		p := strings.Split(seq[:len(seq)-1], ";")
		if len(p) == 3 && p[0] == "6" {
			h, _ := strconv.Atoi(p[1])
			w, _ := strconv.Atoi(p[2])
			return Key{Name: "cell", X: w, Y: h}, true
		}
		return Key{}, false
	}
	if n, ok := csiKeys[seq]; ok {
		return Key{Name: n}, true
	}
	// com modificador: 1;5C, 5;2~ ...
	if i := strings.IndexByte(seq, ';'); i > 0 {
		s := string(last)
		if last == '~' {
			s = seq[:i] + "~"
		}
		if n, ok := csiKeys[s]; ok {
			return Key{Name: n}, true
		}
	}
	return Key{}, false
}

func readKeys(read func([]byte) (int, error), out chan<- any) {
	raw := make(chan []byte, 16)
	go func() {
		fails := 0
		for {
			buf := make([]byte, 4096)
			n, err := read(buf)
			if n > 0 {
				fails = 0
				raw <- buf[:n]
			}
			if err != nil { // ctrl+z no Windows devolve EOF sem o stdin ter morrido
				if fails++; fails > 20 {
					close(raw)
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
	}()
	var pend []byte
	for {
		var timeout <-chan time.Time
		if len(pend) > 0 {
			d := 40 * time.Millisecond
			if len(pend) > 1 {
				d = 300 * time.Millisecond
			}
			timeout = time.After(d)
		}
		var ks []Key
		select {
		case b, ok := <-raw:
			if !ok {
				out <- Key{Name: "eof"}
				return
			}
			ks, pend = parseKeys(append(pend, b...), false)
		case <-timeout:
			ks, pend = parseKeys(pend, true)
		}
		for _, k := range ks {
			out <- k
		}
	}
}
