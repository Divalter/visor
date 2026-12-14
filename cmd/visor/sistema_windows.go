//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// comandoNavegador abre o endereço no navegador padrão. O rundll32 recebe
// o endereço como um argumento só (o "start" do cmd quebraria no "&").
func comandoNavegador(u string) *exec.Cmd {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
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
