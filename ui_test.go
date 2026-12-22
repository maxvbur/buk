package main

import "testing"

func TestPaletteMatch(t *testing.T) {
	m := &Modal{find: true, items: []item{{"números", nil}, {"trocar capa", nil}, {"O Nome da Rosa", nil}, {"Duna", nil}},
		hints: []string{"3", "b", "Umberto Eco", "Frank Herbert"}, late: 2}
	for q, want := range map[string][]int{"": {0, 1}, "ros": {2}, "num": {0}, "herb": {3}, "nome eco": {2}, "zzz": nil} {
		m.in.Set(q)
		got := m.visible()
		if len(got) != len(want) {
			t.Fatalf("%q: %v", q, got)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%q: %v", q, got)
			}
		}
	}
}

// desenha tudo em vários tamanhos e temas: nada pode estourar
func TestDrawEverywhere(t *testing.T) {
	fakeNow = "2026-12-22"
	defer func() { fakeNow = "" }()
	dir, err := makeDemo()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(Config{Vault: dir, Pasta: "Livros", MetaDia: 10, MetaAno: 12, Imagem: "nada"})
	a.demo = true
	a.imgs = NewImages(t.TempDir(), func() {})
	a.s = NewScreen(func([]byte) {})
	a.openVault()
	for _, z := range [][2]int{{64, 20}, {80, 24}, {120, 30}, {200, 60}, {40, 10}} {
		a.s.Resize(z[0], z[1])
		for _, th := range themes {
			a.setTheme(th.Name)
			for _, ks := range []string{"1", "2", "2v", "2v", "3", "?", ",", "T", "p", "s", "n", "a", "t", "\x10", "2\r"} {
				for _, k := range ks {
					n := string(k)
					switch k {
					case 0x10:
						n = "ctrl+p"
					case 13:
						n = "enter"
					}
					a.key(Key{Name: n, Text: string(k)})
				}
				a.draw()
				a.modal, a.finding, a.timing, a.detail = nil, false, "", ""
			}
		}
	}
}
