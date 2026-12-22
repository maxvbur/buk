package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const repo = "maxvbur/lombada"

func newer(a, b string) bool { // a é mais nova que b? 1.10 > 1.9
	x, y := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < max(len(x), len(y)); i++ {
		m, n := 0, 0
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m > n
		}
	}
	return false
}

func grab(u string, most int64) ([]byte, error) {
	c := http.Client{Timeout: 3 * time.Minute}
	r, err := c.Get(u)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return nil, errors.New("não achei versão publicada em github.com/" + repo + " (repo privado não serve)")
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("o GitHub respondeu %d", r.StatusCode)
	}
	return io.ReadAll(io.LimitReader(r.Body, most))
}

// cmdUpdate baixa a última versão do GitHub, confere a soma e instala por cima.
func cmdUpdate() error {
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := getJSON(envOr("LOMBADA_GHA", "https://api.github.com")+"/repos/"+repo+"/releases/latest", &rel); err != nil {
		return fmt.Errorf("não consegui ver a última versão em github.com/%s: %w", repo, err)
	}
	if !newer(rel.Tag, version) {
		fmt.Printf("você já tá na mais nova (%s)\n", version)
		return nil
	}
	name := "lombada-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	base := envOr("LOMBADA_GH", "https://github.com") + "/" + repo + "/releases/download/" + rel.Tag + "/"
	sums, err := grab(base+"SHA256SUMS", 1<<20)
	if err != nil {
		return err
	}
	fmt.Printf("baixando a %s…\n", strings.TrimPrefix(rel.Tag, "v"))
	d, err := grab(base+name, 200<<20)
	if err != nil {
		return err
	}
	h := sha256.Sum256(d)
	good := false
	for _, l := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			good = f[0] == hex.EncodeToString(h[:])
		}
	}
	if !good {
		return errors.New("o arquivo veio diferente do publicado, não instalei")
	}
	to, err := installTo()
	if err != nil {
		return err
	}
	tmp := filepath.Join(os.TempDir(), "novo-"+name)
	if err := os.WriteFile(tmp, d, 0o755); err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := replaceExe(tmp, to); err != nil {
		return err
	}
	fmt.Printf("lombada %s instalada\n", strings.TrimPrefix(rel.Tag, "v"))
	_, err = addPath(filepath.Dir(to))
	return err
}
