# 0012 — Executável para Windows e ícone

**Status:** Decidido (2026-12-14)

## Contexto

O foco continua no Linux (ADR 0007), mas nas mesmas redes há
computadores com Windows, e o código já é Go puro, sem cgo: o mesmo
programa compila para Windows sem mudar o que ele faz. Faltavam detalhes
do sistema (abrir o navegador, não mostrar a senha digitada, onde fica o
cofre) e um ícone, que o Windows mostra no arquivo e na barra de tarefas.

## Decisão

- `scripts/build.sh` gera também `bin/visor-windows-amd64.exe` (entra no
  `SHA256SUMS`). Mesmo código, mesmos testes; o que é de cada sistema fica
  em `cmd/visor/sistema_unix.go` e `sistema_windows.go`:
  - navegador: `rundll32 url.dll,FileProtocolHandler` (no Linux,
    `xdg-open`);
  - senha sem eco: `SetConsoleMode` do `kernel32` (no Linux, `stty`).
- Pastas no Windows: cofre em `%LOCALAPPDATA%\visor\cofre`; trechos
  gravados em `%USERPROFILE%\Videos\visor` (a regra que já existia).
- Duplo clique no `.exe` (sem argumentos) ou arrastar um `.dav` sobre ele
  equivale a `visor abrir`: a tela abre no navegador e o console fica
  aberto enquanto o Visor roda.
- Sem instalador e sem assinatura de código: o Windows (SmartScreen) avisa
  na primeira vez. Assinar fica para quando houver onde publicar.
- A tela mostra o sistema no selo do topo (Linux, Windows, macOS).
- **Ícone:** câmera branca sobre quadrado arredondado vermelho, desenho
  próprio, em `web/public/icone.svg` (favicon da tela). O ícone do `.exe`
  é gerado por `scripts/icone` (só biblioteca padrão do Go, nada externo,
  brain 0006): desenha o mesmo SVG por distância em 9 tamanhos (16 a 256)
  e grava `cmd/visor/rsrc_windows_amd64.syso`, um objeto COFF com a seção
  `.rsrc` (RT_ICON e RT_GROUP_ICON) que o linker do Go junta só ao build
  de Windows amd64. O arquivo fica versionado para que um `go build`
  simples também leve o ícone; o `build.sh` o regenera (o resultado é
  sempre o mesmo).
- O ícone não lembra o fabricante nem o programa dele (ADR 0007).

## Consequências

- Nada muda para o Linux; o `.syso` é ignorado fora de Windows amd64.
- Windows em ARM e macOS não são gerados (o código compila, mas não é
  testado).
- Testes do Windows são só de compilação (`GOOS=windows go vet ./...`);
  o uso real precisa de ensaio numa máquina com Windows.
