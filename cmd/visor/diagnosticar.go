package main

// visor diagnosticar: testa o login num gravador pela API HTTP e pelo
// RTSP e imprime um relatório sem a senha, para mandar a quem está
// ajudando. Cada passo faz no máximo uma tentativa assinada.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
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
	portaRTSP := fs.Int("porta-rtsp", rtsp.PortaPadrao, "porta RTSP (com --https o vídeo vai na porta HTTPS)")
	canal := fs.Int("canal", 1, "câmera para o teste de vídeo")
	soONVIF := fs.Bool("onvif", false, "testar só o ONVIF (gravadores de outras marcas): um login, sem os caminhos da API Intelbras")
	seguro := fs.Bool("https", false, "falar por TLS com a API e o ONVIF e com o vídeo, todos na porta HTTPS (443 por padrão): aparelho em modo seguro")
	semLogin := fs.Bool("sem-login", false, "só ver como o aparelho atende (portas, TLS, tipo de login), sem senha e sem gastar tentativa")
	legado := fs.Bool("legado", false, "testar também o endereço RTSP antigo (usuário e senha no endereço; não gasta login: se o aparelho pedir Digest, para)")
	cameras := fs.Bool("cameras", false, "listar as câmeras IP ligadas ao NVR (getCameraAll) e o estado online de cada uma (getCameraState); a senha de cada câmera é ocultada")
	configCam := fs.Bool("config-camera", false, "ler a configuração da câmera do canal (MotionDetect, VideoColor, LossDetect, BlindDetect) para conferir os campos; só leitura, não grava nada")
	configCamEscrita := fs.Bool("config-camera-escrita", false, "ensaio de ESCRITA idempotente: grava a sensibilidade do movimento com o mesmo valor lido, para provar que o setConfig é aceito sem mudar a configuração")
	usar(fs, errOut, true,
		"Testa o login num gravador (API HTTP e vídeo RTSP) e imprime um relatório\nsem a senha. Bom para descobrir por que o cadastro não conecta.",
		"visor diagnosticar [opções] [--sem-login | --legado | --onvif] ENDEREÇO",
		"VISOR_SENHA=... visor diagnosticar 192.168.1.10 --usuario admin",
		"visor diagnosticar 192.168.1.10 --sem-login     # sem senha, só como atende",
		"VISOR_SENHA=... visor diagnosticar 192.168.1.10 --onvif --usuario admin")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(errOut, "uso: visor diagnosticar [--usuario U] [--porta-http N] [--porta-rtsp N] [--canal N] [--https] [--sem-login | --legado | --onvif] ENDERECO")
		return 2
	}
	host := fs.Arg(0)
	// No modo seguro a API costuma ficar na 443; só muda se a porta não foi
	// informada.
	if *seguro && *portaHTTP == 80 {
		*portaHTTP = 443
	}
	if *semLogin {
		return diagnosticarSemLogin(ctx, host, *portaHTTP, *portaRTSP, *canal, *seguro, out)
	}
	senha := os.Getenv("VISOR_SENHA")
	if senha == "" {
		var err error
		if senha, err = lerSenha(in, errOut, fmt.Sprintf("Senha de %s em %s: ", *usuario, host)); err != nil || senha == "" {
			fmt.Fprintln(errOut, "senha não informada")
			return 2
		}
	}
	if *soONVIF {
		return diagnosticarONVIF(ctx, host, *portaHTTP, *usuario, senha, *seguro, out, errOut)
	}
	if *cameras {
		return diagnosticarCameras(ctx, host, *portaHTTP, *usuario, senha, *seguro, out, errOut)
	}
	if *configCam {
		return diagnosticarConfigCamera(ctx, host, *portaHTTP, *usuario, senha, *seguro, *canal, out, errOut)
	}
	if *configCamEscrita {
		return diagnosticarEscritaConfig(ctx, host, *portaHTTP, *usuario, senha, *seguro, *canal, out, errOut)
	}
	tentativas := 3
	fmt.Fprintf(errOut, "Atenção: são até %d logins no gravador. Se a senha estiver errada, ele pode bloquear o usuário por um tempo.\n\n", tentativas)

	r := &relatorio{out: out, senha: senha}
	r.linha("visor %s — diagnóstico de %s (usuário %q, senha com %d caracteres%s)", versao, host, *usuario, len([]rune(senha)), especiais(senha))
	r.linha("data: %s", time.Now().Format("2006-01-02 15:04:05"))

	// Portas abertas (só conectar, sem login).
	r.portas(host, *portaHTTP, *portaRTSP, 37777)

	// 1. API HTTP: um pedido assinado.
	esquema := "HTTP"
	if *seguro {
		esquema = "HTTPS"
	}
	cli := digest.NovoCliente(host, *portaHTTP, *usuario, senha, 15*time.Second, *seguro)
	c1, cancel := context.WithTimeout(ctx, 20*time.Second)
	texto, err := cli.Texto(c1, "/cgi-bin/magicBox.cgi?action=getDeviceType")
	cancel()
	switch {
	case err != nil:
		r.linha("%s getDeviceType: erro: %v", esquema, err)
		if !*seguro && errors.Is(err, digest.ErrNaoEncontrado) {
			r.linha("  → 404 na API HTTP: o aparelho pode estar em modo seguro (API só por HTTPS). Tente de novo com --https.")
		}
	default:
		r.linha("%s getDeviceType: resposta %q (login Basic: %v)", esquema, resumir(texto), cli.SoBasic)
		if _, err := aparelho.Valores(texto); errors.Is(err, aparelho.ErrSemAutoridade) {
			r.linha("  → Invalid Authority: senha errada (é assim no MHDX 1016) ou usuário sem permissão")
		}
	}

	// 2. RTSP no formato da documentação. Com --https, só por TLS:
	// testar também o RTSP puro gastaria mais um login.
	video, portaVideo := "RTSP", *portaRTSP
	if *seguro {
		portaVideo = *portaHTTP
		video = fmt.Sprintf("RTSP sobre TLS (porta %d)", portaVideo)
	}
	r.rtsp(ctx, video+" /cam/realmonitor", rtsp.Opcoes{Host: host, Porta: portaVideo, TLS: *seguro, Usuario: *usuario, Senha: senha,
		Caminho: fmt.Sprintf("/cam/realmonitor?channel=%d&subtype=0", *canal)})

	// 3. ONVIF (outro tipo de login: WS-Security). Se o login passar, pede
	// o endereço RTSP que o próprio aparelho indica.
	ov := onvif.Novo(host, *portaHTTP, *usuario, senha, *seguro)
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
		r.rtsp(ctx, video+" legado (user=…&password=…&stream=0.sdp)", rtsp.Opcoes{Host: host, Porta: portaVideo, TLS: *seguro, Caminho: caminho})
	}
	r.linha("fim. Copie o relatório acima (não tem a senha).")
	return 0
}

// diagnosticarCameras lista as câmeras IP ligadas ao NVR (getCameraAll, [A]
// 4.6.25) e o estado online de cada canal (getCameraState, [A] 4.6.29). A
// senha que cada câmera traz em texto puro NUNCA é impressa: redigirJSON zera
// qualquer campo "...assword...".
func diagnosticarCameras(ctx context.Context, host string, porta int, usuario, senha string, seguro bool, out, errOut io.Writer) int {
	fmt.Fprintln(errOut, "Atenção: faz login no gravador; se a senha estiver errada, ele pode bloquear o usuário.")
	fmt.Fprintln(errOut)
	r := &relatorio{out: out, senha: senha}
	r.linha("visor %s — câmeras do NVR %s (usuário %q, senha com %d caracteres%s)", versao, host, usuario, len([]rune(senha)), especiais(senha))
	r.linha("data: %s", time.Now().Format("2006-01-02 15:04:05"))
	cli := digest.NovoCliente(host, porta, usuario, senha, 30*time.Second, seguro)

	// getCameraAll (GET): dados de cada câmera. A senha é ocultada.
	cA, cancelA := context.WithTimeout(ctx, 30*time.Second)
	a, err := cli.Texto(cA, "/cgi-bin/LogicDeviceManager.cgi?action=getCameraAll")
	cancelA()
	if err != nil {
		r.linha("getCameraAll: erro: %v", err)
	} else {
		r.linha("getCameraAll: %d bytes (senhas ocultadas):", len(a))
		for _, l := range strings.Split(redigirJSON([]byte(a), 3500), "\n") {
			r.linha("  %s", l)
		}
	}

	// getCameraState: estado online por canal. Tento várias formas e mostro o
	// corpo do erro (os aparelhos Dahua explicam o 400 no corpo). Para na
	// primeira que der 2xx.
	formas := []struct{ nome, metodo, caminho, tipo, corpo string }{
		{"CGI GET", http.MethodGet, "/cgi-bin/LogicDeviceManager.cgi?action=getCameraState", "", ""},
		{"CGI GET &channel=-1", http.MethodGet, "/cgi-bin/LogicDeviceManager.cgi?action=getCameraState&channel=-1", "", ""},
		{"CGI POST json", http.MethodPost, "/cgi-bin/LogicDeviceManager.cgi?action=getCameraState", "application/json", `{"uniqueChannels":[-1]}`},
		{"REST POST [-1]", http.MethodPost, "/cgi-bin/api/LogicDeviceManager/getCameraState", "application/json", `{"uniqueChannels":[-1]}`},
		{"REST POST [0,1,2]", http.MethodPost, "/cgi-bin/api/LogicDeviceManager/getCameraState", "application/json", `{"uniqueChannels":[0,1,2]}`},
	}
	for _, f := range formas {
		cS, cancelS := context.WithTimeout(ctx, 20*time.Second)
		var corpoReq []byte
		if f.corpo != "" {
			corpoReq = []byte(f.corpo)
		}
		status, corpo, err := cli.EnviarBruto(cS, f.metodo, f.caminho, f.tipo, corpoReq)
		cancelS()
		if err != nil {
			r.linha("getCameraState %s: erro: %v", f.nome, err)
			continue
		}
		r.linha("getCameraState %s: status %d, %d bytes:", f.nome, status, len(corpo))
		for _, l := range strings.Split(redigirJSON(corpo, 800), "\n") {
			r.linha("    %s", l)
		}
		if status/100 == 2 {
			break
		}
	}
	r.linha("fim. Copie o relatório acima (sem senhas de gravador nem de câmera).")
	return 0
}

// diagnosticarEscritaConfig prova que o setConfig é aceito nesses grupos sem
// mudar nada: lê a sensibilidade do movimento do canal e grava o MESMO valor
// de volta, depois relê para conferir. É idempotente — a configuração fica
// igual. Só para ensaio de escrita, com aviso claro.
func diagnosticarEscritaConfig(ctx context.Context, host string, porta int, usuario, senha string, seguro bool, canal int, out, errOut io.Writer) int {
	fmt.Fprintln(errOut, "Atenção: este teste GRAVA no gravador — mas o mesmo valor que leu (idempotente, não muda a configuração). Faz login; se a senha estiver errada, pode bloquear o usuário.")
	fmt.Fprintln(errOut)
	ch := canal - 1
	chave := fmt.Sprintf("MotionDetect[%d].MotionDetectWindow[0].Sensitive", ch)
	r := &relatorio{out: out, senha: senha}
	r.linha("visor %s — ensaio de ESCRITA idempotente no canal %d (ch=%d) de %s (usuário %q)", versao, canal, ch, host, usuario)
	r.linha("data: %s", time.Now().Format("2006-01-02 15:04:05"))
	r.linha("chave de teste: table.%s (grava o mesmo valor lido)", chave)
	cli := digest.NovoCliente(host, porta, usuario, senha, 30*time.Second, seguro)

	ler := func() (string, bool) {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		texto, err := cli.Texto(c, "/cgi-bin/configManager.cgi?action=getConfig&name=MotionDetect")
		if err != nil {
			r.linha("getConfig: erro: %v", err)
			return "", false
		}
		for _, l := range strings.Split(texto, "\n") {
			l = strings.TrimRight(l, "\r")
			if p := "table." + chave + "="; strings.HasPrefix(l, p) {
				return strings.TrimSpace(strings.TrimPrefix(l, p)), true
			}
		}
		r.linha("getConfig: a chave %s não veio na resposta", chave)
		return "", false
	}

	antes, ok := ler()
	if !ok {
		return 1
	}
	r.linha("valor antes: %s", antes)

	// Grava o MESMO valor de volta.
	c2, cancel2 := context.WithTimeout(ctx, 30*time.Second)
	resp, err := cli.Texto(c2, fmt.Sprintf("/cgi-bin/configManager.cgi?action=setConfig&%s=%s", chave, url.QueryEscape(antes)))
	cancel2()
	if err != nil {
		r.linha("setConfig: erro: %v", err)
		r.linha("→ a gravação NÃO foi aceita neste firmware; a tela de configurar não funcionaria.")
		return 1
	}
	r.linha("setConfig: resposta %q", resumir(resp))

	depois, ok := ler()
	if !ok {
		return 1
	}
	r.linha("valor depois: %s", depois)
	if depois == antes {
		r.linha("→ OK: setConfig aceito e conferência bate (%s). A gravação funciona nesses grupos.", depois)
	} else {
		r.linha("→ ATENÇÃO: o valor mudou de %s para %s — conferir antes de confiar na tela.", antes, depois)
	}
	r.linha("fim. Nada mudou de fato (gravou o mesmo valor).")
	return 0
}

// diagnosticarConfigCamera lê (só leitura) os grupos de configuração da câmera
// do canal e imprime os campos, para conferir se o firmware de teste os
// oferece e se batem com o que o Visor espera (grade 22×18, índice duplo do
// VideoColor, índices do TimeSection). NÃO grava nada. Qualquer senha é
// ocultada.
func diagnosticarConfigCamera(ctx context.Context, host string, porta int, usuario, senha string, seguro bool, canal int, out, errOut io.Writer) int {
	fmt.Fprintln(errOut, "Atenção: faz login no gravador (só leitura, não grava nada); se a senha estiver errada, ele pode bloquear o usuário.")
	fmt.Fprintln(errOut)
	ch := canal - 1
	r := &relatorio{out: out, senha: senha}
	r.linha("visor %s — configuração da câmera %d (canal %d, ch=%d) do gravador %s (usuário %q, senha com %d caracteres%s)",
		versao, canal, canal, ch, host, usuario, len([]rune(senha)), especiais(senha))
	r.linha("data: %s", time.Now().Format("2006-01-02 15:04:05"))
	r.linha("SÓ LEITURA: este diagnóstico não grava nada no gravador.")
	cli := digest.NovoCliente(host, porta, usuario, senha, 30*time.Second, seguro)

	for _, grupo := range []string{"MotionDetect", "VideoColor", "LossDetect", "BlindDetect"} {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		texto, err := cli.Texto(c, "/cgi-bin/configManager.cgi?action=getConfig&name="+grupo)
		cancel()
		if err != nil {
			r.linha("")
			r.linha("%s: erro: %v", grupo, err)
			continue
		}
		// Só as linhas deste canal, para o relatório não virar as 16 câmeras.
		prefixo := fmt.Sprintf("table.%s[%d]", grupo, ch)
		var linhas []string
		maxRegiao, nRegiao := 0, 0
		for _, l := range strings.Split(texto, "\n") {
			l = strings.TrimRight(l, "\r")
			if !strings.HasPrefix(l, prefixo) {
				continue
			}
			if strings.Contains(strings.ToLower(l), "password") {
				if j := strings.IndexByte(l, '='); j >= 0 {
					l = l[:j+1] + "***"
				}
			}
			linhas = append(linhas, l)
			if strings.Contains(l, ".Region[") {
				if j := strings.IndexByte(l, '='); j >= 0 {
					if n, e := strconv.Atoi(strings.TrimSpace(l[j+1:])); e == nil {
						nRegiao++
						if bits := bitLen(n); bits > maxRegiao {
							maxRegiao = bits
						}
					}
				}
			}
		}
		r.linha("")
		r.linha("%s[%d]: %d campos deste canal", grupo, ch, len(linhas))
		if grupo == "MotionDetect" && nRegiao > 0 {
			r.linha("  resumo da grade: %d linhas Region, até %d colunas (bit mais alto visto)", nRegiao, maxRegiao)
		}
		for _, l := range linhas {
			r.linha("  %s", l)
		}
	}
	r.linha("")
	r.linha("fim. Copie o relatório acima (sem senhas). Nada foi gravado.")
	return 0
}

// bitLen diz quantos bits tem o número (para deduzir quantas colunas a grade
// de movimento usa).
func bitLen(n int) int {
	b := 0
	for n > 0 {
		b++
		n >>= 1
	}
	return b
}

// redigirJSON devolve o JSON legível com todo campo cujo nome contém
// "password" (maiúsc./minúsc.) trocado por "***", truncado em max. Se não for
// JSON, descarta as linhas que contêm "password" e trunca.
func redigirJSON(raw []byte, max int) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		// Não é JSON (resposta chave=valor): mascara o valor das chaves com
		// "password", mantendo a chave para a gente saber que ela existe.
		var ls []string
		for _, l := range strings.Split(string(raw), "\n") {
			if strings.Contains(strings.ToLower(l), "password") {
				if j := strings.IndexAny(l, "=:"); j >= 0 {
					l = l[:j+1] + "***"
				} else {
					continue
				}
			}
			ls = append(ls, strings.TrimRight(l, "\r"))
		}
		return truncar(strings.TrimSpace(strings.Join(ls, "\n")), max)
	}
	redigirSenhas(v)
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "(resposta ilegível)"
	}
	return truncar(string(b), max)
}

// redigirSenhas zera, no lugar, qualquer valor de chave que contenha
// "password" em qualquer nível do JSON.
func redigirSenhas(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if strings.Contains(strings.ToLower(k), "password") {
				x[k] = "***"
			} else {
				redigirSenhas(val)
			}
		}
	case []any:
		for _, e := range x {
			redigirSenhas(e)
		}
	}
}

func truncar(s string, max int) string {
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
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

// portas diz quais estão abertas (só conecta, sem login).
func (r *relatorio) portas(host string, ps ...int) {
	for _, p := range ps {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(p)), 3*time.Second)
		if err != nil {
			r.linha("porta %d: fechada ou sem resposta (%v)", p, err)
			continue
		}
		c.Close()
		r.linha("porta %d: aberta", p)
	}
}

// diagnosticarSemLogin mostra como o aparelho atende sem mandar usuário nem
// senha: o desafio de login da API e se o vídeo é RTSP puro ou sobre TLS
// (o pedido sem login para no 401, que já prova que o RTSP responde).
func diagnosticarSemLogin(ctx context.Context, host string, portaHTTP, portaRTSP, canal int, seguro bool, out io.Writer) int {
	r := &relatorio{out: out}
	r.linha("visor %s — diagnóstico sem login de %s", versao, host)
	r.linha("data: %s", time.Now().Format("2006-01-02 15:04:05"))
	r.portas(host, portaHTTP, portaRTSP, 37777)
	cli := digest.NovoCliente(host, portaHTTP, "", "", 15*time.Second, seguro)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cli.Base+"/cgi-bin/magicBox.cgi?action=getDeviceType", nil)
	if err != nil {
		r.linha("API: erro: %v", err)
		return 1
	}
	if res, err := cli.HTTP.Do(req); err != nil {
		r.linha("API: erro: %v", err)
	} else {
		res.Body.Close()
		r.linha("API: %s, login pedido: %q", res.Status, res.Header.Values("WWW-Authenticate"))
	}
	portaTLS := portaHTTP
	if !seguro {
		portaTLS = 443
	}
	for _, t := range []struct {
		nome  string
		porta int
		tls   bool
	}{{"RTSP sobre TLS", portaTLS, true}, {"RTSP puro", portaRTSP, false}} {
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		s, err := rtsp.Conectar(c, rtsp.Opcoes{Host: host, Porta: t.porta, TLS: t.tls,
			Caminho: fmt.Sprintf("/cam/realmonitor?channel=%d&subtype=0", canal)})
		cancel()
		switch {
		case errors.Is(err, digest.ErrSenhaRecusada):
			r.linha("%s (porta %d): responde e pede login", t.nome, t.porta)
		case err != nil:
			r.linha("%s (porta %d): erro: %v", t.nome, t.porta, err)
		default:
			s.Fechar()
			r.linha("%s (porta %d): responde e toca sem login", t.nome, t.porta)
		}
	}
	r.linha("fim (nenhuma senha foi enviada).")
	return 0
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
		if religar := semEco(f); religar != nil {
			defer func() {
				religar()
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

// diagnosticarONVIF testa só o ONVIF: a hora sem login, um pedido com login
// e, se ele passar, os serviços e as câmeras (perfis), com um trecho das
// respostas cruas. Se o login falhar, para.
func diagnosticarONVIF(ctx context.Context, host string, porta int, usuario, senha string, seguro bool, out, errOut io.Writer) int {
	fmt.Fprintln(errOut, "Atenção: é 1 login no gravador pelo ONVIF; se a senha estiver errada, o diagnóstico para.")
	fmt.Fprintln(errOut)
	r := &relatorio{out: out, senha: senha}
	r.linha("visor %s — diagnóstico ONVIF de %s:%d (usuário %q, senha com %d caracteres%s)", versao, host, porta, usuario, len([]rune(senha)), especiais(senha))
	r.linha("data: %s", time.Now().Format("2006-01-02 15:04:05"))
	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	ov := onvif.Novo(host, porta, usuario, senha, seguro)
	if err := ov.Sincronizar(ctx); err != nil {
		r.linha("GetSystemDateAndTime (sem login): erro: %v", err)
	} else {
		r.linha("GetSystemDateAndTime (sem login): relógio do aparelho %+v em relação a este computador", ov.Deslocamento)
	}
	d, err := ov.Informacoes(ctx)
	if err != nil {
		r.linha("GetDeviceInformation: erro: %v", err)
		r.linha("fim (login não passou; nada mais foi tentado).")
		return 1
	}
	r.linha("GetDeviceInformation: OK — %s %s, firmware %s", d.Fabricante, d.Modelo, d.Firmware)
	if err := ov.Servicos(ctx); err != nil {
		r.linha("GetCapabilities/GetServices: erro: %v", err)
	}
	r.linha("serviços: mídia %q, Media2 %q, PTZ %q, gravações %q, busca %q, reprodução %q", ov.Media, ov.Media2, ov.PTZ, ov.Gravacao, ov.Busca, ov.Reproducao)
	cru := func(nome, caminho, corpo string) {
		if caminho == "" {
			caminho = "/onvif/device_service"
		}
		b, err := ov.Pedir(ctx, caminho, corpo)
		if err != nil {
			r.linha("%s em %s: erro: %v", nome, caminho, err)
			return
		}
		r.linha("%s em %s: %d bytes, %d perfis. Início da resposta:", nome, caminho, len(b), strings.Count(string(b), "Profiles token="))
		t := string(b)
		if i := strings.Index(t, "Body>"); i >= 0 {
			t = t[i+5:]
		}
		if len(t) > 2500 {
			t = t[:2500] + "…"
		}
		r.linha("  %s", t)
	}
	cru("GetServices", "", `<GetServices xmlns="http://www.onvif.org/ver10/device/wsdl"><IncludeCapability>false</IncludeCapability></GetServices>`)
	cru("GetProfiles (Media)", ov.Media, `<GetProfiles xmlns="http://www.onvif.org/ver10/media/wsdl"/>`)
	if ov.Media2 != "" {
		cru("GetProfiles (Media2)", ov.Media2, `<GetProfiles xmlns="http://www.onvif.org/ver20/media/wsdl"><Type>All</Type></GetProfiles>`)
	}
	cru("GetVideoSources (Media)", ov.Media, `<GetVideoSources xmlns="http://www.onvif.org/ver10/media/wsdl"/>`)
	ps, err := ov.Perfis(ctx)
	if err != nil {
		r.linha("Perfis: erro: %v", err)
	} else {
		cams := onvif.Cameras(ps)
		r.linha("câmeras para o Visor: %d (de %d perfis; Media2: %v)", len(cams), len(ps), ov.UsarMedia2)
		if len(cams) > 0 {
			if u, err := ov.EnderecoRTSP(ctx, cams[0].Principal.Token); err != nil {
				r.linha("GetStreamUri (câmera 1): erro: %v", err)
			} else {
				r.linha("GetStreamUri (câmera 1): %s", semCredenciais(u))
			}
		}
	}
	// Gravações (Profile G): lista e trechos das últimas 2 horas da primeira.
	if ov.Busca == "" || ov.Reproducao == "" {
		r.linha("gravações: o gravador não anuncia busca (%q) e reprodução (%q)", ov.Busca, ov.Reproducao)
	} else {
		ini := time.Now()
		gs, err := ov.GravacoesPorLista(ctx)
		if err != nil {
			r.linha("GetRecordings: erro (%s): %v", time.Since(ini).Round(time.Millisecond), err)
		} else {
			r.linha("GetRecordings: %d gravações em %s", len(gs), time.Since(ini).Round(time.Millisecond))
		}
		ini = time.Now()
		gs2, err := ov.GravacoesPorBusca(ctx)
		if err != nil {
			r.linha("FindRecordings: erro (%s): %v", time.Since(ini).Round(time.Millisecond), err)
		} else {
			r.linha("FindRecordings: %d gravações em %s", len(gs2), time.Since(ini).Round(time.Millisecond))
			if len(gs2) > 0 {
				gs = gs2 // a busca traz o período de cada uma
			}
		}
		for i, x := range gs {
			if i == 6 {
				r.linha("  …")
				break
			}
			var tr []string
			for _, t := range x.Trilhas {
				tr = append(tr, t.Tipo+":"+t.Token)
			}
			r.linha("  %q fonte %q nome %q, de %s até %s, trilhas %v, %s", x.Token, x.Fonte, x.Nome,
				x.De.Format(time.RFC3339), x.Ate.Format(time.RFC3339), tr, x.Situacao)
		}
		if len(gs) > 0 {
			ate := time.Now().UTC().Add(ov.Deslocamento)
			ini = time.Now()
			fs, aprox, err := ov.Trechos(ctx, gs[0], ate.Add(-2*time.Hour), ate)
			if err != nil {
				r.linha("FindEvents (%s, últimas 2 h): erro (%s): %v", gs[0].Token, time.Since(ini).Round(time.Millisecond), err)
			} else {
				r.linha("FindEvents (%s, últimas 2 h, em %s): %d trechos (aproximado: %v) %v", gs[0].Token, time.Since(ini).Round(time.Millisecond), len(fs), aprox, fs)
			}
			if u, err := ov.EnderecoReproducao(ctx, gs[0].Token); err != nil {
				r.linha("GetReplayUri: erro: %v", err)
			} else {
				r.linha("GetReplayUri (%s): %s", gs[0].Token, semCredenciais(u))
			}
		}
	}
	r.linha("fim. Copie o relatório acima (não tem a senha).")
	return 0
}
