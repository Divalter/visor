// Comando icone desenha o ícone do Visor (o mesmo de web/public/icone.svg)
// e grava o recurso de ícone do executável do Windows, sem ferramenta de
// fora: só a biblioteca padrão do Go.
//
// Uso: go run ./scripts/icone [-ico arquivo.ico] [-syso cmd/visor/rsrc_windows_amd64.syso]
//
// O desenho é feito por distância (retângulo arredondado, contornos e a
// lente da câmera) com 4×4 amostras por pixel, nos tamanhos que o Windows
// pede. O .syso é um objeto COFF com a seção .rsrc (RT_ICON e
// RT_GROUP_ICON); o linker do Go o junta ao .exe pelo nome do arquivo.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

// Tamanhos gerados. O de 256 vai em PNG; os outros em DIB de 32 bits,
// que todo Windows lê.
var tamanhos = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

func main() {
	ico := flag.String("ico", "", "grava também um .ico")
	syso := flag.String("syso", "cmd/visor/rsrc_windows_amd64.syso", "recurso COFF para o linker do Go")
	flag.Parse()

	var imagens [][]byte
	for _, t := range tamanhos {
		imagens = append(imagens, codificar(Desenhar(t)))
	}
	if *ico != "" {
		if err := os.WriteFile(*ico, ICO(imagens), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "icone:", err)
			os.Exit(1)
		}
	}
	if *syso != "" {
		if err := os.WriteFile(*syso, Syso(imagens), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "icone:", err)
			os.Exit(1)
		}
	}
}

// ---- desenho ----

type ponto struct{ x, y float64 }

// caixa devolve a distância com sinal até um retângulo arredondado
// (negativa dentro).
func caixa(p ponto, x, y, l, a, r float64) float64 {
	cx, cy := x+l/2, y+a/2
	qx := math.Abs(p.x-cx) - (l/2 - r)
	qy := math.Abs(p.y-cy) - (a/2 - r)
	fora := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	return fora + math.Min(math.Max(qx, qy), 0) - r
}

// noTraco diz se p está no traço de largura w do segmento a–b, com ponta
// reta (sem passar das pontas).
func noTraco(p, a, b ponto, w float64) bool {
	dx, dy := b.x-a.x, b.y-a.y
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	if t < 0 || t > 1 {
		return false
	}
	return math.Hypot(p.x-(a.x+t*dx), p.y-(a.y+t*dy)) <= w/2
}

// lente é o caminho "M162 112 212 84v88l-50-28" do SVG, com junções
// redondas.
var lente = []ponto{{162, 112}, {212, 84}, {212, 172}, {162, 144}}

const traco = 18

var (
	corA = [3]float64{0xc0, 0x26, 0x2d}
	corB = [3]float64{0x7a, 0x00, 0x09}
)

// amostra devolve a cor (pré-multiplicada, 0–1) no ponto p do quadro de
// 256×256 do SVG.
func amostra(p ponto) (r, g, b, a float64) {
	if caixa(p, 8, 8, 240, 240, 56) > 0 {
		return 0, 0, 0, 0
	}
	branco := math.Abs(caixa(p, 44, 82, 118, 92, 20)) <= traco/2
	for i := 0; i+1 < len(lente) && !branco; i++ {
		branco = noTraco(p, lente[i], lente[i+1], traco)
	}
	for i := 1; i+1 < len(lente) && !branco; i++ {
		branco = math.Hypot(p.x-lente[i].x, p.y-lente[i].y) <= traco/2
	}
	if branco {
		return 1, 1, 1, 1
	}
	// Degradê de (8,8) a (248,248), como o objectBoundingBox do SVG.
	t := math.Min(math.Max(((p.x-8)+(p.y-8))/480, 0), 1)
	return (corA[0] + (corB[0]-corA[0])*t) / 255,
		(corA[1] + (corB[1]-corA[1])*t) / 255,
		(corA[2] + (corB[2]-corA[2])*t) / 255, 1
}

// Desenhar devolve o ícone com t×t pixels.
func Desenhar(t int) *image.NRGBA {
	const n = 4
	img := image.NewNRGBA(image.Rect(0, 0, t, t))
	esc := 256 / float64(t)
	for y := range t {
		for x := range t {
			var r, g, b, a float64
			for sy := range n {
				for sx := range n {
					p := ponto{(float64(x) + (float64(sx)+0.5)/n) * esc, (float64(y) + (float64(sy)+0.5)/n) * esc}
					rr, gg, bb, aa := amostra(p)
					r, g, b, a = r+rr, g+gg, b+bb, a+aa
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(r / a * 255)),
				G: uint8(math.Round(g / a * 255)),
				B: uint8(math.Round(b / a * 255)),
				A: uint8(math.Round(a / (n * n) * 255)),
			})
		}
	}
	return img
}

// ---- formatos ----

// codificar devolve a imagem como vai dentro do .ico e do recurso: PNG
// para 256, DIB (BITMAPINFOHEADER + BGRA de baixo para cima + máscara
// AND) para os menores.
func codificar(img *image.NRGBA) []byte {
	t := img.Rect.Dx()
	var buf bytes.Buffer
	if t >= 256 {
		_ = png.Encode(&buf, img)
		return buf.Bytes()
	}
	mascara := (t + 31) / 32 * 4
	le := binary.LittleEndian
	cab := make([]byte, 40)
	le.PutUint32(cab[0:], 40)
	le.PutUint32(cab[4:], uint32(t))
	le.PutUint32(cab[8:], uint32(2*t)) // cor + máscara
	le.PutUint16(cab[12:], 1)
	le.PutUint16(cab[14:], 32)
	le.PutUint32(cab[20:], uint32(t*t*4+mascara*t))
	buf.Write(cab)
	for y := t - 1; y >= 0; y-- {
		for x := range t {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	for y := t - 1; y >= 0; y-- {
		linha := make([]byte, mascara)
		for x := range t {
			if img.NRGBAAt(x, y).A == 0 {
				linha[x/8] |= 0x80 >> (x % 8)
			}
		}
		buf.Write(linha)
	}
	return buf.Bytes()
}

// entrada escreve os 12 primeiros bytes comuns a ICONDIRENTRY e
// GRPICONDIRENTRY.
func entrada(w *bytes.Buffer, t, tam int) {
	lado := byte(t)
	if t >= 256 {
		lado = 0
	}
	w.Write([]byte{lado, lado, 0, 0})
	binary.Write(w, binary.LittleEndian, uint16(1))  // planos
	binary.Write(w, binary.LittleEndian, uint16(32)) // bits por pixel
	binary.Write(w, binary.LittleEndian, uint32(tam))
}

func cabecalhoIcone(w *bytes.Buffer, n int) {
	binary.Write(w, binary.LittleEndian, [3]uint16{0, 1, uint16(n)})
}

// ICO monta um arquivo .ico com as imagens.
func ICO(imagens [][]byte) []byte {
	var w bytes.Buffer
	cabecalhoIcone(&w, len(imagens))
	pos := 6 + 16*len(imagens)
	for i, im := range imagens {
		entrada(&w, tamanhos[i], len(im))
		binary.Write(&w, binary.LittleEndian, uint32(pos))
		pos += len(im)
	}
	for _, im := range imagens {
		w.Write(im)
	}
	return w.Bytes()
}

// grupo monta o RT_GROUP_ICON: as imagens são os RT_ICON 1..n.
func grupo(imagens [][]byte) []byte {
	var w bytes.Buffer
	cabecalhoIcone(&w, len(imagens))
	for i, im := range imagens {
		entrada(&w, tamanhos[i], len(im))
		binary.Write(&w, binary.LittleEndian, uint16(i+1))
	}
	return w.Bytes()
}

const (
	rtIcone      = 3
	rtGrupoIcone = 14
	idioma       = 0x0416 // português (Brasil)
)

// Syso monta o objeto COFF (amd64) com a seção .rsrc: a árvore de
// recursos (tipo → nome → idioma → dado) e um reloc ADDR32NB para cada
// dado, que o linker troca pelo endereço final.
func Syso(imagens [][]byte) []byte {
	type recurso struct {
		tipo, id uint32
		dado     []byte
	}
	var rs []recurso
	for i, im := range imagens {
		rs = append(rs, recurso{rtIcone, uint32(i + 1), im})
	}
	rs = append(rs, recurso{rtGrupoIcone, 1, grupo(imagens)})
	tipos := []uint32{rtIcone, rtGrupoIcone}
	porTipo := map[uint32][]int{}
	for i, r := range rs {
		porTipo[r.tipo] = append(porTipo[r.tipo], i)
	}

	// Posições: raiz, diretórios de tipo, diretórios de idioma, entradas
	// de dado e, por fim, os dados (alinhados em 8).
	dir := func(n int) int { return 16 + 8*n }
	pos := dir(len(tipos))
	posTipo := map[uint32]int{}
	for _, t := range tipos {
		posTipo[t] = pos
		pos += dir(len(porTipo[t]))
	}
	posIdioma := make([]int, len(rs))
	for i := range rs {
		posIdioma[i] = pos
		pos += dir(1)
	}
	posEntrada := make([]int, len(rs))
	for i := range rs {
		posEntrada[i] = pos
		pos += 16
	}
	posDado := make([]int, len(rs))
	for i, r := range rs {
		pos = (pos + 7) &^ 7
		posDado[i] = pos
		pos += len(r.dado)
	}
	sec := make([]byte, (pos+7)&^7)
	le := binary.LittleEndian
	cabDir := func(em, n int) {
		le.PutUint16(sec[em+14:], uint16(n)) // só entradas por número
	}
	item := func(em int, id uint32, alvo int, subdir bool) {
		le.PutUint32(sec[em:], id)
		v := uint32(alvo)
		if subdir {
			v |= 1 << 31
		}
		le.PutUint32(sec[em+4:], v)
	}
	cabDir(0, len(tipos))
	for i, t := range tipos {
		item(16+8*i, t, posTipo[t], true)
		cabDir(posTipo[t], len(porTipo[t]))
		for j, k := range porTipo[t] {
			item(posTipo[t]+16+8*j, rs[k].id, posIdioma[k], true)
		}
	}
	var relocs []uint32
	for i, r := range rs {
		cabDir(posIdioma[i], 1)
		item(posIdioma[i]+16, idioma, posEntrada[i], false)
		le.PutUint32(sec[posEntrada[i]:], uint32(posDado[i])) // + RVA da seção, pelo reloc
		le.PutUint32(sec[posEntrada[i]+4:], uint32(len(r.dado)))
		relocs = append(relocs, uint32(posEntrada[i]))
		copy(sec[posDado[i]:], r.dado)
	}

	const (
		cabArquivo = 20
		cabSecao   = 40
	)
	inicioDados := cabArquivo + cabSecao
	inicioRelocs := inicioDados + len(sec)
	inicioSimbolos := inicioRelocs + 10*len(relocs)

	var w bytes.Buffer
	binary.Write(&w, le, struct {
		Maquina, Secoes              uint16
		Data, Simbolos, NSimbolos    uint32
		TamOpcional, Caracteristicas uint16
	}{0x8664, 1, 0, uint32(inicioSimbolos), 1, 0, 0})
	nome := [8]byte{'.', 'r', 's', 'r', 'c'}
	binary.Write(&w, le, struct {
		Nome                                                 [8]byte
		TamVirtual, EndVirtual, TamDados, PosDados, PosReloc uint32
		PosLinhas                                            uint32
		NRelocs, NLinhas                                     uint16
		Caracteristicas                                      uint32
	}{nome, 0, 0, uint32(len(sec)), uint32(inicioDados), uint32(inicioRelocs), 0, uint16(len(relocs)), 0, 0x40000040})
	w.Write(sec)
	for _, r := range relocs {
		binary.Write(&w, le, struct {
			End, Simbolo uint32
			Tipo         uint16
		}{r, 0, 3}) // IMAGE_REL_AMD64_ADDR32NB contra o símbolo .rsrc
	}
	binary.Write(&w, le, struct {
		Nome         [8]byte
		Valor        uint32
		Secao        int16
		Tipo         uint16
		Classe, NAux uint8
	}{nome, 0, 1, 0, 3, 0})
	binary.Write(&w, le, uint32(4)) // tabela de nomes vazia
	return w.Bytes()
}
