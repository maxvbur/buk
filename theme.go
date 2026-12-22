package main

import (
	"hash/fnv"
	"math"
)

// Color é 0xRRGGBB; Keep mantém a cor de fundo que já estava na célula.
type Color int32

const Keep Color = -1

type Theme struct {
	Name                              string
	Bg, Sheet, Ink, Soft, Faint, Line Color
	Accent, OnAccent, Sat             Color
	Dark                              bool
}

var themes = []Theme{
	{Name: "papel", Bg: 0xECE4D4, Sheet: 0xF8F3E8, Ink: 0x2A2521, Soft: 0x665C50, Faint: 0x8C8171, Line: 0xD2C7B3,
		Accent: 0xB9301C, OnAccent: 0xFFF9EE, Sat: 0x2C5A86},
	{Name: "noite", Bg: 0x000000, Sheet: 0x100F0D, Ink: 0xDDD6C8, Soft: 0xA39B8D, Faint: 0x736C61, Line: 0x2A2723,
		Accent: 0xE8593D, OnAccent: 0x140300, Sat: 0x7FA9D1, Dark: true},
	{Name: "grafite", Bg: 0x0A0A0A, Sheet: 0x161616, Ink: 0xEEEEEE, Soft: 0xA0A0A0, Faint: 0x757575, Line: 0x2C2C2C,
		Accent: 0xFAB283, OnAccent: 0x1A0F08, Sat: 0x7FB4F0, Dark: true},
	{Name: "gruvbox", Bg: 0x1D2021, Sheet: 0x282828, Ink: 0xEBDBB2, Soft: 0xBDAE93, Faint: 0x928374, Line: 0x3C3836,
		Accent: 0xFE8019, OnAccent: 0x1D2021, Sat: 0x83A598, Dark: true},
	{Name: "rosé pine", Bg: 0x191724, Sheet: 0x211F2F, Ink: 0xE0DEF4, Soft: 0xA8A4C4, Faint: 0x7A7694, Line: 0x35324A,
		Accent: 0xEBBCBA, OnAccent: 0x191724, Sat: 0x9CCFD8, Dark: true},
	{Name: "tokyo night", Bg: 0x16161E, Sheet: 0x1F2030, Ink: 0xC0CAF5, Soft: 0x9AA5CE, Faint: 0x6B7399, Line: 0x2F334D,
		Accent: 0xBB9AF7, OnAccent: 0x16161E, Sat: 0x7DCFFF, Dark: true},
	{Name: "catppuccin", Bg: 0x1E1E2E, Sheet: 0x27273A, Ink: 0xCDD6F4, Soft: 0xA6ADC8, Faint: 0x7F849C, Line: 0x3B3C51,
		Accent: 0xF5C2E7, OnAccent: 0x1E1E2E, Sat: 0x89B4FA, Dark: true},
}

// Elem é a superfície um degrau acima do painel: linha selecionada, campo.
func (t Theme) Elem() Color { return mix(t.Sheet, t.Ink, 0.08) }

func rgb(c Color) (int, int, int) { return int(c>>16) & 255, int(c>>8) & 255, int(c) & 255 }
func mk(r, g, b int) Color        { return Color(r<<16 | g<<8 | b) }

func mix(a, b Color, t float64) Color {
	ar, ag, ab := rgb(a)
	br, bg, bb := rgb(b)
	f := func(x, y int) int { return int(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return mk(f(ar, br), f(ag, bg), f(ab, bb))
}

func luma(c Color) float64 {
	r, g, b := rgb(c)
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255
}

// inkOn escolhe tinta clara ou escura pra ler em cima de c.
func inkOn(c Color) Color {
	if luma(c) > 0.56 {
		return mix(c, 0x120E0A, 0.86)
	}
	return mix(c, 0xFFF8EA, 0.9)
}

// tons de encadernação em tecido, pra livro sem capa
var cloth = []Color{0x7A2E2A, 0x2F4A3C, 0x27405C, 0xC08A2E, 0x5A3A57, 0xD9C7A0, 0x8C4F2B, 0x3C5B63,
	0x9B3B4A, 0x4E5B2F, 0x1F2A3A, 0xB86B4B, 0x6E7F8C, 0xA7A05A}

func clothFor(s string) Color {
	h := fnv.New32a()
	h.Write([]byte(s))
	return cloth[h.Sum32()%uint32(len(cloth))]
}
