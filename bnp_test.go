package main

import "testing"

// resposta real do serviço em 22/12/2026
const bnpReal = `<?xml version="1.0" encoding="UTF-8"?><dc xmlns:bn="http://www.bn.pt/standards/metadata/marcxml/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>Máquina de escrever sentimentos</dc:title><dc:creator>Meneses, Inês, 1971-</dc:creator><dc:subject>821.134.3-84"20", por</dc:subject><dc:description>Monografia</dc:description><dc:description>1ª ed</dc:description><dc:publisher>Contraponto</dc:publisher><dc:publisher>Lisboa</dc:publisher><dc:contributor>Maria Inês, 2008-</dc:contributor><dc:date>2023</dc:date><dc:type>material textual, impresso</dc:type><dc:format>79, [1] p., il., 19 cm</dc:format><dc:identifier>Id. do registo: 3708238</dc:identifier><dc:identifier>URN:ISBN:978-989-666-412-1</dc:identifier><dc:identifier>http://rnod.bnportugal.gov.pt/ImagesBN/winlibimg.aspx?skey=&amp;doc=2156971&amp;img=189766&amp;save=true</dc:identifier><dc:language>por</dc:language></dc>`

func TestBNP(t *testing.T) {
	b, err := parseDC(bnpReal)
	if err != nil || b.Title != "Máquina de escrever sentimentos" || b.Author != "Inês Meneses" || b.Pages != 80 || b.Year != 2023 ||
		b.Cover != "https://rnod.bnportugal.gov.pt/ImagesBN/winlibimg.aspx?skey=&doc=2156971&img=189766" {
		t.Fatalf("%v %+v", err, b)
	}
	if _, err := parseDC("<dc></dc>"); err == nil {
		t.Fatal("vazio")
	}
	b, _ = parseDC(`<dc xmlns:dc="x"><dc:title>&lt;O &gt;quarto livro</dc:title><dc:creator>Platão</dc:creator></dc>`)
	if b.Title != "O quarto livro" || b.Author != "Platão" {
		t.Fatalf("%+v", b)
	}
}
