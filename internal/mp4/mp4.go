// Package mp4 escreve arquivos MP4 (ISO/IEC 14496-12) com o índice (moov)
// na frente, para o navegador começar a tocar sem baixar tudo. Os dados das
// amostras vão primeiro para um arquivo temporário; no fim o índice é montado
// e o arquivo final é escrito de uma vez.
package mp4

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// TipoFaixa diz se a faixa é de vídeo ou de áudio.
type TipoFaixa int

const (
	Video TipoFaixa = iota
	Audio
)

type amostra struct {
	pos   int64 // dentro do mdat
	tam   uint32
	dts   int64
	chave bool
}

// Faixa é uma trilha do MP4.
type Faixa struct {
	id        uint32
	tipo      TipoFaixa
	escala    uint32
	entrada   []byte // caixa da descrição da amostra (avc1/hvc1/mp4a)
	largura   int
	altura    int
	amostras  []amostra
	durPadrao uint32 // duração da última amostra, se não houver como saber
}

// Escritor junta as faixas e escreve o MP4.
type Escritor struct {
	tmp    *os.File
	buf    *bufio.Writer
	tam    int64
	faixas []*Faixa
}

// NovoEscritor cria o arquivo temporário dos dados em pasta ("" = padrão).
func NovoEscritor(pasta string) (*Escritor, error) {
	f, err := os.CreateTemp(pasta, "davlivre-*.mdat")
	if err != nil {
		return nil, err
	}
	return &Escritor{tmp: f, buf: bufio.NewWriterSize(f, 1<<20)}, nil
}

// Descartar apaga o temporário sem gerar nada.
func (e *Escritor) Descartar() {
	if e.tmp != nil {
		e.tmp.Close()
		os.Remove(e.tmp.Name())
		e.tmp = nil
	}
}

// NovaFaixaVideo cria a faixa de vídeo. config é o conteúdo do avcC/hvcC;
// h265 escolhe "hvc1" em vez de "avc1". A escala de tempo é 90 kHz.
func (e *Escritor) NovaFaixaVideo(h265 bool, largura, altura int, config []byte, durQuadro uint32) *Faixa {
	tipoEntrada, tipoConfig := "avc1", "avcC"
	if h265 {
		tipoEntrada, tipoConfig = "hvc1", "hvcC"
	}
	var c caixa
	c.zeros(6)
	c.u16(1) // data_reference_index
	c.zeros(16)
	c.u16(uint16(largura))
	c.u16(uint16(altura))
	c.u32(0x00480000) // 72 dpi
	c.u32(0x00480000)
	c.u32(0)
	c.u16(1) // frame_count
	nome := make([]byte, 32)
	copy(nome[1:], "davlivre")
	nome[0] = byte(len("davlivre"))
	c.bytes(nome)
	c.u16(0x0018)
	c.u16(0xffff)
	c.bytes(embrulhar(tipoConfig, config))
	f := &Faixa{
		id: uint32(len(e.faixas) + 1), tipo: Video, escala: 90000,
		entrada: embrulhar(tipoEntrada, c.b), largura: largura, altura: altura,
		durPadrao: max(durQuadro, 1),
	}
	e.faixas = append(e.faixas, f)
	return f
}

// NovaFaixaAAC cria a faixa de áudio AAC. asc é o AudioSpecificConfig. A
// escala de tempo é a taxa de amostragem.
func (e *Escritor) NovaFaixaAAC(asc []byte, taxa, canais int) *Faixa {
	var esds caixa
	esds.u32(0) // versão e flags
	dsi := descritor(0x05, asc)
	var dcd caixa
	dcd.bytes([]byte{0x40, 0x15, 0, 0, 0}) // AAC, áudio, bufferSizeDB
	dcd.u32(0)                             // maxBitrate
	dcd.u32(0)                             // avgBitrate
	dcd.bytes(dsi)
	var es caixa
	es.u16(0) // ES_ID
	es.bytes([]byte{0})
	es.bytes(descritor(0x04, dcd.b))
	es.bytes(descritor(0x06, []byte{0x02}))
	esds.bytes(descritor(0x03, es.b))

	var c caixa
	c.zeros(6)
	c.u16(1)
	c.zeros(8)
	c.u16(uint16(canais))
	c.u16(16)
	c.u32(0)
	c.u32(uint32(min(taxa, 65535)) << 16)
	c.bytes(embrulhar("esds", esds.b))
	f := &Faixa{
		id: uint32(len(e.faixas) + 1), tipo: Audio, escala: uint32(taxa),
		entrada: embrulhar("mp4a", c.b), durPadrao: 1024,
	}
	e.faixas = append(e.faixas, f)
	return f
}

// Escala devolve as unidades por segundo da faixa.
func (f *Faixa) Escala() uint32 { return f.escala }

// Amostras devolve quantas amostras a faixa já tem.
func (f *Faixa) Amostras() int { return len(f.amostras) }

// UltimoDTS devolve o tempo da última amostra (ou -1).
func (f *Faixa) UltimoDTS() int64 {
	if len(f.amostras) == 0 {
		return -1
	}
	return f.amostras[len(f.amostras)-1].dts
}

// ErrTempoParaTras é devolvido quando uma amostra chega com tempo menor ou
// igual ao da anterior.
var ErrTempoParaTras = errors.New("mp4: tempo da amostra não avança")

// Escrever junta uma amostra à faixa. dts está na escala da faixa e precisa
// crescer de uma amostra para a outra.
func (e *Escritor) Escrever(f *Faixa, dados []byte, dts int64, chave bool) error {
	if n := len(f.amostras); n > 0 && dts <= f.amostras[n-1].dts {
		return ErrTempoParaTras
	}
	if _, err := e.buf.Write(dados); err != nil {
		return err
	}
	f.amostras = append(f.amostras, amostra{pos: e.tam, tam: uint32(len(dados)), dts: dts, chave: chave})
	e.tam += int64(len(dados))
	return nil
}

// Finalizar escreve o MP4 completo em dst e apaga o temporário.
func (e *Escritor) Finalizar(dst io.Writer) error {
	defer e.Descartar()
	if err := e.buf.Flush(); err != nil {
		return err
	}
	ftyp := ftyp()
	grande := e.tam+8 > 0xffffffff
	cabMdat := 8
	if grande {
		cabMdat = 16
	}
	// O tamanho do moov não depende da base; a 1ª montagem descobre o tamanho.
	co64 := int64(len(ftyp))+e.tam+16+(64<<20) > 0xffffffff
	moov := e.moov(0, co64)
	base := int64(len(ftyp) + len(moov) + cabMdat)
	moov = e.moov(base, co64)

	w := bufio.NewWriterSize(dst, 1<<20)
	w.Write(ftyp)
	w.Write(moov)
	if grande {
		var h [16]byte
		binary.BigEndian.PutUint32(h[0:], 1)
		copy(h[4:], "mdat")
		binary.BigEndian.PutUint64(h[8:], uint64(e.tam+16))
		w.Write(h[:])
	} else {
		var h [8]byte
		binary.BigEndian.PutUint32(h[0:], uint32(e.tam+8))
		copy(h[4:], "mdat")
		w.Write(h[:])
	}
	if _, err := e.tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.Copy(w, e.tmp); err != nil {
		return err
	}
	return w.Flush()
}

func ftyp() []byte {
	var c caixa
	c.bytes([]byte("isom"))
	c.u32(0x200)
	for _, m := range []string{"isom", "iso2", "avc1", "mp41"} {
		c.bytes([]byte(m))
	}
	return embrulhar("ftyp", c.b)
}

const escalaFilme = 1000

// duracoes calcula a duração de cada amostra pelo tempo da seguinte.
func (f *Faixa) duracoes() []uint32 {
	d := make([]uint32, len(f.amostras))
	for i := range f.amostras {
		if i+1 < len(f.amostras) {
			d[i] = uint32(min(f.amostras[i+1].dts-f.amostras[i].dts, 0xffffffff))
		} else {
			d[i] = f.durPadrao
		}
	}
	return d
}

func (f *Faixa) duracaoTotal() int64 {
	if len(f.amostras) == 0 {
		return 0
	}
	ult := f.amostras[len(f.amostras)-1]
	return ult.dts - f.amostras[0].dts + int64(f.durPadrao)
}

func (e *Escritor) moov(base int64, co64 bool) []byte {
	var dur int64
	for _, f := range e.faixas {
		dur = max(dur, f.duracaoTotal()*escalaFilme/int64(f.escala))
	}
	var mvhd caixa
	mvhd.u32(0)
	mvhd.u32(0)
	mvhd.u32(0)
	mvhd.u32(escalaFilme)
	mvhd.u32(uint32(min(dur, 0xffffffff)))
	mvhd.u32(0x00010000) // velocidade 1.0
	mvhd.u16(0x0100)     // volume 1.0
	mvhd.zeros(10)
	mvhd.matriz()
	mvhd.zeros(24)
	mvhd.u32(uint32(len(e.faixas) + 1))
	m := embrulhar("mvhd", mvhd.b)
	for _, f := range e.faixas {
		if len(f.amostras) == 0 {
			continue
		}
		m = append(m, f.trak(base, co64)...)
	}
	return embrulhar("moov", m)
}

func (f *Faixa) trak(base int64, co64 bool) []byte {
	durMidia := f.duracaoTotal()
	durFilme := durMidia * escalaFilme / int64(f.escala)

	var tkhd caixa
	tkhd.u32(3) // versão 0, habilitada e no filme
	tkhd.u32(0)
	tkhd.u32(0)
	tkhd.u32(f.id)
	tkhd.u32(0)
	tkhd.u32(uint32(min(durFilme, 0xffffffff)))
	tkhd.zeros(8)
	tkhd.u16(0) // camada
	tkhd.u16(0) // grupo
	if f.tipo == Audio {
		tkhd.u16(0x0100)
	} else {
		tkhd.u16(0)
	}
	tkhd.u16(0)
	tkhd.matriz()
	tkhd.u32(uint32(f.largura) << 16)
	tkhd.u32(uint32(f.altura) << 16)

	var mdhd caixa
	mdhd.u32(0)
	mdhd.u32(0)
	mdhd.u32(0)
	mdhd.u32(f.escala)
	mdhd.u32(uint32(min(durMidia, 0xffffffff)))
	mdhd.u16(0x55c4) // "und"
	mdhd.u16(0)

	var hdlr caixa
	hdlr.u32(0)
	hdlr.u32(0)
	nome := "Video"
	if f.tipo == Audio {
		hdlr.bytes([]byte("soun"))
		nome = "Audio"
	} else {
		hdlr.bytes([]byte("vide"))
	}
	hdlr.zeros(12)
	hdlr.bytes(append([]byte(nome), 0))

	var cab []byte
	if f.tipo == Audio {
		cab = embrulhar("smhd", make([]byte, 8))
	} else {
		cab = embrulhar("vmhd", []byte{0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0})
	}
	var dref caixa
	dref.u32(0)
	dref.u32(1)
	dref.bytes(embrulhar("url ", []byte{0, 0, 0, 1}))
	dinf := embrulhar("dinf", embrulhar("dref", dref.b))

	minf := append(cab, dinf...)
	minf = append(minf, f.stbl(base, co64)...)
	mdia := embrulhar("mdhd", mdhd.b)
	mdia = append(mdia, embrulhar("hdlr", hdlr.b)...)
	mdia = append(mdia, embrulhar("minf", minf)...)
	trak := embrulhar("tkhd", tkhd.b)
	trak = append(trak, embrulhar("mdia", mdia)...)
	return embrulhar("trak", trak)
}

func (f *Faixa) stbl(base int64, co64 bool) []byte {
	var stsd caixa
	stsd.u32(0)
	stsd.u32(1)
	stsd.bytes(f.entrada)
	s := embrulhar("stsd", stsd.b)

	// stts: durações iguais seguidas viram uma entrada só.
	var stts caixa
	stts.u32(0)
	stts.u32(0)
	n := 0
	durs := f.duracoes()
	for i := 0; i < len(durs); {
		j := i
		for j < len(durs) && durs[j] == durs[i] {
			j++
		}
		stts.u32(uint32(j - i))
		stts.u32(durs[i])
		n++
		i = j
	}
	binary.BigEndian.PutUint32(stts.b[4:], uint32(n))
	s = append(s, embrulhar("stts", stts.b)...)

	if f.tipo == Video {
		var stss caixa
		stss.u32(0)
		stss.u32(0)
		k := 0
		for i, a := range f.amostras {
			if a.chave {
				stss.u32(uint32(i + 1))
				k++
			}
		}
		if k < len(f.amostras) {
			binary.BigEndian.PutUint32(stss.b[4:], uint32(k))
			s = append(s, embrulhar("stss", stss.b)...)
		}
	}

	var stsc caixa
	stsc.u32(0)
	if len(f.amostras) == 0 { // segmento de início do MP4 fragmentado
		stsc.u32(0)
	} else {
		stsc.u32(1)
		stsc.u32(1) // a partir do 1º bloco
		stsc.u32(1) // uma amostra por bloco
		stsc.u32(1)
	}
	s = append(s, embrulhar("stsc", stsc.b)...)

	var stsz caixa
	stsz.u32(0)
	stsz.u32(0)
	stsz.u32(uint32(len(f.amostras)))
	for _, a := range f.amostras {
		stsz.u32(a.tam)
	}
	s = append(s, embrulhar("stsz", stsz.b)...)

	var stco caixa
	stco.u32(0)
	stco.u32(uint32(len(f.amostras)))
	for _, a := range f.amostras {
		if co64 {
			stco.u64(uint64(base + a.pos))
		} else {
			stco.u32(uint32(base + a.pos))
		}
	}
	if co64 {
		s = append(s, embrulhar("co64", stco.b)...)
	} else {
		s = append(s, embrulhar("stco", stco.b)...)
	}
	return embrulhar("stbl", s)
}

// caixa acumula bytes em ordem de rede.
type caixa struct{ b []byte }

func (c *caixa) u16(v uint16)   { c.b = binary.BigEndian.AppendUint16(c.b, v) }
func (c *caixa) u32(v uint32)   { c.b = binary.BigEndian.AppendUint32(c.b, v) }
func (c *caixa) u64(v uint64)   { c.b = binary.BigEndian.AppendUint64(c.b, v) }
func (c *caixa) bytes(v []byte) { c.b = append(c.b, v...) }
func (c *caixa) zeros(n int)    { c.b = append(c.b, make([]byte, n)...) }
func (c *caixa) matriz() {
	for _, v := range []uint32{0x00010000, 0, 0, 0, 0x00010000, 0, 0, 0, 0x40000000} {
		c.u32(v)
	}
}

func embrulhar(tipo string, conteudo []byte) []byte {
	b := make([]byte, 8, 8+len(conteudo))
	binary.BigEndian.PutUint32(b, uint32(8+len(conteudo)))
	copy(b[4:], tipo)
	return append(b, conteudo...)
}

// descritor monta um descritor MPEG-4 (tag + tamanho em 4 bytes).
func descritor(tag byte, conteudo []byte) []byte {
	n := len(conteudo)
	b := []byte{tag, 0x80 | byte(n>>21&0x7f), 0x80 | byte(n>>14&0x7f), 0x80 | byte(n>>7&0x7f), byte(n & 0x7f)}
	return append(b, conteudo...)
}
