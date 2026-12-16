// Package aovivo mantém as sessões de vídeo dos gravadores: uma conexão RTSP
// por câmera, compartilhada entre quem assiste, convertida em MP4
// fragmentado para o navegador (MSE). Também grava trechos em MP4 local.
package aovivo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"syscall"
	"time"

	"visor/internal/cofre"
	"visor/internal/digest"
	"visor/internal/h26x"
	"visor/internal/mp4"
	"visor/internal/onvif"
	"visor/internal/rtsp"
)

// Chave identifica uma fonte de vídeo.
type Chave struct {
	Gravador string
	Canal    int  // começa em 1
	Extra    bool // stream extra (menor; usado no mosaico)
	// Reprodução de gravação (no relógio do gravador); zero = ao vivo.
	De, Ate time.Time
}

func (c Chave) Reproducao() bool { return !c.De.IsZero() }

// FormatoReproducao é como o gravador recebe as horas no RTSP de reprodução.
const FormatoReproducao = "2006_01_02_15_04_05"

func (c Chave) caminho() string {
	if c.Reproducao() {
		// Sem subtype: a reprodução não tem esse parâmetro na documentação
		// (HTTP API 3.26, 4.1.2).
		return fmt.Sprintf("/cam/playback?channel=%d&starttime=%s&endtime=%s",
			c.Canal, c.De.Format(FormatoReproducao), c.Ate.Format(FormatoReproducao))
	}
	sub := 0
	if c.Extra {
		sub = 1
	}
	return fmt.Sprintf("/cam/realmonitor?channel=%d&subtype=%d", c.Canal, sub)
}

// ErrReproducaoONVIF: o gravador ONVIF não oferece reprodução.
var ErrReproducaoONVIF = errors.New("esse gravador não oferece reprodução de gravações pelo ONVIF")

// ReproducaoONVIF acha o endereço RTSP da gravação de uma câmera ONVIF e
// converte o período (na hora do gravador) para UTC.
type ReproducaoONVIF func(ctx context.Context, gv cofre.Gravador, canal int, de, ate time.Time) (caminho string, deUTC, ateUTC time.Time, err error)

// opcoes monta a conexão RTSP da câmera (ao vivo ou reprodução).
func (c Chave) opcoes(ctx context.Context, gv cofre.Gravador, rep ReproducaoONVIF) (rtsp.Opcoes, error) {
	op := rtsp.Opcoes{Host: gv.Endereco, Porta: gv.PortaVideo(), TLS: gv.Seguro, Usuario: gv.Usuario, Senha: gv.Senha}
	if gv.EhONVIF() && c.Reproducao() {
		if rep == nil {
			return op, ErrReproducaoONVIF
		}
		caminho, de, ate, err := rep(ctx, gv, c.Canal, c.De, c.Ate)
		if err != nil {
			return op, err
		}
		op.Caminho, op.Cabecalhos, op.Faixa = caminho, onvif.CabecalhosReplay, onvif.FaixaReplay(de, ate)
		return op, nil
	}
	var err error
	op.Caminho, err = c.caminhoDe(gv)
	return op, err
}

// caminhoDe escolhe o caminho RTSP para o gravador: o da API HTTP ou o que
// o aparelho indicou no cadastro pelo ONVIF.
func (c Chave) caminhoDe(gv cofre.Gravador) (string, error) {
	if !gv.EhONVIF() {
		return c.caminho(), nil
	}
	if c.Reproducao() {
		return "", ErrReproducaoONVIF
	}
	for _, k := range gv.Canais {
		if k.Numero != c.Canal {
			continue
		}
		if c.Extra && k.RTSPExtra != "" {
			return k.RTSPExtra, nil
		}
		if k.RTSP != "" {
			return k.RTSP, nil
		}
	}
	return "", rtsp.ErrNaoAchado
}

// Resolver devolve o cadastro (com a senha) de um gravador.
type Resolver func(id string) (cofre.Gravador, error)

// Estado de uma câmera, mandado ao navegador.
type Estado struct {
	Estado   string `json:"estado"` // conectando, tocando, erro, fim
	Mensagem string `json:"mensagem,omitempty"`
}

// Gerente guarda as câmeras abertas.
type Gerente struct {
	resolver Resolver
	// ONVIF resolve a reprodução de gravações das câmeras ONVIF.
	ONVIF ReproducaoONVIF
	// Espera é quanto uma câmera fica conectada sem ninguém assistindo, para
	// trocar do mosaico para a tela cheia sem reconectar.
	Espera time.Duration

	mu      sync.Mutex
	cameras map[Chave]*camera
	gravs   map[string]*Gravacao
	fechado bool
}

// Novo cria o gerente.
func Novo(r Resolver) *Gerente {
	return &Gerente{resolver: r, Espera: 10 * time.Second, cameras: map[Chave]*camera{}, gravs: map[string]*Gravacao{}}
}

// Fechar derruba todas as câmeras (as gravações em curso são salvas).
func (g *Gerente) Fechar() {
	g.mu.Lock()
	g.fechado = true
	gravs := make([]*Gravacao, 0, len(g.gravs))
	for _, gr := range g.gravs {
		gravs = append(gravs, gr)
	}
	g.mu.Unlock()
	for _, gr := range gravs {
		g.PararGravacao(gr.ID)
	}
	g.mu.Lock()
	cams := make([]*camera, 0, len(g.cameras))
	for _, c := range g.cameras {
		cams = append(cams, c)
	}
	g.cameras = map[Chave]*camera{}
	g.mu.Unlock()
	for _, c := range cams {
		c.cancelar()
	}
}

// Esquecer derruba as câmeras de um gravador (ex.: o cadastro mudou). Quem
// estava assistindo recebe o estado de erro e precisa pedir de novo.
func (g *Gerente) Esquecer(gravador string) {
	g.mu.Lock()
	var cams []*camera
	for k, c := range g.cameras {
		if k.Gravador == gravador {
			cams = append(cams, c)
			delete(g.cameras, k)
		}
	}
	g.mu.Unlock()
	for _, c := range cams {
		c.encerrar(Estado{Estado: "erro", Mensagem: "O cadastro do gravador mudou. Abra a câmera de novo."})
	}
}

// pegar devolve a câmera da chave, criando se preciso, com uma referência a mais.
func (g *Gerente) pegar(ch Chave) (*camera, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.fechado {
		return nil, errors.New("encerrando")
	}
	c := g.cameras[ch]
	if c == nil {
		ctx, cancel := context.WithCancel(context.Background())
		c = &camera{g: g, chave: ch, cancelar: cancel, assin: map[*assinante]bool{}, gravs: map[*Gravacao]bool{}}
		c.est = Estado{Estado: "conectando"}
		g.cameras[ch] = c
		go c.rodar(ctx)
	}
	c.refs++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	return c, nil
}

// soltar tira uma referência; sem nenhuma, a câmera fecha depois da espera.
func (g *Gerente) soltar(c *camera) {
	g.mu.Lock()
	defer g.mu.Unlock()
	c.refs--
	if c.refs > 0 || g.cameras[c.chave] != c {
		return
	}
	espera := g.Espera
	if c.chave.Reproducao() {
		espera = 0 // gravação não se reaproveita
	}
	c.timer = time.AfterFunc(espera, func() {
		g.mu.Lock()
		if c.refs > 0 || g.cameras[c.chave] != c {
			g.mu.Unlock()
			return
		}
		delete(g.cameras, c.chave)
		g.mu.Unlock()
		c.cancelar()
	})
}

// Abertas conta as câmeras conectadas (para os testes e o diagnóstico).
func (g *Gerente) Abertas() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.cameras)
}

// assinante é quem recebe o vídeo de uma câmera (um quadro do mosaico).
type assinante struct {
	// enviar não pode bloquear: devolve false quando a saída está cheia.
	enviar   func(tipo byte, dados []byte) bool
	atrasado bool // perdeu algo; volta no próximo quadro-chave
}

const (
	TipoInicio    = 'I' // [tamanho do codec][codec][segmento de início]
	TipoFragmento = 'F' // moof+mdat
	TipoEstado    = 'E' // JSON de Estado
)

type camera struct {
	g        *Gerente
	chave    Chave
	cancelar context.CancelFunc
	refs     int         // sob g.mu
	timer    *time.Timer // sob g.mu

	mu     sync.Mutex
	assin  map[*assinante]bool
	gravs  map[*Gravacao]bool
	est    Estado
	inicio []byte   // mensagem de início atual (codec + init)
	gop    [][]byte // fragmentos desde o último quadro-chave
	gopTam int
}

const maxGOP = 16 << 20

func (c *camera) entrar(a *assinante) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.assin[a] = true
	a.enviar(TipoEstado, estadoJSON(c.est))
	if c.inicio == nil {
		return
	}
	if !a.enviar(TipoInicio, c.inicio) {
		a.atrasado = true
		return
	}
	for _, f := range c.gop {
		if !a.enviar(TipoFragmento, f) {
			a.atrasado = true
			return
		}
	}
}

func (c *camera) sair(a *assinante) {
	c.mu.Lock()
	delete(c.assin, a)
	c.mu.Unlock()
}

func estadoJSON(e Estado) []byte {
	b, _ := json.Marshal(e)
	return b
}

func (c *camera) mudarEstado(e Estado) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.est == e {
		return
	}
	c.est = e
	m := estadoJSON(e)
	for a := range c.assin {
		a.enviar(TipoEstado, m) // melhor esforço
	}
}

// encerrar para a câmera de vez, avisando quem assiste.
func (c *camera) encerrar(e Estado) {
	c.cancelar()
	c.mudarEstado(e)
}

func (c *camera) novoInicio(fr *mp4.Fragmentado) {
	cod := fr.Codec()
	m := append([]byte{byte(len(cod))}, cod...)
	m = append(m, fr.Inicio()...)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inicio, c.gop, c.gopTam = m, nil, 0
	for a := range c.assin {
		if !a.enviar(TipoInicio, m) {
			a.atrasado = true
		} else {
			a.atrasado = false
		}
	}
}

func (c *camera) fragmento(f []byte, chave bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if chave {
		c.gop, c.gopTam = nil, 0
	}
	if c.gopTam+len(f) <= maxGOP && (chave || c.gop != nil) {
		c.gop = append(c.gop, f)
		c.gopTam += len(f)
	} else {
		c.gop, c.gopTam = nil, 0 // GOP longo demais: quem chegar espera a próxima chave
	}
	for a := range c.assin {
		if a.atrasado {
			if !chave || !a.enviar(TipoInicio, c.inicio) {
				continue
			}
			a.atrasado = false
		}
		if !a.enviar(TipoFragmento, f) {
			a.atrasado = true
		}
	}
}

// Mensagem traduz o erro para quem está assistindo.
func Mensagem(err error, gv cofre.Gravador) string {
	var ne net.Error
	switch {
	case errors.Is(err, digest.ErrSenhaRecusada):
		return "O gravador recusou o usuário ou a senha. Confira o cadastro."
	case errors.Is(err, digest.ErrSemPermissao):
		return "Esse usuário não tem permissão para ver essa câmera."
	case errors.Is(err, rtsp.ErrNaoAchado):
		return "O gravador não tem essa câmera ou esse trecho."
	case errors.Is(err, rtsp.ErrSemVideo):
		return "O gravador não mandou vídeo H.264 nem H.265 nessa câmera."
	case errors.Is(err, rtsp.ErrSemSinal):
		return "O vídeo parou de chegar. Tentando de novo."
	case errors.Is(err, cofre.ErrNaoAchado):
		return "Esse gravador não está mais cadastrado."
	case errors.Is(err, ErrReproducaoONVIF):
		return "Esse gravador não oferece reprodução de gravações pelo ONVIF. O ao vivo funciona."
	case errors.As(err, &ne) && ne.Timeout():
		return "O gravador não respondeu. Tentando de novo."
	case errors.Is(err, rtsp.ErrTLS):
		return "O gravador não aceitou a conexão segura (TLS) do vídeo em " + net.JoinHostPort(gv.Endereco, strconv.Itoa(gv.PortaVideo())) + ". Confira a porta HTTPS no cadastro. Tentando de novo."
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET):
		return "O gravador fechou a conexão. Tentando de novo."
	case errors.As(err, new(*net.OpError)):
		return "Não foi possível conectar em " + net.JoinHostPort(gv.Endereco, strconv.Itoa(gv.PortaVideo())) + ". Tentando de novo."
	}
	return "Falha no vídeo: " + err.Error()
}

// semNovaTentativa diz quais erros não adianta repetir. Senha recusada,
// em especial: repetir pode bloquear o usuário no gravador.
func semNovaTentativa(err error) bool {
	return errors.Is(err, digest.ErrSenhaRecusada) || errors.Is(err, digest.ErrSemPermissao) ||
		errors.Is(err, rtsp.ErrNaoAchado) || errors.Is(err, rtsp.ErrSemVideo) || errors.Is(err, cofre.ErrNaoAchado) ||
		errors.Is(err, digest.ErrSemDesafio) || errors.Is(err, ErrReproducaoONVIF)
}

// esperaMax limita o intervalo entre as tentativas de reconectar.
var esperaMax = 30 * time.Second

func (c *camera) rodar(ctx context.Context) {
	espera := time.Second
	var base int64 // tempo acumulado das sessões anteriores (1/90000 s)
	for {
		c.mudarEstado(Estado{Estado: "conectando"})
		gv, err := c.g.resolver(c.chave.Gravador)
		tocou := false
		if err == nil {
			base, tocou, err = c.sessao(ctx, gv, base)
		}
		if ctx.Err() != nil {
			return
		}
		if c.chave.Reproducao() && tocou {
			c.encerrar(Estado{Estado: "fim", Mensagem: "Fim do trecho."})
			return
		}
		msg := Mensagem(err, gv)
		if semNovaTentativa(err) || c.chave.Reproducao() {
			c.encerrar(Estado{Estado: "erro", Mensagem: msg})
			return
		}
		c.mudarEstado(Estado{Estado: "erro", Mensagem: msg})
		if tocou {
			espera = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(espera):
		}
		espera = min(espera*2, esperaMax)
	}
}

type pendente struct {
	fr    *mp4.Fragmentado
	dados []byte
	t     int64
	chave bool
}

// sessao toca uma conexão RTSP até ela cair. Devolve o tempo onde a próxima
// sessão deve continuar e se chegou a tocar.
func (c *camera) sessao(ctx context.Context, gv cofre.Gravador, base int64) (int64, bool, error) {
	op, err := c.chave.opcoes(ctx, gv, c.g.ONVIF)
	if err != nil {
		return base, false, err
	}
	s, err := rtsp.Conectar(ctx, op)
	if err != nil {
		return base, false, err
	}
	pararAo := context.AfterFunc(ctx, s.Fechar)
	defer pararAo()
	defer s.Fechar()

	codec := s.Codec()
	params := s.Parametros()
	var fr *mp4.Fragmentado
	var frParams *h26x.Parametros
	var pend *pendente
	durUlt := int64(90000 / 15)
	tocou := false
	ultimo := base - durUlt

	soltar := func(prox int64) {
		if pend == nil {
			return
		}
		dur := prox - pend.t
		if dur <= 0 || dur > 5*90000 {
			dur = durUlt
		}
		durUlt = dur
		c.fragmento(pend.fr.Fragmento(pend.dados, pend.t, uint32(dur), pend.chave), pend.chave)
		ultimo = pend.t
		pend = nil
	}

	for {
		q, err := s.Proximo()
		if err != nil {
			soltar(-1)
			return ultimo + durUlt, tocou, err
		}
		if novos, _ := h26x.Coletar(codec, q.NALs); novos != nil {
			params = params.Juntar(novos)
		}
		t := base + q.Tempo
		if q.Chave && params != nil && params.Completo() && (fr == nil || !params.MesmosDe(frParams)) {
			soltar(t)
			config := params.AVCC()
			if codec == h26x.H265 {
				config = params.HVCC()
			}
			fr = mp4.NovoFragmentado(codec == h26x.H265, params.Largura, params.Altura, config, params.CodecRFC6381())
			frParams = params
			c.novoInicio(fr)
		}
		if fr == nil {
			continue // esperando o primeiro quadro-chave com os parâmetros
		}
		dados := h26x.AmostraMP4(codec, q.NALs)
		if len(dados) == 0 {
			continue
		}
		soltar(t)
		pend = &pendente{fr: fr, dados: dados, t: t, chave: q.Chave}
		c.gravar(frParams, q.Chave, dados, t)
		if !tocou {
			tocou = true
			c.mudarEstado(Estado{Estado: "tocando"})
		}
	}
}

// Fluxo é a saída de uma aba do navegador: as câmeras dela, multiplexadas.
// Cada mensagem é [quadro u32][tipo u8][tamanho u32][dados].
type Fluxo struct {
	g     *Gerente
	saida chan []byte

	mu      sync.Mutex
	quadros map[uint32]*inscricao
	fechado bool
}

type inscricao struct {
	c *camera
	a *assinante
}

// TamSaida é quantas mensagens cabem na fila de uma aba (uns 2 s de 16 câmeras).
const TamSaida = 512

// NovoFluxo cria a saída de uma aba.
func (g *Gerente) NovoFluxo() *Fluxo {
	return &Fluxo{g: g, saida: make(chan []byte, TamSaida), quadros: map[uint32]*inscricao{}}
}

func mensagem(quadro uint32, tipo byte, dados []byte) []byte {
	m := make([]byte, 9, 9+len(dados))
	m[0], m[1], m[2], m[3] = byte(quadro>>24), byte(quadro>>16), byte(quadro>>8), byte(quadro)
	m[4] = tipo
	n := len(dados)
	m[5], m[6], m[7], m[8] = byte(n>>24), byte(n>>16), byte(n>>8), byte(n)
	return append(m, dados...)
}

// Enviar põe uma mensagem na fila sem bloquear.
func (f *Fluxo) Enviar(quadro uint32, tipo byte, dados []byte) bool {
	select {
	case f.saida <- mensagem(quadro, tipo, dados):
		return true
	default:
		return false
	}
}

// Assistir liga a câmera ao quadro (número escolhido pela página; um número
// novo a cada troca, para mensagens antigas não se confundirem).
func (f *Fluxo) Assistir(quadro uint32, ch Chave) error {
	f.Parar(quadro)
	f.mu.Lock()
	fechado := f.fechado
	f.mu.Unlock()
	if fechado {
		return errors.New("a aba fechou")
	}
	c, err := f.g.pegar(ch)
	if err != nil {
		return err
	}
	a := &assinante{enviar: func(tipo byte, dados []byte) bool { return f.Enviar(quadro, tipo, dados) }}
	f.mu.Lock()
	if f.fechado {
		f.mu.Unlock()
		f.g.soltar(c)
		return errors.New("a aba fechou")
	}
	f.quadros[quadro] = &inscricao{c: c, a: a}
	f.mu.Unlock()
	c.entrar(a)
	return nil
}

// Parar desliga o quadro.
func (f *Fluxo) Parar(quadro uint32) {
	f.mu.Lock()
	in := f.quadros[quadro]
	delete(f.quadros, quadro)
	f.mu.Unlock()
	if in != nil {
		in.c.sair(in.a)
		f.g.soltar(in.c)
	}
}

// Fechar desliga todos os quadros.
func (f *Fluxo) Fechar() {
	f.mu.Lock()
	f.fechado = true
	qs := make([]uint32, 0, len(f.quadros))
	for q := range f.quadros {
		qs = append(qs, q)
	}
	f.mu.Unlock()
	for _, q := range qs {
		f.Parar(q)
	}
}

// Transmitir escreve as mensagens em w até ctx acabar ou a escrita falhar.
// flush é chamado quando a fila esvazia.
func (f *Fluxo) Transmitir(ctx context.Context, w io.Writer, flush func()) error {
	defer f.Fechar()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-f.saida:
			if _, err := w.Write(m); err != nil {
				return err
			}
			if len(f.saida) == 0 {
				flush()
			}
		}
	}
}
