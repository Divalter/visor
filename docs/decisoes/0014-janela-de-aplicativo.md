# 0014 — Abrir como aplicativo, em janela própria

**Status:** Decidido (2026-12-16)

## Contexto

A tela do Visor é uma UI web (React embutida) servida por um servidor
local só em `127.0.0.1` (ADR 0004), aberta no navegador padrão. Isso tem
"cara de site": abre numa aba, com barra de endereço, misturada com a
navegação do usuário. Queríamos que parecesse um aplicativo de verdade —
janela própria, com ícone, sem abas — sem abrir mão das restrições do
projeto: Go só com a biblioteca padrão e nada externo em runtime nem no
build (brain 0006).

Go não tem GUI na biblioteca padrão, então "janela nativa de verdade"
exigiria uma dependência externa:

- **Wails** (o "Electron do Go"): reusa a UI, mas usa cgo e a webview do
  sistema (WebKitGTK/WebView2) — quebra o brain 0006 e, pior, o
  cross-compile sofre muito (na prática, um build por sistema operacional,
  via CI), acabando com o `scripts/build.sh` de hoje (um comando, três
  binários, `CGO_ENABLED=0`).
- **Lorca**: Go puro, pilota um Chrome instalado por um canal próprio —
  mas ainda é dependência externa e depende de um Chrome na máquina.
- **webview_go**: como o Wails, com cgo.
- **Gio**: GUI de modo imediato, não web — jogaria fora toda a UI React e
  transformaria o vídeo (hoje decodificado pelo `<video>` do navegador)
  num projeto à parte. Ainda é dependência externa.

## Decisão

Abrir o Visor numa janela própria lançando um navegador da família
Chromium **já instalado** em "modo app", com `os/exec` (biblioteca
padrão). Sem dependência nova, sem cgo, o build continua idêntico.

- `comandoAppMode` (em `cmd/visor/sistema_unix.go` e `sistema_windows.go`)
  procura um Chromium (Chrome, Chromium, Edge, Brave, Vivaldi; no Windows,
  Edge ou Chrome por caminho conhecido e pelo PATH) e o abre com
  `--app=<url> --user-data-dir=<perfil> --no-first-run
  --no-default-browser-check --window-size=…` (no Linux, `--class=Visor`).
  O ícone da janela é o favicon da página (`icone.svg`, ADR 0012).
- **Perfil separado** (`~/.local/share/visor/janela`, ao lado do cofre):
  isola a janela da navegação do usuário e, principalmente, garante um
  processo nosso para acompanhar o ciclo de vida.
- **Ciclo de vida nos dois sentidos:**
  - fechar a janela encerra o Visor (`cmd.Wait` → cancela o contexto);
  - encerrar o Visor (Ctrl+C ou o botão "Fechar o Visor") fecha a janela.
    Como a janela mantém uma conexão aberta com o servidor (os eventos da
    tela), ela é fechada já no começo do desligamento — senão o servidor
    não conseguiria drenar e travaria.
  - fechar a janela sinaliza o **grupo de processos** inteiro do
    navegador, não só o script lançador: o binário `brave-browser` (e
    afins) é um script que lança o navegador real noutro processo
    (`SysProcAttr{Setpgid: true}` + `kill(-pgid)` no Unix; `taskkill /T` no
    Windows).
- Sem nenhum Chromium instalado, cai no navegador padrão como antes
  (`xdg-open`/`rundll32`), sem amarrar o ciclo de vida.
- Flags novas do `visor abrir`: `--janela=false` força o navegador padrão;
  `--sem-navegador` continua só imprimindo o endereço.

## Consequências

- Nada de dependência externa nem de cgo: o brain 0006 e o cross-compile
  de hoje continuam intactos.
- Não é "sem servidor web": o servidor local (`127.0.0.1`, ADR 0004)
  continua existindo, só que invisível, atrás da janela.
- Depende de um Chromium instalado para a janela própria; sem ele, a
  experiência é a de antes (aba do navegador padrão). Firefox não entra:
  não tem modo app equivalente.
- O modo app expõe a página num perfil dedicado e vazio; nenhum dado de
  navegação do usuário é tocado.
- Testado em ensaio no Linux (abrir, fechar a janela, Ctrl+C). No Windows,
  só compilação (`GOOS=windows go vet ./...`); o uso real precisa de
  ensaio numa máquina com Windows.
