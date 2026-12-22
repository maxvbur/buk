package main

import (
	"bytes"
	"errors"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCamera(t *testing.T) {
	c := &camera{token: "segredo", ips: []string{"192.168.0.2"}, port: 4877}
	c.aim(0)
	if len(c.qr) < 21 {
		t.Fatal("sem QR")
	}
	got := ""
	s := httptest.NewServer(c.handler(func() []camBook { return []camBook{{"1", "Duna", "Herbert", false, false}} }, func(id string, d []byte) error {
		if _, err := tidyPhoto(d); err != nil {
			return err
		}
		if id != "1" {
			return errors.New("não tem")
		}
		got = id
		return nil
	}))
	defer s.Close()
	do := func(m, p, ct string, b io.Reader) (int, string) {
		r, _ := http.NewRequest(m, s.URL+p, b)
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		x, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer x.Body.Close()
		d, _ := io.ReadAll(x.Body)
		return x.StatusCode, string(d)
	}
	var j bytes.Buffer
	jpeg.Encode(&j, testImg(60, 400), nil)
	for _, x := range []struct {
		m, p, ct, body string
		code           int
	}{
		{"GET", "/", "", "", 404}, {"GET", "/livros", "", "", 404}, {"GET", "/errado/livros", "", "", 404}, {"POST", "/errado/foto?id=1", "image/jpeg", j.String(), 404},
		{"GET", "/segredo/", "", "", 200}, {"GET", "/segredo/livros", "", "", 200}, {"GET", "/segredo/../go.mod", "", "", 404},
		{"POST", "/segredo/foto?id=1", "text/plain", j.String(), 415}, {"POST", "/segredo/foto?id=1", "image/jpeg", "lixo", 400},
		{"POST", "/segredo/foto?id=9", "image/jpeg", j.String(), 400}, {"POST", "/segredo/foto?id=1", "image/jpeg", strings.Repeat("x", maxPhoto+1), 413},
		{"POST", "/segredo/foto?id=1", "image/jpeg", j.String(), 204},
	} {
		if c, b := do(x.m, x.p, x.ct, strings.NewReader(x.body)); c != x.code {
			t.Errorf("%s %s: %d %.80s", x.m, x.p, c, b)
		}
	}
	if got != "1" {
		t.Fatal("não gravou")
	}
}
