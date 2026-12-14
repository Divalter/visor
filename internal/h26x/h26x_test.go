package h26x_test

import (
	"bytes"
	"testing"

	"davlivre/internal/amostra"
	"davlivre/internal/h26x"
)

func TestSepararNAL(t *testing.T) {
	b := []byte{0, 0, 0, 1, 0x67, 1, 2, 0, 0, 1, 0x68, 3, 0, 0, 0, 1, 0x65, 4, 0}
	nals := h26x.SepararNAL(b)
	esperado := [][]byte{{0x67, 1, 2}, {0x68, 3}, {0x65, 4}}
	if len(nals) != len(esperado) {
		t.Fatalf("nals: %x", nals)
	}
	for i := range esperado {
		if !bytes.Equal(nals[i], esperado[i]) {
			t.Fatalf("nal %d: %x", i, nals[i])
		}
	}
	if n := h26x.SepararNAL([]byte{0x65, 1}); len(n) != 1 {
		t.Fatalf("sem código de início: %x", n)
	}
}

func TestProtegerEmulacao(t *testing.T) {
	d := []byte{0, 0, 1, 0, 0, 0, 0, 0, 3, 5}
	p := h26x.ProtegerEmulacao(d)
	if bytes.Contains(p, []byte{0, 0, 1}) || bytes.Contains(p, []byte{0, 0, 0}) {
		t.Fatalf("ainda tem código de início: %x", p)
	}
}

func TestSPS264(t *testing.T) {
	for _, tc := range [][2]int{{1920, 1080}, {1280, 720}, {704, 480}, {352, 240}} {
		p, err := h26x.Coletar(h26x.H264, [][]byte{amostra.SPS264(tc[0], tc[1]), amostra.PPS264()})
		if err != nil {
			t.Fatal(err)
		}
		if p.Largura != tc[0] || p.Altura != tc[1] || !p.Completo() {
			t.Fatalf("%v: lido %dx%d", tc, p.Largura, p.Altura)
		}
		c := p.AVCC()
		if c[0] != 1 || c[1] != 100 || c[3] != 40 || c[4] != 0xff || c[5] != 0xe1 {
			t.Fatalf("avcC: %x", c[:6])
		}
		if p.CodecRFC6381() != "avc1.640028" {
			t.Fatalf("codecs: %s", p.CodecRFC6381())
		}
	}
}

func TestSPS265(t *testing.T) {
	p, err := h26x.Coletar(h26x.H265, [][]byte{amostra.VPS265(), amostra.SPS265(1920, 1080), amostra.PPS265()})
	if err != nil {
		t.Fatal(err)
	}
	if p.Largura != 1920 || p.Altura != 1080 || !p.Completo() {
		t.Fatalf("lido %dx%d", p.Largura, p.Altura)
	}
	c := p.HVCC()
	if c[0] != 1 || c[1] != 0x01 || c[12] != 93 || c[22] != 3 {
		t.Fatalf("hvcC: %x", c[:23])
	}
	// Três listas: VPS, SPS, PPS, cada uma com uma NAL.
	if c[23] != 0x80|32 {
		t.Fatalf("primeira lista: %x", c[23])
	}
	// Main, compatível com Main, tier L, nível 93 (3.1), restrições 0x90.
	if p.CodecRFC6381() != "hvc1.1.6.L93.90" {
		t.Fatalf("codecs: %s", p.CodecRFC6381())
	}
}

func TestDetectar(t *testing.T) {
	if h26x.Detectar(amostra.Quadro(false, true, 0, 640, 480)) != h26x.H264 {
		t.Fatal("H.264 chave")
	}
	if h26x.Detectar(amostra.Quadro(false, false, 1, 640, 480)) != h26x.H264 {
		t.Fatal("H.264 comum")
	}
	if h26x.Detectar(amostra.Quadro(true, true, 0, 640, 480)) != h26x.H265 {
		t.Fatal("H.265 chave")
	}
	if h26x.Detectar(amostra.Quadro(true, false, 1, 640, 480)) != h26x.H265 {
		t.Fatal("H.265 comum")
	}
}

func TestJuntar(t *testing.T) {
	a, _ := h26x.Coletar(h26x.H265, [][]byte{amostra.VPS265(), amostra.SPS265(640, 480)})
	b, _ := h26x.Coletar(h26x.H265, [][]byte{amostra.PPS265()})
	j := a.Juntar(b)
	if !j.Completo() || j.Largura != 640 {
		t.Fatalf("juntar: %+v", j)
	}
	if a.Completo() {
		t.Fatal("Juntar não pode mexer no original")
	}
}
