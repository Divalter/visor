package mp4

import "errors"

// QuadroAAC é um quadro AAC sem o cabeçalho ADTS.
type QuadroAAC struct {
	Dados  []byte
	ASC    []byte // AudioSpecificConfig equivalente ao cabeçalho
	Taxa   int
	Canais int
}

var taxasAAC = []int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

// ErrADTS indica um trecho que não é AAC com cabeçalho ADTS.
var ErrADTS = errors.New("mp4: áudio AAC sem cabeçalho ADTS válido")

// SepararADTS corta um trecho com um ou mais quadros ADTS.
func SepararADTS(b []byte) ([]QuadroAAC, error) {
	var qs []QuadroAAC
	for len(b) > 0 {
		if len(b) < 7 || b[0] != 0xff || b[1]&0xf6 != 0xf0 {
			return qs, ErrADTS
		}
		semCRC := b[1]&1 == 1
		perfil := int(b[2]>>6) + 1 // audioObjectType
		iTaxa := int(b[2]>>2) & 0x0f
		canais := int(b[2]&1)<<2 | int(b[3]>>6)
		tam := int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5]>>5)
		cab := 7
		if !semCRC {
			cab = 9
		}
		if iTaxa >= len(taxasAAC) || tam < cab || tam > len(b) {
			return qs, ErrADTS
		}
		asc := uint16(perfil)<<11 | uint16(iTaxa)<<7 | uint16(canais)<<3
		qs = append(qs, QuadroAAC{
			Dados: b[cab:tam], ASC: []byte{byte(asc >> 8), byte(asc)},
			Taxa: taxasAAC[iTaxa], Canais: canais,
		})
		b = b[tam:]
	}
	return qs, nil
}
