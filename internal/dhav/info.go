package dhav

import (
	"errors"
	"io"
	"sort"
	"time"

	"davlivre/internal/h26x"
)

// LimiteBuraco é o intervalo sem vídeo a partir do qual o trecho conta como
// buraco na gravação.
const LimiteBuraco = 2 * time.Second

// Buraco é um trecho sem vídeo dentro de um canal.
type Buraco struct {
	De  time.Time `json:"de"`
	Ate time.Time `json:"ate"`
}

// InfoCanal resume um canal do arquivo.
type InfoCanal struct {
	Canal        int       `json:"canal"` // como aparece para o usuário (1 = primeiro)
	Video        string    `json:"video"`
	Largura      int       `json:"largura"`
	Altura       int       `json:"altura"`
	QPS          int       `json:"qps"`
	Quadros      int64     `json:"quadros"`
	QuadrosChave int64     `json:"quadrosChave"`
	Inicio       time.Time `json:"inicio"`
	Fim          time.Time `json:"fim"`
	DuracaoMs    int64     `json:"duracaoMs"`
	Audio        string    `json:"audio,omitempty"`
	CanaisAudio  int       `json:"canaisAudio,omitempty"`
	TaxaAudio    int       `json:"taxaAudio,omitempty"`
	QuadrosAudio int64     `json:"quadrosAudio,omitempty"`
	Buracos      []Buraco  `json:"buracos"`
	codecVideo   CodecVideo
	ultimaVideo  time.Time
	relogio      Relogio
	primeiroMs   int64
	temVideo     bool
}

// Info resume um arquivo .dav inteiro.
type Info struct {
	Tamanho     int64        `json:"tamanho"`
	Registros   int64        `json:"registros"`
	Descartados int64        `json:"descartados"`
	Enchimento  int64        `json:"enchimento"` // 0x00/0xFF no fim do arquivo; normal
	Canais      []*InfoCanal `json:"canais"`
}

// LerInfo percorre o arquivo todo e devolve o resumo. progresso, se não for
// nil, recebe os bytes já lidos de tempos em tempos.
func LerInfo(r io.Reader, tamanho int64, progresso func(lidos int64)) (*Info, error) {
	l := NovoLeitor(r)
	canais := map[int]*InfoCanal{}
	var ultimoAviso int64
	for {
		reg, err := l.Proximo()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if progresso != nil && l.Posicao()-ultimoAviso > 4<<20 {
			ultimoAviso = l.Posicao()
			progresso(ultimoAviso)
		}
		c := canais[reg.Canal]
		if c == nil {
			c = &InfoCanal{Canal: reg.Canal + 1, Buracos: []Buraco{}}
			canais[reg.Canal] = c
		}
		ms := c.relogio.Ms(reg.Data, reg.Contador)
		switch {
		case reg.EhVideo():
			if reg.Video != VideoDesconhecido {
				c.codecVideo = reg.Video
			}
			if c.codecVideo == VideoDesconhecido {
				c.codecVideo = Detectar(reg.Carga)
			}
			if reg.Largura > 0 && reg.Altura > 0 {
				c.Largura, c.Altura = reg.Largura, reg.Altura
			}
			if reg.QPS > 0 {
				c.QPS = reg.QPS
			}
			c.Quadros++
			if reg.Tipo == TipoVideoChave {
				c.QuadrosChave++
			}
			if !reg.Data.IsZero() {
				if c.Inicio.IsZero() {
					c.Inicio = reg.Data
				}
				if !c.ultimaVideo.IsZero() && reg.Data.Sub(c.ultimaVideo) > LimiteBuraco {
					c.Buracos = append(c.Buracos, Buraco{De: c.ultimaVideo, Ate: reg.Data})
				}
				c.ultimaVideo = reg.Data
				c.Fim = reg.Data
			}
			if !c.temVideo {
				c.temVideo = true
				c.primeiroMs = ms
			}
			c.DuracaoMs = ms - c.primeiroMs
		case reg.EhAudio():
			if reg.Audio != AudioDesconhecido {
				c.Audio = reg.Audio.String()
				c.CanaisAudio, c.TaxaAudio = reg.CanaisAudio, reg.Taxa
			}
			c.QuadrosAudio++
		}
	}
	if l.Registros == 0 {
		return nil, ErrNaoEhDAV
	}
	info := &Info{Tamanho: tamanho, Registros: l.Registros, Descartados: l.Descartados, Enchimento: l.Enchimento}
	for _, c := range canais {
		if !c.temVideo && c.QuadrosAudio == 0 {
			continue
		}
		c.Video = c.codecVideo.String()
		if c.Audio == "" && c.QuadrosAudio > 0 {
			c.Audio = AudioDesconhecido.String()
		}
		// O último quadro também dura: soma um intervalo de quadro.
		if c.QPS > 0 && c.Quadros > 0 {
			c.DuracaoMs += int64(1000 / c.QPS)
		}
		info.Canais = append(info.Canais, c)
	}
	sort.Slice(info.Canais, func(i, j int) bool { return info.Canais[i].Canal < info.Canais[j].Canal })
	return info, nil
}

// Detectar tenta descobrir o codec de vídeo pela própria carga, quando o
// registro não trouxe a extensão de codec.
func Detectar(carga []byte) CodecVideo {
	switch h26x.Detectar(carga) {
	case h26x.H264:
		return VideoH264
	case h26x.H265:
		return VideoH265
	}
	return VideoDesconhecido
}
