//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// comandoNavegador abre o endereço no navegador padrão.
func comandoNavegador(u string) *exec.Cmd { return exec.Command("xdg-open", u) }

// comandoAppMode procura um navegador da família Chromium instalado e devolve
// o comando para abri-lo em "modo app" (janela própria, sem abas nem barra),
// com um perfil só do Visor. Devolve nil se não achar nenhum (aí usamos o
// navegador padrão). O perfil separado garante um processo nosso, cujo fim
// (fechar a janela) dá para acompanhar.
func comandoAppMode(u, perfil string) *exec.Cmd {
	if perfil == "" {
		return nil
	}
	for _, nome := range []string{
		"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
		"brave-browser", "microsoft-edge", "microsoft-edge-stable", "vivaldi-stable",
	} {
		caminho, err := exec.LookPath(nome)
		if err != nil {
			continue
		}
		c := exec.Command(caminho,
			"--app="+u,
			"--user-data-dir="+perfil,
			"--class=Visor",
			"--no-first-run",
			"--no-default-browser-check",
			"--window-size=1280,860",
		)
		// Grupo de processos próprio: o binário "brave-browser" (e afins) é
		// um script que lança o navegador de verdade noutro processo; para
		// fechar a janela ao encerrar o Visor é preciso sinalizar o grupo
		// todo, não só o script.
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		return c
	}
	return nil
}

// encerrarApp fecha a janela do app (o grupo de processos do navegador).
func encerrarApp(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
}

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
