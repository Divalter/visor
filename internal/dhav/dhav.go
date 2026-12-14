// Package dhav lê arquivos .dav (contêiner DHAV) exportados por gravadores
// de vídeo. A descrição do formato está em docs/formato-dav.md; o código foi
// escrito a partir dela, sem copiar implementação de ninguém (ADR 0001).
package dhav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// Tipos de registro (byte 4 do cabeçalho).
const (
	TipoVideoChave byte = 0xfd
	TipoVideo      byte = 0xfc
	TipoAudio      byte = 0xf0
	TipoEspecial   byte = 0xf1
)

const (
	tamCabecalho = 24
	tamFecho     = 8
	tamPrefixo   = 1024
	// MaxRegistro limita o tamanho de um registro. Acima disso o "DHAV"
	// encontrado é tratado como coincidência no meio dos dados.
	MaxRegistro = 16 << 20
)

var (
	magico      = []byte("DHAV")
	magicoFecho = []byte("dhav")
	prefixo     = []byte("DAHUA")
)

// CodecVideo identifica o codec de vídeo de um canal.
type CodecVideo int

const (
	VideoDesconhecido CodecVideo = iota
	VideoH264
	VideoH265
	VideoMJPEG
	VideoMPEG4
)

func (c CodecVideo) String() string {
	switch c {
	case VideoH264:
		return "H.264"
	case VideoH265:
		return "H.265"
	case VideoMJPEG:
		return "MJPEG"
	case VideoMPEG4:
		return "MPEG-4"
	}
	return "desconhecido"
}

// CodecAudio identifica o codec de áudio de um canal.
type CodecAudio int

const (
	AudioDesconhecido CodecAudio = iota
	AudioPCM8
	AudioPCM16
	AudioMuLaw
	AudioALaw
	AudioAAC
	AudioMP2
	AudioMP3
	AudioADPCM
)

func (c CodecAudio) String() string {
	switch c {
	case AudioPCM8:
		return "PCM 8 bits"
	case AudioPCM16:
		return "PCM 16 bits"
	case AudioMuLaw:
		return "G.711 μ-law"
	case AudioALaw:
		return "G.711 A-law"
	case AudioAAC:
		return "AAC"
	case AudioMP2:
		return "MP2"
	case AudioMP3:
		return "MP3"
	case AudioADPCM:
		return "ADPCM"
	}
	return "desconhecido"
}

func codecVideo(b byte) CodecVideo {
	switch b {
	case 1:
		return VideoMPEG4
	case 3:
		return VideoMJPEG
	case 2, 4, 8:
		return VideoH264
	case 0x0c:
		return VideoH265
	}
	return VideoDesconhecido
}

func codecAudio(b byte) CodecAudio {
	switch b {
	case 0x07:
		return AudioPCM8
	case 0x0c, 0x10:
		return AudioPCM16
	case 0x0a, 0x16:
		return AudioMuLaw
	case 0x0e:
		return AudioALaw
	case 0x1a:
		return AudioAAC
	case 0x1f:
		return AudioMP2
	case 0x21:
		return AudioMP3
	case 0x0d:
		return AudioADPCM
	}
	return AudioDesconhecido
}

var taxas = []int{8000, 4000, 8000, 11025, 16000, 20000, 22050, 32000, 44100, 48000, 96000, 192000, 64000}

func taxaAmostragem(i byte) int {
	if int(i) < len(taxas) {
		return taxas[i]
	}
	return 8000
}

// Registro é um registro DHAV já separado: cabeçalho, o que as extensões
// disseram e a carga útil (o quadro de vídeo ou de áudio).
type Registro struct {
	Posicao   int64 // deslocamento do "DHAV" no arquivo
	Tipo      byte
	Subtipo   byte
	Canal     int // como está no arquivo (0 = primeiro canal)
	Subnumero byte
	Numero    uint32 // número do quadro
	Data      time.Time
	Contador  uint16
	ComFecho  bool

	// Preenchidos só quando a extensão correspondente veio neste registro.
	Largura, Altura int
	Video           CodecVideo
	QPS             int
	Audio           CodecAudio
	CanaisAudio     int
	Taxa            int

	Carga []byte
}

// EhVideo diz se o registro traz um quadro de vídeo.
func (r *Registro) EhVideo() bool { return r.Tipo == TipoVideoChave || r.Tipo == TipoVideo }

// EhAudio diz se o registro traz áudio.
func (r *Registro) EhAudio() bool { return r.Tipo == TipoAudio }

// Data compactada: segundos nos bits 0–5, minutos 6–11, hora 12–16, dia
// 17–21, mês 22–25 e ano (desde 2000) 26–31. É a hora do gravador, sem fuso;
// aqui ela vai como UTC só para poder ser guardada num time.Time.
func dataCompactada(v uint32) time.Time {
	seg := int(v & 0x3f)
	min := int(v>>6) & 0x3f
	hora := int(v>>12) & 0x1f
	dia := int(v>>17) & 0x1f
	mes := int(v>>22) & 0x0f
	ano := int(v>>26) + 2000
	if seg > 59 || min > 59 || hora > 23 || dia < 1 || dia > 31 || mes < 1 || mes > 12 {
		return time.Time{}
	}
	return time.Date(ano, time.Month(mes), dia, hora, min, seg, 0, time.UTC)
}

// CompactarData faz o caminho inverso de dataCompactada (usado nos testes e
// no gerador de amostras).
func CompactarData(t time.Time) uint32 {
	return uint32(t.Second()) | uint32(t.Minute())<<6 | uint32(t.Hour())<<12 |
		uint32(t.Day())<<17 | uint32(t.Month())<<22 | uint32(t.Year()-2000)<<26
}

// Leitor percorre os registros de um .dav. Ele tolera lixo entre os
// registros, registro sem fecho e o prefixo de 1024 bytes que alguns
// exportadores colocam no começo.
type Leitor struct {
	r       io.Reader
	buf     []byte
	ini     int
	fim     int
	eof     bool
	errLido error
	pos     int64 // posição no arquivo de buf[ini]
	comecou bool

	// Descartados conta os bytes pulados por não formarem registro válido.
	Descartados int64
	// Enchimento conta os bytes 0x00/0xFF depois do último registro.
	Enchimento   int64
	enchPendente int64
	// Registros conta os registros devolvidos.
	Registros int64
}

// NovoLeitor cria um leitor sobre r.
func NovoLeitor(r io.Reader) *Leitor {
	return &Leitor{r: r, buf: make([]byte, 256<<10)}
}

// Posicao devolve quantos bytes do arquivo já foram consumidos.
func (l *Leitor) Posicao() int64 { return l.pos }

// garantir tenta deixar n bytes disponíveis em buf[ini:fim]. Devolve falso
// se o arquivo acabou antes.
func (l *Leitor) garantir(n int) bool {
	for l.fim-l.ini < n {
		if l.eof {
			return false
		}
		if l.ini > 0 && (l.fim == len(l.buf) || l.ini >= len(l.buf)/2) {
			copy(l.buf, l.buf[l.ini:l.fim])
			l.fim -= l.ini
			l.ini = 0
		}
		if n > len(l.buf)-l.ini {
			novo := make([]byte, max(n, 2*len(l.buf)))
			copy(novo, l.buf[l.ini:l.fim])
			l.fim -= l.ini
			l.ini = 0
			l.buf = novo
		}
		k, err := l.r.Read(l.buf[l.fim:])
		l.fim += k
		if err != nil {
			l.eof = true
			if !errors.Is(err, io.EOF) {
				l.errLido = err
			}
		}
	}
	return true
}

func (l *Leitor) pular(n int) {
	l.ini += n
	l.pos += int64(n)
}

// descartar pula n bytes que não formam registro. Trechos só de 0x00 ou só
// de 0xFF ficam em espera: se o arquivo acabar depois deles, são
// enchimento (o gravador completa o último bloco), não defeito.
func (l *Leitor) descartar(n int) {
	trecho := l.buf[l.ini : l.ini+n]
	if uniforme(trecho, 0x00) || uniforme(trecho, 0xff) {
		l.enchPendente += int64(n)
	} else {
		l.Descartados += l.enchPendente + int64(n)
		l.enchPendente = 0
	}
	l.pular(n)
}

func uniforme(b []byte, v byte) bool {
	for _, x := range b {
		if x != v {
			return false
		}
	}
	return true
}

// Proximo devolve o próximo registro válido, ou io.EOF no fim do arquivo.
// A carga útil do registro devolvido só vale até a próxima chamada.
func (l *Leitor) Proximo() (*Registro, error) {
	if !l.comecou {
		l.comecou = true
		if l.garantir(len(prefixo)) && bytes.Equal(l.buf[l.ini:l.ini+len(prefixo)], prefixo) {
			if !l.garantir(tamPrefixo) {
				l.descartar(l.fim - l.ini)
				return nil, l.fimDoArquivo()
			}
			l.pular(tamPrefixo)
		}
	}
	for {
		if !l.sincronizar() {
			return nil, l.fimDoArquivo()
		}
		reg, ok := l.tentarRegistro()
		if ok {
			// Enchimento no meio do arquivo não é enchimento: conta como descarte.
			l.Descartados += l.enchPendente
			l.enchPendente = 0
			l.Registros++
			return reg, nil
		}
		// Não era registro: pula o "D" e procura o próximo "DHAV".
		l.descartar(1)
	}
}

func (l *Leitor) fimDoArquivo() error {
	l.Enchimento += l.enchPendente
	l.enchPendente = 0
	if l.errLido != nil {
		return l.errLido
	}
	return io.EOF
}

// sincronizar avança até buf[ini] começar com "DHAV". Falso no fim do arquivo.
func (l *Leitor) sincronizar() bool {
	for {
		if !l.garantir(len(magico)) {
			l.descartar(l.fim - l.ini)
			return false
		}
		janela := l.buf[l.ini:l.fim]
		i := bytes.Index(janela, magico)
		if i == 0 {
			return true
		}
		if i > 0 {
			l.descartar(i)
			return true
		}
		// Guarda os 3 últimos bytes: o "DHAV" pode estar cortado na borda.
		l.descartar(len(janela) - (len(magico) - 1))
	}
}

// tentarRegistro lê o registro em buf[ini]. Só consome bytes se ele for
// válido: tamanho coerente e confirmado pelo fecho, pelo próximo "DHAV" ou
// pelo fim do arquivo.
func (l *Leitor) tentarRegistro() (*Registro, bool) {
	if !l.garantir(tamCabecalho) {
		return nil, false
	}
	c := l.buf[l.ini : l.ini+tamCabecalho]
	total := int(binary.LittleEndian.Uint32(c[12:]))
	ext := int(c[22])
	if total < tamCabecalho+ext+tamFecho || total > MaxRegistro {
		return nil, false
	}
	// O registro ocupa total bytes; a carga vai até o lugar do fecho.
	if !l.garantir(total) {
		return nil, false
	}
	d := l.buf[l.ini : l.ini+total]
	fecho := d[total-tamFecho:]
	comFecho := bytes.Equal(fecho[:4], magicoFecho) && int(binary.LittleEndian.Uint32(fecho[4:])) == total
	if !comFecho {
		// Sem fecho, o registro só é aceito se o próximo começar logo depois
		// (ou se o arquivo acabar exatamente ali).
		seguinte := l.garantir(total + len(magico))
		if seguinte && !bytes.Equal(l.buf[l.ini+total:l.ini+total+len(magico)], magico) {
			return nil, false
		}
		if !seguinte && l.fim-l.ini != total {
			return nil, false
		}
		d = l.buf[l.ini : l.ini+total]
	}

	reg := &Registro{
		Posicao:   l.pos,
		Tipo:      d[4],
		Subtipo:   d[5],
		Canal:     int(d[6]),
		Subnumero: d[7],
		Numero:    binary.LittleEndian.Uint32(d[8:]),
		Data:      dataCompactada(binary.LittleEndian.Uint32(d[16:])),
		Contador:  binary.LittleEndian.Uint16(d[20:]),
		ComFecho:  comFecho,
	}
	lerExtensoes(reg, d[tamCabecalho:tamCabecalho+ext])
	reg.Carga = d[tamCabecalho+ext : total-tamFecho]
	l.pular(total)
	return reg, true
}

// Tamanho de cada extensão conhecida que só é pulada.
var extensoesPuladas = map[byte]int{
	0x88: 8, 0x90: 8, 0x91: 8, 0x92: 8, 0x93: 8, 0x95: 8, 0x9a: 8, 0x9b: 8, 0xb3: 8,
	0x84: 4, 0x85: 4, 0x8b: 4, 0x94: 4, 0x96: 4, 0xa0: 4, 0xb2: 4, 0xb4: 4,
}

func lerExtensoes(reg *Registro, e []byte) {
	for i := 0; i < len(e); {
		tam := 0
		switch e[i] {
		case 0x80, 0x81, 0x83:
			tam = 4
		case 0x82, 0x8c:
			tam = 8
		default:
			tam = extensoesPuladas[e[i]]
		}
		if tam == 0 || i+tam > len(e) {
			return // desconhecida ou cortada: ignora o resto
		}
		b := e[i : i+tam]
		switch b[0] {
		case 0x80:
			reg.Largura, reg.Altura = 8*int(b[2]), 8*int(b[3])
		case 0x81:
			reg.Video, reg.QPS = codecVideo(b[2]), int(b[3])
		case 0x82:
			reg.Largura = int(binary.LittleEndian.Uint16(b[4:]))
			reg.Altura = int(binary.LittleEndian.Uint16(b[6:]))
		case 0x83:
			reg.CanaisAudio, reg.Audio, reg.Taxa = int(b[1]), codecAudio(b[2]), taxaAmostragem(b[3])
		case 0x8c:
			reg.CanaisAudio, reg.Audio, reg.Taxa = int(b[2]), codecAudio(b[3]), taxaAmostragem(b[4])
		}
		i += tam
	}
}

// Relogio transforma a data e o contador dos registros de um canal numa
// linha do tempo em milissegundos. O contador é um relógio de 16 bits em
// milissegundos que dá a volta a cada 65,536 s; a data compactada serve de
// conferência: se os dois discordarem em mais de 2 s (gravação parada,
// contador zerado), vale a data.
type Relogio struct {
	iniciado bool
	data     time.Time
	contador uint16
	ms       int64
}

// Ms devolve o tempo do registro, em ms, contado do primeiro que passou.
func (r *Relogio) Ms(data time.Time, contador uint16) int64 {
	if !r.iniciado {
		r.iniciado = true
		r.data, r.contador = data, contador
		return 0
	}
	// Diferença com sinal: dá a volta sozinha e aceita um registro um pouco
	// mais antigo que o anterior (áudio e vídeo intercalados fora de ordem).
	dc := int64(int16(contador - r.contador))
	d := dc
	if !data.IsZero() && !r.data.IsZero() {
		ds := data.Sub(r.data).Milliseconds()
		if diff := dc - ds; diff > 2000 || diff < -2000 {
			d = ds
		}
	}
	r.ms += d
	if !data.IsZero() {
		r.data = data
	}
	r.contador = contador
	return r.ms
}

// Erro de formato, para mensagens ao usuário.
var ErrNaoEhDAV = fmt.Errorf("o arquivo não parece ser um .dav: nenhum registro DHAV encontrado")
