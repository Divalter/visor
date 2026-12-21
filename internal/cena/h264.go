// Package cena gera vídeo H.264 de verdade (que um navegador decodifica) com
// cenas fictícias desenhadas por código, para o modo demonstração. Nenhuma
// imagem real entra aqui: tudo é geometria inventada.
//
// O codificador é o mais simples que a norma H.264 (ITU-T H.264, pública)
// permite: perfil Baseline, um quadro-chave com macroblocos I_PCM (amostras
// sem compressão, §7.3.5) seguido de quadros P só de macroblocos pulados
// (mb_skip_run, §7.3.4), que repetem a imagem.
package cena

import "visor/internal/h26x"

// Tamanho do vídeo. A altura codificada é múltipla de 16; o SPS recorta.
const (
	Largura = 960
	Altura  = 540
	mbL     = Largura / 16
	mbA     = (Altura + 15) / 16
)

type bits struct {
	b   []byte
	pos int // bits usados no último byte (0 = alinhado)
}

func (e *bits) u(n int, v uint32) {
	for i := n - 1; i >= 0; i-- {
		if e.pos == 0 {
			e.b = append(e.b, 0)
		}
		if v>>i&1 == 1 {
			e.b[len(e.b)-1] |= 1 << (7 - e.pos)
		}
		e.pos = (e.pos + 1) % 8
	}
}

// ue: Exp-Golomb sem sinal (§9.1).
func (e *bits) ue(v uint32) {
	v++
	n := 0
	for x := v; x > 1; x >>= 1 {
		n++
	}
	e.u(n, 0)
	e.u(n+1, v)
}

func (e *bits) alinhar() { e.pos = 0 }

// nal fecha o RBSP (bit de parada) e protege contra emulação de início.
func (e *bits) nal() []byte {
	e.u(1, 1)
	return h26x.ProtegerEmulacao(e.b)
}

func sps() []byte {
	var e bits
	e.u(8, 0x67) // NAL: referência, tipo 7 (SPS)
	e.u(8, 66)   // Baseline
	e.u(8, 0xc0) // constraint_set0 e 1
	e.u(8, 31)   // nível 3.1
	e.ue(0)      // sps_id
	e.ue(0)      // log2_max_frame_num - 4
	e.ue(2)      // pic_order_cnt_type: ordem de saída = de decodificação
	e.ue(1)      // quadros de referência
	e.u(1, 0)
	e.ue(mbL - 1)
	e.ue(mbA - 1)
	e.u(1, 1) // frame_mbs_only
	e.u(1, 1) // direct_8x8_inference
	e.u(1, 1) // recorte
	e.ue(0)
	e.ue(0)
	e.ue(0)
	e.ue((mbA*16 - Altura) / 2)
	e.u(1, 0) // sem VUI
	return e.nal()
}

func pps() []byte {
	var e bits
	e.u(8, 0x68)
	e.ue(0)   // pps_id
	e.ue(0)   // sps_id
	e.u(1, 0) // CAVLC
	e.u(1, 0)
	e.ue(0) // um grupo de fatias
	e.ue(0)
	e.ue(0)
	e.u(1, 0)
	e.u(2, 0)
	e.ue(0) // qp inicial 26
	e.ue(0)
	e.ue(0)
	e.u(1, 1) // controle do filtro de blocos na fatia
	e.u(1, 0)
	e.u(1, 0)
	return e.nal()
}

// chave monta o quadro IDR com as amostras YUV 4:2:0 em I_PCM. y tem
// Largura×Altura; cb e cr, a metade em cada eixo.
func chave(y, cb, cr []byte) []byte {
	e := bits{b: make([]byte, 0, mbL*mbA*386+16)}
	e.u(8, 0x65) // NAL: referência, tipo 5 (IDR)
	e.ue(0)      // first_mb
	e.ue(7)      // fatia I
	e.ue(0)      // pps_id
	e.u(4, 0)    // frame_num
	e.ue(0)      // idr_pic_id
	e.u(1, 0)
	e.u(1, 0)
	e.ue(0) // qp_delta
	e.ue(1) // sem filtro de blocos
	am := func(p []byte, l, a, x, yy int) byte {
		x, yy = min(x, l-1), min(yy, a-1)
		return max(p[yy*l+x], 1) // sem zeros: menos bytes de proteção
	}
	for my := 0; my < mbA; my++ {
		for mx := 0; mx < mbL; mx++ {
			e.ue(25) // mb_type I_PCM
			e.alinhar()
			for j := 0; j < 16; j++ {
				for i := 0; i < 16; i++ {
					e.b = append(e.b, am(y, Largura, Altura, mx*16+i, my*16+j))
				}
			}
			for _, p := range [][]byte{cb, cr} {
				for j := 0; j < 8; j++ {
					for i := 0; i < 8; i++ {
						e.b = append(e.b, am(p, Largura/2, Altura/2, mx*8+i, my*8+j))
					}
				}
			}
		}
	}
	return e.nal()
}

// repete monta um quadro P que só copia o anterior (tudo pulado).
func repete(n int) []byte {
	var e bits
	e.u(8, 0x41) // NAL: referência, tipo 1
	e.ue(0)
	e.ue(5) // fatia P
	e.ue(0)
	e.u(4, uint32(n%16)) // frame_num
	e.u(1, 0)            // num_ref_idx_override
	e.u(1, 0)            // sem reordenar a lista
	e.u(1, 0)            // marcação por janela deslizante
	e.ue(0)
	e.ue(1)
	e.ue(mbL * mbA) // mb_skip_run
	return e.nal()
}

// Quadro é um quadro do vídeo: as NALs, se é chave e o tempo em ms.
type Quadro struct {
	NALs  [][]byte
	Chave bool
	Ms    int64
}

// Video devolve um laço curto (2 s, 5 quadros/s) da cena com esse nome.
func Video(nome string) []Quadro {
	y, cb, cr := yuv(Imagem(nome))
	qs := []Quadro{{NALs: [][]byte{sps(), pps(), chave(y, cb, cr)}, Chave: true}}
	for i := 1; i < 10; i++ {
		qs = append(qs, Quadro{NALs: [][]byte{repete(i)}, Ms: int64(i) * 200})
	}
	return qs
}
