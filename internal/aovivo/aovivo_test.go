package aovivo

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"visor/internal/amostra"
	"visor/internal/cofre"
	"visor/internal/falso"
	"visor/internal/h26x"
	"visor/internal/mp4"
	"visor/internal/rtsp"
)

func quadros() []falso.Quadro {
	var qs []falso.Quadro
	for i := range 12 {
		b := amostra.Quadro(false, i%6 == 0, i, 640, 360)
		qs = append(qs, falso.Sintetico([][]byte{b}, h26x.H264, 0)[0])
		qs[i].Ms = int64(i) * 40
	}
	return qs
}

// montar sobe um gravador falso e um gerente que aponta para ele.
func montar(t *testing.T, senhaCadastro string) (*falso.Gravador, *Gerente) {
	t.Helper()
	fg := &falso.Gravador{Usuario: "admin", Senha: "certa", Codec: h26x.H264, Quadros: quadros(), Ritmo: 4}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go fg.ServirRTSP(ln)
	host, porta, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(porta)
	g := Novo(func(id string) (cofre.Gravador, error) {
		if id != "g1" {
			return cofre.Gravador{}, cofre.ErrNaoAchado
		}
		return cofre.Gravador{ID: id, Endereco: host, PortaRTSP: p, Usuario: "admin", Senha: senhaCadastro}, nil
	})
	g.Espera = 50 * time.Millisecond
	t.Cleanup(g.Fechar)
	return fg, g
}

type msg struct {
	quadro uint32
	tipo   byte
	dados  []byte
}

func receber(t *testing.T, f *Fluxo) msg {
	t.Helper()
	select {
	case m := <-f.saida:
		n := binary.BigEndian.Uint32(m[5:])
		if int(n) != len(m)-9 {
			t.Fatalf("tamanho %d, mas vieram %d", n, len(m)-9)
		}
		return msg{binary.BigEndian.Uint32(m), m[4], m[9:]}
	case <-time.After(5 * time.Second):
		t.Fatal("nada chegou")
	}
	return msg{}
}

// esperarTipo lê até chegar uma mensagem do tipo; devolve os estados vistos no caminho.
func esperarTipo(t *testing.T, f *Fluxo, tipo byte) (msg, []Estado) {
	t.Helper()
	var ests []Estado
	for {
		m := receber(t, f)
		if m.tipo == TipoEstado {
			var e Estado
			json.Unmarshal(m.dados, &e)
			ests = append(ests, e)
		}
		if m.tipo == tipo {
			return m, ests
		}
	}
}

func esperarEstado(t *testing.T, f *Fluxo, estado string) Estado {
	t.Helper()
	for {
		m, _ := esperarTipo(t, f, TipoEstado)
		var e Estado
		json.Unmarshal(m.dados, &e)
		if e.Estado == estado {
			return e
		}
	}
}

// fragInfo lê o tempo e se é chave de um fragmento.
func fragInfo(t *testing.T, b []byte) (int64, bool) {
	t.Helper()
	tfdt := mp4.Achar(b, "moof", "traf", "tfdt")
	trun := mp4.Achar(b, "moof", "traf", "trun")
	if len(tfdt) != 1 || len(trun) != 1 {
		t.Fatalf("fragmento sem tfdt/trun")
	}
	return int64(binary.BigEndian.Uint64(tfdt[0].Conteudo[4:])), binary.BigEndian.Uint32(trun[0].Conteudo[20:]) == 0x02000000
}

func eventually(t *testing.T, cond func() bool, oque string) {
	t.Helper()
	for range 200 {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("não aconteceu: " + oque)
}

func TestCompartilhadaEGOP(t *testing.T) {
	fg, g := montar(t, "certa")
	ch := Chave{Gravador: "g1", Canal: 2, Extra: true}

	f1 := g.NovoFluxo()
	if err := f1.Assistir(1, ch); err != nil {
		t.Fatal(err)
	}
	ini, ests := esperarTipo(t, f1, TipoInicio)
	if ini.quadro != 1 || len(ests) == 0 || ests[0].Estado != "conectando" {
		t.Fatalf("início: quadro %d, estados %v", ini.quadro, ests)
	}
	cod := string(ini.dados[1 : 1+ini.dados[0]])
	if !strings.HasPrefix(cod, "avc1.") {
		t.Fatalf("codec %q", cod)
	}
	if cs, err := mp4.LerCaixas(ini.dados[1+ini.dados[0]:], 0); err != nil || cs[0].Tipo != "ftyp" {
		t.Fatalf("segmento de início: %v", err)
	}
	ultimo := int64(-1)
	for i := range 8 {
		m, _ := esperarTipo(t, f1, TipoFragmento)
		tempo, chave := fragInfo(t, m.dados)
		if i == 0 && !chave {
			t.Fatal("primeiro fragmento deveria ser chave")
		}
		if tempo <= ultimo {
			t.Fatalf("tempo não cresce: %d depois de %d", tempo, ultimo)
		}
		ultimo = tempo
	}

	// Quem chega depois recebe estado, início e o GOP a partir da chave.
	f2 := g.NovoFluxo()
	if err := f2.Assistir(7, ch); err != nil {
		t.Fatal(err)
	}
	if m := receber(t, f2); m.tipo != TipoEstado || m.quadro != 7 {
		t.Fatalf("1ª mensagem: %c", m.tipo)
	}
	if m := receber(t, f2); m.tipo != TipoInicio {
		t.Fatalf("2ª mensagem: %c", m.tipo)
	}
	if m := receber(t, f2); m.tipo != TipoFragmento {
		t.Fatalf("3ª mensagem: %c", m.tipo)
	} else if _, chave := fragInfo(t, m.dados); !chave {
		t.Fatal("o GOP deveria começar na chave")
	}
	if fg.Sessoes() != 1 {
		t.Fatalf("%d sessões RTSP; deveria ser 1 compartilhada", fg.Sessoes())
	}
	pedidos, _ := fg.Registro()
	if !strings.HasSuffix(pedidos[0], "/cam/realmonitor?channel=2&subtype=1") {
		t.Fatal(pedidos)
	}

	f1.Fechar()
	if g.Abertas() != 1 {
		t.Fatal("a câmera fechou com alguém assistindo")
	}
	f2.Parar(7)
	eventually(t, func() bool { return g.Abertas() == 0 }, "fechar a câmera sem ninguém")
}

func TestReconectaSemVoltarOTempo(t *testing.T) {
	fg, g := montar(t, "certa")
	f := g.NovoFluxo()
	f.Assistir(1, Chave{Gravador: "g1", Canal: 1})
	var ultimo int64
	for range 4 {
		m, _ := esperarTipo(t, f, TipoFragmento)
		ultimo, _ = fragInfo(t, m.dados)
	}
	fg.Derrubar()
	e := esperarEstado(t, f, "erro")
	if !strings.Contains(e.Mensagem, "Tentando de novo") {
		t.Fatalf("mensagem: %q", e.Mensagem)
	}
	// Depois de reconectar vem um início novo; o tempo continua de onde parou.
	if _, ests := esperarTipo(t, f, TipoInicio); len(ests) == 0 || ests[len(ests)-1].Estado != "conectando" {
		t.Fatalf("estados antes do novo início: %v", ests)
	}
	m, _ := esperarTipo(t, f, TipoFragmento)
	tempo, chave := fragInfo(t, m.dados)
	if !chave || tempo <= ultimo {
		t.Fatalf("depois de reconectar: tempo %d (antes %d), chave %v", tempo, ultimo, chave)
	}
	if fg.Sessoes() != 2 {
		t.Fatalf("%d sessões", fg.Sessoes())
	}
}

func TestSenhaErradaNaoRepete(t *testing.T) {
	fg, g := montar(t, "errada")
	f := g.NovoFluxo()
	f.Assistir(1, Chave{Gravador: "g1", Canal: 1})
	e := esperarEstado(t, f, "erro")
	if !strings.Contains(e.Mensagem, "recusou") {
		t.Fatalf("mensagem: %q", e.Mensagem)
	}
	time.Sleep(1500 * time.Millisecond) // mais que a 1ª espera de reconexão
	if fg.Recusas() != 1 {
		t.Fatalf("%d logins recusados; deveria parar no primeiro", fg.Recusas())
	}
}

func TestGravadorRemovido(t *testing.T) {
	_, g := montar(t, "certa")
	f := g.NovoFluxo()
	f.Assistir(1, Chave{Gravador: "outro", Canal: 1})
	if e := esperarEstado(t, f, "erro"); !strings.Contains(e.Mensagem, "não está mais cadastrado") {
		t.Fatal(e.Mensagem)
	}
}

func TestReproducaoAcaba(t *testing.T) {
	fg, g := montar(t, "certa")
	f := g.NovoFluxo()
	de := time.Date(2026, 12, 11, 10, 0, 0, 0, time.Local)
	f.Assistir(1, Chave{Gravador: "g1", Canal: 3, De: de, Ate: de.Add(5 * time.Minute)})
	esperarEstado(t, f, "tocando")
	esperarEstado(t, f, "fim")
	pedidos, _ := fg.Registro()
	if !strings.HasSuffix(pedidos[0], "/cam/playback?channel=3&starttime=2026_12_11_10_00_00&endtime=2026_12_11_10_05_00") {
		t.Fatal(pedidos)
	}
}

func TestGravar(t *testing.T) {
	_, g := montar(t, "certa")
	dir := t.TempDir()
	destino := filepath.Join(dir, "sub", "trecho.mp4")
	gr, err := g.Gravar(Chave{Gravador: "g1", Canal: 1}, destino)
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { n, _, _ := gr.Estado(); return n >= 15 }, "gravar 15 quadros")
	r, err := g.PararGravacao(gr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Caminho != destino || r.Quadros < 15 || r.DuracaoMs < 14*40 {
		t.Fatalf("%+v", r)
	}
	b, err := os.ReadFile(destino)
	if err != nil {
		t.Fatal(err)
	}
	if len(mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stss")) != 1 {
		t.Fatal("MP4 sem índice de quadros-chave")
	}
	if sobras, _ := filepath.Glob(filepath.Join(dir, "sub", "*")); len(sobras) != 1 {
		t.Fatalf("sobrou temporário: %v", sobras)
	}
	eventually(t, func() bool { return g.Abertas() == 0 }, "fechar a câmera depois de gravar")
	if _, err := g.Gravar(Chave{Gravador: "g1", Canal: 1}, destino); !errors.Is(err, os.ErrExist) {
		t.Fatalf("sobrescreveu: %v", err)
	}
	if _, err := g.PararGravacao("nao-existe"); err == nil {
		t.Fatal("parou gravação inexistente")
	}
}

func TestGravarTempoMaximo(t *testing.T) {
	MaxGravacao = 200 * time.Millisecond // ~5 quadros do vídeo (tempo do vídeo, não do relógio)
	defer func() { MaxGravacao = 2 * time.Hour }()
	_, g := montar(t, "certa")
	gr, err := g.Gravar(Chave{Gravador: "g1", Canal: 1}, filepath.Join(t.TempDir(), "x.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { _, parada, _ := gr.Estado(); return parada }, "parar sozinha")
	r, err := g.PararGravacao(gr.ID)
	if err != nil || !strings.Contains(r.Motivo, "tempo máximo") || r.Quadros < 5 || r.Quadros > 7 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestClienteLento(t *testing.T) {
	var enviados []string
	cheio := false
	a := &assinante{enviar: func(tipo byte, d []byte) bool {
		if cheio {
			return false
		}
		enviados = append(enviados, string(tipo)+string(d))
		return true
	}}
	c := &camera{assin: map[*assinante]bool{a: true}, inicio: []byte("ini")}
	c.fragmento([]byte("k1"), true)
	cheio = true
	c.fragmento([]byte("p1"), false) // perdido: atrasa
	cheio = false
	c.fragmento([]byte("p2"), false) // pulado: depende do p1
	c.fragmento([]byte("k2"), true)  // volta com o início de novo
	c.fragmento([]byte("p3"), false)
	if got := strings.Join(enviados, ","); got != "Fk1,Iini,Fk2,Fp3" {
		t.Fatal(got)
	}
	if len(c.gop) != 2 || string(c.gop[0]) != "k2" {
		t.Fatalf("GOP: %q", c.gop)
	}
}

func TestTransmitir(t *testing.T) {
	g := Novo(nil)
	f := g.NovoFluxo()
	f.Enviar(258, TipoEstado, []byte("oi"))
	var buf bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	flushes := 0
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	f.Transmitir(ctx, &buf, func() { flushes++ })
	if !bytes.Equal(buf.Bytes(), []byte{0, 0, 1, 2, 'E', 0, 0, 0, 2, 'o', 'i'}) || flushes != 1 {
		t.Fatalf("%v (%d flushes)", buf.Bytes(), flushes)
	}
	if err := f.Assistir(1, Chave{Gravador: "x", Canal: 1}); err == nil {
		t.Fatal("assistiu num fluxo fechado")
	}
}

func TestCaminhoONVIF(t *testing.T) {
	gv := cofre.Gravador{Protocolo: cofre.ProtocoloONVIF, Canais: []cofre.Canal{
		{Numero: 1, RTSP: "/Streaming/Channels/101", RTSPExtra: "/Streaming/Channels/102"},
		{Numero: 2, RTSP: "/Streaming/Channels/201"},
	}}
	for _, c := range []struct {
		ch   Chave
		quer string
	}{
		{Chave{Canal: 1}, "/Streaming/Channels/101"},
		{Chave{Canal: 1, Extra: true}, "/Streaming/Channels/102"},
		{Chave{Canal: 2, Extra: true}, "/Streaming/Channels/201"},
	} {
		if got, err := c.ch.caminhoDe(gv); err != nil || got != c.quer {
			t.Fatalf("%+v: %q %v", c.ch, got, err)
		}
	}
	if _, err := (Chave{Canal: 3}).caminhoDe(gv); !errors.Is(err, rtsp.ErrNaoAchado) {
		t.Fatal(err)
	}
	de := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	if _, err := (Chave{Canal: 1, De: de, Ate: de.Add(time.Minute)}).caminhoDe(gv); !errors.Is(err, ErrReproducaoONVIF) {
		t.Fatal(err)
	}
	if got, _ := (Chave{Canal: 2, Extra: true}).caminhoDe(cofre.Gravador{}); got != "/cam/realmonitor?channel=2&subtype=1" {
		t.Fatal(got)
	}

	// Reprodução ONVIF: o endereço vem do gravador, com o Range em UTC.
	ch := Chave{Canal: 2, De: de, Ate: de.Add(10 * time.Minute)}
	if _, err := ch.opcoes(context.Background(), gv, nil); !errors.Is(err, ErrReproducaoONVIF) {
		t.Fatal(err)
	}
	rep := func(_ context.Context, _ cofre.Gravador, canal int, a, b time.Time) (string, time.Time, time.Time, error) {
		return fmt.Sprintf("/replay/%d", canal), a.Add(3 * time.Hour), b.Add(3 * time.Hour), nil
	}
	op, err := ch.opcoes(context.Background(), gv, rep)
	if err != nil || op.Caminho != "/replay/2" || op.Faixa != "clock=20261214T130000Z-20261214T131000Z" || op.Cabecalhos["Require"] != "onvif-replay" {
		t.Fatalf("%+v %v", op, err)
	}
}

// TestOpcoesModoSeguro: gravador em modo seguro pede o vídeo por TLS na
// porta HTTPS do cadastro, ao vivo e na reprodução (API e ONVIF).
func TestOpcoesModoSeguro(t *testing.T) {
	de := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	rep := func(_ context.Context, _ cofre.Gravador, _ int, de, ate time.Time) (string, time.Time, time.Time, error) {
		return "/rep", de, ate, nil
	}
	api := cofre.Gravador{Endereco: "10.0.0.5", PortaHTTP: 443, PortaRTSP: 554, Seguro: true}
	onvif := api
	onvif.Protocolo = cofre.ProtocoloONVIF
	for _, gv := range []cofre.Gravador{api, onvif} {
		gv.Canais = []cofre.Canal{{Numero: 1, RTSP: "/c1"}}
		for _, ch := range []Chave{{Canal: 1}, {Canal: 1, De: de, Ate: de.Add(time.Hour)}} {
			op, err := ch.opcoes(context.Background(), gv, rep)
			if err != nil || !op.TLS || op.Porta != 443 {
				t.Fatalf("%+v: TLS=%v porta %d, %v", ch, op.TLS, op.Porta, err)
			}
			gv2 := gv
			gv2.Seguro = false
			if op, err := ch.opcoes(context.Background(), gv2, rep); err != nil || op.TLS || op.Porta != 554 {
				t.Fatalf("sem modo seguro %+v: TLS=%v porta %d, %v", ch, op.TLS, op.Porta, err)
			}
		}
	}
}
