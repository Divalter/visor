//go:build !windows

package main

import (
	"os/exec"
	"testing"
)

func TestComandoAppModeSemPerfil(t *testing.T) {
	// Sem perfil não dá para acompanhar o ciclo de vida: não abre a janela.
	if c := comandoAppMode("http://127.0.0.1:1/", ""); c != nil {
		t.Fatalf("esperava nil sem perfil, veio %v", c.Args)
	}
}

func TestEncerrarAppSemProcesso(t *testing.T) {
	// Não pode entrar em pânico quando não há janela (nil) nem quando o
	// comando nunca chegou a iniciar (Process nil).
	encerrarApp(nil)
	encerrarApp(&exec.Cmd{})
}
