package h26x

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
	"strconv"
)

// Parametros guarda os conjuntos de parâmetros de um fluxo e o que foi lido
// do SPS.
type Parametros struct {
	Codec   Codec
	VPS     [][]byte
	SPS     [][]byte
	PPS     [][]byte
	Largura int
	Altura  int

	// Do SPS, para o avcC/hvcC.
	perfil, compat, nivel uint8
	croma                 uint32
	profBitsLuma          uint32
	profBitsCroma         uint32
	// H.265: profile_tier_level geral (12 bytes) e camadas temporais.
	ptl         [12]byte
	subCamadas  uint32
	aninhamento uint32
}

// Completo diz se já há tudo o que o codec pede.
func (p *Parametros) Completo() bool {
	if p.Codec == H265 {
		return len(p.VPS) > 0 && len(p.SPS) > 0 && len(p.PPS) > 0
	}
	return len(p.SPS) > 0 && len(p.PPS) > 0
}

// MesmosDe diz se os conjuntos são os mesmos (byte a byte).
func (p *Parametros) MesmosDe(o *Parametros) bool {
	igual := func(a, b [][]byte) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if !bytes.Equal(a[i], b[i]) {
				return false
			}
		}
		return true
	}
	return p.Codec == o.Codec && igual(p.VPS, o.VPS) && igual(p.SPS, o.SPS) && igual(p.PPS, o.PPS)
}

// Juntar devolve os parâmetros de p atualizados com o que veio em o: cada
// lista presente em o substitui a de p. Serve para quando VPS, SPS e PPS
// chegam em quadros diferentes.
func (p *Parametros) Juntar(o *Parametros) *Parametros {
	if p == nil {
		return o
	}
	if o == nil {
		return p
	}
	n := *p
	if len(o.VPS) > 0 {
		n.VPS = o.VPS
	}
	if len(o.SPS) > 0 {
		v, pp := n.VPS, n.PPS
		n = *o
		n.VPS, n.PPS = v, pp
		if len(o.VPS) > 0 {
			n.VPS = o.VPS
		}
	}
	if len(o.PPS) > 0 {
		n.PPS = o.PPS
	}
	return &n
}

// Coletar lê os conjuntos de parâmetros que estiverem em nals. Devolve nil
// se o quadro não trouxer nenhum.
func Coletar(c Codec, nals [][]byte) (*Parametros, error) {
	p := &Parametros{Codec: c}
	achou := false
	for _, n := range nals {
		copia := append([]byte(nil), n...)
		switch t := TipoNAL(c, n); {
		case c == H265 && t == H265VPS:
			p.VPS = append(p.VPS, copia)
		case c == H265 && t == H265SPS, c == H264 && t == H264SPS:
			if len(p.SPS) == 0 {
				var err error
				if c == H265 {
					err = p.lerSPS265(n)
				} else {
					err = p.lerSPS264(n)
				}
				if err != nil {
					return nil, err
				}
			}
			p.SPS = append(p.SPS, copia)
		case c == H265 && t == H265PPS, c == H264 && t == H264PPS:
			p.PPS = append(p.PPS, copia)
		default:
			continue
		}
		achou = true
	}
	if !achou {
		return nil, nil
	}
	return p, nil
}

var errSPS = errors.New("h26x: SPS inválido")

func (p *Parametros) lerSPS264(n []byte) error {
	if len(n) < 4 {
		return errSPS
	}
	d := rbsp(n[1:])
	l := &leitorBits{b: d}
	p.perfil = uint8(l.bits(8))
	p.compat = uint8(l.bits(8))
	p.nivel = uint8(l.bits(8))
	l.ue() // seq_parameter_set_id
	p.croma = 1
	switch p.perfil {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		p.croma = l.ue()
		if p.croma == 3 {
			l.pular(1) // separate_colour_plane_flag
		}
		p.profBitsLuma = l.ue()
		p.profBitsCroma = l.ue()
		l.pular(1)        // qpprime_y_zero_transform_bypass_flag
		if l.bit() == 1 { // seq_scaling_matrix_present_flag
			listas := 8
			if p.croma == 3 {
				listas = 12
			}
			for i := range listas {
				if l.bit() == 1 {
					tam := 16
					if i >= 6 {
						tam = 64
					}
					ultimo, proximo := int32(8), int32(8)
					for range tam {
						if proximo != 0 {
							proximo = (ultimo + l.se() + 256) % 256
						}
						if proximo != 0 {
							ultimo = proximo
						}
					}
				}
			}
		}
	}
	l.ue()          // log2_max_frame_num_minus4
	switch l.ue() { // pic_order_cnt_type
	case 0:
		l.ue()
	case 1:
		l.pular(1)
		l.se()
		l.se()
		ciclo := l.ue()
		if ciclo > 255 {
			return errSPS
		}
		for range ciclo {
			l.se()
		}
	}
	l.ue()     // max_num_ref_frames
	l.pular(1) // gaps_in_frame_num_value_allowed_flag
	larguraMB := l.ue() + 1
	alturaMapa := l.ue() + 1
	soQuadros := l.bit()
	if soQuadros == 0 {
		l.pular(1) // mb_adaptive_frame_field_flag
	}
	l.pular(1) // direct_8x8_inference_flag
	var esq, dir, cima, baixo uint32
	if l.bit() == 1 {
		esq, dir, cima, baixo = l.ue(), l.ue(), l.ue(), l.ue()
	}
	if l.err != nil {
		return l.err
	}
	cortaX, cortaY := uint32(1), 2-soQuadros
	switch p.croma {
	case 1:
		cortaX, cortaY = 2, 2*(2-soQuadros)
	case 2:
		cortaX = 2
	}
	larg := int64(larguraMB)*16 - int64(cortaX)*int64(esq+dir)
	alt := int64(2-soQuadros)*int64(alturaMapa)*16 - int64(cortaY)*int64(cima+baixo)
	if larg <= 0 || alt <= 0 || larg > 16384 || alt > 16384 {
		return errSPS
	}
	p.Largura, p.Altura = int(larg), int(alt)
	return nil
}

func (p *Parametros) lerSPS265(n []byte) error {
	if len(n) < 16 {
		return errSPS
	}
	d := rbsp(n[2:])
	l := &leitorBits{b: d}
	l.pular(4) // sps_video_parameter_set_id
	p.subCamadas = l.bits(3) + 1
	p.aninhamento = l.bit()
	// profile_tier_level: a parte geral tem 12 bytes alinhados aqui.
	if l.pos%8 != 0 || len(d) < 1+12 {
		return errSPS
	}
	copy(p.ptl[:], d[1:13])
	l.pular(96)
	maxSub := p.subCamadas - 1
	perfilSub := make([]uint32, maxSub)
	nivelSub := make([]uint32, maxSub)
	for i := range maxSub {
		perfilSub[i] = l.bit()
		nivelSub[i] = l.bit()
	}
	if maxSub > 0 {
		for i := maxSub; i < 8; i++ {
			l.pular(2)
		}
	}
	for i := range maxSub {
		if perfilSub[i] == 1 {
			l.pular(88)
		}
		if nivelSub[i] == 1 {
			l.pular(8)
		}
	}
	l.ue() // sps_seq_parameter_set_id
	p.croma = l.ue()
	if p.croma == 3 {
		l.pular(1)
	}
	larg := l.ue()
	alt := l.ue()
	var esq, dir, cima, baixo uint32
	if l.bit() == 1 {
		esq, dir, cima, baixo = l.ue(), l.ue(), l.ue(), l.ue()
	}
	p.profBitsLuma = l.ue()
	p.profBitsCroma = l.ue()
	if l.err != nil {
		return l.err
	}
	sx, sy := uint32(1), uint32(1)
	switch p.croma {
	case 1:
		sx, sy = 2, 2
	case 2:
		sx = 2
	}
	w := int64(larg) - int64(sx)*int64(esq+dir)
	h := int64(alt) - int64(sy)*int64(cima+baixo)
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return errSPS
	}
	p.Largura, p.Altura = int(w), int(h)
	return nil
}

// AVCC monta a caixa de configuração do H.264 (conteúdo do "avcC").
func (p *Parametros) AVCC() []byte {
	b := []byte{1, p.perfil, p.compat, p.nivel, 0xfc | 3, 0xe0 | byte(len(p.SPS))}
	for _, s := range p.SPS {
		b = binary.BigEndian.AppendUint16(b, uint16(len(s)))
		b = append(b, s...)
	}
	b = append(b, byte(len(p.PPS)))
	for _, s := range p.PPS {
		b = binary.BigEndian.AppendUint16(b, uint16(len(s)))
		b = append(b, s...)
	}
	switch p.perfil {
	case 100, 110, 122, 144:
		b = append(b, 0xfc|byte(p.croma&3), 0xf8|byte(p.profBitsLuma&7), 0xf8|byte(p.profBitsCroma&7), 0)
	}
	return b
}

// HVCC monta a caixa de configuração do H.265 (conteúdo do "hvcC").
func (p *Parametros) HVCC() []byte {
	b := []byte{1}
	b = append(b, p.ptl[:]...) // perfil, compatibilidade, restrições, nível
	b = append(b, 0xf0, 0x00)  // min_spatial_segmentation_idc = 0
	b = append(b, 0xfc)        // parallelismType = 0
	b = append(b, 0xfc|byte(p.croma&3))
	b = append(b, 0xf8|byte(p.profBitsLuma&7), 0xf8|byte(p.profBitsCroma&7))
	b = append(b, 0, 0) // avgFrameRate desconhecida
	b = append(b, byte(p.subCamadas&7)<<3|byte(p.aninhamento&1)<<2|3)
	b = append(b, 3)
	for _, g := range []struct {
		tipo byte
		nals [][]byte
	}{{H265VPS, p.VPS}, {H265SPS, p.SPS}, {H265PPS, p.PPS}} {
		b = append(b, 0x80|g.tipo)
		b = binary.BigEndian.AppendUint16(b, uint16(len(g.nals)))
		for _, n := range g.nals {
			b = binary.BigEndian.AppendUint16(b, uint16(len(n)))
			b = append(b, n...)
		}
	}
	return b
}

// CodecRFC6381 devolve o texto "codecs" para o navegador (ex.: avc1.640028).
func (p *Parametros) CodecRFC6381() string {
	const hex = "0123456789ABCDEF"
	if p.Codec == H265 {
		// hvc1.[espaço]perfil.compat.[L|H]nível[.restrições] (14496-15, E.3)
		espaco := p.ptl[0] >> 6
		s := "hvc1."
		if espaco > 0 {
			s += string(rune('A' + espaco - 1))
		}
		s += strconv.Itoa(int(p.ptl[0] & 0x1f))
		compat := uint32(p.ptl[1])<<24 | uint32(p.ptl[2])<<16 | uint32(p.ptl[3])<<8 | uint32(p.ptl[4])
		s += "." + strconv.FormatUint(uint64(bits.Reverse32(compat)), 16)
		if p.ptl[0]&0x20 != 0 {
			s += ".H"
		} else {
			s += ".L"
		}
		s += strconv.Itoa(int(p.ptl[11]))
		restr := p.ptl[5:11]
		fim := len(restr)
		for fim > 0 && restr[fim-1] == 0 {
			fim--
		}
		for _, b := range restr[:fim] {
			s += "." + string([]byte{hex[b>>4], hex[b&15]})
		}
		return s
	}
	return "avc1." + string([]byte{hex[p.perfil>>4], hex[p.perfil&15], hex[p.compat>>4], hex[p.compat&15], hex[p.nivel>>4], hex[p.nivel&15]})
}

// ProtegerEmulacao insere os bytes 03 onde o RBSP formaria 00 00 0x
// (o inverso de rbsp). Usado para gerar NALs nos testes.
func ProtegerEmulacao(d []byte) []byte {
	out := make([]byte, 0, len(d)+8)
	zeros := 0
	for _, b := range d {
		if zeros >= 2 && b <= 3 {
			out = append(out, 3)
			zeros = 0
		}
		out = append(out, b)
		if b == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	return out
}
