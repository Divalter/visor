package mp4

// MP4 fragmentado (ISO/IEC 14496-12, 8.8) de uma faixa de vídeo, para o
// navegador tocar ao vivo pelo Media Source Extensions: um segmento de
// início (ftyp + moov sem amostras + mvex) e depois um moof/mdat por quadro.

// Fragmentado gera os segmentos de uma faixa de vídeo.
type Fragmentado struct {
	f      *Faixa
	codec  string
	seq    uint32
	inicio []byte
}

// NovoFragmentado prepara a faixa. config é o avcC/hvcC; codec é a cadeia
// RFC 6381 (ex.: avc1.4d4028) que o navegador pede no addSourceBuffer.
func NovoFragmentado(h265 bool, largura, altura int, config []byte, codec string) *Fragmentado {
	var e Escritor
	f := e.NovaFaixaVideo(h265, largura, altura, config, 3000)
	g := &Fragmentado{f: f, codec: codec}
	g.inicio = g.montarInicio()
	return g
}

// Codec devolve a cadeia do codec para o MSE.
func (g *Fragmentado) Codec() string { return g.codec }

// Inicio devolve o segmento de início (sempre o mesmo).
func (g *Fragmentado) Inicio() []byte { return g.inicio }

func (g *Fragmentado) montarInicio() []byte {
	var ft caixa
	ft.bytes([]byte("iso5"))
	ft.u32(0x200)
	for _, m := range []string{"iso5", "iso6", "mp41"} {
		ft.bytes([]byte(m))
	}

	var mvhd caixa
	mvhd.u32(0)
	mvhd.u32(0)
	mvhd.u32(0)
	mvhd.u32(escalaFilme)
	mvhd.u32(0) // duração desconhecida
	mvhd.u32(0x00010000)
	mvhd.u16(0x0100)
	mvhd.zeros(10)
	mvhd.matriz()
	mvhd.zeros(24)
	mvhd.u32(g.f.id + 1)

	var trex caixa
	trex.u32(0)
	trex.u32(g.f.id)
	trex.u32(1) // descrição da amostra
	trex.u32(0) // duração padrão
	trex.u32(0) // tamanho padrão
	trex.u32(0) // flags padrão

	moov := embrulhar("mvhd", mvhd.b)
	moov = append(moov, g.f.trak(0, false)...)
	moov = append(moov, embrulhar("mvex", embrulhar("trex", trex.b))...)
	return append(embrulhar("ftyp", ft.b), embrulhar("moov", moov)...)
}

// Fragmento monta o moof/mdat de um quadro. dados vem de h26x.AmostraMP4;
// dts e dur estão em 1/90000 s.
func (g *Fragmentado) Fragmento(dados []byte, dts int64, dur uint32, chave bool) []byte {
	g.seq++
	var mfhd caixa
	mfhd.u32(0)
	mfhd.u32(g.seq)

	var tfhd caixa
	tfhd.u32(0x020000) // default-base-is-moof
	tfhd.u32(g.f.id)

	var tfdt caixa
	tfdt.u32(0x01000000) // versão 1: tempo em 64 bits
	tfdt.u64(uint64(max(dts, 0)))

	var trun caixa
	trun.u32(0x000701) // data-offset, duração, tamanho e flags da amostra
	trun.u32(1)
	posOffset := len(trun.b)
	trun.u32(0) // data-offset, preenchido abaixo
	trun.u32(max(dur, 1))
	trun.u32(uint32(len(dados)))
	if chave {
		trun.u32(0x02000000) // não depende de outro quadro
	} else {
		trun.u32(0x01010000) // depende de outro; não é ponto de sincronia
	}

	traf := embrulhar("tfhd", tfhd.b)
	traf = append(traf, embrulhar("tfdt", tfdt.b)...)
	inicioTrun := len(traf) + 8 // cabeçalho da caixa trun
	traf = append(traf, embrulhar("trun", trun.b)...)
	moofCorpo := embrulhar("mfhd", mfhd.b)
	inicioTraf := len(moofCorpo) + 8
	moofCorpo = append(moofCorpo, embrulhar("traf", traf)...)
	moof := embrulhar("moof", moofCorpo)

	// data-offset: do começo do moof até os dados (depois do cabeçalho do mdat).
	off := 8 + inicioTraf + inicioTrun + posOffset
	n := uint32(len(moof) + 8)
	moof[off], moof[off+1], moof[off+2], moof[off+3] = byte(n>>24), byte(n>>16), byte(n>>8), byte(n)

	out := make([]byte, 0, len(moof)+8+len(dados))
	out = append(out, moof...)
	out = append(out, embrulhar("mdat", nil)...)
	tam := uint32(8 + len(dados))
	out[len(moof)], out[len(moof)+1], out[len(moof)+2], out[len(moof)+3] = byte(tam>>24), byte(tam>>16), byte(tam>>8), byte(tam)
	return append(out, dados...)
}
