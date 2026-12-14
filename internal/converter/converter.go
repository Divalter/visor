// Package converter transforma um .dav em um MP4 por canal (e, se pedido,
// um WAV com o áudio G.711/PCM que o MP4 do navegador não toca).
package converter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"davlivre/internal/dhav"
	"davlivre/internal/h26x"
	"davlivre/internal/mp4"
)

// Opcoes ajusta a conversão.
type Opcoes struct {
	Pasta     string // onde gravar; "" = ao lado do .dav
	Audio     bool   // gerar .wav para áudio G.711/PCM
	Temp      string // pasta dos temporários; "" = a do sistema
	Progresso func(lidos, total int64)
}

// Saida é um arquivo gerado.
type Saida struct {
	Caminho   string `json:"-"`
	Nome      string `json:"nome"`
	Tipo      string `json:"tipo"` // "video" ou "audio"
	Canal     int    `json:"canal"`
	Parte     int    `json:"parte"`
	Codec     string `json:"codec"` // texto "codecs" do navegador (avc1.…, hvc1) ou do áudio
	Largura   int    `json:"largura,omitempty"`
	Altura    int    `json:"altura,omitempty"`
	Quadros   int    `json:"quadros,omitempty"`
	DuracaoMs int64  `json:"duracaoMs"`
	ComAudio  bool   `json:"comAudio,omitempty"`
	Tamanho   int64  `json:"tamanho"`
}

// Resultado resume a conversão.
type Resultado struct {
	Saidas      []Saida  `json:"saidas"`
	Descartados int64    `json:"descartados"`
	Avisos      []string `json:"avisos"`
}

// ErrSemVideo indica que nada pôde ser convertido.
var ErrSemVideo = errors.New("nenhum vídeo H.264 ou H.265 foi encontrado no arquivo")

type conversao struct {
	op     Opcoes
	base   string
	canais map[int]*canal
	res    *Resultado
	avisou map[string]bool
}

type canal struct {
	num     int // como o usuário vê (1 = primeiro)
	codec   dhav.CodecVideo
	qps     int
	largura int
	altura  int
	relogio dhav.Relogio
	vistos  *h26x.Parametros

	// Parte em andamento.
	parte    int
	esc      *mp4.Escritor
	fv, fa   *mp4.Faixa
	params   *h26x.Parametros
	inicioMs int64
	quadros  int

	// Último formato de áudio informado.
	audio       dhav.CodecAudio
	taxa        int
	canaisAudio int

	// Áudio em WAV.
	wav       *wav
	codecWav  dhav.CodecAudio
	inicioWav int64
	comecou   bool // já houve o primeiro quadro-chave
}

// Converter converte o arquivo caminho. Os arquivos gerados só aparecem
// com o nome final quando estão completos.
func Converter(ctx context.Context, caminho string, op Opcoes) (*Resultado, error) {
	f, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	pasta := op.Pasta
	if pasta == "" {
		pasta = filepath.Dir(caminho)
	}
	nome := strings.TrimSuffix(filepath.Base(caminho), filepath.Ext(caminho))
	c := &conversao{
		op: op, base: filepath.Join(pasta, nome), canais: map[int]*canal{},
		res: &Resultado{Saidas: []Saida{}, Avisos: []string{}}, avisou: map[string]bool{},
	}
	err = c.rodar(ctx, &contador{r: f}, st.Size())
	if err != nil {
		c.descartarTudo()
		return nil, err
	}
	if len(c.res.Saidas) == 0 {
		return c.res, ErrSemVideo
	}
	return c.res, nil
}

type contador struct {
	r io.Reader
	n int64
}

func (c *contador) Read(p []byte) (int, error) {
	k, err := c.r.Read(p)
	c.n += int64(k)
	return k, err
}

func (c *conversao) rodar(ctx context.Context, r *contador, total int64) error {
	l := dhav.NovoLeitor(r)
	var aviso int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		reg, err := l.Proximo()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if c.op.Progresso != nil && r.n-aviso >= 1<<20 {
			aviso = r.n
			c.op.Progresso(r.n, total)
		}
		ca := c.canais[reg.Canal]
		if ca == nil {
			ca = &canal{num: reg.Canal + 1}
			c.canais[reg.Canal] = ca
		}
		ms := ca.relogio.Ms(reg.Data, reg.Contador)
		switch {
		case reg.EhVideo():
			if err := c.video(ca, reg, ms); err != nil {
				return err
			}
		case reg.EhAudio():
			if err := c.audio(ca, reg, ms); err != nil {
				return err
			}
		}
	}
	if l.Registros == 0 {
		return dhav.ErrNaoEhDAV
	}
	c.res.Descartados = l.Descartados
	nums := make([]int, 0, len(c.canais))
	for k := range c.canais {
		nums = append(nums, k)
	}
	sort.Ints(nums)
	for _, k := range nums {
		ca := c.canais[k]
		if err := c.fecharParte(ca); err != nil {
			return err
		}
		if ca.wav != nil {
			if err := ca.wav.fechar(); err != nil {
				return err
			}
			c.saidaWAV(ca)
			ca.wav = nil
		}
		if !ca.comecou && (ca.codec == dhav.VideoH264 || ca.codec == dhav.VideoH265) {
			c.avisar(fmt.Sprintf("canal %d: nenhum quadro-chave com os parâmetros do vídeo; nada foi gerado", ca.num))
		}
	}
	if c.op.Progresso != nil {
		c.op.Progresso(total, total)
	}
	return nil
}

func (c *conversao) avisar(msg string) {
	if !c.avisou[msg] {
		c.avisou[msg] = true
		c.res.Avisos = append(c.res.Avisos, msg)
	}
}

func (c *conversao) video(ca *canal, reg *dhav.Registro, ms int64) error {
	if reg.Video != dhav.VideoDesconhecido {
		ca.codec = reg.Video
	}
	if ca.codec == dhav.VideoDesconhecido {
		ca.codec = dhav.Detectar(reg.Carga)
	}
	if reg.QPS > 0 {
		ca.qps = reg.QPS
	}
	if reg.Largura > 0 {
		ca.largura, ca.altura = reg.Largura, reg.Altura
	}
	var codec h26x.Codec
	switch ca.codec {
	case dhav.VideoH264:
		codec = h26x.H264
	case dhav.VideoH265:
		codec = h26x.H265
	case dhav.VideoDesconhecido:
		return nil
	default:
		c.avisar(fmt.Sprintf("canal %d: vídeo em %s ainda não é convertido", ca.num, ca.codec))
		return nil
	}

	nals := h26x.SepararNAL(reg.Carga)
	novos, err := h26x.Coletar(codec, nals)
	if err != nil {
		c.avisar(fmt.Sprintf("canal %d: conjunto de parâmetros do vídeo ilegível; quadro ignorado", ca.num))
		return nil
	}
	if novos != nil {
		if ca.vistos != nil && ca.vistos.Codec != codec {
			ca.vistos = nil
		}
		ca.vistos = ca.vistos.Juntar(novos)
	}
	chave := false
	for _, n := range nals {
		if h26x.EhChave(codec, n) {
			chave = true
			break
		}
	}

	if chave && ca.vistos != nil && ca.vistos.Completo() {
		if ca.esc != nil && !ca.params.MesmosDe(ca.vistos) {
			// Mudou a resolução ou o codec: começa outro arquivo.
			if err := c.fecharParte(ca); err != nil {
				return err
			}
		}
		if ca.esc == nil {
			if err := c.abrirParte(ca, ms); err != nil {
				return err
			}
		}
	}
	if ca.esc == nil {
		return nil // ainda esperando o primeiro quadro-chave
	}

	amostra := h26x.AmostraMP4(codec, nals)
	if len(amostra) == 0 {
		return nil
	}
	dts := (ms - ca.inicioMs) * 90
	if ult := ca.fv.UltimoDTS(); dts <= ult {
		dts = ult + int64(durQuadro(ca.qps))
	}
	if err := ca.esc.Escrever(ca.fv, amostra, dts, chave); err != nil {
		return err
	}
	ca.quadros++
	return nil
}

func durQuadro(qps int) uint32 {
	if qps <= 0 || qps > 240 {
		qps = 25
	}
	return uint32(90000 / qps)
}

func (c *conversao) abrirParte(ca *canal, ms int64) error {
	esc, err := mp4.NovoEscritor(c.op.Temp)
	if err != nil {
		return err
	}
	p := ca.vistos
	larg, alt := p.Largura, p.Altura
	if larg == 0 {
		larg, alt = ca.largura, ca.altura
	}
	var config []byte
	if p.Codec == h26x.H265 {
		config = p.HVCC()
	} else {
		config = p.AVCC()
	}
	ca.parte++
	ca.esc = esc
	ca.params = p
	ca.fv = esc.NovaFaixaVideo(p.Codec == h26x.H265, larg, alt, config, durQuadro(ca.qps))
	ca.fa = nil
	ca.inicioMs = ms
	ca.quadros = 0
	if !ca.comecou {
		ca.comecou = true
		ca.inicioWav = ms
	}
	return nil
}

func (c *conversao) nomeParte(ca *canal) string {
	if ca.parte <= 1 {
		return fmt.Sprintf("%s-c%d.mp4", c.base, ca.num)
	}
	return fmt.Sprintf("%s-c%d-p%d.mp4", c.base, ca.num, ca.parte)
}

func (c *conversao) fecharParte(ca *canal) error {
	if ca.esc == nil {
		return nil
	}
	esc := ca.esc
	ca.esc = nil
	final := c.nomeParte(ca)
	parcial := final + ".parcial"
	f, err := os.Create(parcial)
	if err != nil {
		esc.Descartar()
		return err
	}
	err = esc.Finalizar(f)
	if err2 := f.Close(); err == nil {
		err = err2
	}
	if err == nil {
		err = os.Rename(parcial, final)
	}
	if err != nil {
		os.Remove(parcial)
		return err
	}
	tam := int64(0)
	if st, err := os.Stat(final); err == nil {
		tam = st.Size()
	}
	dur := int64(0)
	if ult := ca.fv.UltimoDTS(); ult >= 0 {
		dur = (ult + int64(durQuadro(ca.qps))) / 90
	}
	c.res.Saidas = append(c.res.Saidas, Saida{
		Caminho: final, Nome: filepath.Base(final), Tipo: "video", Canal: ca.num, Parte: ca.parte,
		Codec: ca.params.CodecRFC6381(), Largura: ca.params.Largura, Altura: ca.params.Altura,
		Quadros: ca.quadros, DuracaoMs: dur, ComAudio: ca.fa != nil && ca.fa.Amostras() > 0, Tamanho: tam,
	})
	return nil
}

func (c *conversao) audio(ca *canal, reg *dhav.Registro, ms int64) error {
	// A extensão de áudio pode faltar em alguns registros: vale a última vista.
	if reg.Audio != dhav.AudioDesconhecido {
		ca.audio, ca.taxa, ca.canaisAudio = reg.Audio, reg.Taxa, reg.CanaisAudio
	} else {
		reg.Audio, reg.Taxa, reg.CanaisAudio = ca.audio, ca.taxa, ca.canaisAudio
	}
	codec := reg.Audio
	switch codec {
	case dhav.AudioAAC:
		return c.audioAAC(ca, reg, ms)
	case dhav.AudioMuLaw, dhav.AudioALaw, dhav.AudioPCM8, dhav.AudioPCM16:
		if !c.op.Audio {
			c.avisar(fmt.Sprintf("canal %d: tem áudio %s, que o MP4 do navegador não toca; use --audio para gerar um .wav ao lado", ca.num, codec))
			return nil
		}
		return c.audioWAV(ca, reg, ms)
	case dhav.AudioDesconhecido:
		c.avisar(fmt.Sprintf("canal %d: áudio em formato desconhecido, ignorado", ca.num))
	default:
		c.avisar(fmt.Sprintf("canal %d: áudio em %s ainda não é convertido", ca.num, codec))
	}
	return nil
}

func (c *conversao) audioAAC(ca *canal, reg *dhav.Registro, ms int64) error {
	if ca.esc == nil || ms < ca.inicioMs {
		return nil
	}
	qs, err := mp4.SepararADTS(reg.Carga)
	if err != nil && len(qs) == 0 {
		c.avisar(fmt.Sprintf("canal %d: áudio AAC ilegível, ignorado", ca.num))
		return nil
	}
	for i, q := range qs {
		if ca.fa == nil {
			ca.fa = ca.esc.NovaFaixaAAC(q.ASC, q.Taxa, q.Canais)
		}
		taxa := int64(ca.fa.Escala())
		dts := (ms-ca.inicioMs)*taxa/1000 + int64(i)*1024
		if ult := ca.fa.UltimoDTS(); dts <= ult {
			dts = ult + 1024
		}
		if err := ca.esc.Escrever(ca.fa, q.Dados, dts, true); err != nil {
			return err
		}
	}
	return nil
}

// Uma volta de silêncio maior que isso é cortada (gravação parada por horas
// não vira horas de silêncio).
const maxSilencioMs = 10 * 60 * 1000

func (c *conversao) audioWAV(ca *canal, reg *dhav.Registro, ms int64) error {
	if !ca.comecou || ms < ca.inicioWav {
		return nil
	}
	if ca.wav == nil {
		w, err := novoWAV(fmt.Sprintf("%s-c%d.wav", c.base, ca.num), reg.Taxa, reg.CanaisAudio)
		if err != nil {
			return err
		}
		ca.wav, ca.codecWav = w, reg.Audio
	}
	if reg.Audio != ca.codecWav {
		c.avisar(fmt.Sprintf("canal %d: o formato do áudio mudou no meio do arquivo; o resto do áudio foi ignorado", ca.num))
		return nil
	}
	w := ca.wav
	esperado := (ms - ca.inicioWav) * int64(w.taxa) / 1000
	if falta := esperado - w.amostras; falta > int64(w.taxa)/5 {
		w.silencio(min(falta, int64(w.taxa)*maxSilencioMs/1000))
	}
	w.escrever(pcm(reg.Audio, reg.Carga))
	return w.err
}

func (c *conversao) saidaWAV(ca *canal) {
	w := ca.wav
	tam := int64(0)
	if st, err := os.Stat(w.final); err == nil {
		tam = st.Size()
	}
	c.res.Saidas = append(c.res.Saidas, Saida{
		Caminho: w.final, Nome: filepath.Base(w.final), Tipo: "audio", Canal: ca.num, Parte: 1,
		Codec: ca.codecWav.String(), DuracaoMs: w.amostras * 1000 / int64(max(w.taxa, 1)), Tamanho: tam,
	})
}

func (c *conversao) descartarTudo() {
	for _, ca := range c.canais {
		if ca.esc != nil {
			ca.esc.Descartar()
			ca.esc = nil
		}
		if ca.wav != nil {
			ca.wav.descartar()
			ca.wav = nil
		}
	}
	for _, s := range c.res.Saidas {
		os.Remove(s.Caminho)
	}
	c.res.Saidas = nil
}
