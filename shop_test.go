package main

import "testing"

func TestISBN(t *testing.T) {
	for in, want := range map[string]bool{"978-989-666-412-1": true, "ISBN: 9789896664121": true, "9789896664122": false, "0-306-40615-2": true, "080442957X": true, "1984": false, "dom casmurro": false} {
		if _, ok := cleanISBN(in); ok != want {
			t.Error(in, ok)
		}
	}
}

func TestShop(t *testing.T) {
	ld := `<html><head><meta property="og:title" content="M&aacute;quina de Escrever - Loja"><meta content='https://x/og.jpg' property='og:image'>
<script type="application/ld+json">{"@graph":[{"@type":"BreadcrumbList"},{"@type":["Product","Book"],"name":"M&aacute;quina de Escrever Sentimentos","author":[{"@type":"Person","name":"Inês Meneses"}],"image":["https://x/capa.webp"],"gtin13":"9789896664121"},{"@type":"Product","name":"Outro","author":"Zé"}]}</script></head>
<body><tr><td>Páginas:</td><td> 80 </td></tr></body></html>`
	b := parseShop(ld)
	if b.Title != "Máquina de Escrever Sentimentos" || b.Author != "Inês Meneses" || b.Cover != "https://x/capa.webp" || b.Pages != 80 || b.ISBN != "9789896664121" {
		t.Fatalf("%+v", b)
	}
	b = parseShop(`<meta property="og:title" content="Só OG - IBOOK"><meta property="og:image" content="/c.jpg"><p>Nº Páginas: <b>88</b> ISBN 978-989-666-412-1</p>`)
	if b.Title != "Só OG" || b.Cover != "/c.jpg" || b.Pages != 88 || b.ISBN != "9789896664121" {
		t.Fatalf("%+v", b)
	}
	b = parseShop(`<meta property="og:title" content="Máquina - parte 2, de Inês Meneses - Livro">`)
	if b.Title != "Máquina - parte 2" || b.Author != "Inês Meneses" {
		t.Fatalf("%+v", b)
	}
	if b := parseShop("<html>nada"); b.Title != "" {
		t.Fatal(b)
	}
}
