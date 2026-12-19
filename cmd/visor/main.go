// visor: cliente Linux para gravadores de câmeras (DVR/NVR) e leitor de vídeos .dav.
//
// Copyright (C) 2026 os autores do Visor.
// Este programa é software livre: GPL-3.0, sem garantia nenhuma. Ver LICENSE.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"visor/internal/cofre"
	"visor/internal/converter"
	"visor/internal/dhav"
	"visor/internal/tela"
)

var versao = "dev"

const ajuda = `visor — câmeras, gravações e automação dos gravadores (DVR/NVR) no Linux,
e leitor/conversor de vídeos .dav.

Detalhes e exemplos de cada comando:  visor COMANDO -h   (ex.: visor ptz -h)

COMECE ASSIM (automação de um gravador):
  export VISOR_SENHA='sua-senha'              # a senha nunca vai em opção
  visor descobrir --rede 192.168.1.0/24       # ache os gravadores na rede
  visor identificar 192.168.1.10 --usuario admin
  visor gravacoes  192.168.1.10 --usuario admin --canal 1 --de 24h
  visor baixar     192.168.1.10 --usuario admin --caminho CAMINHO -o a.dav

A SENHA: nunca em opção (apareceria no "ps", no histórico e nos logs). Vem de
VISOR_SENHA (por endereço) ou VISOR_COFRE_SENHA (cofre); sem elas, é perguntada
sem aparecer na tela. O gravador vem do ENDEREÇO (com --usuario) ou de
--gravador NOME, lido do cofre.

ARQUIVOS .dav
  info          mostra canais, codec, duração, áudio e buracos de um .dav
  converter     converte um .dav em MP4 por canal (e .wav com --audio)

INTERFACE GRÁFICA
  abrir         abre a tela (ao vivo, PTZ, busca, download) neste computador

GRAVADORES — automação (Intelbras, API HTTP; quase tudo aceita --json)
  descobrir     procura gravadores na rede (ou ONVIF por multicast)
  diagnosticar  testa o login e imprime um relatório sem a senha
  identificar   modelo, firmware, série, relógio, câmeras, capacidades
  canais        número e nome de cada câmera
  gravacoes     lista as gravações de um período
  alertas       gravações disparadas por alarme (com o evento)
  baixar        baixa um trecho .dav
  foto          salva uma foto (snapshot) da câmera
  ptz           move a câmera (cima, baixo, zoom+, foco+, …)
  config ler    lê um grupo de configuração (senhas ocultadas)
  config gravar grava chaves de configuração (não grava senha)
  hora          mostra ou acerta o relógio
  reiniciar     reinicia o gravador (exige --confirmar)

  cofre resetar APAGA o cofre (senha-mestra perdida); recomeça do zero
  versao        mostra a versão do Visor

Opções comuns de conexão: --gravador NOME | --usuario U, --porta-http N,
--porta-rtsp N, --https, --cofre ARQUIVO.

Nada é enviado para fora do computador. Licença GPL-3.0.
`

func main() {
	os.Exit(rodar(os.Args[1:], os.Stdout, os.Stderr))
}

func rodar(args []string, out, errOut io.Writer) int {
	// Dois cliques no executável (Windows) ou .dav arrastado para cima
	// dele: abre a tela.
	if len(args) == 0 && runtime.GOOS == "windows" || len(args) > 0 && strings.EqualFold(filepath.Ext(args[0]), ".dav") {
		args = append([]string{"abrir"}, args...)
	}
	if len(args) == 0 {
		fmt.Fprint(errOut, ajuda)
		return 2
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()
	switch args[0] {
	case "info":
		return cmdInfo(args[1:], out, errOut)
	case "converter":
		return cmdConverter(ctx, args[1:], out, errOut)
	case "abrir":
		return cmdAbrir(ctx, args[1:], out, errOut)
	case "diagnosticar":
		return cmdDiagnosticar(ctx, args[1:], os.Stdin, out, errOut)
	case "descobrir":
		return cmdDescobrir(ctx, args[1:], out, errOut)
	case "identificar":
		return cmdIdentificar(ctx, args[1:], os.Stdin, out, errOut)
	case "canais":
		return cmdCanais(ctx, args[1:], os.Stdin, out, errOut)
	case "gravacoes":
		return cmdGravacoes(ctx, args[1:], os.Stdin, out, errOut, false)
	case "alertas":
		return cmdGravacoes(ctx, args[1:], os.Stdin, out, errOut, true)
	case "baixar":
		return cmdBaixar(ctx, args[1:], os.Stdin, out, errOut)
	case "foto":
		return cmdFoto(ctx, args[1:], os.Stdin, out, errOut)
	case "ptz":
		return cmdPTZ(ctx, args[1:], os.Stdin, out, errOut)
	case "config":
		return cmdConfig(ctx, args[1:], os.Stdin, out, errOut)
	case "cofre":
		return cmdCofre(ctx, args[1:], os.Stdin, out, errOut)
	case "hora":
		return cmdHora(ctx, args[1:], os.Stdin, out, errOut)
	case "reiniciar":
		return cmdReiniciar(ctx, args[1:], os.Stdin, out, errOut)
	case "versao", "--versao", "-v":
		fmt.Fprintf(out, "visor %s\n", versao)
		return 0
	case "ajuda", "-h", "--help", "help":
		fmt.Fprint(out, ajuda)
		return 0
	}
	fmt.Fprintf(errOut, "comando desconhecido: %q\n\n%s", args[0], ajuda)
	return 2
}

func novoFlags(nome string, errOut io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(nome, flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprint(errOut, ajuda) }
	return fs
}

func cmdInfo(args []string, out, errOut io.Writer) int {
	fs := novoFlags("info", errOut)
	comoJSON := fs.Bool("json", false, "saída em JSON")
	usar(fs, errOut, false,
		"Mostra, de cada vídeo .dav: canais, codec, resolução, início, fim,\nduração, áudio e buracos (trechos sem gravação).",
		"visor info [--json] ARQUIVO.dav...",
		"visor info gravacao.dav",
		"visor info --json *.dav")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprint(errOut, "informe ao menos um arquivo .dav\n")
		return 2
	}
	codigo := 0
	todos := map[string]*dhav.Info{}
	for _, c := range fs.Args() {
		info, err := lerInfo(c)
		if err != nil {
			fmt.Fprintf(errOut, "%s: %v\n", c, err)
			codigo = 1
			continue
		}
		if *comoJSON {
			todos[c] = info
			continue
		}
		imprimirInfo(out, c, info)
	}
	if *comoJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		enc.Encode(todos)
	}
	return codigo
}

func lerInfo(caminho string) (*dhav.Info, error) {
	f, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return dhav.LerInfo(f, st.Size(), nil)
}

func imprimirInfo(out io.Writer, caminho string, in *dhav.Info) {
	fmt.Fprintf(out, "%s  (%s, %d registros)\n", caminho, Tamanho(in.Tamanho), in.Registros)
	for _, c := range in.Canais {
		fmt.Fprintf(out, "  Canal %d: %s", c.Canal, c.Video)
		if c.Largura > 0 {
			fmt.Fprintf(out, " %d×%d", c.Largura, c.Altura)
		}
		if c.QPS > 0 {
			fmt.Fprintf(out, ", %d quadros/s", c.QPS)
		}
		fmt.Fprintln(out)
		if !c.Inicio.IsZero() {
			fmt.Fprintf(out, "    Início    %s (hora do gravador)\n", c.Inicio.Format("02/01/2006 15:04:05"))
			fmt.Fprintf(out, "    Fim       %s\n", c.Fim.Format("02/01/2006 15:04:05"))
		}
		fmt.Fprintf(out, "    Duração   %s\n", Duracao(time.Duration(c.DuracaoMs)*time.Millisecond))
		fmt.Fprintf(out, "    Quadros   %d (%d quadros-chave)\n", c.Quadros, c.QuadrosChave)
		if c.Audio != "" {
			fmt.Fprintf(out, "    Áudio     %s", c.Audio)
			if c.TaxaAudio > 0 {
				fmt.Fprintf(out, ", %d Hz", c.TaxaAudio)
			}
			fmt.Fprintln(out)
		}
		if n := len(c.Buracos); n > 0 {
			fmt.Fprintf(out, "    Buracos   %d sem gravação:\n", n)
			for i, b := range c.Buracos {
				if i == 10 {
					fmt.Fprintf(out, "              … e mais %d\n", n-10)
					break
				}
				fmt.Fprintf(out, "              %s → %s (%s)\n", b.De.Format("02/01 15:04:05"), b.Ate.Format("02/01 15:04:05"), Duracao(b.Ate.Sub(b.De)))
			}
		}
	}
	if in.Descartados > 0 {
		fmt.Fprintf(out, "  %s ignorados por não formarem registro (arquivo cortado ou com trechos estragados)\n", Tamanho(in.Descartados))
	}
}

func cmdConverter(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := novoFlags("converter", errOut)
	pasta := fs.String("o", "", "pasta de saída (padrão: a do arquivo)")
	audio := fs.Bool("audio", false, "gerar .wav com o áudio G.711/PCM")
	usar(fs, errOut, false,
		"Converte cada vídeo .dav num MP4 por canal (NOME-c1.mp4, NOME-c2.mp4…).\nCom --audio, o áudio G.711/PCM sai num .wav ao lado (o MP4 só leva AAC).",
		"visor converter [-o PASTA] [--audio] ARQUIVO.dav...",
		"visor converter gravacao.dav",
		"visor converter -o ~/Vídeos --audio *.dav")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprint(errOut, "informe ao menos um arquivo .dav\n")
		return 2
	}
	if *pasta != "" {
		if err := os.MkdirAll(*pasta, 0o755); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	codigo := 0
	terminal := ehTerminal(errOut)
	for _, c := range fs.Args() {
		nome := filepath.Base(c)
		ultimo := -1
		op := converter.Opcoes{Pasta: *pasta, Audio: *audio}
		if terminal {
			// Fora do terminal (log, pipe) a barra só faria sujeira.
			op.Progresso = func(lidos, total int64) {
				if p := int(100 * lidos / max(total, 1)); p != ultimo {
					ultimo = p
					fmt.Fprintf(errOut, "\r%s: %3d%%", nome, p)
				}
			}
		}
		res, err := converter.Converter(ctx, c, op)
		if ultimo >= 0 {
			fmt.Fprintln(errOut)
		}
		if res != nil {
			for _, s := range res.Saidas {
				fmt.Fprintf(out, "%s  %s\n", s.Caminho, descreverSaida(s))
			}
			for _, a := range res.Avisos {
				fmt.Fprintf(errOut, "%s: aviso: %s\n", nome, a)
			}
			if res.Descartados > 0 {
				fmt.Fprintf(errOut, "%s: %s ignorados por não formarem registro\n", nome, Tamanho(res.Descartados))
			}
		}
		if err != nil {
			if errors.Is(err, context.Canceled) {
				fmt.Fprintln(errOut, "cancelado")
				return 130
			}
			fmt.Fprintf(errOut, "%s: %v\n", c, err)
			codigo = 1
		}
	}
	return codigo
}

func ehTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func descreverSaida(s converter.Saida) string {
	d := Duracao(time.Duration(s.DuracaoMs) * time.Millisecond)
	if s.Tipo == "audio" {
		return fmt.Sprintf("(canal %d, áudio %s, %s)", s.Canal, s.Codec, d)
	}
	t := fmt.Sprintf("(canal %d, %d×%d, %s, %d quadros", s.Canal, s.Largura, s.Altura, d, s.Quadros)
	if s.ComAudio {
		t += ", com áudio"
	}
	return t + ")"
}

func cmdAbrir(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := novoFlags("abrir", errOut)
	porta := fs.Int("porta", 0, "porta local (padrão: uma livre)")
	semNavegador := fs.Bool("sem-navegador", false, "não abrir o navegador")
	janela := fs.Bool("janela", true, "abrir em janela própria (modo app); --janela=false usa o navegador padrão")
	arqCofre := fs.String("cofre", "", "arquivo do cofre dos gravadores")
	gravacoes := fs.String("gravacoes", "", "pasta dos trechos gravados ao vivo")
	demo := fs.Bool("demo", false, "modo demonstração: gravadores fictícios, para capturas de tela")
	usar(fs, errOut, false,
		"Abre a interface gráfica (ao vivo, PTZ, busca e download de gravações,\narquivos .dav), só neste computador (127.0.0.1). Sem um navegador Chromium,\nabre no navegador padrão. Fechar a janela encerra o Visor.\n\n--demo sobe gravadores fictícios (dados inventados, nada real nem na rede)\ne já entra no app: serve para tirar prints da interface sem expor nada.",
		"visor abrir [--porta N] [--janela=false] [--sem-navegador] [--cofre ARQ] [--gravacoes PASTA] [ARQUIVO.dav...]",
		"visor abrir",
		"visor abrir gravacao.dav",
		"visor abrir --janela=false        # usa o navegador padrão",
		"visor abrir --sem-navegador       # só imprime o endereço",
		"visor abrir --demo                # dados fictícios, para capturas de tela")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	// ctx próprio para que fechar a janela do app encerre o Visor.
	ctx, cancelar := context.WithCancel(ctx)
	defer cancelar()

	// Perfil só do Visor para a janela do app (fica ao lado do cofre).
	perfil := ""
	if p, err := cofre.CaminhoPadrao(); err == nil {
		perfil = filepath.Join(filepath.Dir(p), "janela")
	}

	var app *exec.Cmd
	op := tela.Opcoes{
		Endereco:       fmt.Sprintf("127.0.0.1:%d", *porta),
		Arquivos:       fs.Args(),
		Cofre:          *arqCofre,
		PastaGravacoes: *gravacoes,
		Log:            errOut,
		Pronto: func(u string) {
			if *semNavegador {
				fmt.Fprintf(out, "Visor no ar, só neste computador. Endereço (vale uma vez):\n  %s\nPara encerrar: Ctrl+C.\n", u)
				return
			}
			// Janela própria (modo app): sem abas nem barra, com ícone do
			// Visor. Fechá-la encerra o Visor. Sem Chromium, cai no padrão.
			if *janela {
				if c := comandoAppMode(u, perfil); c != nil {
					c.Stdout, c.Stderr = nil, nil
					if c.Start() == nil {
						app = c
						fmt.Fprint(out, "Visor aberto em janela própria. Feche a janela para encerrar (ou Ctrl+C).\n")
						// Fechar a janela encerra o Visor.
						go func() { c.Wait(); cancelar() }()
						// E encerrar o Visor (Ctrl+C) fecha a janela já no
						// começo do desligamento, para o cliente soltar a
						// conexão e o servidor conseguir desligar.
						go func() { <-ctx.Done(); encerrarApp(c) }()
						return
					}
				}
			}
			fmt.Fprintf(out, "Tela do Visor aberta. Se o navegador não abrir sozinho, use este endereço (vale uma vez):\n  %s\nPara encerrar: Ctrl+C ou o botão \"Fechar o Visor\".\n", u)
			abrirNavegador(u, errOut)
		},
	}
	if *demo {
		limpar, err := prepararDemo(&op, errOut)
		if err != nil {
			fmt.Fprintln(errOut, "não consegui preparar o modo demo:", err)
			return 1
		}
		defer limpar()
	}
	err := tela.Servir(ctx, op)
	// Ctrl+C ou o botão "Fechar o Visor" também fecham a janela do app.
	encerrarApp(app)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func abrirNavegador(u string, errOut io.Writer) {
	cmd := comandoNavegador(u)
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(errOut, "não consegui abrir o navegador; copie o endereço acima")
		return
	}
	go cmd.Wait()
}

// Tamanho formata bytes em unidades legíveis (1,5 GB).
func Tamanho(n int64) string {
	unidades := []string{"bytes", "KB", "MB", "GB", "TB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(unidades)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d bytes", n)
	}
	return strings.Replace(fmt.Sprintf("%.1f %s", v, unidades[i]), ".", ",", 1)
}

// Duracao formata como 1h02min03s.
func Duracao(d time.Duration) string {
	s := int64(d.Round(time.Second) / time.Second)
	h, m, seg := s/3600, s/60%60, s%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%02dmin%02ds", h, m, seg)
	case m > 0:
		return fmt.Sprintf("%dmin%02ds", m, seg)
	}
	if d < time.Second && d > 0 {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%ds", seg)
}
