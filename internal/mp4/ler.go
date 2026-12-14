package mp4

import (
	"encoding/binary"
	"errors"
)

// Caixa é uma caixa lida de um MP4 (usado para conferir o que foi escrito).
type Caixa struct {
	Tipo     string
	Pos      int64
	Conteudo []byte
}

var containers = map[string]bool{
	"moov": true, "trak": true, "mdia": true, "minf": true, "stbl": true, "dinf": true, "edts": true,
	"mvex": true, "moof": true, "traf": true,
}

// LerCaixas devolve as caixas de primeiro nível de b.
func LerCaixas(b []byte, base int64) ([]Caixa, error) {
	var cs []Caixa
	for i := 0; i < len(b); {
		if len(b)-i < 8 {
			return cs, errors.New("mp4: caixa cortada")
		}
		tam := int64(binary.BigEndian.Uint32(b[i:]))
		tipo := string(b[i+4 : i+8])
		cab := int64(8)
		if tam == 1 {
			if len(b)-i < 16 {
				return cs, errors.New("mp4: caixa cortada")
			}
			tam = int64(binary.BigEndian.Uint64(b[i+8:]))
			cab = 16
		}
		if tam < cab || int64(i)+tam > int64(len(b)) {
			return cs, errors.New("mp4: tamanho de caixa inválido")
		}
		cs = append(cs, Caixa{Tipo: tipo, Pos: base + int64(i), Conteudo: b[int64(i)+cab : int64(i)+tam]})
		i += int(tam)
	}
	return cs, nil
}

// Achar procura, descendo pelos contêineres, a caixa no caminho dado
// (ex.: "moov/trak/mdia/mdhd"). Devolve todas as que casarem.
func Achar(b []byte, caminho ...string) []Caixa {
	cs, _ := LerCaixas(b, 0)
	var out []Caixa
	for _, c := range cs {
		if c.Tipo != caminho[0] {
			continue
		}
		if len(caminho) == 1 {
			out = append(out, c)
			continue
		}
		if containers[c.Tipo] {
			out = append(out, Achar(c.Conteudo, caminho[1:]...)...)
		}
	}
	return out
}
