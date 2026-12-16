//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// comandoNavegador abre o endereço no navegador padrão. O rundll32 recebe
// o endereço como um argumento só (o "start" do cmd quebraria no "&").
func comandoNavegador(u string) *exec.Cmd {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
}

// comandoAppMode procura o Edge ou o Chrome e devolve o comando para abri-lo
// em "modo app" (janela própria), com um perfil só do Visor. Devolve nil se
// não achar nenhum (aí usamos o navegador padrão). O perfil separado garante
// um processo nosso, cujo fim (fechar a janela) dá para acompanhar.
func comandoAppMode(u, perfil string) *exec.Cmd {
	if perfil == "" {
		return nil
	}
	var candidatos []string
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
		if base == "" {
			continue
		}
		candidatos = append(candidatos,
			filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(base, `Google\Chrome\Application\chrome.exe`),
		)
	}
	for _, c := range candidatos {
		if _, err := os.Stat(c); err == nil {
			return exec.Command(c,
				"--app="+u,
				"--user-data-dir="+perfil,
				"--no-first-run",
				"--no-default-browser-check",
				"--window-size=1280,860",
			)
		}
	}
	for _, nome := range []string{"msedge", "chrome"} {
		if caminho, err := exec.LookPath(nome); err == nil {
			return exec.Command(caminho,
				"--app="+u,
				"--user-data-dir="+perfil,
				"--no-first-run",
				"--no-default-browser-check",
				"--window-size=1280,860",
			)
		}
	}
	return nil
}

// encerrarApp fecha a janela do app (e a árvore de processos do navegador).
func encerrarApp(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	}
}

var setConsoleMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

// ecoLigado é o ENABLE_ECHO_INPUT do console.
const ecoLigado = 0x0004

// semEco desliga o eco do console e devolve como religar; nil se não deu.
func semEco(f *os.File) func() {
	h := syscall.Handle(f.Fd())
	var modo uint32
	if syscall.GetConsoleMode(h, &modo) != nil {
		return nil
	}
	if r, _, _ := setConsoleMode.Call(uintptr(h), uintptr(modo&^ecoLigado)); r == 0 {
		return nil
	}
	return func() { setConsoleMode.Call(uintptr(h), uintptr(modo)) }
}
