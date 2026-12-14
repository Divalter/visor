package main

// visor diagnosticar: testa o login num gravador pela API HTTP e pelo
// RTSP e imprime um relatório sem a senha, para mandar a quem está
// ajudando. Cada passo faz no máximo uma tentativa assinada.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"visor/internal/aparelho"
	"visor/internal/digest"
	"visor/internal/h26x"
	"visor/internal/onvif"
	"visor/internal/rtsp"
)

func cmdDiagnosticar(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("diagnosticar", errOut)
	usuario := fs.String("usuario", "admin", "usuário do gravador")
	portaHTTP := fs.Int("porta-http", 80, "porta HTTP")
	portaRTSP := fs.Int("porta-rtsp", 554, "porta RTSP")
	canal := fs.Int("canal", 1, "câmera para o teste de vídeo")
	legado := fs.Bool("legado", false, "testar também o endereço RTSP antigo (usuário e senha no endereço; não gasta login: se o aparelho pedir Digest, para)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errOut, "uso: visor diagnosticar [--usuario U] [--porta-http N] [--porta-rtsp N] [--canal N] [--legado] ENDERECO")
		return 2
	}
	host := fs.Arg(0)
	senha := os.Getenv("VISOR_SENHA")
	if senha == "" {
		var err error
		if senha, err = lerSenha(in, errOut, fmt.Sprintf("Senha de %s em %s: ", *usuario, host)); err != nil || senha == "" {
			fmt.Fprintln(errOut, "senha não informada")
			return 2
		}
	}
	tentativas := 3
	fmt.Fprintf(errOut, "Atenção: são até %d logins no gravador. Se a senha estiver errada, ele pode bloquear o usuário por um tempo.\n\n", tentativas)

	r := &relatorio{out: out, senha: senha}
	r.linha("visor %s — diagnóstico de %s (usuário %q, senha com %d caracteres%s)", versao, host, *usuario, len([]rune(senha)), especiais(senha))
	r.linha("data: %s", time.Now().Format("2006-01-02 15:04:05"))

	// Portas abertas (só conectar, sem login).
	for _, p := range []int{*portaHTTP, *portaRTSP, 37777} {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(p)), 3*time.Second)
		if err != nil {
			r.linha("porta %d: fechada ou sem resposta (%v)", p, err)
			continue
		}
		c.Close()
		r.linha("porta %d: aberta", p)
	}

	// 1. API HTTP: um pedido assinado.
	cli := digest.NovoCliente(host, *portaHTTP, *usuario, senha, 15*time.Second)
	c1, cancel := context.WithTimeout(ctx, 20*time.Second)
	texto, err := cli.Texto(c1, "/cgi-bin/magicBox.cgi?action=getDeviceType")
	cancel()
	switch {
	case err != nil:
		r.linha("HTTP getDeviceType: erro: %v", err)
	default:
		r.linha("HTTP getDeviceType: resposta %q (login Basic: %v)", resumir(texto), cli.SoBasic)
		if _, err := aparelho.Valores(texto); errors.Is(err, aparelho.ErrSemAutoridade) {
			r.linha("  → Invalid Authority: senha errada (é assim no MHDX 1016) ou usuário sem permissão")
		}
	}

	// 2. RTSP no formato da documentação.
	r.rtsp(ctx, "RTSP /cam/realmonitor", rtsp.Opcoes{Host: host, Porta: *portaRTSP, Usuario: *usuario, Senha: senha,
		Caminho: fmt.Sprintf("/cam/realmonitor?channel=%d&subtype=0", *canal)})

	// 3. ONVIF (outro tipo de login: WS-Security). Se o login passar, pede
	// o endereço RTSP que o próprio aparelho indica.
	ov := onvif.Novo(host, *portaHTTP, *usuario, senha)
	c3, cancel3 := context.WithTimeout(ctx, 30*time.Second)
	if err := ov.Sincronizar(c3); err != nil {
		r.linha("ONVIF GetSystemDateAndTime (sem login): erro: %v", err)
	} else {
		r.linha("ONVIF GetSystemDateAndTime (sem login): relógio do aparelho %+v em relação a este computador", ov.Deslocamento)
	}
	if d, err := ov.Informacoes(c3); err != nil {
		r.linha("ONVIF GetDeviceInformation: erro: %v", err)
	} else {
		r.linha("ONVIF GetDeviceInformation: OK — %s %s, firmware %s", d.Fabricante, d.Modelo, d.Firmware)
		if err := ov.Servicos(c3); err != nil {
			r.linha("ONVIF GetCapabilities: erro: %v", err)
		} else {
			r.linha("ONVIF GetCapabilities: mídia em %q, PTZ em %q", ov.Media, ov.PTZ)
		}
		if ps, err := ov.Perfis(c3); err != nil {
			r.linha("ONVIF GetProfiles: erro: %v", err)
		} else {
			r.linha("ONVIF GetProfiles: %d perfis", len(ps))
			if len(ps) > 0 {
				if u, err := ov.EnderecoRTSP(c3, ps[0].Token); err != nil {
					r.linha("ONVIF GetStreamUri: erro: %v", err)
				} else {
					r.linha("ONVIF GetStreamUri (%s): %s", ps[0].Nome, semCredenciais(u))
				}
			}
		}
	}
	cancel3()

	// 4. Formato antigo, com usuário e senha no endereço (sem Digest).
	if *legado {
		// Sem Usuario em Opcoes: se o aparelho pedir Digest, o teste para sem
		// assinar (não conta como login errado).
		caminho := fmt.Sprintf("/user=%s&password=%s&channel=%d&stream=0.sdp", url.PathEscape(*usuario), url.PathEscape(senha), *canal)
		r.rtsp(ctx, "RTSP legado (user=…&password=…&stream=0.sdp)", rtsp.Opcoes{Host: host, Porta: *portaRTSP, Caminho: caminho})
	}
	r.linha("fim. Copie o relatório acima (não tem a senha).")
	return 0
}

type relatorio struct {
	out   io.Writer
	senha string
}

// linha escreve tirando a senha, se aparecer por acaso.
func (r *relatorio) linha(f string, a ...any) {
	s := fmt.Sprintf(f, a...)
	if r.senha != "" {
		s = strings.ReplaceAll(s, r.senha, "***")
		s = strings.ReplaceAll(s, url.PathEscape(r.senha), "***")
	}
	fmt.Fprintln(r.out, s)
}

func (r *relatorio) rtsp(ctx context.Context, nome string, op rtsp.Opcoes) {
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	s, err := rtsp.Conectar(c, op)
	if err != nil {
		r.linha("%s: erro: %v", nome, err)
		return
	}
	defer s.Fechar()
	codec := "H.264"
	if s.Codec() == h26x.H265 {
		codec = "H.265"
	}
	r.linha("%s: OK, vídeo %s", nome, codec)
}

// semCredenciais tira usuário e senha de um endereço rtsp://u:s@h/...
func semCredenciais(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return "(endereço ilegível)"
	}
	if p.User != nil {
		p.User = url.User("***")
	}
	return p.String()
}

func resumir(t string) string {
	t = strings.TrimSpace(strings.ReplaceAll(t, "\r\n", " | "))
	if len(t) > 160 {
		t = t[:160] + "…"
	}
	return t
}

// especiais diz se a senha tem caracteres fora de letras e números ASCII
// (sem dizer quais), para suspeitar de codificação.
func especiais(s string) string {
	acento, simbolo := false, false
	for _, c := range s {
		switch {
		case c > 127:
			acento = true
		case !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'):
			simbolo = true
		}
	}
	var p []string
	if simbolo {
		p = append(p, "com símbolos")
	}
	if acento {
		p = append(p, "com acento ou caractere não ASCII")
	}
	if len(p) == 0 {
		return ", só letras e números"
	}
	return ", " + strings.Join(p, " e ")
}

// lerSenha lê uma linha do terminal sem mostrar o que é digitado (stty);
// fora de terminal, lê a linha como está.
func lerSenha(in io.Reader, errOut io.Writer, pergunta string) (string, error) {
	fmt.Fprint(errOut, pergunta)
	if f, ok := in.(*os.File); ok && ehTerminal(f) {
		desligar := exec.Command("stty", "-echo")
		desligar.Stdin = f
		if desligar.Run() == nil {
			defer func() {
				ligar := exec.Command("stty", "echo")
				ligar.Stdin = f
				ligar.Run()
				fmt.Fprintln(errOut)
			}()
		}
	}
	linha, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && linha == "" {
		return "", err
	}
	return strings.TrimRight(linha, "\r\n"), nil
}
