package rtsp

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"visor/internal/amostra"
	"visor/internal/digest"
	"visor/internal/falso"
	"visor/internal/h26x"
)

// grande monta um corpo de NAL de n bytes com o cabeçalho dado.
func grande(cab []byte, n, semente int) []byte {
	b := append([]byte{}, cab...)
	for i := range n {
		b = append(b, byte(0x11+(semente+i)%0xe0))
	}
	return b
}

func quadros(codec h26x.Codec) []falso.Quadro {
	var qs []falso.Quadro
	for i := range 12 {
		var nals [][]byte
		chave := i%6 == 0
		switch {
		case codec == h26x.H265 && chave:
			nals = [][]byte{amostra.VPS265(), amostra.SPS265(640, 360), amostra.PPS265(), grande([]byte{0x26, 0x01}, 5000, i)}
		case codec == h26x.H265:
			nals = [][]byte{grande([]byte{0x02, 0x01}, 700, i)}
		case chave:
			nals = [][]byte{amostra.SPS264(640, 360), amostra.PPS264(), grande([]byte{0x65, 0x88}, 5000, i)}
		default:
			nals = [][]byte{grande([]byte{0x41, 0x9a}, 700, i), grande([]byte{0x41, 0x9a}, 1500, i+1)}
		}
		qs = append(qs, falso.Quadro{NALs: nals, Chave: chave, Ms: int64(i) * 40})
	}
	return qs
}

func servir(t *testing.T, g *falso.Gravador) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go g.ServirRTSP(ln)
	host, porta, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(porta)
	return host, p
}

func TestAoVivo(t *testing.T) {
	for _, codec := range []h26x.Codec{h26x.H264, h26x.H265} {
		t.Run(map[h26x.Codec]string{h26x.H264: "H264", h26x.H265: "H265"}[codec], func(t *testing.T) {
			qs := quadros(codec)
			g := &falso.Gravador{Usuario: "admin", Senha: "s3nh@#:x", Codec: codec, Quadros: qs, Ritmo: 20}
			host, porta := servir(t, g)
			ctx := context.Background()
			s, err := Conectar(ctx, Opcoes{Host: host, Porta: porta, Caminho: "/cam/realmonitor?channel=2&subtype=1", Usuario: "admin", Senha: "s3nh@#:x"})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Fechar()
			if s.Codec() != codec {
				t.Fatalf("codec %v", s.Codec())
			}
			if p := s.Parametros(); p == nil || p.Largura != 640 || p.Altura != 360 {
				t.Fatalf("parâmetros do SDP: %+v", p)
			}
			// Duas voltas: confere conteúdo e tempo crescente.
			var ultimo int64 = -1
			for i := range 2 * len(qs) {
				q, err := s.Proximo()
				if err != nil {
					t.Fatal(i, err)
				}
				esp := qs[i%len(qs)]
				if q.Chave != esp.Chave || len(q.NALs) != len(esp.NALs) {
					t.Fatalf("quadro %d: chave=%v nals=%d, esperado %v/%d", i, q.Chave, len(q.NALs), esp.Chave, len(esp.NALs))
				}
				for j := range esp.NALs {
					if !bytes.Equal(q.NALs[j], esp.NALs[j]) {
						t.Fatalf("quadro %d NAL %d diferente (%d x %d bytes)", i, j, len(q.NALs[j]), len(esp.NALs[j]))
					}
				}
				if q.Ms <= ultimo {
					t.Fatalf("tempo não cresce: %d depois de %d", q.Ms, ultimo)
				}
				ultimo = q.Ms
			}
			if ultimo != int64(2*len(qs)-1)*40 {
				t.Fatalf("tempo final %d ms", ultimo)
			}
			pedidos, _ := g.Registro()
			if len(pedidos) != 1 || !strings.HasSuffix(pedidos[0], "/cam/realmonitor?channel=2&subtype=1") {
				t.Fatalf("pedidos: %v", pedidos)
			}
		})
	}
}

// servirTLS é o servir de um aparelho em modo seguro (RTSP sobre TLS).
func servirTLS(t *testing.T, g *falso.Gravador) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go g.ServirSeguro(ln)
	a := ln.Addr().(*net.TCPAddr)
	return a.IP.String(), a.Port
}

// TestTLS: o vídeo chega inteiro por RTSP sobre TLS, com o GET_PARAMETER
// saindo no meio, e Fechar destrava a leitura.
func TestTLS(t *testing.T) {
	intervaloVida = 15 * time.Millisecond
	defer func() { intervaloVida = 0 }()
	qs := quadros(h26x.H265)
	g := &falso.Gravador{Usuario: "admin", Senha: "x", Codec: h26x.H265, Quadros: qs, Ritmo: 4}
	host, porta := servirTLS(t, g)
	s, err := Conectar(context.Background(), Opcoes{Host: host, Porta: porta, TLS: true,
		Caminho: "/cam/realmonitor?channel=1&subtype=0", Usuario: "admin", Senha: "x"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Fechar()
	for i := range 2 * len(qs) {
		q, err := s.Proximo()
		if err != nil {
			t.Fatal(i, err)
		}
		esp := qs[i%len(qs)]
		if len(q.NALs) != len(esp.NALs) {
			t.Fatalf("quadro %d: %d NALs, esperado %d", i, len(q.NALs), len(esp.NALs))
		}
		for j := range esp.NALs {
			if !bytes.Equal(q.NALs[j], esp.NALs[j]) {
				t.Fatalf("quadro %d NAL %d diferente", i, j)
			}
		}
	}
	if pedidos, _ := g.Registro(); len(pedidos) != 1 || !strings.HasPrefix(pedidos[0], "RTSP rtsp://") {
		t.Fatalf("pedidos: %v", pedidos)
	}
	if n := g.Recusas(); n != 0 {
		t.Fatalf("%d logins recusados", n)
	}
	s.Fechar()
	if _, err := s.Proximo(); err == nil {
		t.Fatal("Proximo deveria falhar depois de Fechar")
	}
}

// TestTLSContraPuro: aparelho que não fala TLS na porta dá ErrTLS, sem
// login e sem voltar sozinho para o RTSP puro.
func TestTLSContraPuro(t *testing.T) {
	g := &falso.Gravador{Usuario: "admin", Senha: "x", Codec: h26x.H264, Quadros: quadros(h26x.H264)}
	host, porta := servir(t, g)
	_, err := Conectar(context.Background(), Opcoes{Host: host, Porta: porta, TLS: true, Caminho: "/x",
		Usuario: "admin", Senha: "x", Limite: 500 * time.Millisecond})
	if !errors.Is(err, ErrTLS) {
		t.Fatalf("erro %v", err)
	}
	if pedidos, _ := g.Registro(); len(pedidos) != 0 {
		t.Fatalf("pedidos: %v", pedidos)
	}
}

func TestManterViva(t *testing.T) {
	intervaloVida = 15 * time.Millisecond
	defer func() { intervaloVida = 0 }()
	qs := quadros(h26x.H264)
	g := &falso.Gravador{Usuario: "a", Senha: "b", Codec: h26x.H264, Quadros: qs, Ritmo: 2}
	host, porta := servir(t, g)
	s, err := Conectar(context.Background(), Opcoes{Host: host, Porta: porta, Caminho: "/x", Usuario: "a", Senha: "b"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Fechar()
	for i := range 2 * len(qs) { // ~480 ms, uns 30 GET_PARAMETER no meio
		q, err := s.Proximo()
		if err != nil {
			t.Fatal(i, err)
		}
		if !bytes.Equal(q.NALs[len(q.NALs)-1], qs[i%len(qs)].NALs[len(q.NALs)-1]) {
			t.Fatalf("quadro %d diferente", i)
		}
	}
}

func TestSenhaErrada(t *testing.T) {
	g := &falso.Gravador{Usuario: "admin", Senha: "certa", Codec: h26x.H264, Quadros: quadros(h26x.H264)}
	host, porta := servir(t, g)
	_, err := Conectar(context.Background(), Opcoes{Host: host, Porta: porta, Caminho: "/cam/realmonitor?channel=1&subtype=0", Usuario: "admin", Senha: "errada"})
	if !errors.Is(err, digest.ErrSenhaRecusada) {
		t.Fatalf("erro %v", err)
	}
	if g.Recusados > 1 {
		t.Fatalf("%d tentativas recusadas; deveria ser no máximo 1", g.Recusados)
	}
}

func TestBasic(t *testing.T) {
	g := &falso.Gravador{Usuario: "admin", Senha: "x", SoBasic: true, Codec: h26x.H264, Quadros: quadros(h26x.H264), Ritmo: 20}
	host, porta := servir(t, g)
	s, err := Conectar(context.Background(), Opcoes{Host: host, Porta: porta, Caminho: "/cam/realmonitor?channel=1&subtype=1", Usuario: "admin", Senha: "x"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Fechar()
	if _, err := s.Proximo(); err != nil {
		t.Fatal(err)
	}
}

func TestCancelarAoConectar(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() { // aceita e nunca responde
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	host, porta, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(porta)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	inicio := time.Now()
	_, err = Conectar(ctx, Opcoes{Host: host, Porta: p, Caminho: "/", Limite: 5 * time.Second})
	if err == nil || time.Since(inicio) > 2*time.Second {
		t.Fatalf("err=%v em %v", err, time.Since(inicio))
	}
}

func TestFecharDestravaProximo(t *testing.T) {
	g := &falso.Gravador{Usuario: "a", Senha: "b", Codec: h26x.H264, Quadros: quadros(h26x.H264), Ritmo: 0.01}
	host, porta := servir(t, g)
	s, err := Conectar(context.Background(), Opcoes{Host: host, Porta: porta, Caminho: "/x", Usuario: "a", Senha: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Proximo(); err != nil { // o primeiro sai na hora
		t.Fatal(err)
	}
	feito := make(chan error, 1)
	go func() { _, err := s.Proximo(); feito <- err }()
	time.Sleep(50 * time.Millisecond)
	s.Fechar()
	select {
	case err := <-feito:
		if err == nil {
			t.Fatal("Proximo deveria falhar depois de Fechar")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Proximo não destravou")
	}
}

func TestPerdaDePacote(t *testing.T) {
	m := montador{codec: h26x.H264, esperarChave: true}
	idr := []byte{0x65, 1, 2, 3}
	p := []byte{0x41, 4, 5}
	// Um P antes da primeira chave é descartado.
	if qs := m.pacote(10, 900, true, p); len(qs) != 0 {
		t.Fatal("quadro antes da chave")
	}
	if qs := m.pacote(11, 1800, true, idr); len(qs) != 1 || !qs[0].Chave {
		t.Fatal("chave não saiu")
	}
	// Fragmento perdido no meio (seq 13 falta): o quadro some e o P seguinte também.
	m.pacote(12, 2700, false, []byte{0x7c, 0x81, 9})
	if qs := m.pacote(14, 2700, true, []byte{0x7c, 0x41, 9}); len(qs) != 0 {
		t.Fatal("quadro incompleto saiu")
	}
	if qs := m.pacote(15, 3600, true, p); len(qs) != 0 {
		t.Fatal("P depois da perda saiu")
	}
	qs := m.pacote(16, 4500, true, idr)
	if len(qs) != 1 || !qs[0].Chave || qs[0].Ms != (4500-1800)/90 {
		t.Fatalf("chave depois da perda: %+v", qs)
	}
	// Quadro sem marca fecha quando o tempo muda, e o seguinte também sai.
	m.pacote(17, 5400, false, p)
	qs = m.pacote(18, 6300, true, p)
	if len(qs) != 2 || qs[0].Ms != (5400-1800)/90 || qs[1].Ms != (6300-1800)/90 {
		t.Fatalf("quadro sem marca: %+v", qs)
	}
	// Fragmento que começa e não termina antes da marca: descartado.
	m.pacote(19, 7200, false, []byte{0x7c, 0x85, 9})
	if qs := m.pacote(20, 7200, true, p); len(qs) != 0 {
		t.Fatalf("FU sem fim saiu: %+v", qs)
	}
}

func TestSDP(t *testing.T) {
	sdp := "v=0\r\nm=audio 0 RTP/AVP 0\r\na=control:trackID=1\r\n" +
		"m=video 0 RTP/AVP 98\r\na=rtpmap:98 H265/90000\r\na=control:rtsp://1.2.3.4/x/track0\r\n"
	f, err := lerSDP(sdp)
	if err != nil || f.codec != h26x.H265 || f.pt != 98 || f.controle != "rtsp://1.2.3.4/x/track0" || f.params != nil {
		t.Fatalf("%+v %v", f, err)
	}
	if _, err := lerSDP("v=0\r\nm=video 0 RTP/AVP 26\r\na=rtpmap:26 JPEG/90000\r\n"); !errors.Is(err, ErrSemVideo) {
		t.Fatal(err)
	}
}
