// Package rtsp é um cliente RTSP mínimo para câmeras e gravadores: TCP
// intercalado, autenticação Digest/Basic, só a faixa de vídeo H.264 ou
// H.265 (RFC 2326, 3550, 6184 e 7798). Fala também RTSP sobre TLS (rtsps,
// RFC 7826) com aparelhos em modo seguro.
package rtsp

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"time"

	"visor/internal/digest"
	"visor/internal/h26x"
)

var (
	ErrSemVideo  = errors.New("o gravador não ofereceu vídeo H.264 nem H.265 nesse canal")
	ErrSemSinal  = errors.New("o vídeo parou de chegar")
	ErrNaoAchado = errors.New("o gravador não tem esse canal ou trecho")
	ErrTLS       = errors.New("a conexão segura (TLS) com o gravador falhou")
)

// Portas padrão do RTSP puro e do RTSP sobre TLS (RFC 7826).
const (
	PortaPadrao = 554
	PortaTLS    = 322
)

// intervaloVida força o intervalo do GET_PARAMETER (só nos testes).
var intervaloVida time.Duration

// Opcoes da conexão.
type Opcoes struct {
	Host    string
	Porta   int    // 0 = a padrão (554, ou 322 com TLS)
	TLS     bool   // RTSP sobre TLS (aparelho em modo seguro)
	Caminho string // com a consulta, ex.: /cam/realmonitor?channel=1&subtype=1
	Usuario string
	Senha   string
	Limite  time.Duration // para conectar e para cada resposta (padrão 10 s)
	// Cabecalhos vão no DESCRIBE, no SETUP e no PLAY (ex.: "Require:
	// onvif-replay" na reprodução ONVIF).
	Cabecalhos map[string]string
	// Faixa é o Range do PLAY (padrão "npt=0.000-"); na reprodução ONVIF,
	// "clock=20261214T130000Z-20261214T131000Z" (UTC).
	Faixa string
}

// Quadro é uma unidade de acesso de vídeo (as NALs de um quadro).
type Quadro struct {
	NALs  [][]byte
	Chave bool
	Tempo int64 // desde o primeiro quadro, em 1/90000 s (relógio RTP)
	Ms    int64 // o mesmo em milissegundos
}

// Sessao é uma conexão RTSP tocando.
type Sessao struct {
	conn    net.Conn
	br      *bufio.Reader
	escrita sync.Mutex
	url     string
	usuario string
	senha   string
	limite  time.Duration
	extras  map[string]string
	faixa   string

	cseq    int
	desafio *digest.Desafio
	nc      int
	sessao  string
	timeout time.Duration
	vida    time.Duration // intervalo do GET_PARAMETER

	codec  h26x.Codec
	params *h26x.Parametros
	pt     byte
	canal  byte

	mont   montador
	fila   []*Quadro
	parar  chan struct{}
	fechou sync.Once
}

// Conectar faz OPTIONS, DESCRIBE, SETUP e PLAY.
func Conectar(ctx context.Context, op Opcoes) (*Sessao, error) {
	if op.Limite == 0 {
		op.Limite = 10 * time.Second
	}
	if op.Porta == 0 {
		op.Porta = PortaPadrao
		if op.TLS {
			op.Porta = PortaTLS
		}
	}
	endereco := net.JoinHostPort(op.Host, strconv.Itoa(op.Porta))
	var d net.Dialer
	dctx, cancel := context.WithTimeout(ctx, op.Limite)
	defer cancel()
	conn, err := d.DialContext(dctx, "tcp", endereco)
	if err != nil {
		return nil, err
	}
	esquema := "rtsp://"
	if op.TLS {
		esquema = "rtsps://"
		// O certificado é do próprio aparelho (autoassinado): não há cadeia
		// para conferir, como na API por HTTPS.
		seguro := tls.Client(conn, &tls.Config{InsecureSkipVerify: true})
		if err := seguro.HandshakeContext(dctx); err != nil {
			conn.Close()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: %w", ErrTLS, err)
		}
		conn = seguro
	}
	s := &Sessao{
		conn: conn, br: bufio.NewReaderSize(conn, 256<<10),
		url:     esquema + endereco + op.Caminho,
		usuario: op.Usuario, senha: op.Senha, limite: op.Limite,
		extras: op.Cabecalhos, faixa: op.Faixa,
		parar: make(chan struct{}),
	}
	// Cancelar o ctx durante a negociação derruba a conexão.
	pronto := make(chan struct{})
	defer close(pronto)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-pronto:
		}
	}()
	if err := s.negociar(); err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	s.vida = max(s.timeout/2, 5*time.Second)
	if intervaloVida > 0 {
		s.vida = intervaloVida
	}
	go s.manterViva()
	return s, nil
}

// Codec devolve o codec do vídeo.
func (s *Sessao) Codec() h26x.Codec { return s.codec }

// Parametros devolve os conjuntos de parâmetros anunciados no SDP (pode ser nil).
func (s *Sessao) Parametros() *h26x.Parametros { return s.params }

type resposta struct {
	status int
	cab    textproto.MIMEHeader
	corpo  []byte
}

func (s *Sessao) pedir(metodo, url string, extra map[string]string) (*resposta, error) {
	for tentativa := 0; ; tentativa++ {
		s.cseq++
		var b strings.Builder
		fmt.Fprintf(&b, "%s %s RTSP/1.0\r\nCSeq: %d\r\nUser-Agent: visor\r\n", metodo, url, s.cseq)
		if s.desafio != nil {
			s.nc++
			fmt.Fprintf(&b, "Authorization: %s\r\n", s.desafio.Autorizacao(metodo, url, s.usuario, s.senha, s.nc))
		}
		if s.sessao != "" {
			fmt.Fprintf(&b, "Session: %s\r\n", s.sessao)
		}
		for k, v := range extra {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
		b.WriteString("\r\n")
		s.escrita.Lock()
		s.conn.SetWriteDeadline(time.Now().Add(s.limite))
		_, err := io.WriteString(s.conn, b.String())
		s.escrita.Unlock()
		if err != nil {
			return nil, err
		}
		s.conn.SetReadDeadline(time.Now().Add(s.limite))
		r, err := s.lerResposta()
		if err != nil {
			return nil, err
		}
		if r.status == 401 {
			d, err := digest.LerDesafios(r.cab.Values("Www-Authenticate"))
			if err != nil {
				return nil, err
			}
			// Sem usuário não há o que assinar: assinar com usuário vazio só
			// gastaria uma tentativa (e ajudaria a bloquear) no aparelho.
			if s.usuario == "" {
				return nil, fmt.Errorf("%w (o gravador exige login %s; nenhum usuário foi dado)", digest.ErrSenhaRecusada, d.Esquema)
			}
			// Uma tentativa assinada só: 401 de novo é senha recusada, a não
			// ser que o aparelho diga que só o nonce venceu (stale).
			if tentativa > 0 && !(d.Stale && tentativa < 3) {
				nonce := "o mesmo nonce"
				if s.desafio != nil && d.Nonce != s.desafio.Nonce {
					nonce = "nonce novo"
				}
				return nil, fmt.Errorf("%w (RTSP %s assinado com %s: o aparelho respondeu 401 de novo, %s, realm %q)",
					digest.ErrSenhaRecusada, metodo, d.Esquema, nonce, d.Realm)
			}
			s.desafio, s.nc = &d, 0
			continue
		}
		switch {
		case r.status == 403:
			return nil, digest.ErrSemPermissao
		case r.status == 404:
			return nil, ErrNaoAchado
		case r.status/100 != 2:
			return nil, fmt.Errorf("o gravador respondeu %d ao %s", r.status, metodo)
		}
		return r, nil
	}
}

// lerResposta lê uma resposta RTSP, pulando pacotes intercalados que
// cheguem antes dela.
func (s *Sessao) lerResposta() (*resposta, error) {
	for {
		c, err := s.br.Peek(1)
		if err != nil {
			return nil, err
		}
		if c[0] == '$' {
			if _, _, err := s.lerIntercalado(); err != nil {
				return nil, err
			}
			continue
		}
		tp := textproto.NewReader(s.br)
		linha, err := tp.ReadLine()
		if err != nil {
			return nil, err
		}
		partes := strings.SplitN(linha, " ", 3)
		if len(partes) < 2 || !strings.HasPrefix(partes[0], "RTSP/") {
			return nil, fmt.Errorf("resposta RTSP inválida: %q", linha)
		}
		st, _ := strconv.Atoi(partes[1])
		cab, err := tp.ReadMIMEHeader()
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		r := &resposta{status: st, cab: cab}
		if n, _ := strconv.Atoi(cab.Get("Content-Length")); n > 0 {
			if n > 1<<20 {
				return nil, errors.New("resposta RTSP grande demais")
			}
			r.corpo = make([]byte, n)
			if _, err := io.ReadFull(s.br, r.corpo); err != nil {
				return nil, err
			}
		}
		return r, nil
	}
}

func (s *Sessao) negociar() error {
	if _, err := s.pedir("OPTIONS", s.url, nil); err != nil {
		return err
	}
	r, err := s.pedir("DESCRIBE", s.url, s.com(map[string]string{"Accept": "application/sdp"}))
	if err != nil {
		return err
	}
	base := r.cab.Get("Content-Base")
	if base == "" {
		base = s.url
	}
	faixa, err := lerSDP(string(r.corpo))
	if err != nil {
		return err
	}
	s.codec, s.params, s.pt = faixa.codec, faixa.params, faixa.pt
	controle := faixa.controle
	switch {
	case strings.HasPrefix(controle, "rtsp://"), strings.HasPrefix(controle, "rtsps://"):
	case controle == "" || controle == "*":
		controle = base
	case strings.HasSuffix(base, "/"):
		controle = base + controle
	default:
		controle = base + "/" + controle
	}
	r, err = s.pedir("SETUP", controle, s.com(map[string]string{"Transport": "RTP/AVP/TCP;unicast;interleaved=0-1"}))
	if err != nil {
		return err
	}
	sess, resto, _ := strings.Cut(r.cab.Get("Session"), ";")
	s.sessao = strings.TrimSpace(sess)
	s.timeout = 60 * time.Second
	if t, ok := strings.CutPrefix(strings.TrimSpace(resto), "timeout="); ok {
		if n, err := strconv.Atoi(t); err == nil && n > 0 {
			s.timeout = time.Duration(n) * time.Second
		}
	}
	if t := r.cab.Get("Transport"); strings.Contains(t, "interleaved=") {
		_, v, _ := strings.Cut(t, "interleaved=")
		a, _, _ := strings.Cut(v, "-")
		if n, err := strconv.Atoi(strings.TrimRight(a, ";")); err == nil {
			s.canal = byte(n)
		}
	}
	intervalo := s.faixa
	if intervalo == "" {
		intervalo = "npt=0.000-"
	}
	if _, err := s.pedir("PLAY", s.url, s.com(map[string]string{"Range": intervalo})); err != nil {
		return err
	}
	s.mont = montador{codec: s.codec, esperarChave: true}
	return nil
}

// com junta os cabeçalhos extras da conexão aos do pedido.
func (s *Sessao) com(m map[string]string) map[string]string {
	for k, v := range s.extras {
		m[k] = v
	}
	return m
}

// manterViva manda GET_PARAMETER antes do fim do tempo da sessão. A resposta
// chega no meio do vídeo e é pulada por Proximo.
func (s *Sessao) manterViva() {
	t := time.NewTicker(s.vida)
	defer t.Stop()
	for {
		select {
		case <-s.parar:
			return
		case <-t.C:
			// Depois do PLAY, cseq e nc só mudam aqui e em Fechar, sob a trava.
			s.escrita.Lock()
			s.cseq++
			var b strings.Builder
			fmt.Fprintf(&b, "GET_PARAMETER %s RTSP/1.0\r\nCSeq: %d\r\nUser-Agent: visor\r\nSession: %s\r\n", s.url, s.cseq, s.sessao)
			if s.desafio != nil {
				s.nc++
				fmt.Fprintf(&b, "Authorization: %s\r\n", s.desafio.Autorizacao("GET_PARAMETER", s.url, s.usuario, s.senha, s.nc))
			}
			b.WriteString("\r\n")
			s.conn.SetWriteDeadline(time.Now().Add(s.limite))
			_, err := io.WriteString(s.conn, b.String())
			s.escrita.Unlock()
			if err != nil {
				return
			}
		}
	}
}

func (s *Sessao) lerIntercalado() (byte, []byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(s.br, h[:]); err != nil {
		return 0, nil, err
	}
	n := int(binary.BigEndian.Uint16(h[2:]))
	p := make([]byte, n)
	if _, err := io.ReadFull(s.br, p); err != nil {
		return 0, nil, err
	}
	return h[1], p, nil
}

// Proximo devolve o próximo quadro completo.
func (s *Sessao) Proximo() (*Quadro, error) {
	for {
		if len(s.fila) > 0 {
			q := s.fila[0]
			s.fila = s.fila[1:]
			return q, nil
		}
		s.conn.SetReadDeadline(time.Now().Add(max(s.limite, 10*time.Second)))
		c, err := s.br.Peek(1)
		if err != nil {
			return nil, s.erroLeitura(err)
		}
		if c[0] != '$' {
			// Resposta ao GET_PARAMETER (ou outra mensagem): pula.
			if _, err := s.lerResposta(); err != nil {
				return nil, s.erroLeitura(err)
			}
			continue
		}
		canal, p, err := s.lerIntercalado()
		if err != nil {
			return nil, s.erroLeitura(err)
		}
		if canal != s.canal || len(p) < 12 || p[0]>>6 != 2 {
			continue
		}
		if p[1]&0x7f != s.pt {
			continue
		}
		cab := 12 + 4*int(p[0]&0x0f)
		if p[0]&0x10 != 0 { // extensão
			if len(p) < cab+4 {
				continue
			}
			cab += 4 + 4*int(binary.BigEndian.Uint16(p[cab+2:]))
		}
		fim := len(p)
		if p[0]&0x20 != 0 && fim > 0 { // preenchimento
			fim -= int(p[fim-1])
		}
		if cab > fim {
			continue
		}
		s.fila = append(s.fila, s.mont.pacote(binary.BigEndian.Uint16(p[2:]), binary.BigEndian.Uint32(p[4:]), p[1]&0x80 != 0, p[cab:fim])...)
	}
}

func (s *Sessao) erroLeitura(err error) error {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return ErrSemSinal
	}
	select {
	case <-s.parar:
		return net.ErrClosed
	default:
	}
	return err
}

// Fechar manda TEARDOWN (sem esperar resposta) e fecha a conexão.
func (s *Sessao) Fechar() {
	s.fechou.Do(func() {
		close(s.parar)
		s.escrita.Lock()
		s.conn.SetWriteDeadline(time.Now().Add(time.Second))
		fmt.Fprintf(s.conn, "TEARDOWN %s RTSP/1.0\r\nCSeq: %d\r\nSession: %s\r\n\r\n", s.url, s.cseq+1, s.sessao)
		s.escrita.Unlock()
		s.conn.Close()
	})
}

type faixaSDP struct {
	codec    h26x.Codec
	pt       byte
	controle string
	params   *h26x.Parametros
}

// lerSDP acha a primeira faixa de vídeo H.264/H.265.
func lerSDP(sdp string) (*faixaSDP, error) {
	var atual *faixaSDP
	var achada *faixaSDP
	fmtp := ""
	fechar := func() {
		if atual != nil && atual.codec != h26x.Nenhum && achada == nil {
			atual.params = paramsDoFmtp(atual.codec, fmtp)
			achada = atual
		}
	}
	for _, l := range strings.Split(strings.ReplaceAll(sdp, "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "m="):
			fechar()
			atual, fmtp = nil, ""
			c := strings.Fields(l[2:])
			if len(c) >= 4 && c[0] == "video" {
				pt, _ := strconv.Atoi(c[3])
				atual = &faixaSDP{pt: byte(pt)}
			}
		case atual == nil:
		case strings.HasPrefix(l, "a=rtpmap:"):
			_, v, _ := strings.Cut(l, " ")
			nome, _, _ := strings.Cut(v, "/")
			switch strings.ToUpper(nome) {
			case "H264":
				atual.codec = h26x.H264
			case "H265", "HEVC":
				atual.codec = h26x.H265
			}
		case strings.HasPrefix(l, "a=fmtp:"):
			_, fmtp, _ = strings.Cut(l, " ")
		case strings.HasPrefix(l, "a=control:"):
			atual.controle = strings.TrimPrefix(l, "a=control:")
		}
	}
	fechar()
	if achada == nil {
		return nil, ErrSemVideo
	}
	return achada, nil
}

func paramsDoFmtp(c h26x.Codec, fmtp string) *h26x.Parametros {
	var nals [][]byte
	for _, parte := range strings.Split(fmtp, ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(parte), "=")
		switch strings.ToLower(k) {
		case "sprop-parameter-sets":
			for _, b := range strings.Split(v, ",") {
				if n, err := base64.StdEncoding.DecodeString(b); err == nil && len(n) > 0 {
					nals = append(nals, n)
				}
			}
		case "sprop-vps", "sprop-sps", "sprop-pps":
			if n, err := base64.StdEncoding.DecodeString(v); err == nil && len(n) > 0 {
				nals = append(nals, n)
			}
		}
	}
	p, err := h26x.Coletar(c, nals)
	if err != nil || p == nil || !p.Completo() {
		return nil
	}
	return p
}

// montador junta os pacotes RTP em quadros (RFC 6184 e 7798).
type montador struct {
	codec        h26x.Codec
	nals         [][]byte
	fu           []byte
	ts           uint32
	temTS        bool
	seq          uint16
	temSeq       bool
	perdeu       bool
	esperarChave bool

	acum   int64
	ultTS  uint32
	inicio bool
}

// pacote recebe uma carga RTP e devolve os quadros que ficaram prontos
// (até dois: o anterior, que acabou sem marca, e o atual).
func (m *montador) pacote(seq uint16, ts uint32, marca bool, carga []byte) []*Quadro {
	var prontos []*Quadro
	if m.temSeq && seq != m.seq+1 {
		// Pacote perdido: o quadro atual está incompleto.
		m.perdeu = true
		m.fu = nil
	}
	m.seq, m.temSeq = seq, true
	if m.temTS && ts != m.ts && (len(m.nals) > 0 || m.fu != nil) {
		if q := m.fechar(); q != nil { // o quadro anterior acabou sem a marca
			prontos = append(prontos, q)
		}
	}
	m.ts, m.temTS = ts, true
	m.desmontar(carga)
	if marca {
		if q := m.fechar(); q != nil {
			prontos = append(prontos, q)
		}
	}
	return prontos
}

func (m *montador) desmontar(p []byte) {
	if len(p) == 0 {
		return
	}
	if m.codec == h26x.H265 {
		if len(p) < 3 {
			return
		}
		switch (p[0] >> 1) & 0x3f {
		case 48: // agregação
			m.agregado(p[2:])
		case 49: // fragmento
			fu := p[2]
			tipo := fu & 0x3f
			if fu&0x80 != 0 {
				m.fu = append([]byte{(p[0] & 0x81) | tipo<<1, p[1]}, p[3:]...)
			} else if m.fu != nil {
				m.fu = append(m.fu, p[3:]...)
			}
			if fu&0x40 != 0 && m.fu != nil {
				m.nals = append(m.nals, m.fu)
				m.fu = nil
			}
		default:
			m.nals = append(m.nals, append([]byte(nil), p...))
		}
		return
	}
	switch p[0] & 0x1f {
	case 24: // STAP-A
		m.agregado(p[1:])
	case 28: // FU-A
		if len(p) < 2 {
			return
		}
		fu := p[1]
		if fu&0x80 != 0 {
			m.fu = append([]byte{p[0]&0xe0 | fu&0x1f}, p[2:]...)
		} else if m.fu != nil {
			m.fu = append(m.fu, p[2:]...)
		}
		if fu&0x40 != 0 && m.fu != nil {
			m.nals = append(m.nals, m.fu)
			m.fu = nil
		}
	default:
		m.nals = append(m.nals, append([]byte(nil), p...))
	}
}

func (m *montador) agregado(p []byte) {
	for len(p) >= 2 {
		n := int(binary.BigEndian.Uint16(p))
		p = p[2:]
		if n == 0 || n > len(p) {
			return
		}
		m.nals = append(m.nals, append([]byte(nil), p[:n]...))
		p = p[n:]
	}
}

func (m *montador) fechar() *Quadro {
	nals := m.nals
	if m.fu != nil { // fragmento sem o fim
		m.perdeu = true
	}
	m.nals, m.fu = nil, nil
	if m.perdeu {
		// Quadro incompleto (mesmo que seja chave): descarta e espera a
		// próxima chave para não mostrar imagem quebrada.
		m.perdeu, m.esperarChave = false, true
		return nil
	}
	if len(nals) == 0 {
		return nil
	}
	chave := false
	for _, n := range nals {
		if h26x.EhChave(m.codec, n) {
			chave = true
		}
	}
	if m.esperarChave {
		if !chave {
			return nil
		}
		m.esperarChave = false
	}
	if !m.inicio {
		m.inicio, m.ultTS = true, m.ts
	}
	m.acum += int64(int32(m.ts - m.ultTS))
	m.ultTS = m.ts
	return &Quadro{NALs: nals, Chave: chave, Tempo: m.acum, Ms: m.acum / 90}
}
