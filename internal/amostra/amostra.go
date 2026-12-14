// Package amostra gera arquivos .dav fictícios para os testes: vídeo H.264
// ou H.265 com parâmetros válidos, áudio, lixo no meio, registro sem fecho e
// buracos. Nada aqui vem de gravação real.
package amostra

import (
	"encoding/binary"
	"time"

	"davlivre/internal/dhav"
	"davlivre/internal/h26x"
)

// Registro descreve um registro DHAV a gerar.
type Registro struct {
	Tipo     byte
	Canal    int
	Numero   uint32
	Data     time.Time
	Contador uint16
	Ext      []byte
	Carga    []byte
	SemFecho bool
}

// Bytes monta o registro.
func (r Registro) Bytes() []byte {
	total := 24 + len(r.Ext) + len(r.Carga) + 8
	b := make([]byte, 24, total)
	copy(b, "DHAV")
	b[4] = r.Tipo
	b[6] = byte(r.Canal)
	binary.LittleEndian.PutUint32(b[8:], r.Numero)
	binary.LittleEndian.PutUint32(b[12:], uint32(total))
	binary.LittleEndian.PutUint32(b[16:], dhav.CompactarData(r.Data))
	binary.LittleEndian.PutUint16(b[20:], r.Contador)
	b[22] = byte(len(r.Ext))
	b = append(b, r.Ext...)
	b = append(b, r.Carga...)
	if r.SemFecho {
		return append(b, make([]byte, 8)...)
	}
	b = append(b, "dhav"...)
	return binary.LittleEndian.AppendUint32(b, uint32(total))
}

// ExtVideo monta as extensões de codec (0x81) e de tamanho (0x82).
func ExtVideo(codec, qps byte, largura, altura uint16) []byte {
	e := []byte{0x81, 0, codec, qps, 0x82, 0, 0, 0}
	e = binary.LittleEndian.AppendUint16(e, largura)
	return binary.LittleEndian.AppendUint16(e, altura)
}

// ExtAudio monta a extensão de áudio (0x83).
func ExtAudio(codec, canais, iTaxa byte) []byte { return []byte{0x83, canais, codec, iTaxa} }

// Códigos de codec como aparecem no arquivo.
const (
	CodecH264  byte = 0x02
	CodecH265  byte = 0x0c
	CodecMJPEG byte = 0x03
	AudioMuLaw byte = 0x0a
	AudioALaw  byte = 0x0e
	AudioAAC   byte = 0x1a
)

func nal(cab []byte, rbsp []byte) []byte {
	return append(append([]byte{}, cab...), h26x.ProtegerEmulacao(rbsp)...)
}

// SPS264 gera um SPS H.264 (perfil High, 4:2:0) para a resolução dada.
func SPS264(largura, altura int) []byte {
	var e h26x.EscritorBits
	e.Bits(8, 100) // perfil High
	e.Bits(8, 0)
	e.Bits(8, 40) // nível 4.0
	e.UE(0)
	e.UE(1) // 4:2:0
	e.UE(0)
	e.UE(0)
	e.Bits(1, 0)
	e.Bits(1, 0)
	e.UE(0)
	e.UE(0)
	e.UE(0)
	e.UE(1)
	e.Bits(1, 0)
	mbX, mbY := (largura+15)/16, (altura+15)/16
	e.UE(uint32(mbX - 1))
	e.UE(uint32(mbY - 1))
	e.Bits(1, 1) // só quadros
	e.Bits(1, 1)
	cx, cy := mbX*16-largura, mbY*16-altura
	if cx > 0 || cy > 0 {
		e.Bits(1, 1)
		e.UE(0)
		e.UE(uint32(cx / 2))
		e.UE(0)
		e.UE(uint32(cy / 2))
	} else {
		e.Bits(1, 0)
	}
	e.Bits(1, 0) // sem VUI
	return nal([]byte{0x67}, e.Fechar())
}

// PPS264 é um PPS H.264 qualquer (não é interpretado).
func PPS264() []byte { return []byte{0x68, 0xee, 0x3c, 0x80} }

// VPS265 é um VPS H.265 qualquer (não é interpretado).
func VPS265() []byte {
	return []byte{0x40, 0x01, 0x0c, 0x01, 0xff, 0xff, 0x01, 0x60, 0x00, 0x00, 0x03, 0x00, 0x90, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x5d, 0x95, 0x98, 0x09}
}

// SPS265 gera um SPS H.265 (perfil Main, 4:2:0) para a resolução dada.
func SPS265(largura, altura int) []byte {
	var e h26x.EscritorBits
	e.Bits(4, 0)
	e.Bits(3, 0)
	e.Bits(1, 1)
	e.Bits(8, 0x01)        // espaço 0, tier 0, perfil Main
	e.Bits(32, 0x60000000) // compatível com Main e Main 10
	e.Bits(8, 0x90)        // progressivo, só quadros
	e.Bits(32, 0)
	e.Bits(8, 0)
	e.Bits(8, 93) // nível 3.1
	e.UE(0)
	e.UE(1)
	w, h := (largura+7)/8*8, (altura+7)/8*8
	e.UE(uint32(w))
	e.UE(uint32(h))
	if w != largura || h != altura {
		e.Bits(1, 1)
		e.UE(0)
		e.UE(uint32((w - largura) / 2))
		e.UE(0)
		e.UE(uint32((h - altura) / 2))
	} else {
		e.Bits(1, 0)
	}
	e.UE(0)
	e.UE(0)
	e.UE(4) // log2_max_pic_order_cnt_lsb_minus4 (o resto não é lido)
	return nal([]byte{0x42, 0x01}, e.Fechar())
}

// PPS265 é um PPS H.265 qualquer.
func PPS265() []byte { return []byte{0x44, 0x01, 0xc1, 0x72, 0xb4, 0x62, 0x40} }

func corpo(cab []byte, n, tam int) []byte {
	b := append([]byte{}, cab...)
	for i := range tam {
		b = append(b, byte(0x11+(n+i)%0xe0))
	}
	return b
}

func anexoB(nals ...[]byte) []byte {
	var b []byte
	for i, n := range nals {
		if i%2 == 0 {
			b = append(b, 0, 0, 0, 1)
		} else {
			b = append(b, 0, 0, 1)
		}
		b = append(b, n...)
	}
	return b
}

// Quadro monta a carga de um quadro de vídeo (Annex B). O quadro-chave leva
// os conjuntos de parâmetros e um delimitador na frente.
func Quadro(h265, chave bool, n, largura, altura int) []byte {
	if h265 {
		if chave {
			return anexoB([]byte{0x46, 0x01, 0x10}, VPS265(), SPS265(largura, altura), PPS265(), corpo([]byte{0x26, 0x01}, n, 300))
		}
		return anexoB([]byte{0x46, 0x01, 0x50}, corpo([]byte{0x02, 0x01}, n, 80))
	}
	if chave {
		return anexoB([]byte{0x09, 0x10}, SPS264(largura, altura), PPS264(), corpo([]byte{0x65, 0x88}, n, 300))
	}
	return anexoB([]byte{0x09, 0x30}, corpo([]byte{0x41, 0x9a}, n, 80))
}

// ADTS monta um quadro AAC-LC com cabeçalho ADTS (sem CRC).
func ADTS(iTaxa, canais, tam int) []byte {
	total := 7 + tam
	h := []byte{
		0xff, 0xf1,
		byte(1<<6 | iTaxa<<2 | canais>>2),
		byte(canais&3<<6 | total>>11),
		byte(total >> 3),
		byte(total&7<<5 | 0x1f),
		0xfc,
	}
	return corpo(h, total, tam)
}

// Config descreve o arquivo a gerar.
type Config struct {
	H265        bool
	Canais      []int // bytes de canal (0 = primeiro)
	Segundos    int
	QPS         int
	GOP         int // quadros entre quadros-chave
	Largura     int
	Altura      int
	Inicio      time.Time
	Contador    uint16 // valor inicial do contador (testa a volta)
	Audio       byte   // 0 = sem áudio
	Prefixo     bool   // 1024 bytes "DAHUA…" no começo
	LixoACada   int    // lixo (com um "DHAV" falso) a cada N registros
	SemFecho    int    // tira o fecho a cada N registros
	BuracoEm    int    // segundo em que a gravação para…
	BuracoDe    int    // …por tantos segundos
	MudaEm      int    // segundo em que a resolução muda (0 = nunca)
	SemExtVideo bool   // não informa codec nem tamanho
	Codec       byte   // força o código do codec (ex.: MJPEG)
}

// Lixo é o trecho inserido entre registros quando LixoACada > 0.
var Lixo = []byte("lixo\x00DHAV\x10\x00\x00\x00\xff\xff\xff\x7f..DHA")

// Arquivo gera o .dav inteiro.
func Arquivo(c Config) []byte {
	if c.QPS == 0 {
		c.QPS = 25
	}
	if c.GOP == 0 {
		c.GOP = c.QPS
	}
	if len(c.Canais) == 0 {
		c.Canais = []int{0}
	}
	if c.Largura == 0 {
		c.Largura, c.Altura = 1920, 1080
	}
	if c.Inicio.IsZero() {
		c.Inicio = time.Date(2026, 11, 30, 23, 59, 50, 0, time.UTC)
	}
	var out []byte
	if c.Prefixo {
		p := make([]byte, 1024)
		copy(p, "DAHUA")
		out = append(out, p...)
	}
	codec := CodecH264
	if c.H265 {
		codec = CodecH265
	}
	if c.Codec != 0 {
		codec = c.Codec
	}
	n := 0
	emitir := func(r Registro) {
		n++
		if c.SemFecho > 0 && n%c.SemFecho == 0 {
			r.SemFecho = true
		}
		out = append(out, r.Bytes()...)
		if c.LixoACada > 0 && n%c.LixoACada == 0 {
			out = append(out, Lixo...)
		}
	}
	intervalo := 1000 / c.QPS
	total := c.Segundos * c.QPS
	audioMs := 0
	for q := range total {
		ms := q * intervalo
		seg := ms / 1000
		if c.BuracoDe > 0 && seg >= c.BuracoEm {
			ms += c.BuracoDe * 1000
		}
		data := c.Inicio.Add(time.Duration(ms) * time.Millisecond).Truncate(time.Second)
		cont := c.Contador + uint16(ms)
		larg, alt := c.Largura, c.Altura
		if c.MudaEm > 0 && seg >= c.MudaEm {
			larg, alt = 1280, 720
		}
		chave := q%c.GOP == 0 || (c.MudaEm > 0 && q == c.MudaEm*c.QPS)
		for _, canal := range c.Canais {
			r := Registro{Tipo: dhav.TipoVideo, Canal: canal, Numero: uint32(q), Data: data, Contador: cont}
			if chave {
				r.Tipo = dhav.TipoVideoChave
				if !c.SemExtVideo {
					r.Ext = ExtVideo(codec, byte(c.QPS), uint16(larg), uint16(alt))
				}
			}
			if codec == CodecMJPEG {
				r.Carga = corpo([]byte{0xff, 0xd8}, q, 100)
			} else {
				r.Carga = Quadro(codec == CodecH265, chave, q, larg, alt)
			}
			emitir(r)
		}
		// Áudio: G.711 em blocos de 40 ms; AAC em quadros de 1024 amostras.
		for c.Audio != 0 && audioMs <= q*intervalo {
			ams := audioMs
			if c.BuracoDe > 0 && ams/1000 >= c.BuracoEm {
				ams += c.BuracoDe * 1000
			}
			ad := c.Inicio.Add(time.Duration(ams) * time.Millisecond).Truncate(time.Second)
			for _, canal := range c.Canais {
				r := Registro{Tipo: dhav.TipoAudio, Canal: canal, Data: ad, Contador: c.Contador + uint16(ams)}
				if c.Audio == AudioAAC {
					r.Ext = ExtAudio(AudioAAC, 1, 4) // 16 kHz
					r.Carga = ADTS(8, 1, 60)         // 16 kHz no índice ADTS
				} else {
					r.Ext = ExtAudio(c.Audio, 1, 0) // 8 kHz
					r.Carga = corpo(nil, ams, 320)
				}
				emitir(r)
			}
			if c.Audio == AudioAAC {
				audioMs += 64 // 1024 amostras a 16 kHz
			} else {
				audioMs += 40
			}
		}
	}
	return out
}
