package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// cmdInstall copia este programa pra um lugar fixo e deixa o terminal achar ele de qualquer pasta.
// Rodar de novo com uma versão nova atualiza.
func cmdInstall() error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	if p, err := filepath.EvalSymlinks(me); err == nil {
		me = p
	}
	dst, err := installTo()
	if err != nil {
		return err
	}
	a, _ := os.Stat(me)
	b, err := os.Stat(dst)
	if err == nil && os.SameFile(a, b) {
		fmt.Println("esse aqui já é o instalado. pra atualizar, roda o instala a partir do novo que você baixou")
	} else if err := replaceExe(me, dst); err != nil {
		return err
	} else {
		fmt.Printf("lombada %s em %s\n", version, dst)
	}
	added, err := addPath(filepath.Dir(dst))
	if err != nil {
		return fmt.Errorf("copiei, mas não consegui mexer no PATH: %w", err)
	}
	if added {
		fmt.Println("agora fecha esse terminal, abre outro e digita: lombada")
	} else {
		fmt.Println("pronto, é só digitar: lombada")
	}
	return nil
}

// replaceExe troca o programa mesmo se o antigo estiver aberto: programa rodando não dá pra apagar, mas dá pra renomear.
func replaceExe(from, to string) error {
	d, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	old := to + ".velho"
	os.Remove(old)
	had := os.Rename(to, old) == nil
	if err := os.WriteFile(to, d, 0o755); err != nil {
		if had {
			os.Remove(to)
			os.Rename(old, to)
		}
		return err
	}
	os.Remove(old) // se ainda estiver aberto fica pra próxima
	return nil
}
