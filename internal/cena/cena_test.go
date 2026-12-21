package cena

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"

	"visor/internal/h26x"
)

func TestVideo(t *testing.T) {
	qs := Video("Entrada")
	if len(qs) != 10 || !qs[0].Chave || qs[1].Chave {
		t.Fatalf("laço inesperado: %d quadros", len(qs))
	}
	p, err := h26x.Coletar(h26x.H264, qs[0].NALs)
	if err != nil || !p.Completo() {
		t.Fatalf("parâmetros: %v", err)
	}
	if p.Largura != Largura || p.Altura != Altura {
		t.Fatalf("tamanho lido do SPS: %d×%d", p.Largura, p.Altura)
	}
	if !h26x.EhChave(h26x.H264, qs[0].NALs[2]) || h26x.EhChave(h26x.H264, qs[1].NALs[0]) {
		t.Fatal("tipos de NAL trocados")
	}
}

// Com VISOR_CENAS=arquivo.png, grava uma folha com todas as cenas (para
// conferir o desenho a olho).
func TestFolha(t *testing.T) {
	saida := os.Getenv("VISOR_CENAS")
	if saida == "" {
		t.Skip("defina VISOR_CENAS para gravar a folha de cenas")
	}
	ns := Nomes()
	folha := image.NewRGBA(image.Rect(0, 0, Largura*3, Altura*((len(ns)+2)/3)))
	for i, n := range ns {
		o := image.Pt(i%3*Largura, i/3*Altura)
		draw.Draw(folha, image.Rectangle{o, o.Add(image.Pt(Largura, Altura))}, Imagem(n), image.Point{}, draw.Src)
	}
	f, err := os.Create(saida)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, folha); err != nil {
		t.Fatal(err)
	}
}
