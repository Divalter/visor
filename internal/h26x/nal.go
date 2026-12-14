// Package h26x separa as unidades NAL de H.264 e H.265 e monta, a partir dos
// conjuntos de parâmetros (VPS/SPS/PPS), as configurações que o MP4 pede
// (avcC e hvcC). Referências: ITU-T H.264 e H.265, ISO/IEC 14496-15.
package h26x

// Codec é H.264 ou H.265.
type Codec int

const (
	Nenhum Codec = iota
	H264
	H265
)

// Tipos de NAL usados aqui.
const (
	H264IDR = 5
	H264SEI = 6
	H264SPS = 7
	H264PPS = 8
	H264AUD = 9

	H265VPS = 32
	H265SPS = 33
	H265PPS = 34
	H265AUD = 35
)

// SepararNAL corta um trecho no formato Annex B (NALs precedidas de
// 00 00 01 ou 00 00 00 01) nas NALs, sem os códigos de início. Se não houver
// código de início nenhum, devolve o trecho inteiro como uma NAL.
func SepararNAL(b []byte) [][]byte {
	var nals [][]byte
	ini := -1
	i := 0
	for i+2 < len(b) {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			if ini >= 0 {
				nals = appendNAL(nals, b[ini:i])
			}
			i += 3
			ini = i
			continue
		}
		i++
	}
	if ini < 0 {
		if len(b) > 0 {
			return [][]byte{b}
		}
		return nil
	}
	return appendNAL(nals, b[ini:])
}

// appendNAL tira os zeros do fim (que pertencem ao próximo código de início
// de 4 bytes ou são enchimento) e descarta NAL vazia.
func appendNAL(nals [][]byte, n []byte) [][]byte {
	for len(n) > 0 && n[len(n)-1] == 0 {
		n = n[:len(n)-1]
	}
	if len(n) == 0 {
		return nals
	}
	return append(nals, n)
}

// TipoNAL devolve o tipo da NAL conforme o codec.
func TipoNAL(c Codec, n []byte) int {
	if len(n) == 0 {
		return -1
	}
	if c == H265 {
		return int(n[0]>>1) & 0x3f
	}
	return int(n[0]) & 0x1f
}

// EhChave diz se a NAL começa um quadro que pode ser decodificado sozinho.
func EhChave(c Codec, n []byte) bool {
	t := TipoNAL(c, n)
	if c == H265 {
		return t >= 16 && t <= 21 // BLA, IDR e CRA
	}
	return t == H264IDR
}

// EhParametro diz se a NAL é VPS, SPS ou PPS.
func EhParametro(c Codec, n []byte) bool {
	t := TipoNAL(c, n)
	if c == H265 {
		return t == H265VPS || t == H265SPS || t == H265PPS
	}
	return t == H264SPS || t == H264PPS
}

// EhDelimitador diz se a NAL é só um delimitador de quadro (AUD), que no MP4
// não faz falta.
func EhDelimitador(c Codec, n []byte) bool {
	t := TipoNAL(c, n)
	if c == H265 {
		return t == H265AUD
	}
	return t == H264AUD
}

// AmostraMP4 junta as NALs de um quadro no formato do MP4 (tamanho em 4
// bytes + NAL), sem os conjuntos de parâmetros e o delimitador, que no MP4
// ficam no avcC/hvcC.
func AmostraMP4(c Codec, nals [][]byte) []byte {
	n := 0
	for _, x := range nals {
		n += 4 + len(x)
	}
	out := make([]byte, 0, n)
	for _, x := range nals {
		if len(x) == 0 || EhParametro(c, x) || EhDelimitador(c, x) {
			continue
		}
		out = append(out, byte(len(x)>>24), byte(len(x)>>16), byte(len(x)>>8), byte(len(x)))
		out = append(out, x...)
	}
	return out
}

// Detectar tenta adivinhar o codec olhando as NALs de um quadro. Serve para
// quando o arquivo não informa o codec.
func Detectar(b []byte) Codec {
	nals := SepararNAL(b)
	for _, n := range nals {
		// H.265: cabeçalho de 2 bytes, bit proibido zerado, camada 0 e
		// temporal_id_plus1 = 1 (o comum em câmeras).
		if len(n) >= 2 && n[0]&0x81 == 0 && n[1] == 0x01 {
			switch TipoNAL(H265, n) {
			case H265VPS, H265SPS, H265PPS, 1, 19, 20, 21:
				return H265
			}
		}
	}
	for _, n := range nals {
		if n[0]&0x80 != 0 {
			continue
		}
		switch TipoNAL(H264, n) {
		case H264SPS, H264PPS, H264IDR, 1:
			return H264
		}
	}
	return Nenhum
}

// rbsp tira os bytes de prevenção de emulação (00 00 03 -> 00 00).
func rbsp(n []byte) []byte {
	out := make([]byte, 0, len(n))
	zeros := 0
	for _, b := range n {
		if zeros >= 2 && b == 3 {
			zeros = 0
			continue
		}
		if b == 0 {
			zeros++
		} else {
			zeros = 0
		}
		out = append(out, b)
	}
	return out
}
