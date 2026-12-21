package cena

import (
	"fmt"
	"image"
)

// Paleta.
var (
	branco   = cor{0.92, 0.92, 0.90}
	parede   = cor{0.84, 0.82, 0.77}
	piso     = cor{0.70, 0.68, 0.63}
	concreto = cor{0.56, 0.56, 0.54}
	asfalto  = cor{0.27, 0.28, 0.30}
	madeira  = cor{0.56, 0.39, 0.22}
	papelao  = cor{0.74, 0.58, 0.38}
	escuro   = cor{0.10, 0.11, 0.13}
	vidroDia = cor{0.80, 0.91, 0.97}
	verde    = cor{0.20, 0.45, 0.22}
	amarelo  = cor{0.93, 0.75, 0.12}
	vermelho = cor{0.72, 0.16, 0.14}
	azul     = cor{0.16, 0.34, 0.62}
	laranja  = cor{0.88, 0.45, 0.12}
	ceuCima  = cor{0.50, 0.68, 0.88}
	ceuBaixo = cor{0.80, 0.87, 0.92}
	teto     = cor{0.80, 0.80, 0.78}
)

var vivas = []cor{vermelho, azul, amarelo, laranja, verde, {0.55, 0.25, 0.60}, {0.10, 0.60, 0.62}, branco}
var lataria = []cor{{0.75, 0.76, 0.78}, {0.12, 0.13, 0.15}, branco, vermelho, azul, {0.45, 0.47, 0.50}}

func (m *mundo) viva() cor { return vivas[int(m.sorte()*float64(len(vivas)))%len(vivas)] }

func dentro(m *mundo) { m.ceu, m.fundo, m.nevoa = teto, teto.vezes(0.9), 0.012 }
func fora(m *mundo)   { m.ceu, m.fundo, m.nevoa = ceuCima, ceuBaixo, 0.010 }

// carro estacionado ao longo de z (ou de x, se deitado).
func (m *mundo) carro(x, z float64, c cor, deitado bool) {
	lx, lz := 1.8, 4.3
	cx, cz := 1.6, 2.2
	if deitado {
		lx, lz, cx, cz = lz, lx, cz, cx
	}
	for _, d := range [][2]float64{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		// Rodas: um nada para fora da lataria, perto das pontas.
		if deitado {
			m.caixa(x+d[0]*(lx/2-0.9), z+d[1]*(lz/2-0.1), 0.7, 0.25, 0, 0.62, escuro)
		} else {
			m.caixa(x+d[0]*(lx/2-0.1), z+d[1]*(lz/2-0.9), 0.25, 0.7, 0, 0.62, escuro)
		}
	}
	m.caixa(x, z, lx, lz, 0.28, 0.92, c)
	m.caixa(x, z, cx, cz, 0.92, 1.42, cor{0.13, 0.17, 0.22})
	m.caixa(x, z, cx*0.92, cz*0.9, 1.42, 1.46, c)
}

// gondola de mercado ao longo de z, com produtos coloridos nas duas faces.
func (m *mundo) gondola(x, z0, z1, alt float64) {
	m.caixa(x, (z0+z1)/2, 0.9, z1-z0, 0, alt, branco)
	for y := 0.25; y < alt-0.3; y += 0.45 {
		for z := z0 + 0.3; z < z1-0.2; z += 0.55 {
			for _, l := range []float64{-1, 1} {
				m.caixa(x+l*0.47, z, 0.08, 0.45, y, y+0.3, m.viva())
			}
		}
	}
}

// estante de depósito (porta-paletes) ao longo de z, com caixas.
func (m *mundo) estante(x, z0, z1 float64) {
	for z := z0; z <= z1+0.01; z += 2.8 {
		for _, l := range []float64{-0.55, 0.55} {
			m.caixa(x+l, z, 0.1, 0.1, 0, 5.2, azul)
		}
	}
	for _, y := range []float64{0.12, 1.7, 3.3, 4.9} {
		m.caixa(x, (z0+z1)/2, 1.2, z1-z0, y-0.07, y, laranja)
		if y > 4 {
			continue
		}
		for z := z0 + 0.75; z < z1-0.5; z += 1.4 {
			if m.sorte() < 0.2 {
				continue
			}
			c := papelao.vezes(0.85 + 0.3*m.sorte())
			if m.sorte() < 0.2 {
				c = m.viva()
			}
			m.caixa(x, z, 1.0, 1.1, y, y+0.6+0.7*m.sorte(), c)
		}
	}
}

func (m *mundo) palete(x, z, alt float64, c cor) {
	m.caixa(x, z, 1.2, 1.0, 0, 0.14, madeira)
	m.caixa(x, z, 1.1, 0.9, 0.14, 0.14+alt, c)
}

func (m *mundo) arvore(x, z float64) {
	m.caixa(x, z, 0.3, 0.3, 0, 2.2, madeira.vezes(0.7))
	m.caixa(x, z, 2.4, 2.4, 2.2, 4.4, verde)
	m.caixa(x, z, 1.5, 1.5, 4.4, 5.4, verde.vezes(1.15))
}

// sala fecha um ambiente: piso, teto e paredes.
func (m *mundo) sala(x0, z0, x1, z1, alt float64, chao cor) {
	dentro(m)
	m.plano(0, x0-1, z0-10, x1+1, z1+1, chao)
	m.plano(alt, x0-1, z0-10, x1+1, z1+1, teto)
	m.caixa(x0-0.2, (z0+z1)/2-5, 0.4, z1-z0+10, 0, alt, parede)
	m.caixa(x1+0.2, (z0+z1)/2-5, 0.4, z1-z0+10, 0, alt, parede)
	m.caixa((x0+x1)/2, z1+0.2, x1-x0+1, 0.4, 0, alt, parede)
}

var cenas = map[string]func(m *mundo){
	"Entrada": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{-4.2, 2.9, 0}, 0.36, 0.26, 0.62
		m.sala(-6, 0, 6, 11, 3.4, piso)
		for x := -4.0; x <= 4; x += 4 {
			m.luz(3.39, x-0.6, 3, x+0.6, 3.5)
			m.luz(3.39, x-0.6, 7, x+0.6, 7.5)
		}
		m.vidro(0, 10.98, 5, 0, 2.6, vidroDia)
		for _, x := range []float64{-2.5, -1.25, 0, 1.25, 2.5} {
			m.caixa(x, 10.95, 0.09, 0.1, 0, 2.6, escuro)
		}
		m.caixa(0, 10.95, 5.1, 0.1, 2.6, 2.75, escuro)
		m.marca(-1.4, 8.4, 1.4, 10.4, cor{0.30, 0.10, 0.10})
		for _, x := range []float64{-3.4, 3.4} {
			m.caixa(x, 10.2, 0.55, 0.55, 0, 0.55, madeira.vezes(0.8))
			m.caixa(x, 10.2, 0.8, 0.8, 0.55, 1.7, verde)
		}
		m.caixa(4.6, 5.5, 0.9, 3.2, 0, 0.45, azul)
		m.caixa(5.0, 5.5, 0.25, 3.2, 0.45, 0.95, azul.vezes(0.9))
		m.caixa(-1.2, 6.2, 0.5, 0.5, 0, 1.15, concreto.vezes(1.2))
		m.caixa(-1.2, 6.2, 0.7, 0.12, 1.15, 1.6, vermelho)
	},
	"Estacionamento": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{-2, 7, -6}, 0.18, 0.40, 0.66
		fora(m)
		m.plano(0, -80, -20, 80, 120, asfalto)
		for _, z := range []float64{9, 22} {
			for x := -13.0; x <= 13.01; x += 2.6 {
				m.marca(x-0.06, z-2.6, x+0.06, z+2.6, branco)
			}
		}
		for i, v := range []int{1, 0, 1, 1, 0, 1, 0, 1, 1, 1} {
			if v == 1 {
				m.carro(-11.7+2.6*float64(i), 9, lataria[i%len(lataria)], false)
			}
		}
		for i, v := range []int{0, 1, 1, 0, 1, 1, 1, 0, 0, 1} {
			if v == 1 {
				m.carro(-11.7+2.6*float64(i), 22, lataria[(i+3)%len(lataria)], false)
			}
		}
		m.carro(3, 15.4, lataria[3], true)
		m.caixa(0, 27, 34, 0.5, 0, 0.5, concreto)
		m.caixa(0, 28, 34, 1.4, 0, 1.1, verde)
		m.caixa(-4, 40, 30, 10, 0, 9, parede)
		for x := -16.0; x < 9; x += 3.4 {
			m.vidro(x, 34.98, 2.2, 3, 5, cor{0.35, 0.47, 0.58})
		}
		for _, x := range []float64{-14, 14} {
			m.caixa(x, 15.5, 0.18, 0.18, 0, 6, concreto.vezes(0.6))
			m.caixa(x, 15.5, 1.6, 0.3, 6, 6.15, concreto.vezes(0.6))
		}
	},
	"Recepção": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{4.3, 2.8, 0.3}, -0.42, 0.27, 0.62
		m.sala(-6, 0, 6, 10, 3.2, cor{0.62, 0.55, 0.47})
		m.luz(3.19, -2.5, 4, -1, 4.6)
		m.luz(3.19, 1, 4, 2.5, 4.6)
		m.caixa(-1, 7.2, 4.6, 0.9, 0, 1.1, madeira)
		m.caixa(-1, 7.15, 4.8, 1.05, 1.1, 1.16, branco)
		m.caixa(-2.2, 7.3, 0.6, 0.08, 1.16, 1.6, escuro)
		m.caixa(0.1, 7.3, 0.6, 0.08, 1.16, 1.6, escuro)
		m.caixa(-1, 9.95, 3.4, 0.1, 1.6, 2.5, azul)
		m.caixa(-1, 9.9, 1.2, 0.1, 1.85, 2.25, branco)
		m.caixa(-5.2, 4.5, 1, 3.4, 0, 0.45, cor{0.30, 0.33, 0.38})
		m.caixa(-5.6, 4.5, 0.25, 3.4, 0.45, 1, cor{0.27, 0.30, 0.35})
		m.caixa(-3.6, 4.5, 0.9, 1.4, 0, 0.4, madeira.vezes(1.2))
		m.caixa(-5.3, 8.8, 0.5, 0.5, 0, 0.5, branco)
		m.caixa(-5.3, 8.8, 0.9, 0.9, 0.5, 1.8, verde)
		m.marca(-4.6, 2.6, -2.6, 6.4, cor{0.42, 0.20, 0.18})
	},
	"Corredor": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{0.45, 2.5, 0}, -0.02, 0.17, 0.6
		m.sala(-1.5, 0, 1.5, 30, 2.8, cor{0.74, 0.74, 0.72})
		for z := 4.0; z < 30; z += 5 {
			m.luz(2.79, -0.5, z, 0.5, z+1.2)
		}
		for i, z := range []float64{5, 9.5, 14, 18.5, 23, 27} {
			l := float64(i%2*2 - 1)
			m.caixa(l*1.48, z, 0.06, 1.0, 0, 2.1, madeira)
			m.caixa(l*1.47, z, 0.06, 1.14, 2.1, 2.18, escuro)
			m.caixa(l*1.44, z+0.36, 0.06, 0.12, 0.98, 1.04, concreto)
		}
		m.vidro(0, 29.98, 1.6, 0.9, 2.3, vidroDia)
		m.marca(-0.1, 1, 0.1, 29, cor{0.62, 0.62, 0.60})
		m.caixa(-1.2, 11.6, 0.45, 0.45, 0, 1.2, vermelho)
		m.caixa(1.25, 20.5, 0.4, 1.4, 0, 0.45, concreto.vezes(0.8))
	},
	"Caixa 1": func(m *mundo) { caixas(m, v3{-1.5, 3.6, -1}, 0.16) },
	"Caixa 2": func(m *mundo) { m.semente = 77; caixas(m, v3{6.5, 3.4, 0.5}, -0.52) },
	"Vitrine": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{0.5, 3.3, 0}, -0.03, 0.24, 0.6
		m.sala(-9, 0, 9, 26, 4.2, cor{0.80, 0.78, 0.72})
		for _, x := range []float64{-1.9, 1.9, -5.7, 5.7} {
			m.gondola(x, 3, 22, 1.9)
		}
		for z := 5.0; z < 24; z += 6 {
			m.luz(4.19, -3.2, z, 3.2, z+0.5)
		}
		m.caixa(0, 25.9, 16, 0.1, 2.6, 3.4, vermelho)
		m.caixa(0.3, 13, 0.6, 0.9, 0.2, 1.0, concreto.vezes(1.3))
	},
	"Estoque": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{-0.6, 4.6, 0}, 0.03, 0.27, 0.6
		m.sala(-9, 0, 9, 34, 7, concreto.vezes(0.9))
		m.noite, m.nevoa = true, 0.016
		for _, x := range []float64{-2.4, 2.4, -6.6, 6.6} {
			m.estante(x, 4, 29.2)
		}
		for _, x := range []float64{-1.6, 1.6} {
			m.marca(x-0.06, 2, x+0.06, 32, amarelo)
		}
		m.palete(0.6, 9, 1.2, papelao)
		m.palete(-0.5, 16, 0.8, papelao.vezes(0.9))
		m.caixa(0.2, 23, 1.1, 2, 0.15, 1.2, amarelo)
		m.caixa(0.2, 22.2, 0.15, 0.15, 0, 2.4, escuro)
	},
	"Doca": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{-11, 6.5, -5}, 0.62, 0.33, 0.62
		fora(m)
		m.plano(0, -80, -30, 80, 100, concreto.vezes(1.12))
		m.caixa(2, 22, 44, 12, 0, 7, cor{0.78, 0.79, 0.80})
		m.caixa(2, 15.9, 44, 0.4, 5.6, 6.2, azul)
		for _, x := range []float64{-9, -3, 3, 9, 15} {
			m.caixa(x, 15.95, 3.2, 0.12, 1.1, 4.6, cor{0.30, 0.31, 0.33})
			m.caixa(x, 15.6, 3.6, 0.8, 0, 1.1, concreto.vezes(0.75))
			m.marca(x-1.9, 3, x-1.78, 15, amarelo)
		}
		m.caixa(-3, 10.4, 2.6, 10, 1.25, 4.1, branco)
		m.caixa(-3, 3.6, 2.5, 2.4, 0.5, 3.2, vermelho)
		m.caixa(-3, 2.37, 2.2, 0.08, 1.9, 2.8, cor{0.13, 0.17, 0.22})
		for _, z := range []float64{3.6, 11.5, 13} {
			for _, l := range []float64{-1.15, 1.15} {
				m.caixa(-3+l, z, 0.35, 1.05, 0, 1.05, escuro)
			}
		}
		m.palete(2.2, 9, 1.1, papelao)
		m.palete(3.7, 9.3, 0.7, papelao.vezes(0.9))
		m.palete(2.6, 11, 1.4, azul)
		m.palete(9.3, 12.5, 0.9, papelao)
		m.caixa(7, 7.5, 1.1, 2, 0.15, 1.25, amarelo)
		m.caixa(7, 8.4, 0.15, 0.15, 0, 2.5, escuro)
	},
	"Portão": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{5.5, 5.2, -5}, -0.33, 0.30, 0.62
		fora(m)
		m.plano(0, -80, -30, 80, 120, cor{0.50, 0.55, 0.42})
		m.marca(-3.2, -30, 3.2, 120, asfalto)
		for z := -6.0; z < 60; z += 5 {
			m.marca(-0.08, z, 0.08, z+2.4, amarelo)
		}
		for _, l := range []float64{-1, 1} {
			m.caixa(l*13.5, 14, 20, 0.3, 0, 2.6, parede)
			m.caixa(l*3.5, 14, 0.5, 0.5, 0, 3, concreto)
		}
		m.caixa(-1.3, 14.25, 4, 0.1, 0.15, 2.3, cor{0.33, 0.36, 0.40})
		m.caixa(6.2, 10.5, 2.4, 2.4, 0, 2.6, branco)
		m.caixa(6.2, 10.5, 3, 3, 2.6, 2.8, escuro)
		m.caixa(5.0, 10.5, 0.06, 1.4, 1.1, 2.1, cor{0.13, 0.17, 0.22})
		m.caixa(3.5, 11.2, 0.12, 0.12, 0, 1.1, vermelho)
		m.carro(1.6, 25, lataria[0], false)
		m.carro(-1.6, 6, lataria[4], false)
		for _, p := range [][2]float64{{-8, 19}, {-13, 22}, {9, 20}, {14, 18}, {-18, 18}} {
			m.arvore(p[0], p[1])
		}
	},
	"Pátio": func(m *mundo) {
		m.pos, m.giro, m.baixo, m.foco = v3{-9, 8, -7}, 0.45, 0.36, 0.62
		fora(m)
		m.plano(0, -80, -30, 80, 120, cor{0.52, 0.49, 0.44})
		cs := []cor{{0.62, 0.22, 0.14}, azul, verde.vezes(0.9), laranja, concreto, {0.62, 0.22, 0.14}, azul}
		for i, p := range [][3]float64{{-6, 16, 0}, {-3.2, 16, 0}, {-0.4, 16, 0}, {-4.6, 16, 2.65}, {6, 14, 0}, {8.8, 14, 0}, {7.4, 14, 2.65}} {
			m.caixa(p[0], p[1], 2.44, 6.1, p[2], p[2]+2.6, cs[i%len(cs)])
		}
		for i, x := range []float64{-8, -1, 6, 13} {
			m.caixa(x, 27, 6.1, 2.44, 0, 2.6, cs[(i+2)%len(cs)])
		}
		m.caixa(2, 31, 60, 0.3, 0, 3, parede)
		m.caixa(3, 8, 1.2, 2.2, 0.15, 1.3, amarelo)
		m.caixa(3, 9, 0.15, 0.15, 0, 2.6, escuro)
		m.palete(-1, 7, 0.9, papelao)
		m.palete(0.6, 6.4, 0.6, papelao.vezes(0.9))
		for _, x := range []float64{-2.2, 3.4} {
			m.marca(x-0.07, 2, x+0.07, 24, amarelo)
		}
		m.arvore(-14, 36)
		m.arvore(10, 37)
	},
}

// caixas é a frente de caixa de um mercado, vista de duas câmeras.
func caixas(m *mundo, pos v3, giro float64) {
	m.pos, m.giro, m.baixo, m.foco = pos, giro, 0.36, 0.62
	m.sala(-10, 0, 10, 30, 4.2, cor{0.80, 0.78, 0.72})
	for i := 0; i < 5; i++ {
		x := -7 + 3.3*float64(i)
		m.caixa(x, 6.5, 0.85, 2.8, 0, 0.9, cor{0.62, 0.64, 0.66})
		m.caixa(x, 6.3, 0.6, 2.0, 0.9, 0.93, escuro)
		m.caixa(x+0.75, 7.6, 0.6, 0.6, 0, 1.0, cor{0.62, 0.64, 0.66})
		m.caixa(x+0.75, 7.7, 0.45, 0.08, 1.0, 1.4, escuro)
		m.caixa(x-0.4, 7.9, 0.07, 0.07, 0.9, 2.5, concreto)
		m.caixa(x-0.4, 7.9, 0.5, 0.1, 2.5, 2.9, []cor{verde, verde, vermelho, verde, vermelho}[i])
	}
	for x := -8.3; x < 9; x += 3.3 {
		m.gondola(x, 13, 27, 1.9)
	}
	for z := 4.0; z < 28; z += 6 {
		m.luz(4.19, -8, z, 8, z+0.5)
	}
	m.caixa(0, 29.9, 19, 0.1, 2.6, 3.5, vermelho)
}

// Nomes das cenas disponíveis.
func Nomes() []string {
	return []string{"Entrada", "Estacionamento", "Recepção", "Corredor", "Caixa 1", "Caixa 2", "Vitrine", "Estoque", "Doca", "Portão", "Pátio"}
}

// Imagem desenha a cena com esse nome (ou o corredor, se não existir), com
// a legenda "CAM NN" queimada.
func Imagem(nome string) *image.RGBA {
	m := &mundo{semente: 12345}
	f, ok := cenas[nome]
	if !ok {
		f = cenas["Corredor"]
	}
	f(m)
	img := m.desenhar()
	n := 1
	for i, c := range Nomes() {
		if c == nome {
			n = i + 1
		}
	}
	legenda(img, fmt.Sprintf("CAM %02d", n))
	return img
}
