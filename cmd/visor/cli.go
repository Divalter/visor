// Subcomandos de linha de comando para automação: descobrir gravadores na
// rede e operá-los (identificar, canais, gravações, alertas, baixar, foto,
// PTZ, configuração, relógio, reiniciar). Tudo fala só com o gravador, na
// rede local; nada sai para a internet.
//
// Credencial (duas formas, a senha NUNCA vai em opção de linha de comando):
//   - ad-hoc: ENDEREÇO + --usuario, com a senha em VISOR_SENHA ou perguntada
//     sem eco;
//   - pelo cofre: --gravador NOME, com a senha-mestra em VISOR_COFRE_SENHA ou
//     perguntada sem eco.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"sort"
	"strings"
	"time"

	"visor/internal/aparelho"
	"visor/internal/cofre"
	"visor/internal/descoberta"
)

// ---------- infraestrutura comum ----------

// conexao reúne as opções que dizem em qual gravador operar.
type conexao struct {
	gravador  *string
	cofreArq  *string
	usuario   *string
	portaHTTP *int
	portaRTSP *int
	seguro    *bool
}

func registrarConexao(fs *flag.FlagSet) *conexao {
	return &conexao{
		gravador:  fs.String("gravador", "", "nome do gravador salvo no cofre (em vez do ENDEREÇO)"),
		cofreArq:  fs.String("cofre", "", "arquivo do cofre (padrão: o do aplicativo)"),
		usuario:   fs.String("usuario", "admin", "usuário do gravador (modo ad-hoc, com ENDEREÇO)"),
		portaHTTP: fs.Int("porta-http", 80, "porta da API HTTP"),
		portaRTSP: fs.Int("porta-rtsp", 554, "porta do RTSP (vídeo)"),
		seguro:    fs.Bool("https", false, "aparelho em modo seguro (API e RTSP sobre TLS na 443)"),
	}
}

// parsePosicional analisa as opções deixando o ENDEREÇO em qualquer posição
// (antes ou depois das opções) e devolve os argumentos posicionais.
func parsePosicional(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// resolver devolve o gravador escolhido (do cofre pelo nome, ou montado do
// ENDEREÇO) e uma função para fechar o cofre. A senha nunca vem de opção.
func (c *conexao) resolver(pos []string, in io.Reader, errOut io.Writer) (cofre.Gravador, func(), error) {
	if *c.gravador != "" {
		caminho := *c.cofreArq
		if caminho == "" {
			p, err := cofre.CaminhoPadrao()
			if err != nil {
				return cofre.Gravador{}, nil, err
			}
			caminho = p
		}
		senha := os.Getenv("VISOR_COFRE_SENHA")
		if senha == "" {
			var err error
			if senha, err = lerSenha(in, errOut, "Senha do cofre: "); err != nil || senha == "" {
				return cofre.Gravador{}, nil, errors.New("senha do cofre não informada")
			}
		}
		cf, err := cofre.Abrir(caminho, senha)
		if err != nil {
			return cofre.Gravador{}, nil, err
		}
		for _, g := range cf.Gravadores() {
			if strings.EqualFold(g.Nome, *c.gravador) {
				return g, cf.Fechar, nil
			}
		}
		cf.Fechar()
		return cofre.Gravador{}, nil, fmt.Errorf("gravador %q não está no cofre", *c.gravador)
	}
	if len(pos) == 0 {
		return cofre.Gravador{}, nil, errors.New("informe o ENDEREÇO do gravador ou --gravador NOME")
	}
	endereco := pos[0]
	senha := os.Getenv("VISOR_SENHA")
	if senha == "" {
		var err error
		if senha, err = lerSenha(in, errOut, fmt.Sprintf("Senha de %s em %s: ", *c.usuario, endereco)); err != nil || senha == "" {
			return cofre.Gravador{}, nil, errors.New("senha não informada")
		}
	}
	g := cofre.Gravador{
		Nome: endereco, Endereco: endereco, PortaHTTP: *c.portaHTTP, PortaRTSP: *c.portaRTSP,
		Usuario: *c.usuario, Senha: senha, Seguro: *c.seguro,
	}
	return g, func() {}, nil
}

// aparelhoCGI resolve o alvo e exige que ele fale a API HTTP (Intelbras); os
// comandos abaixo não passam pelo ONVIF.
func (c *conexao) aparelhoCGI(pos []string, in io.Reader, errOut io.Writer) (*aparelho.Aparelho, cofre.Gravador, func(), error) {
	g, fechar, err := c.resolver(pos, in, errOut)
	if err != nil {
		return nil, g, nil, err
	}
	if g.EhONVIF() {
		fechar()
		return nil, g, nil, errors.New("este comando é só para gravadores Intelbras (API HTTP); o gravador escolhido é ONVIF")
	}
	return aparelho.Novo(g), g, fechar, nil
}

// notaSenha lembra como informar a senha nos comandos que fazem login.
const notaSenha = `A senha NUNCA vai em opção (apareceria no "ps", no histórico do shell e nos
logs). Informe pelo ambiente, ou deixe o Visor perguntar sem mostrar:
  VISOR_SENHA        senha do gravador        (modo por ENDEREÇO + --usuario)
  VISOR_COFRE_SENHA  senha-mestra do cofre    (modo --gravador NOME)
`

// usar monta uma ajuda focada no comando (resumo, uso, opções e exemplos),
// no lugar do paredão geral. É mostrada em "visor COMANDO -h" e nos erros de
// opção. pedeSenha acrescenta a nota sobre a senha.
func usar(fs *flag.FlagSet, errOut io.Writer, pedeSenha bool, resumo, uso string, exemplos ...string) {
	fs.Usage = func() {
		fmt.Fprintf(errOut, "%s\n\nUso:\n  %s\n\nOpções:\n", resumo, uso)
		fs.PrintDefaults()
		if len(exemplos) > 0 {
			fmt.Fprint(errOut, "\nExemplos:\n")
			for _, e := range exemplos {
				fmt.Fprintf(errOut, "  %s\n", e)
			}
		}
		if pedeSenha {
			fmt.Fprint(errOut, "\n"+notaSenha)
		}
	}
}

// escreverJSON imprime v como JSON indentado.
func escreverJSON(out io.Writer, v any) int {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(out, "erro ao gerar JSON: %v\n", err)
		return 1
	}
	return 0
}

// falhar imprime o erro no stderr e devolve 1 (erro de execução).
func falhar(errOut io.Writer, err error) int {
	fmt.Fprintf(errOut, "erro: %v\n", err)
	return 1
}

// erroUso é para quando falta uma opção obrigatória: mostra o erro e, logo
// abaixo, a ajuda focada do comando. Devolve 2 (erro de uso).
func erroUso(fs *flag.FlagSet, errOut io.Writer, msg string) int {
	fmt.Fprintf(errOut, "erro: %s\n\n", msg)
	fs.Usage()
	return 2
}

const horaLocal = "2006-01-02 15:04:05"

// parseHora lê um instante: vazio = padrão; data/hora absoluta
// (2006-01-02[ 15:04[:05]]); ou uma duração (ex.: 24h, 90m) contada a partir
// de agora para trás.
func parseHora(s string, agora, padrao time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return padrao, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", horaLocal, "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	if d, err := time.ParseDuration(s); err == nil {
		return agora.Add(-d), nil
	}
	return time.Time{}, fmt.Errorf("não entendi a hora %q (use 2006-01-02 15:04:05 ou uma duração como 24h)", s)
}

// ---------- descobrir ----------

func cmdDescobrir(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := novoFlags("descobrir", errOut)
	rede := fs.String("rede", "", "rede(s) a varrer, ex.: 192.168.1.0/24 (sem isto, faz descoberta ONVIF por multicast)")
	comoJSON := fs.Bool("json", false, "saída em JSON")
	espera := fs.Duration("espera", 0, "espera por conexão na varredura (padrão 800ms) ou pela descoberta ONVIF (padrão 2s)")
	paralelo := fs.Int("paralelo", 256, "quantos endereços varrer ao mesmo tempo")
	limite := fs.Int("limite", 65536, "máximo de endereços na varredura")
	usar(fs, errOut, false,
		"Procura gravadores na rede. Sem --rede, escuta os aparelhos ONVIF\n"+
			"que se anunciam (multicast); com --rede, varre os endereços dados.",
		"visor descobrir [--rede REDE] [--json] [--espera D] [--paralelo N]",
		"visor descobrir --json",
		"visor descobrir --rede 192.168.1.0/24 --json",
		"visor descobrir --rede 10.0.0.1-50,10.0.1.0/24")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *rede == "" {
		esp := *espera
		if esp == 0 {
			esp = 2 * time.Second
		}
		achados, err := descoberta.Buscar(ctx, "", esp)
		if err != nil {
			return falhar(errOut, err)
		}
		if *comoJSON {
			if achados == nil {
				achados = []descoberta.Aparelho{}
			}
			return escreverJSON(out, achados)
		}
		if len(achados) == 0 {
			fmt.Fprintln(out, "nenhum aparelho ONVIF respondeu")
			return 0
		}
		for _, a := range achados {
			fmt.Fprintf(out, "%s\t%s\t%s\n", a.IP, nvl(a.Fabricante, "?"), nvl(a.Modelo, a.Nome))
		}
		return 0
	}

	alvos, err := descoberta.Alvos(*rede, *limite)
	if err != nil {
		return falhar(errOut, err)
	}
	s := descoberta.Sonda{PortaHTTP: 80, PortaRTSP: 554, Espera: *espera}
	achados := []descoberta.Achado{}
	descoberta.Varrer(ctx, alvos, s, *paralelo, func(a descoberta.Achado) {
		achados = append(achados, a)
	}, func(int) {})
	sort.Slice(achados, func(i, j int) bool { return menorIP(achados[i].IP, achados[j].IP) })
	if *comoJSON {
		return escreverJSON(out, achados)
	}
	if len(achados) == 0 {
		fmt.Fprintf(out, "nenhum gravador encontrado em %s (%d endereços)\n", *rede, len(alvos))
		return 0
	}
	for _, a := range achados {
		fmt.Fprintf(out, "%s\tportas %v\t%s\n", a.IP, a.Portas, nvl(a.Realm, a.Modelo))
	}
	return 0
}

func menorIP(a, b string) bool {
	x, err1 := netip.ParseAddr(a)
	y, err2 := netip.ParseAddr(b)
	if err1 != nil || err2 != nil {
		return a < b
	}
	return x.Less(y)
}

func nvl(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ---------- identificar ----------

func cmdIdentificar(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("identificar", errOut)
	con := registrarConexao(fs)
	comoJSON := fs.Bool("json", false, "saída em JSON")
	usar(fs, errOut, true,
		"Identifica o gravador: modelo, firmware, série, MAC, relógio, câmeras\ne capacidades de cada canal.",
		"visor identificar [opções] ENDEREÇO   (ou --gravador NOME)",
		"VISOR_SENHA=... visor identificar 192.168.1.10 --usuario admin",
		"VISOR_SENHA=... visor identificar 192.168.1.10 --usuario admin --json",
		"VISOR_COFRE_SENHA=... visor identificar --gravador \"Loja Centro\"")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	ap, g, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	info, err := ap.Identificar(ctx)
	if err != nil {
		return falhar(errOut, err)
	}
	det, _ := ap.Detalhes(ctx) // best-effort: firmware, série, câmeras, capacidades

	saida := struct {
		Endereco        string               `json:"endereco"`
		Modelo          string               `json:"modelo"`
		Serie           string               `json:"serie,omitempty"`
		Fabricante      string               `json:"fabricante,omitempty"`
		Firmware        string               `json:"firmware,omitempty"`
		Hardware        string               `json:"hardware,omitempty"`
		MAC             string               `json:"mac,omitempty"`
		Relogio         time.Time            `json:"relogio"`
		DeslocamentoSeg float64              `json:"deslocamentoSeg"`
		Canais          []cofre.Canal        `json:"canais"`
		Estado          []cofre.EstadoCanal  `json:"estado,omitempty"`
		Cameras         []cofre.CameraRemota `json:"cameras,omitempty"`
		Avisos          []string             `json:"avisos,omitempty"`
	}{
		Endereco: g.Endereco, Modelo: info.Modelo, Serie: info.Serie,
		Relogio: info.Relogio, DeslocamentoSeg: info.Deslocamento.Seconds(),
		Canais: info.Canais, Avisos: info.Avisos,
	}
	if det != nil {
		saida.Serie = nvl(det.Serie, saida.Serie)
		saida.Fabricante, saida.Firmware, saida.Hardware, saida.MAC = det.Fabricante, det.Firmware, det.Hardware, det.MAC
		saida.Estado, saida.Cameras = det.Canais, det.Cameras
		if saida.Modelo == "" {
			saida.Modelo = det.Modelo
		}
	}
	if *comoJSON {
		return escreverJSON(out, saida)
	}
	fmt.Fprintf(out, "Endereço:   %s\n", saida.Endereco)
	fmt.Fprintf(out, "Modelo:     %s\n", nvl(saida.Modelo, "?"))
	if saida.Fabricante != "" {
		fmt.Fprintf(out, "Fabricante: %s\n", saida.Fabricante)
	}
	if saida.Firmware != "" {
		fmt.Fprintf(out, "Firmware:   %s\n", saida.Firmware)
	}
	if saida.Serie != "" {
		fmt.Fprintf(out, "Série:      %s\n", saida.Serie)
	}
	if saida.MAC != "" {
		fmt.Fprintf(out, "MAC:        %s\n", saida.MAC)
	}
	fmt.Fprintf(out, "Relógio:    %s (%.0fs em relação a este computador)\n", saida.Relogio.Local().Format(horaLocal), saida.DeslocamentoSeg)
	fmt.Fprintf(out, "Câmeras:    %d\n", len(saida.Canais))
	for _, w := range saida.Avisos {
		fmt.Fprintf(out, "Aviso:      %s\n", w)
	}
	return 0
}

// ---------- canais ----------

func cmdCanais(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("canais", errOut)
	con := registrarConexao(fs)
	comoJSON := fs.Bool("json", false, "saída em JSON")
	usar(fs, errOut, true,
		"Lista o número e o nome de cada câmera do gravador.",
		"visor canais [opções] ENDEREÇO   (ou --gravador NOME)",
		"VISOR_SENHA=... visor canais 192.168.1.10 --usuario admin",
		"VISOR_SENHA=... visor canais 192.168.1.10 --usuario admin --json")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	canais, err := ap.Canais(ctx)
	if err != nil {
		return falhar(errOut, err)
	}
	if *comoJSON {
		return escreverJSON(out, canais)
	}
	for _, c := range canais {
		fmt.Fprintf(out, "%2d\t%s\n", c.Numero, nvl(c.Nome, fmt.Sprintf("Câmera %d", c.Numero)))
	}
	return 0
}

// ---------- gravacoes / alertas ----------

func cmdGravacoes(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, soEventos bool) int {
	nome := "gravacoes"
	if soEventos {
		nome = "alertas"
	}
	fs := novoFlags(nome, errOut)
	con := registrarConexao(fs)
	canal := fs.Int("canal", 1, "número da câmera (começa em 1)")
	deS := fs.String("de", "24h", "início: data/hora (2026-12-18 08:00) ou duração atrás (24h, 90m)")
	ateS := fs.String("ate", "", "fim: data/hora ou duração atrás (padrão: agora)")
	comoJSON := fs.Bool("json", false, "saída em JSON")
	resumo := "Lista as gravações de uma câmera num período (início, duração, caminho)."
	if soEventos {
		resumo = "Lista só as gravações disparadas por alarme (movimento, obstrução,\nperda de vídeo…), com o código do evento."
	}
	usar(fs, errOut, true, resumo,
		"visor "+nome+" --canal N [--de 24h] [--ate ...] [--json] [opções] ENDEREÇO",
		"VISOR_SENHA=... visor "+nome+" 192.168.1.10 --usuario admin --canal 1",
		"VISOR_SENHA=... visor "+nome+" 192.168.1.10 --usuario admin --canal 1 --de \"2026-12-18 08:00\" --ate \"2026-12-18 18:00\" --json")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	agora := time.Now()
	de, err := parseHora(*deS, agora, agora.Add(-24*time.Hour))
	if err != nil {
		return falhar(errOut, err)
	}
	ate, err := parseHora(*ateS, agora, agora)
	if err != nil {
		return falhar(errOut, err)
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	var trechos []aparelho.Trecho
	if soEventos {
		trechos, err = ap.BuscarAlertas(ctx, *canal, de, ate)
	} else {
		trechos, err = ap.Buscar(ctx, *canal, de, ate)
	}
	if err != nil {
		return falhar(errOut, err)
	}
	if *comoJSON {
		return escreverJSON(out, trechos)
	}
	if len(trechos) == 0 {
		fmt.Fprintln(out, "nada encontrado no período")
		return 0
	}
	for _, t := range trechos {
		linha := fmt.Sprintf("%s\t%s\t%s", t.Inicio.Local().Format(horaLocal), duracao(t.Inicio, t.Fim), t.Caminho)
		if t.Evento != "" {
			linha += "\t" + t.Evento
		}
		fmt.Fprintln(out, linha)
	}
	return 0
}

func duracao(de, ate time.Time) string {
	d := ate.Sub(de).Round(time.Second)
	return d.String()
}

// ---------- baixar ----------

func cmdBaixar(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("baixar", errOut)
	con := registrarConexao(fs)
	caminho := fs.String("caminho", "", "caminho do trecho no gravador (o campo \"caminho\" da listagem)")
	saida := fs.String("o", "", "arquivo .dav de saída (padrão: o nome do trecho)")
	usar(fs, errOut, true,
		"Baixa um trecho gravado para um arquivo .dav. O --caminho é o campo\n\"caminho\" que `visor gravacoes` mostra.",
		"visor baixar --caminho CAMINHO [-o arquivo.dav] [opções] ENDEREÇO",
		"VISOR_SENHA=... visor baixar 192.168.1.10 --usuario admin \\",
		"  --caminho /mnt/dvr/2026-12-18/001/dav/08.00.00-08.05.00.dav -o manha.dav")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	if *caminho == "" {
		return erroUso(fs, errOut, "informe --caminho (o campo \"caminho\" que `visor gravacoes` mostra)")
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	dest := *saida
	if dest == "" {
		dest = nomeArquivoDe(*caminho)
	}
	f, err := os.Create(dest)
	if err != nil {
		return falhar(errOut, err)
	}
	defer f.Close()
	n, err := ap.Baixar(ctx, *caminho, f, nil)
	if err != nil {
		os.Remove(dest)
		return falhar(errOut, err)
	}
	fmt.Fprintf(errOut, "salvo %s (%d bytes)\n", dest, n)
	return 0
}

func nomeArquivoDe(caminho string) string {
	caminho = strings.TrimRight(caminho, "/")
	if i := strings.LastIndexByte(caminho, '/'); i >= 0 {
		caminho = caminho[i+1:]
	}
	if caminho == "" {
		return "trecho.dav"
	}
	if !strings.HasSuffix(strings.ToLower(caminho), ".dav") {
		caminho += ".dav"
	}
	return caminho
}

// ---------- foto ----------

func cmdFoto(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("foto", errOut)
	con := registrarConexao(fs)
	canal := fs.Int("canal", 1, "número da câmera (começa em 1)")
	saida := fs.String("o", "", "arquivo .jpg de saída (padrão: foto-cN.jpg)")
	usar(fs, errOut, true,
		"Salva uma foto (snapshot) do que a câmera vê agora, num .jpg.",
		"visor foto [--canal N] [-o foto.jpg] [opções] ENDEREÇO",
		"VISOR_SENHA=... visor foto 192.168.1.10 --usuario admin --canal 1 -o entrada.jpg")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	img, err := ap.Foto(ctx, *canal)
	if err != nil {
		return falhar(errOut, err)
	}
	dest := *saida
	if dest == "" {
		dest = fmt.Sprintf("foto-c%d.jpg", *canal)
	}
	if err := os.WriteFile(dest, img, 0o644); err != nil {
		return falhar(errOut, err)
	}
	fmt.Fprintf(errOut, "salvo %s (%d bytes)\n", dest, len(img))
	return 0
}

// ---------- ptz ----------

var movimentosPTZ = map[string]string{
	"cima": "Up", "baixo": "Down", "esquerda": "Left", "direita": "Right",
	"cima-esquerda": "LeftUp", "cima-direita": "RightUp",
	"baixo-esquerda": "LeftDown", "baixo-direita": "RightDown",
	"zoom+": "ZoomTele", "zoom-": "ZoomWide",
	"foco+": "FocusFar", "foco-": "FocusNear",
}

func cmdPTZ(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("ptz", errOut)
	con := registrarConexao(fs)
	canal := fs.Int("canal", 1, "número da câmera (começa em 1)")
	mover := fs.String("mover", "", "cima|baixo|esquerda|direita|cima-esquerda|...|zoom+|zoom-|foco+|foco- (ou o código cru)")
	velocidade := fs.Int("velocidade", 4, "velocidade de 1 a 8")
	dur := fs.Duration("duracao", 500*time.Millisecond, "quanto tempo manter o movimento antes de parar")
	usar(fs, errOut, true,
		"Move uma câmera PTZ por um tempo e para sozinho. Direções em português:\n"+
			"cima, baixo, esquerda, direita, cima-esquerda, cima-direita,\n"+
			"baixo-esquerda, baixo-direita, zoom+, zoom-, foco+, foco-.",
		"visor ptz --mover DIREÇÃO [--canal N] [--velocidade 1-8] [--duracao 500ms] [opções] ENDEREÇO",
		"VISOR_SENHA=... visor ptz 192.168.1.10 --usuario admin --canal 1 --mover cima --duracao 1s",
		"VISOR_SENHA=... visor ptz 192.168.1.10 --usuario admin --canal 1 --mover zoom+")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	if *mover == "" {
		return erroUso(fs, errOut, "informe --mover (ex.: --mover cima)")
	}
	codigo := *mover
	if c, ok := movimentosPTZ[strings.ToLower(codigo)]; ok {
		codigo = c
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	if err := ap.PTZ(ctx, *canal, codigo, true, *velocidade); err != nil {
		return falhar(errOut, err)
	}
	select {
	case <-time.After(*dur):
	case <-ctx.Done():
	}
	// Para o movimento mesmo se o contexto foi cancelado.
	parar, cancelar := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelar()
	if err := ap.PTZ(parar, *canal, codigo, false, *velocidade); err != nil {
		return falhar(errOut, err)
	}
	fmt.Fprintf(errOut, "movimento %q no canal %d por %s\n", *mover, *canal, dur.String())
	return 0
}

// ---------- config ----------

func cmdConfig(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "uso: visor config ler --grupo GRUPO ...  |  visor config gravar CHAVE=VALOR ...")
		return 2
	}
	switch args[0] {
	case "ler":
		return cmdConfigLer(ctx, args[1:], in, out, errOut)
	case "gravar":
		return cmdConfigGravar(ctx, args[1:], in, out, errOut)
	}
	fmt.Fprintf(errOut, "config: subcomando desconhecido %q (use ler ou gravar)\n", args[0])
	return 2
}

func cmdConfigLer(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("config ler", errOut)
	con := registrarConexao(fs)
	grupo := fs.String("grupo", "", "grupo de configuração (ex.: Encode, MotionDetect, Network)")
	comoJSON := fs.Bool("json", false, "saída em JSON")
	usar(fs, errOut, true,
		"Lê um grupo de configuração do gravador. Campos de senha são ocultados.\nGrupos permitidos: "+strings.Join(aparelho.Grupos, ", ")+".",
		"visor config ler --grupo GRUPO [--json] [opções] ENDEREÇO",
		"VISOR_SENHA=... visor config ler 192.168.1.10 --usuario admin --grupo Encode --json")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	if *grupo == "" {
		return erroUso(fs, errOut, "informe --grupo (ex.: --grupo Encode)")
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	valores, err := ap.LerConfig(ctx, *grupo)
	if err != nil {
		return falhar(errOut, err)
	}
	// A senha nunca sai: chaves de segredo são removidas.
	ocultas := 0
	for k := range valores {
		if aparelho.EhSegredo(k) {
			delete(valores, k)
			ocultas++
		}
	}
	if *comoJSON {
		return escreverJSON(out, valores)
	}
	chaves := make([]string, 0, len(valores))
	for k := range valores {
		chaves = append(chaves, k)
	}
	sort.Strings(chaves)
	for _, k := range chaves {
		fmt.Fprintf(out, "%s=%s\n", k, valores[k])
	}
	if ocultas > 0 {
		fmt.Fprintf(errOut, "(%d campo(s) de senha ocultados)\n", ocultas)
	}
	return 0
}

func cmdConfigGravar(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("config gravar", errOut)
	con := registrarConexao(fs)
	usar(fs, errOut, true,
		"Grava chaves de configuração no gravador (CHAVE=VALOR). Não grava campos\nde senha pela linha de comando — use a tela para isso.",
		"visor config gravar CHAVE=VALOR... [opções] ENDEREÇO",
		"VISOR_SENHA=... visor config gravar 192.168.1.10 --usuario admin \\",
		"  Encode[0].MainFormat[0].Video.FPS=15")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	// O primeiro posicional pode ser o ENDEREÇO; os CHAVE=VALOR são o resto.
	campos := map[string]string{}
	var endereco []string
	for _, p := range pos {
		if k, v, ok := strings.Cut(p, "="); ok {
			if aparelho.EhSegredo(k) {
				return falhar(errOut, fmt.Errorf("não grava campo de senha (%s) pela linha de comando; use o aplicativo", k))
			}
			campos[k] = v
		} else {
			endereco = append(endereco, p)
		}
	}
	if len(campos) == 0 {
		return erroUso(fs, errOut, "informe ao menos um CHAVE=VALOR (ex.: Encode[0].MainFormat[0].Video.FPS=15)")
	}
	ap, _, fechar, err := con.aparelhoCGI(endereco, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	if err := ap.GravarConfig(ctx, campos); err != nil {
		return falhar(errOut, err)
	}
	fmt.Fprintf(errOut, "gravado(s) %d campo(s)\n", len(campos))
	return 0
}

// ---------- hora ----------

func cmdHora(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("hora", errOut)
	con := registrarConexao(fs)
	acertar := fs.Bool("acertar", false, "acertar o relógio do gravador com a hora deste computador")
	comoJSON := fs.Bool("json", false, "saída em JSON")
	usar(fs, errOut, true,
		"Mostra o relógio do gravador e quanto ele está adiantado/atrasado em\nrelação a este computador. Com --acertar, acerta pela hora daqui.",
		"visor hora [--acertar] [--json] [opções] ENDEREÇO",
		"VISOR_SENHA=... visor hora 192.168.1.10 --usuario admin",
		"VISOR_SENHA=... visor hora 192.168.1.10 --usuario admin --acertar")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	if *acertar {
		if err := ap.AcertarHora(ctx, time.Now()); err != nil {
			return falhar(errOut, err)
		}
		fmt.Fprintln(errOut, "relógio acertado")
	}
	t, desloc, err := ap.Relogio(ctx)
	if err != nil {
		return falhar(errOut, err)
	}
	if *comoJSON {
		return escreverJSON(out, struct {
			Relogio         time.Time `json:"relogio"`
			DeslocamentoSeg float64   `json:"deslocamentoSeg"`
		}{t, desloc.Seconds()})
	}
	fmt.Fprintf(out, "%s (%.0fs em relação a este computador)\n", t.Local().Format(horaLocal), desloc.Seconds())
	return 0
}

// ---------- cofre ----------

func cmdCofre(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "uso: visor cofre resetar [--confirmar] [--cofre ARQUIVO]")
		return 2
	}
	switch args[0] {
	case "resetar":
		return cmdCofreResetar(args[1:], out, errOut)
	}
	fmt.Fprintf(errOut, "cofre: subcomando desconhecido %q (use resetar)\n", args[0])
	return 2
}

func cmdCofreResetar(args []string, out, errOut io.Writer) int {
	fs := novoFlags("cofre resetar", errOut)
	arq := fs.String("cofre", "", "arquivo do cofre (padrão: o do aplicativo)")
	confirmar := fs.Bool("confirmar", false, "confirma apagar o cofre (sem isto, não apaga)")
	usar(fs, errOut, false,
		"APAGA o cofre dos gravadores. Use quando a senha-mestra foi perdida:\n"+
			"sem ela não dá para abrir o cofre, e o app ficaria travado. Apagar não\n"+
			"revela nada (o conteúdo já é ilegível sem a senha) — mas os cadastros\n"+
			"somem e você terá que importar/cadastrar tudo de novo.",
		"visor cofre resetar --confirmar [--cofre ARQUIVO]",
		"visor cofre resetar --confirmar")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	caminho := *arq
	if caminho == "" {
		p, err := cofre.CaminhoPadrao()
		if err != nil {
			return falhar(errOut, err)
		}
		caminho = p
	}
	if !cofre.Existe(caminho) {
		fmt.Fprintln(errOut, "não há cofre para apagar")
		return 0
	}
	if !*confirmar {
		return erroUso(fs, errOut, "isto APAGA os cadastros (sem volta); repita com --confirmar")
	}
	if err := cofre.Resetar(caminho); err != nil {
		return falhar(errOut, err)
	}
	fmt.Fprintln(errOut, "cofre apagado; um novo será criado no próximo uso")
	return 0
}

// ---------- reiniciar ----------

func cmdReiniciar(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	fs := novoFlags("reiniciar", errOut)
	con := registrarConexao(fs)
	confirmar := fs.Bool("confirmar", false, "confirma o reinício (sem isto, não reinicia)")
	usar(fs, errOut, true,
		"Reinicia o gravador. Como é uma ação que derruba o aparelho por um tempo,\nexige --confirmar.",
		"visor reiniciar --confirmar [opções] ENDEREÇO",
		"VISOR_SENHA=... visor reiniciar 192.168.1.10 --usuario admin --confirmar")
	pos, err := parsePosicional(fs, args)
	if err != nil {
		return 2
	}
	if !*confirmar {
		return erroUso(fs, errOut, "isto reinicia o gravador; repita com --confirmar")
	}
	ap, _, fechar, err := con.aparelhoCGI(pos, in, errOut)
	if err != nil {
		return falhar(errOut, err)
	}
	defer fechar()

	if err := ap.Reiniciar(ctx); err != nil {
		return falhar(errOut, err)
	}
	fmt.Fprintln(errOut, "reinício pedido")
	return 0
}
