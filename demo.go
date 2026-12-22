package main

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
)

func makeDemo() (string, error) {
	dir, err := os.MkdirTemp("", "lombada-demo-")
	if err != nil {
		return "", err
	}
	v := NewVault(dir, "Livros")
	r := rand.New(rand.NewSource(7))
	type d struct {
		t, a, g string
		pages   int
		st      string
		nota    int
		ini, n  int // começou há ini dias, leu por n dias
		page    int
	}
	for _, b := range []d{
		{"A Metamorfose", "Franz Kafka", "novela", 96, Lido, 4, 330, 5, 0},
		{"Dom Casmurro", "Machado de Assis", "romance", 256, Lido, 5, 300, 16, 0},
		{"A Revolução dos Bichos", "George Orwell", "novela", 152, Lido, 4, 262, 6, 0},
		{"O Estrangeiro", "Albert Camus", "romance", 126, Lido, 3, 235, 7, 0},
		{"Frankenstein", "Mary Shelley", "terror", 304, Lido, 5, 205, 21, 0},
		{"Duna", "Frank Herbert", "ficção científica", 680, Lido, 5, 172, 58, 0},
		{"E Não Sobrou Nenhum", "Agatha Christie", "mistério", 400, Lido, 4, 92, 12, 0},
		{"A Canção de Aquiles", "Madeline Miller", "romance", 392, Lido, 5, 66, 25, 0},
		{"A Hora da Estrela", "Clarice Lispector", "novela", 88, Lendo, 0, 6, 7, 57},
		{"O Nome da Rosa", "Umberto Eco", "mistério", 592, Lendo, 0, 34, 14, 214},
		{"Ensaio sobre a Cegueira", "José Saramago", "romance", 312, Quero, 0, 0, 0, 0},
		{"O Guia do Mochileiro das Galáxias", "Douglas Adams", "ficção científica", 208, Quero, 0, 0, 0, 0},
		{"Cem Anos de Solidão", "Gabriel García Márquez", "romance", 448, Quero, 0, 0, 0, 0},
		{"Neuromancer", "William Gibson", "ficção científica", 320, Quero, 0, 0, 0, 0},
		{"Ulysses", "James Joyce", "romance", 1112, Largou, 0, 140, 2, 31},
		{"O Mito de Sísifo", "Albert Camus", "filosofia", 160, Pausa, 0, 48, 4, 49},
	} {
		p, err := v.Add(Book{Title: b.t, Author: b.a, Pages: b.pages, Status: b.st, Genres: strings.Split(b.g, ",")})
		if err != nil {
			return dir, err
		}
		end := b.page
		kv := []KV{}
		if b.st == Lido {
			end = b.pages
			kv = append(kv, KV{"fim", daysAgo(b.ini - b.n + 1)}, KV{"nota", fmt.Sprint(b.nota)})
		}
		var log []string
		at := 0
		for i := 0; i < b.n; i++ {
			if i > 0 && i < b.n-1 && r.Intn(5) == 0 {
				continue
			}
			to := min(end, max(at+1, end*(i+1)/b.n+r.Intn(9)-4))
			if i == b.n-1 {
				to = end
			}
			log = append(log, fmt.Sprintf("- %s · p. %d → %d · %d min", daysAgo(b.ini-i), at, to, 8+(to-at)*3/2))
			at = to
		}
		if b.n > 0 {
			kv = append(kv, KV{"pagina", fmt.Sprint(end)}, KV{"inicio", daysAgo(b.ini)})
		}
		if err := editNote(p, func(t string) string {
			t = setKeys(t, kv...)
			for _, l := range log {
				t = appendTo(t, "Diário", l)
			}
			if b.t == "Dom Casmurro" {
				t = appendTo(t, "Citações", "\n> Olhos de cigana oblíqua e dissimulada. (cap. 25)")
				t = appendTo(t, "Notas", "Capitu não traiu ninguém e eu vou morrer nessa trincheira.\n\nReler o capítulo do seminário com calma.")
			}
			return t
		}); err != nil {
			return dir, err
		}
	}
	return dir, nil
}
