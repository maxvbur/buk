package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type Config struct {
	Vault    string `json:"vault"`
	Pasta    string `json:"pasta"`
	Tema     string `json:"tema"`
	Imagem   string `json:"imagem"`
	Lombadas bool   `json:"lombadas"`
	Google   string `json:"google_key,omitempty"` // opcional
	MetaDia  int    `json:"meta_paginas_dia"`
	MetaAno  int    `json:"meta_livros_ano"`
}

func confDir() string {
	if d := os.Getenv("LOMBADA_CONFIG"); d != "" {
		return d
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "lombada")
}

func cacheDir() string {
	if d := os.Getenv("LOMBADA_CONFIG"); d != "" {
		return filepath.Join(d, "cache")
	}
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "lombada")
}

func loadConfig() Config {
	c := Config{}
	if d, err := os.ReadFile(filepath.Join(confDir(), "config.json")); err == nil {
		json.Unmarshal(d, &c)
	}
	if c.Pasta == "" {
		c.Pasta = "Livros"
	}
	if c.Imagem == "" {
		c.Imagem = "auto"
	}
	if c.MetaDia < 1 {
		c.MetaDia = 10
	}
	if c.MetaAno < 1 {
		c.MetaAno = 12
	}
	googleKey = c.Google
	return c
}

func (c Config) Save() error {
	if err := os.MkdirAll(confDir(), 0o755); err != nil {
		return err
	}
	d, _ := json.MarshalIndent(c, "", "  ")
	return writeAtomic(filepath.Join(confDir(), "config.json"), d)
}

// findVaults lê a lista que o próprio Obsidian guarda.
func findVaults() []string {
	var files []string
	if d, err := os.UserConfigDir(); err == nil {
		files = append(files, filepath.Join(d, "obsidian", "obsidian.json"))
	}
	if h, err := os.UserHomeDir(); err == nil && runtime.GOOS == "linux" {
		files = append(files, filepath.Join(h, ".var/app/md.obsidian.Obsidian/config/obsidian/obsidian.json"),
			filepath.Join(h, "snap/obsidian/current/.config/obsidian/obsidian.json"))
	}
	type v struct {
		Path string `json:"path"`
		Ts   int64  `json:"ts"`
	}
	var all []v
	seen := map[string]bool{}
	for _, f := range files {
		d, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var o struct {
			Vaults map[string]v `json:"vaults"`
		}
		if json.Unmarshal(d, &o) != nil {
			continue
		}
		for _, x := range o.Vaults {
			if st, err := os.Stat(x.Path); err == nil && st.IsDir() && !seen[x.Path] {
				seen[x.Path] = true
				all = append(all, x)
			}
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Ts > all[j].Ts })
	var out []string
	for _, x := range all {
		out = append(out, x.Path)
	}
	return out
}

func guessFolder(vault string) string {
	es, _ := os.ReadDir(vault)
	for _, want := range []string{"livros", "leituras", "biblioteca", "books", "estante"} {
		for _, e := range es {
			if e.IsDir() && fold(e.Name()) == want {
				return e.Name()
			}
		}
	}
	return "Livros"
}

func cleanPath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"'`)
	if h, err := os.UserHomeDir(); err == nil && (p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`)) {
		p = filepath.Join(h, p[1:])
	}
	if a, err := filepath.Abs(p); err == nil && p != "" {
		return a
	}
	return p
}

func cleanFolder(t string) (string, bool) {
	t = strings.Trim(strings.ReplaceAll(strings.TrimSpace(t), `\`, "/"), "/")
	t = filepath.ToSlash(filepath.Clean(filepath.FromSlash(t)))
	if t == "" || t == "." || !filepath.IsLocal(filepath.FromSlash(t)) {
		return "", false
	}
	return t, true
}

func escapeURI(p string) string { return strings.ReplaceAll(url.QueryEscape(p), "+", "%20") }
