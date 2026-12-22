package main

import (
	"fmt"
	"math/rand"
)

const shortBook = 200

// askDraw sorteia três da fila: escolher entre três é fácil, entre duzentos é desculpa.
func (a *App) askDraw(short bool) {
	all := a.withStatus(Quero)
	var pool, tiny []*Book
	for _, b := range all {
		if b.Pages > 0 && b.Pages <= shortBook {
			tiny = append(tiny, b)
		}
	}
	if pool = all; short {
		pool = tiny
	}
	if len(pool) == 0 {
		a.say("sua fila tá vazia. põe uns livros em \"quero ler\" primeiro")
		return
	}
	m := &Modal{title: "e se fosse um desses?"}
	for n, i := range rand.Perm(len(pool)) {
		if n == 3 {
			break
		}
		b := pool[i]
		pg := ""
		if b.Pages > 0 {
			pg = fmt.Sprintf("%d p.", b.Pages)
		}
		m.items = append(m.items, item{trunc(b.Title, 34) + "  " + meta(b.Author, pg), func() {
			a.modal = &Modal{title: b.Title, hint: meta(b.Author, pg), items: []item{
				{"começar agora", func() {
					a.do(a.vault.SetStatus(b, Lendo), "bora. dez páginas hoje e já valeu")
					if nb := a.book(b.Path); nb != nil {
						a.open(nb)
					}
				}},
				{"ver a ficha", func() { a.open(b) }},
				{"não é hoje, sorteia de novo", func() { a.askDraw(short) }},
			}}
		}})
	}
	if len(pool) > 3 {
		m.items = append(m.items, item{"outros três", func() { a.askDraw(short) }})
	}
	if short {
		m.items = append(m.items, item{"qualquer tamanho", func() { a.askDraw(false) }})
	} else if len(tiny) > 0 && len(tiny) < len(all) {
		m.items = append(m.items, item{fmt.Sprintf("só os curtinhos (até %d páginas)", shortBook), func() { a.askDraw(true) }})
	}
	a.modal = m
}
