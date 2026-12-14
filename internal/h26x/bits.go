package h26x

import "errors"

var errFimDosBits = errors.New("h26x: conjunto de parâmetros cortado")

// leitorBits lê bits do mais significativo para o menos, com Exp-Golomb.
type leitorBits struct {
	b   []byte
	pos int // em bits
	err error
}

func (l *leitorBits) bit() uint32 {
	if l.pos >= 8*len(l.b) {
		l.err = errFimDosBits
		return 0
	}
	v := uint32(l.b[l.pos/8]>>(7-l.pos%8)) & 1
	l.pos++
	return v
}

func (l *leitorBits) bits(n int) uint32 {
	var v uint32
	for range n {
		v = v<<1 | l.bit()
	}
	return v
}

func (l *leitorBits) pular(n int) { l.pos += n }

// ue lê um inteiro sem sinal em Exp-Golomb.
func (l *leitorBits) ue() uint32 {
	zeros := 0
	for l.bit() == 0 {
		if l.err != nil || zeros > 31 {
			l.err = errFimDosBits
			return 0
		}
		zeros++
	}
	if zeros == 0 {
		return 0
	}
	return (1<<zeros - 1) + l.bits(zeros)
}

// se lê um inteiro com sinal em Exp-Golomb.
func (l *leitorBits) se() int32 {
	k := l.ue()
	if k%2 == 1 {
		return int32((k + 1) / 2)
	}
	return -int32(k / 2)
}

// EscritorBits monta sequências de bits; é usado pelos testes para gerar
// conjuntos de parâmetros válidos.
type EscritorBits struct {
	b   []byte
	pos int
}

// Bits escreve os n bits menos significativos de v.
func (e *EscritorBits) Bits(n int, v uint32) {
	for i := n - 1; i >= 0; i-- {
		if e.pos%8 == 0 {
			e.b = append(e.b, 0)
		}
		if v>>i&1 == 1 {
			e.b[len(e.b)-1] |= 1 << (7 - e.pos%8)
		}
		e.pos++
	}
}

// UE escreve um inteiro sem sinal em Exp-Golomb.
func (e *EscritorBits) UE(v uint32) {
	v++
	n := 0
	for x := v; x > 1; x >>= 1 {
		n++
	}
	e.Bits(n, 0)
	e.Bits(n+1, v)
}

// Fechar completa o último byte com o bit de parada do RBSP e devolve os bytes.
func (e *EscritorBits) Fechar() []byte {
	e.Bits(1, 1)
	for e.pos%8 != 0 {
		e.Bits(1, 0)
	}
	return e.b
}
