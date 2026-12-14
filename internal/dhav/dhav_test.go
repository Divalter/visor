package dhav_test

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"davlivre/internal/amostra"
	"davlivre/internal/dhav"
)

func lerTudo(t *testing.T, b []byte) ([]*dhav.Registro, *dhav.Leitor) {
	t.Helper()
	l := dhav.NovoLeitor(bytes.NewReader(b))
	var regs []*dhav.Registro
	for {
		r, err := l.Proximo()
		if errors.Is(err, io.EOF) {
			return regs, l
		}
		if err != nil {
			t.Fatal(err)
		}
		c := *r
		c.Carga = append([]byte(nil), r.Carga...)
		regs = append(regs, &c)
	}
}

func info(t *testing.T, b []byte) *dhav.Info {
	t.Helper()
	i, err := dhav.LerInfo(bytes.NewReader(b), int64(len(b)), nil)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func TestDataCompactada(t *testing.T) {
	d := time.Date(2026, 12, 11, 14, 3, 59, 0, time.UTC)
	r := amostra.Registro{Tipo: dhav.TipoVideo, Data: d}.Bytes()
	regs, _ := lerTudo(t, r)
	if len(regs) != 1 || !regs[0].Data.Equal(d) {
		t.Fatalf("data lida %v, esperava %v", regs[0].Data, d)
	}
}

func TestArquivoSimples(t *testing.T) {
	b := amostra.Arquivo(amostra.Config{Segundos: 4, QPS: 25, Contador: 65000})
	regs, l := lerTudo(t, b)
	if len(regs) != 100 || l.Descartados != 0 {
		t.Fatalf("registros %d, descartados %d", len(regs), l.Descartados)
	}
	if regs[0].Tipo != dhav.TipoVideoChave || regs[0].Video != dhav.VideoH264 || regs[0].Largura != 1920 || regs[0].QPS != 25 {
		t.Fatalf("primeiro registro: %+v", regs[0])
	}
	if !regs[1].ComFecho || regs[1].Largura != 0 {
		t.Fatalf("segundo registro: %+v", regs[1])
	}

	in := info(t, b)
	if len(in.Canais) != 1 {
		t.Fatalf("canais: %d", len(in.Canais))
	}
	c := in.Canais[0]
	if c.Canal != 1 || c.Video != "H.264" || c.Largura != 1920 || c.Altura != 1080 || c.Quadros != 100 || c.QuadrosChave != 4 {
		t.Fatalf("info: %+v", c)
	}
	// 4 s, mesmo com o contador dando a volta em 65535.
	if c.DuracaoMs != 4000 {
		t.Fatalf("duração %d ms", c.DuracaoMs)
	}
	if len(c.Buracos) != 0 || c.Audio != "" {
		t.Fatalf("buracos %v, áudio %q", c.Buracos, c.Audio)
	}
}

func TestPrefixoLixoESemFecho(t *testing.T) {
	limpo := amostra.Arquivo(amostra.Config{Segundos: 2})
	// Lixo a cada 11 e sem fecho a cada 5 não coincidem nos 50 registros.
	b := amostra.Arquivo(amostra.Config{Segundos: 2, Prefixo: true, LixoACada: 11, SemFecho: 5})
	regs, l := lerTudo(t, b)
	if len(regs) != 50 {
		t.Fatalf("registros %d, esperava 50", len(regs))
	}
	lixo := int64(50/11) * int64(len(amostra.Lixo))
	if l.Descartados != lixo {
		t.Fatalf("descartados %d, esperava %d", l.Descartados, lixo)
	}
	semFecho := 0
	for _, r := range regs {
		if !r.ComFecho {
			semFecho++
		}
	}
	if semFecho != 10 {
		t.Fatalf("sem fecho: %d", semFecho)
	}
	// As cargas são as mesmas do arquivo limpo.
	limpos, _ := lerTudo(t, limpo)
	for i := range limpos {
		if !bytes.Equal(limpos[i].Carga, regs[i].Carga) {
			t.Fatalf("carga %d diferente", i)
		}
	}
}

func TestEnchimentoNoFim(t *testing.T) {
	// Visto em arquivo real: o gravador completa o último bloco com 0xFF.
	b := amostra.Arquivo(amostra.Config{Segundos: 1})
	ff := bytes.Repeat([]byte{0xff}, 300<<10)
	regs, l := lerTudo(t, append(append([]byte{}, b...), ff...))
	if len(regs) != 25 || l.Descartados != 0 || l.Enchimento != int64(len(ff)) {
		t.Fatalf("registros %d, descartados %d, enchimento %d", len(regs), l.Descartados, l.Enchimento)
	}
	// No meio do arquivo, o mesmo trecho é descarte.
	meio := append(append(append([]byte{}, b...), ff[:100]...), b...)
	_, l = lerTudo(t, meio)
	if l.Descartados != 100 || l.Enchimento != 0 {
		t.Fatalf("meio: descartados %d, enchimento %d", l.Descartados, l.Enchimento)
	}
}

func TestSemFechoSeguidoDeLixo(t *testing.T) {
	// Sem fecho e sem um "DHAV" logo depois não há como confirmar o
	// tamanho: o registro é descartado (escolha registrada em formato-dav.md).
	a := amostra.Registro{Tipo: dhav.TipoVideo, Carga: []byte("abc"), SemFecho: true}.Bytes()
	b := amostra.Registro{Tipo: dhav.TipoVideo, Carga: []byte("def")}.Bytes()
	arq := append(append(a, "lixo"...), b...)
	regs, l := lerTudo(t, arq)
	if len(regs) != 1 || string(regs[0].Carga) != "def" {
		t.Fatalf("registros %d", len(regs))
	}
	if l.Descartados != int64(len(a)+4) {
		t.Fatalf("descartados %d", l.Descartados)
	}
}

func TestRegistroCortadoNoFim(t *testing.T) {
	b := amostra.Arquivo(amostra.Config{Segundos: 1})
	b = b[:len(b)-50]
	regs, l := lerTudo(t, b)
	if len(regs) != 24 {
		t.Fatalf("registros %d", len(regs))
	}
	if l.Descartados == 0 {
		t.Fatal("o pedaço cortado devia contar como descartado")
	}
}

func TestDHAVFalsoNaCarga(t *testing.T) {
	// Uma carga que contém "DHAV" não pode quebrar o registro.
	r := amostra.Registro{Tipo: dhav.TipoVideo, Carga: []byte("xxDHAV\x40\x00\x00\x00yy")}
	b := append(r.Bytes(), r.Bytes()...)
	regs, l := lerTudo(t, b)
	if len(regs) != 2 || l.Descartados != 0 {
		t.Fatalf("registros %d, descartados %d", len(regs), l.Descartados)
	}
}

func TestNaoEhDAV(t *testing.T) {
	_, err := dhav.LerInfo(bytes.NewReader([]byte("isto não é vídeo nenhum")), 23, nil)
	if !errors.Is(err, dhav.ErrNaoEhDAV) {
		t.Fatalf("erro %v", err)
	}
}

func TestBuracoEDoisCanaisComAudio(t *testing.T) {
	b := amostra.Arquivo(amostra.Config{
		Segundos: 6, H265: true, Canais: []int{0, 3}, Audio: amostra.AudioMuLaw,
		BuracoEm: 3, BuracoDe: 30, Largura: 1280, Altura: 720,
	})
	in := info(t, b)
	if len(in.Canais) != 2 || in.Canais[0].Canal != 1 || in.Canais[1].Canal != 4 {
		t.Fatalf("canais: %+v", in.Canais)
	}
	for _, c := range in.Canais {
		if c.Video != "H.265" || c.Largura != 1280 || c.Altura != 720 {
			t.Fatalf("vídeo: %+v", c)
		}
		if c.Audio != "G.711 μ-law" || c.TaxaAudio != 8000 || c.QuadrosAudio == 0 {
			t.Fatalf("áudio: %+v", c)
		}
		if len(c.Buracos) != 1 || c.Buracos[0].Ate.Sub(c.Buracos[0].De) < 30*time.Second {
			t.Fatalf("buracos: %+v", c.Buracos)
		}
		if c.DuracaoMs != 36000 {
			t.Fatalf("duração %d", c.DuracaoMs)
		}
	}
}

func TestCodecSemExtensao(t *testing.T) {
	for _, h265 := range []bool{false, true} {
		b := amostra.Arquivo(amostra.Config{Segundos: 1, H265: h265, SemExtVideo: true})
		c := info(t, b).Canais[0]
		esperado := "H.264"
		if h265 {
			esperado = "H.265"
		}
		if c.Video != esperado {
			t.Fatalf("codec %q, esperava %q", c.Video, esperado)
		}
	}
}

func TestRelogio(t *testing.T) {
	d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var r dhav.Relogio
	if r.Ms(d, 65500) != 0 {
		t.Fatal("primeiro devia ser 0")
	}
	if ms := r.Ms(d, 4); ms != 40 { // deu a volta
		t.Fatalf("volta do contador: %d", ms)
	}
	// Áudio um pouco mais antigo que o vídeo anterior volta o tempo, sem acumular.
	if ms := r.Ms(d, 64); ms != 100 {
		t.Fatalf("avanço: %d", ms)
	}
	if ms := r.Ms(d, 48); ms != 84 {
		t.Fatalf("registro mais antigo: %d", ms)
	}
	if ms := r.Ms(d, 104); ms != 140 {
		t.Fatalf("depois do mais antigo: %d", ms)
	}
	// Contador parado em zero: vale a data.
	var z dhav.Relogio
	z.Ms(d, 0)
	if ms := z.Ms(d.Add(10*time.Second), 0); ms != 10000 {
		t.Fatalf("contador parado: %d", ms)
	}
}
