package converter

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"

	"davlivre/internal/dhav"
)

// wav escreve áudio PCM 16 bits num arquivo WAV. O cabeçalho é corrigido no
// fechamento, quando o tamanho é conhecido.
type wav struct {
	f        *os.File
	w        *bufio.Writer
	caminho  string
	final    string
	taxa     int
	canais   int
	amostras int64 // por canal
	err      error
}

func novoWAV(final string, taxa, canais int) (*wav, error) {
	canais = max(canais, 1)
	f, err := os.Create(final + ".parcial")
	if err != nil {
		return nil, err
	}
	w := &wav{f: f, w: bufio.NewWriter(f), caminho: f.Name(), final: final, taxa: taxa, canais: canais}
	w.w.Write(make([]byte, 44))
	return w, nil
}

func (w *wav) escrever(pcm []int16) {
	if w.err != nil {
		return
	}
	b := make([]byte, 2*len(pcm))
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
	}
	_, w.err = w.w.Write(b)
	w.amostras += int64(len(pcm) / w.canais)
}

func (w *wav) silencio(n int64) {
	zeros := make([]byte, 4096)
	total := n * int64(w.canais) * 2
	for total > 0 && w.err == nil {
		k := min(total, int64(len(zeros)))
		_, w.err = w.w.Write(zeros[:k])
		total -= k
	}
	w.amostras += n
}

func (w *wav) fechar() error {
	if w.err == nil {
		w.err = w.w.Flush()
	}
	if w.err == nil {
		dados := uint32(min(w.amostras*int64(w.canais)*2, 0xffffffff-36))
		var h [44]byte
		copy(h[0:], "RIFF")
		binary.LittleEndian.PutUint32(h[4:], 36+dados)
		copy(h[8:], "WAVEfmt ")
		binary.LittleEndian.PutUint32(h[16:], 16)
		binary.LittleEndian.PutUint16(h[20:], 1) // PCM
		binary.LittleEndian.PutUint16(h[22:], uint16(w.canais))
		binary.LittleEndian.PutUint32(h[24:], uint32(w.taxa))
		binary.LittleEndian.PutUint32(h[28:], uint32(w.taxa*w.canais*2))
		binary.LittleEndian.PutUint16(h[32:], uint16(w.canais*2))
		binary.LittleEndian.PutUint16(h[34:], 16)
		copy(h[36:], "data")
		binary.LittleEndian.PutUint32(h[40:], dados)
		_, w.err = w.f.Seek(0, io.SeekStart)
		if w.err == nil {
			_, w.err = w.f.Write(h[:])
		}
	}
	if err := w.f.Close(); w.err == nil {
		w.err = err
	}
	if w.err != nil {
		os.Remove(w.caminho)
		return w.err
	}
	return os.Rename(w.caminho, w.final)
}

func (w *wav) descartar() {
	w.f.Close()
	os.Remove(w.caminho)
}

// pcm decodifica áudio sem compressão ou G.711 para PCM 16 bits.
func pcm(c dhav.CodecAudio, b []byte) []int16 {
	switch c {
	case dhav.AudioMuLaw:
		out := make([]int16, len(b))
		for i, v := range b {
			out[i] = MuLaw(v)
		}
		return out
	case dhav.AudioALaw:
		out := make([]int16, len(b))
		for i, v := range b {
			out[i] = ALaw(v)
		}
		return out
	case dhav.AudioPCM8:
		out := make([]int16, len(b))
		for i, v := range b {
			out[i] = int16(int8(v)) << 8
		}
		return out
	case dhav.AudioPCM16:
		out := make([]int16, len(b)/2)
		for i := range out {
			out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
		}
		return out
	}
	return nil
}

// MuLaw decodifica uma amostra G.711 μ-law (ITU-T G.711).
func MuLaw(u byte) int16 {
	u = ^u
	t := (int(u&0x0f) << 3) + 0x84
	t <<= (u & 0x70) >> 4
	if u&0x80 != 0 {
		return int16(0x84 - t)
	}
	return int16(t - 0x84)
}

// ALaw decodifica uma amostra G.711 A-law (ITU-T G.711).
func ALaw(a byte) int16 {
	a ^= 0x55
	t := int(a&0x0f) << 4
	switch seg := int(a&0x70) >> 4; seg {
	case 0:
		t += 8
	case 1:
		t += 0x108
	default:
		t += 0x108
		t <<= seg - 1
	}
	if a&0x80 != 0 {
		return int16(t)
	}
	return int16(-t)
}
