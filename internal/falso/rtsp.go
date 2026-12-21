package falso

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"time"

	"visor/internal/h26x"
)

const tamMaxPacote = 1200

// ServirRTSP atende conexões RTSP até o listener fechar.
func (g *Gravador) ServirRTSP(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go g.conexaoRTSP(c)
	}
}

// Sessoes conta quantas sessões RTSP já receberam PLAY.
func (g *Gravador) Sessoes() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sessoes
}

// Recusas conta os logins recusados (HTTP e RTSP), com trava.
func (g *Gravador) Recusas() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.Recusados
}

// Derrubar fecha as conexões RTSP abertas (para testar a reconexão).
func (g *Gravador) Derrubar() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for c := range g.conns {
		c.Close()
	}
}

func (g *Gravador) conexaoRTSP(c net.Conn) {
	g.mu.Lock()
	if g.conns == nil {
		g.conns = map[net.Conn]bool{}
	}
	g.conns[c] = true
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		delete(g.conns, c)
		g.mu.Unlock()
	}()
	defer c.Close()
	reproducao := false
	quadros := g.Quadros
	r := textproto.NewReader(bufio.NewReader(c))
	var escrita sync.Mutex
	escrever := func(b []byte) error {
		escrita.Lock()
		defer escrita.Unlock()
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err := c.Write(b)
		return err
	}
	parar := make(chan struct{})
	var tocando bool
	defer func() {
		if tocando {
			close(parar)
		}
	}()
	for {
		linha, err := r.ReadLine()
		if err != nil {
			return
		}
		if linha == "" {
			continue
		}
		partes := strings.Fields(linha)
		if len(partes) != 3 {
			return
		}
		metodo, uri := partes[0], partes[1]
		cab, err := r.ReadMIMEHeader()
		if err != nil {
			return
		}
		if n, _ := strconv.Atoi(cab.Get("Content-Length")); n > 0 {
			io.CopyN(io.Discard, r.R, int64(n))
		}
		cseq := cab.Get("Cseq")
		responder := func(status string, extra string, corpo string) {
			s := "RTSP/1.0 " + status + "\r\nCSeq: " + cseq + "\r\n" + extra
			if corpo != "" {
				s += "Content-Length: " + strconv.Itoa(len(corpo)) + "\r\n"
			}
			escrever([]byte(s + "\r\n" + corpo))
		}
		if a := cab.Get("Authorization"); metodo != "OPTIONS" && !g.autenticado(a, metodo, uri) {
			if a != "" {
				g.mu.Lock()
				g.Recusados++
				g.mu.Unlock()
			}
			responder("401 Unauthorized", "WWW-Authenticate: "+g.desafio()+"\r\n", "")
			continue
		}
		switch metodo {
		case "OPTIONS":
			responder("200 OK", "Public: OPTIONS, DESCRIBE, SETUP, PLAY, TEARDOWN, GET_PARAMETER\r\n", "")
		case "DESCRIBE":
			g.registrar(&g.Pedidos, "RTSP "+uri)
			// Reprodução: a da API ou a do ONVIF (Require: onvif-replay).
			reproducao = strings.Contains(uri, "/cam/playback") || cab.Get("Require") == "onvif-replay"
			quadros = g.quadrosDe(uri)
			responder("200 OK", "Content-Type: application/sdp\r\nContent-Base: "+uri+"/\r\n", g.sdp(quadros))
		case "SETUP":
			responder("200 OK", "Transport: RTP/AVP/TCP;unicast;interleaved=0-1\r\nSession: 7788;timeout=60\r\n", "")
		case "PLAY":
			if r := cab.Get("Require"); r != "" {
				g.registrar(&g.Pedidos, "PLAY "+cab.Get("Range")+" "+r)
			}
			responder("200 OK", "Session: 7788\r\nRange: npt=0.000-\r\n", "")
			if !tocando {
				tocando = true
				g.mu.Lock()
				g.sessoes++
				g.mu.Unlock()
				go func(umaVez bool) {
					// Gravação toca uma vez e o gravador fecha a conexão.
					if g.transmitir(quadros, escrever, parar, umaVez) {
						c.Close()
					}
				}(reproducao)
			}
		case "GET_PARAMETER":
			responder("200 OK", "Session: 7788\r\n", "")
		case "TEARDOWN":
			responder("200 OK", "Session: 7788\r\n", "")
			return
		default:
			responder("405 Method Not Allowed", "", "")
		}
	}
}

// quadrosDe escolhe o vídeo do canal pedido no endereço (channel=N).
func (g *Gravador) quadrosDe(uri string) []Quadro {
	if i := strings.Index(uri, "channel="); i >= 0 {
		n := 0
		for _, c := range uri[i+len("channel="):] {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		if qs := g.QuadrosCanal[n]; len(qs) > 0 {
			return qs
		}
	}
	return g.Quadros
}

func (g *Gravador) sdp(quadros []Quadro) string {
	var vps, sps, pps []byte
	for _, q := range quadros {
		for _, n := range q.NALs {
			t := h26x.TipoNAL(g.Codec, n)
			switch {
			case g.Codec == h26x.H265 && t == h26x.H265VPS:
				vps = n
			case g.Codec == h26x.H265 && t == h26x.H265SPS, g.Codec == h26x.H264 && t == h26x.H264SPS:
				sps = n
			case g.Codec == h26x.H265 && t == h26x.H265PPS, g.Codec == h26x.H264 && t == h26x.H264PPS:
				pps = n
			}
		}
		if sps != nil {
			break
		}
	}
	b64 := base64.StdEncoding.EncodeToString
	s := "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=Media Server\r\nt=0 0\r\nm=video 0 RTP/AVP 96\r\na=control:trackID=0\r\n"
	if g.Codec == h26x.H265 {
		s += "a=rtpmap:96 H265/90000\r\na=fmtp:96 sprop-vps=" + b64(vps) + ";sprop-sps=" + b64(sps) + ";sprop-pps=" + b64(pps) + "\r\n"
	} else {
		s += "a=rtpmap:96 H264/90000\r\na=fmtp:96 packetization-mode=1;sprop-parameter-sets=" + b64(sps) + "," + b64(pps) + "\r\n"
	}
	// Uma faixa de áudio que o cliente deve ignorar.
	return s + "m=audio 0 RTP/AVP 8\r\na=control:trackID=1\r\na=rtpmap:8 PCMA/8000\r\n"
}

// transmitir manda os quadros em laço (ou uma vez só), no ritmo dos tempos
// deles. Devolve true se acabou por ter tocado tudo uma vez.
func (g *Gravador) transmitir(quadros []Quadro, escrever func([]byte) error, parar chan struct{}, umaVez bool) bool {
	seq := uint16(40000)
	base := uint32(3_000_000_000)
	ritmo := g.Ritmo
	if ritmo <= 0 {
		ritmo = 1
	}
	inicio := time.Now()
	var desloc int64 // ms acumulados das voltas anteriores
	for volta := 0; ; volta++ {
		for i, q := range quadros {
			ms := desloc + q.Ms - quadros[0].Ms
			alvo := inicio.Add(time.Duration(float64(ms)/ritmo) * time.Millisecond)
			select {
			case <-parar:
				return false
			case <-time.After(time.Until(alvo)):
			}
			ts := base + uint32(ms*90)
			pacotes := g.pacotes(q)
			for j, p := range pacotes {
				marca := j == len(pacotes)-1
				h := make([]byte, 4+12, 4+12+len(p))
				h[0] = '$'
				binary.BigEndian.PutUint16(h[2:], uint16(12+len(p)))
				h[4] = 0x80
				h[5] = 96
				if marca {
					h[5] |= 0x80
				}
				binary.BigEndian.PutUint16(h[6:], seq)
				binary.BigEndian.PutUint32(h[8:], ts)
				binary.BigEndian.PutUint32(h[12:], 0x12345678)
				seq++
				if escrever(append(h, p...)) != nil {
					return false
				}
			}
			if i == len(quadros)-1 {
				desloc = ms + 40
			}
		}
		if umaVez {
			return true
		}
	}
}

// pacotes fragmenta o quadro em cargas RTP: os conjuntos de parâmetros vão
// juntos num pacote de agregação; NAL grande vai em fragmentos.
func (g *Gravador) pacotes(q Quadro) [][]byte {
	var out, juntos [][]byte
	h265 := g.Codec == h26x.H265
	agregar := func() {
		if len(juntos) == 0 {
			return
		}
		var p []byte
		if h265 {
			p = []byte{48 << 1, 1}
		} else {
			p = []byte{24}
		}
		for _, n := range juntos {
			p = binary.BigEndian.AppendUint16(p, uint16(len(n)))
			p = append(p, n...)
		}
		out = append(out, p)
		juntos = nil
	}
	for _, n := range q.NALs {
		if h26x.EhParametro(g.Codec, n) {
			juntos = append(juntos, n)
			continue
		}
		agregar()
		if len(n) <= tamMaxPacote {
			out = append(out, n)
			continue
		}
		if h265 {
			tipo := (n[0] >> 1) & 0x3f
			cab := []byte{(n[0] & 0x81) | 49<<1, n[1]}
			resto := n[2:]
			for i := 0; len(resto) > 0; i++ {
				k := min(len(resto), tamMaxPacote)
				fu := tipo
				if i == 0 {
					fu |= 0x80
				}
				if k == len(resto) {
					fu |= 0x40
				}
				out = append(out, append(append(append([]byte{}, cab...), fu), resto[:k]...))
				resto = resto[k:]
			}
		} else {
			ind := n[0]&0xe0 | 28
			tipo := n[0] & 0x1f
			resto := n[1:]
			for i := 0; len(resto) > 0; i++ {
				k := min(len(resto), tamMaxPacote)
				fu := tipo
				if i == 0 {
					fu |= 0x80
				}
				if k == len(resto) {
					fu |= 0x40
				}
				out = append(out, append([]byte{ind, fu}, resto[:k]...))
				resto = resto[k:]
			}
		}
	}
	agregar()
	return out
}

// Sintetico monta quadros a partir do gerador de amostras (testes).
func Sintetico(qs [][]byte, codec h26x.Codec, intervaloMs int64) []Quadro {
	out := make([]Quadro, len(qs))
	for i, b := range qs {
		var nals [][]byte
		chave := false
		for _, n := range h26x.SepararNAL(b) {
			if h26x.EhDelimitador(codec, n) {
				continue
			}
			chave = chave || h26x.EhChave(codec, n)
			nals = append(nals, n)
		}
		out[i] = Quadro{NALs: nals, Chave: chave, Ms: int64(i) * intervaloMs}
	}
	return out
}
