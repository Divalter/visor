//go:build !windows

package main

import (
	"os"
	"os/exec"
)

// comandoNavegador abre o endereço no navegador padrão.
func comandoNavegador(u string) *exec.Cmd { return exec.Command("xdg-open", u) }

// semEco desliga o eco do terminal (stty) e devolve como religar; nil se
// não deu.
func semEco(f *os.File) func() {
	desligar := exec.Command("stty", "-echo")
	desligar.Stdin = f
	if desligar.Run() != nil {
		return nil
	}
	return func() {
		ligar := exec.Command("stty", "echo")
		ligar.Stdin = f
		ligar.Run()
	}
}
