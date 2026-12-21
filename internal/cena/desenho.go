package cena

import (
	"image"
	"image/color"
	"math"
)

// Um renderizador 3D mínimo: caixas e planos, câmera de furo, z-buffer e
// névoa. Desenha no dobro do tamanho e reduz, para suavizar as bordas.

const (
	rl = Largura * 2
	ra = Altura * 2
)

type cor struct{ r, g, b float64 }

func (c cor) vezes(f float64) cor { return cor{c.r * f, c.g * f, c.b * f} }
func mistura(a, b cor, t float64) cor {
	return cor{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

type v3 struct{ x, y, z float64 }

type face struct {
	p      []v3
	c      cor
	alfa   float64
	brilho bool // não recebe névoa nem sombra (luz, vidro aceso)
}

// mundo é uma cena: câmera, fundo e faces. Medidas em metros; x para a
// direita, y para cima, z para a frente.
type mundo struct {
	pos         v3
	giro, baixo float64 // radianos: para a direita e para baixo
	foco        float64 // em larguras de imagem
	ceu, fundo  cor     // degradê do fundo (em cima, embaixo)
	nevoa       float64
	noite       bool // imagem de infravermelho (cinza)
	faces       []face
	semente     uint32
}

func (m *mundo) sorte() float64 {
	m.semente = m.semente*1664525 + 1013904223
	return float64(m.semente>>8) / float64(1<<24)
}

// plano põe um retângulo horizontal na altura y.
func (m *mundo) plano(y, x0, z0, x1, z1 float64, c cor) {
	m.faces = append(m.faces, face{p: []v3{{x0, y, z0}, {x1, y, z0}, {x1, y, z1}, {x0, y, z1}}, c: c, alfa: 1})
}

// marca pinta o chão (faixa, tapete), um nada acima dele.
func (m *mundo) marca(x0, z0, x1, z1 float64, c cor) { m.plano(0.015, x0, z0, x1, z1, c) }

// luz põe um retângulo aceso (luminária) na altura y.
func (m *mundo) luz(y, x0, z0, x1, z1 float64) {
	m.faces = append(m.faces, face{p: []v3{{x0, y, z0}, {x1, y, z0}, {x1, y, z1}, {x0, y, z1}}, c: cor{1, 1, 0.96}, alfa: 1, brilho: true})
}

// caixa põe um bloco centrado em (x, z), de lx por lz, de y0 a y1. No chão,
// ganha uma sombra de contato.
func (m *mundo) caixa(x, z, lx, lz, y0, y1 float64, c cor) {
	a, b := x-lx/2, x+lx/2
	d, e := z-lz/2, z+lz/2
	q := func(f float64, p ...v3) { m.faces = append(m.faces, face{p: p, c: c.vezes(f), alfa: 1}) }
	q(1.00, v3{a, y1, d}, v3{b, y1, d}, v3{b, y1, e}, v3{a, y1, e}) // topo
	q(0.78, v3{a, y0, d}, v3{b, y0, d}, v3{b, y1, d}, v3{a, y1, d}) // frente
	q(0.60, v3{a, y0, e}, v3{b, y0, e}, v3{b, y1, e}, v3{a, y1, e}) // fundo
	q(0.66, v3{a, y0, d}, v3{a, y0, e}, v3{a, y1, e}, v3{a, y1, d}) // esquerda
	q(0.88, v3{b, y0, d}, v3{b, y0, e}, v3{b, y1, e}, v3{b, y1, d}) // direita
	if y0 > 0.02 {
		q(0.45, v3{a, y0, d}, v3{b, y0, d}, v3{b, y0, e}, v3{a, y0, e})
		return
	}
	s := 0.12 + 0.05*(y1-y0)
	m.faces = append(m.faces, face{p: []v3{{a - s, 0.02, d - s}, {b + s*2, 0.02, d - s}, {b + s*2, 0.02, e + s}, {a - s, 0.02, e + s}}, c: cor{}, alfa: 0.22})
}

// vidro põe um painel fino e claro (porta, janela) virado para a câmera.
func (m *mundo) vidro(x, z, lx, y0, y1 float64, c cor) {
	a, b := x-lx/2, x+lx/2
	m.faces = append(m.faces, face{p: []v3{{a, y0, z}, {b, y0, z}, {b, y1, z}, {a, y1, z}}, c: c, alfa: 1, brilho: true})
}

func (m *mundo) olhar(p v3) v3 {
	x, y, z := p.x-m.pos.x, p.y-m.pos.y, p.z-m.pos.z
	s, c := math.Sincos(m.giro)
	x, z = x*c-z*s, x*s+z*c
	s, c = math.Sincos(m.baixo)
	y, z = y*c+z*s, -y*s+z*c
	return v3{x, y, z}
}

type ponto struct{ x, y, iz float64 }

// desenhar renderiza e devolve a imagem final (Largura×Altura).
func (m *mundo) desenhar() *image.RGBA {
	pix := make([]cor, rl*ra)
	prof := make([]float64, rl*ra) // 1/z; 0 = fundo
	for y := 0; y < ra; y++ {
		c := mistura(m.ceu, m.fundo, float64(y)/ra)
		for x := 0; x < rl; x++ {
			pix[y*rl+x] = c
		}
	}
	f := m.foco * rl
	nevoa := mistura(m.ceu, m.fundo, 0.45)
	pintar := func(fc face, escreve bool) {
		// Para o espaço da câmera e corte no plano próximo.
		const perto = 0.15
		var cam []v3
		for _, p := range fc.p {
			cam = append(cam, m.olhar(p))
		}
		var rec []v3
		for i, a := range cam {
			b := cam[(i+1)%len(cam)]
			if a.z >= perto {
				rec = append(rec, a)
			}
			if (a.z >= perto) != (b.z >= perto) {
				t := (perto - a.z) / (b.z - a.z)
				rec = append(rec, v3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, perto})
			}
		}
		if len(rec) < 3 {
			return
		}
		ps := make([]ponto, len(rec))
		for i, p := range rec {
			ps[i] = ponto{rl/2 + f*p.x/p.z, ra/2 - f*p.y/p.z, 1 / p.z}
		}
		for i := 1; i+1 < len(ps); i++ {
			a, b, c := ps[0], ps[i], ps[i+1]
			area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
			if math.Abs(area) < 1e-9 {
				continue
			}
			x0 := max(0, int(math.Floor(min(a.x, b.x, c.x))))
			x1 := min(rl-1, int(math.Ceil(max(a.x, b.x, c.x))))
			y0 := max(0, int(math.Floor(min(a.y, b.y, c.y))))
			y1 := min(ra-1, int(math.Ceil(max(a.y, b.y, c.y))))
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					px, py := float64(x)+0.5, float64(y)+0.5
					w0 := ((b.x-px)*(c.y-py) - (b.y-py)*(c.x-px)) / area
					w1 := ((c.x-px)*(a.y-py) - (c.y-py)*(a.x-px)) / area
					w2 := 1 - w0 - w1
					if w0 < 0 || w1 < 0 || w2 < 0 {
						continue
					}
					iz := w0*a.iz + w1*b.iz + w2*c.iz
					i := y*rl + x
					if iz <= prof[i] {
						continue
					}
					c := fc.c
					if !fc.brilho {
						c = mistura(c, nevoa, 1-math.Exp(-m.nevoa/iz))
					}
					if escreve {
						prof[i] = iz
						pix[i] = c
					} else {
						pix[i] = mistura(pix[i], c, fc.alfa)
					}
				}
			}
		}
	}
	for _, fc := range m.faces {
		if fc.alfa >= 1 {
			pintar(fc, true)
		}
	}
	for _, fc := range m.faces {
		if fc.alfa < 1 {
			pintar(fc, false)
		}
	}

	// Reduz à metade, escurece as bordas, põe um pouco de ruído.
	img := image.NewRGBA(image.Rect(0, 0, Largura, Altura))
	for y := 0; y < Altura; y++ {
		for x := 0; x < Largura; x++ {
			var c cor
			for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				p := pix[(y*2+d[1])*rl+x*2+d[0]]
				c.r, c.g, c.b = c.r+p.r/4, c.g+p.g/4, c.b+p.b/4
			}
			dx, dy := float64(x)/Largura-0.5, float64(y)/Altura-0.5
			c = c.vezes(1 - 0.9*(dx*dx+dy*dy))
			r := (m.sorte() - 0.5) * 0.035
			c = cor{c.r + r, c.g + r, c.b + r}
			if m.noite {
				l := 0.25*c.r + 0.6*c.g + 0.15*c.b
				l = math.Pow(max(l, 0), 1.5) * 1.1
				c = cor{l, l, l}
			}
			img.SetRGBA(x, y, color.RGBA{b8(c.r), b8(c.g), b8(c.b), 255})
		}
	}
	return img
}

func b8(v float64) uint8 { return uint8(max(0, min(255, v*255+0.5))) }

// Letras 5×7 para a legenda queimada na imagem (só o que ela usa).
var letras = map[rune][7]string{
	'C': {"01110", "10001", "10000", "10000", "10000", "10001", "01110"},
	'A': {"01110", "10001", "10001", "11111", "10001", "10001", "10001"},
	'M': {"10001", "11011", "10101", "10101", "10001", "10001", "10001"},
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
	'3': {"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
}

// legenda escreve o texto no canto de cima, à direita, branco com sombra.
func legenda(img *image.RGBA, texto string) {
	const e = 3 // escala
	x0, y0 := Largura-18-6*e*len(texto), 16
	for _, r := range texto {
		g, ok := letras[r]
		if ok {
			for _, tom := range []struct {
				d int
				c color.RGBA
			}{{1, color.RGBA{0, 0, 0, 255}}, {0, color.RGBA{245, 245, 245, 255}}} {
				for j, linha := range g {
					for i, b := range linha {
						if b != '1' {
							continue
						}
						for k := 0; k < e*e; k++ {
							img.SetRGBA(x0+i*e+k%e+tom.d, y0+j*e+k/e+tom.d, tom.c)
						}
					}
				}
			}
		}
		x0 += 6 * e
	}
}

// yuv converte para YUV 4:2:0 (BT.601, faixa de vídeo).
func yuv(img *image.RGBA) (y, cb, cr []byte) {
	y = make([]byte, Largura*Altura)
	cb = make([]byte, Largura*Altura/4)
	cr = make([]byte, Largura*Altura/4)
	for j := 0; j < Altura; j++ {
		for i := 0; i < Largura; i++ {
			p := img.RGBAAt(i, j)
			r, g, b := float64(p.R), float64(p.G), float64(p.B)
			y[j*Largura+i] = uint8(16 + 0.257*r + 0.504*g + 0.098*b + 0.5)
			if i%2 == 0 && j%2 == 0 {
				k := j/2*(Largura/2) + i/2
				cb[k] = uint8(128 - 0.148*r - 0.291*g + 0.439*b + 0.5)
				cr[k] = uint8(128 + 0.439*r - 0.368*g - 0.071*b + 0.5)
			}
		}
	}
	return
}
