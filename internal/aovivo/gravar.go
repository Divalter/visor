package aovivo

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"davlivre/internal/cofre"
	"davlivre/internal/h26x"
	"davlivre/internal/mp4"
)

// MaxGravacao é o tempo máximo de um trecho gravado; ao passar, a gravação
// para sozinha (o arquivo fica salvo).
var MaxGravacao = 2 * time.Hour

// Gravacao é um trecho sendo gravado em MP4 no computador.
type Gravacao struct {
	ID      string
	Destino string // caminho final do .mp4
	Chave   Chave
	Inicio  time.Time

	c *camera

	mu      sync.Mutex
	esc     *mp4.Escritor
	faixa   *mp4.Faixa
	params  *h26x.Parametros
	t0      int64
	ultimo  int64
	quadros int
	parada  bool
	motivo  string
	err     error
}

// Resultado de uma gravação encerrada.
type Resultado struct {
	Caminho   string
	Quadros   int
	DuracaoMs int64
	Motivo    string // por que parou sozinha, se parou
}

// ErrNadaGravado: a gravação parou antes do primeiro quadro-chave.
var ErrNadaGravado = errors.New("nenhum quadro foi gravado (a câmera não mandou um quadro-chave a tempo)")

// Gravar começa a gravar a câmera em destino (um .mp4 que ainda não existe).
// A gravação começa no próximo quadro-chave.
func (g *Gerente) Gravar(ch Chave, destino string) (*Gravacao, error) {
	if _, err := os.Stat(destino); err == nil {
		return nil, os.ErrExist
	}
	if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
		return nil, err
	}
	c, err := g.pegar(ch)
	if err != nil {
		return nil, err
	}
	gr := &Gravacao{ID: cofre.NovoID(), Destino: destino, Chave: ch, Inicio: time.Now(), c: c}
	g.mu.Lock()
	g.gravs[gr.ID] = gr
	g.mu.Unlock()
	c.mu.Lock()
	c.gravs[gr] = true
	c.mu.Unlock()
	return gr, nil
}

// Gravacoes lista as gravações em curso.
func (g *Gerente) Gravacoes() []*Gravacao {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]*Gravacao, 0, len(g.gravs))
	for _, gr := range g.gravs {
		out = append(out, gr)
	}
	return out
}

// PararGravacao encerra e salva o arquivo.
func (g *Gerente) PararGravacao(id string) (Resultado, error) {
	g.mu.Lock()
	gr := g.gravs[id]
	delete(g.gravs, id)
	g.mu.Unlock()
	if gr == nil {
		return Resultado{}, errors.New("essa gravação não está em curso")
	}
	gr.c.mu.Lock()
	delete(gr.c.gravs, gr)
	gr.c.mu.Unlock()
	g.soltar(gr.c)
	return gr.finalizar()
}

// gravar entrega um quadro às gravações da câmera.
func (c *camera) gravar(p *h26x.Parametros, chave bool, dados []byte, t int64) {
	c.mu.Lock()
	gravs := make([]*Gravacao, 0, len(c.gravs))
	for gr := range c.gravs {
		gravs = append(gravs, gr)
	}
	c.mu.Unlock()
	for _, gr := range gravs {
		if gr.quadro(p, chave, dados, t) {
			// Parou sozinha (tempo máximo, troca de resolução ou erro de
			// disco): sai da câmera; o arquivo é salvo ao pedir para parar.
			c.mu.Lock()
			delete(c.gravs, gr)
			c.mu.Unlock()
		}
	}
}

// quadro grava um quadro; devolve true se a gravação acabou de parar sozinha.
func (gr *Gravacao) quadro(p *h26x.Parametros, chave bool, dados []byte, t int64) bool {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	if gr.parada {
		return false
	}
	parar := func(motivo string, err error) bool {
		gr.parada, gr.motivo, gr.err = true, motivo, err
		return true
	}
	if gr.esc == nil {
		if !chave {
			return false
		}
		esc, err := mp4.NovoEscritor(filepath.Dir(gr.Destino))
		if err != nil {
			return parar("", err)
		}
		config := p.AVCC()
		if p.Codec == h26x.H265 {
			config = p.HVCC()
		}
		gr.esc, gr.params, gr.t0 = esc, p, t
		gr.faixa = esc.NovaFaixaVideo(p.Codec == h26x.H265, p.Largura, p.Altura, config, 6000)
	} else if p != gr.params && !p.MesmosDe(gr.params) {
		return parar("A câmera mudou de resolução ou de codec; o trecho foi salvo até ali.", nil)
	}
	if time.Duration(t-gr.t0)*time.Second/90000 > MaxGravacao {
		return parar("Chegou ao tempo máximo de gravação ("+MaxGravacao.String()+").", nil)
	}
	switch err := gr.esc.Escrever(gr.faixa, dados, t-gr.t0, chave); {
	case errors.Is(err, mp4.ErrTempoParaTras):
		return false
	case err != nil:
		return parar("", err)
	}
	gr.quadros++
	gr.ultimo = t
	return false
}

// Estado devolve quantos quadros já foram gravados e se parou sozinha.
func (gr *Gravacao) Estado() (quadros int, parada bool, motivo string) {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	return gr.quadros, gr.parada, gr.motivo
}

func (gr *Gravacao) finalizar() (Resultado, error) {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	gr.parada = true
	if gr.esc == nil {
		if gr.err != nil {
			return Resultado{}, gr.err
		}
		return Resultado{}, ErrNadaGravado
	}
	esc := gr.esc
	gr.esc = nil
	if gr.err != nil {
		esc.Descartar()
		return Resultado{}, gr.err
	}
	parcial := gr.Destino + ".parcial"
	f, err := os.OpenFile(parcial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		esc.Descartar()
		return Resultado{}, err
	}
	err = esc.Finalizar(f)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(parcial, gr.Destino)
	}
	if err != nil {
		os.Remove(parcial)
		return Resultado{}, err
	}
	return Resultado{
		Caminho: gr.Destino, Quadros: gr.quadros,
		DuracaoMs: (gr.ultimo - gr.t0) / 90, Motivo: gr.motivo,
	}, nil
}
