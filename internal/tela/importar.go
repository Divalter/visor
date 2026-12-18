package tela

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sort"
	"sync"
	"time"

	"visor/internal/aovivo"
	"visor/internal/aparelho"
	"visor/internal/cofre"
	"visor/internal/digest"
)

// Importação em lote de gravadores a partir de um arquivo (ADR 0013). Cada
// gravador é conferido no aparelho como no cadastro normal (uma tentativa
// só, para não bloquear o usuário) e, se passar, vai para o cofre. Roda em
// segundo plano com progresso, como a varredura, porque são muitos.

// LimiteImportacao é o máximo de gravadores num arquivo.
const LimiteImportacao = 2000

// paraleloImportacao é quantos gravadores são conferidos ao mesmo tempo.
var paraleloImportacao = 8

// esperaImportacao é o tempo-limite por gravador.
var esperaImportacao = 20 * time.Second

type gravadorImport struct {
	Nome      string `json:"nome"`
	Endereco  string `json:"endereco"`
	PortaHTTP int    `json:"portaHttp"`
	PortaRTSP int    `json:"portaRtsp"`
	Usuario   string `json:"usuario"`
	Senha     string `json:"senha"`
	Modelo    string `json:"modelo"`
	Protocolo string `json:"protocolo"`
	Seguro    bool   `json:"seguro,omitempty"` // API por HTTPS e vídeo por RTSPS
}

// resultadoImport é o destino de um gravador do arquivo. Nunca carrega a
// senha.
type resultadoImport struct {
	Nome     string `json:"nome"`
	Endereco string `json:"endereco"`
	Situacao string `json:"situacao"` // cadastrado, atualizado, senha, fora, semApi, erro
	Detalhe  string `json:"detalhe,omitempty"`
}

type importacao struct {
	mu        sync.Mutex
	rodando   bool
	total     int
	feitos    int
	resultado []resultadoImport
	inicio    time.Time
	fim       time.Time
	cancelar  context.CancelFunc
}

func (s *servidor) handleImportar(w http.ResponseWriter, r *http.Request) {
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	var corpo struct {
		Formato    string           `json:"formato"`
		Senha      string           `json:"senha"`
		Iter       int              `json:"iter"`
		Sal        string           `json:"sal"`
		Nonce      string           `json:"nonce"`
		Cifra      string           `json:"cifra"`
		Gravadores []gravadorImport `json:"gravadores"`
		Indices    []int            `json:"indices"` // seleção: posições a importar (nil = todos)
	}
	// Listas grandes (centenas de gravadores, ou cifradas) passam de 64 KiB.
	if !lerJSONLimite(w, r, &corpo, 16<<20) {
		return
	}
	if corpo.Formato == formatoListaCifrada {
		if corpo.Senha == "" {
			erroJSON(w, http.StatusBadRequest, "este arquivo é cifrado: informe a senha da exportação")
			return
		}
		gravs, err := decifrarLista(corpo.Senha, listaCifrada{
			Formato: corpo.Formato, Iter: corpo.Iter, Sal: corpo.Sal, Nonce: corpo.Nonce, Cifra: corpo.Cifra,
		})
		if err != nil {
			erroJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		corpo.Gravadores = gravs
	}
	// Seleção: se vier "indices", importa só esses (posições na lista mostrada).
	if corpo.Indices != nil {
		sel := make([]gravadorImport, 0, len(corpo.Indices))
		for _, i := range corpo.Indices {
			if i >= 0 && i < len(corpo.Gravadores) {
				sel = append(sel, corpo.Gravadores[i])
			}
		}
		corpo.Gravadores = sel
	}
	if len(corpo.Gravadores) == 0 {
		erroJSON(w, http.StatusBadRequest, "o arquivo não tem gravadores")
		return
	}
	if len(corpo.Gravadores) > LimiteImportacao {
		erroJSON(w, http.StatusBadRequest, "o arquivo tem gravadores demais")
		return
	}
	im := &s.importa
	im.mu.Lock()
	if im.rodando {
		im.mu.Unlock()
		erroJSON(w, http.StatusConflict, "Já há uma importação em andamento.")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	im.rodando, im.total, im.feitos, im.resultado = true, len(corpo.Gravadores), 0, nil
	im.inicio, im.fim, im.cancelar = time.Now(), time.Time{}, cancel
	im.mu.Unlock()
	s.log.Printf("importação de %d gravadores", len(corpo.Gravadores))

	s.trabalhos.Add(1)
	go func() {
		defer s.trabalhos.Done()
		defer cancel()
		s.importar(ctx, c, corpo.Gravadores)
		im.mu.Lock()
		im.rodando, im.fim = false, time.Now()
		im.mu.Unlock()
		s.avisar()
	}()
	s.handleImportacao(w, r)
}

// handlePreviaImportacao decifra um arquivo cifrado e devolve só o que
// identifica cada gravador (nome, endereço, usuário) — nunca a senha —,
// para a pessoa escolher quais importar antes de importar de fato.
func (s *servidor) handlePreviaImportacao(w http.ResponseWriter, r *http.Request) {
	if s.grav.aberto() == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	var corpo struct {
		Formato string `json:"formato"`
		Senha   string `json:"senha"`
		Iter    int    `json:"iter"`
		Sal     string `json:"sal"`
		Nonce   string `json:"nonce"`
		Cifra   string `json:"cifra"`
	}
	if !lerJSONLimite(w, r, &corpo, 16<<20) {
		return
	}
	if corpo.Formato != formatoListaCifrada {
		erroJSON(w, http.StatusBadRequest, "o arquivo não é uma lista cifrada do Visor")
		return
	}
	if corpo.Senha == "" {
		erroJSON(w, http.StatusBadRequest, "informe a senha da exportação")
		return
	}
	gravs, err := decifrarLista(corpo.Senha, listaCifrada{
		Formato: corpo.Formato, Iter: corpo.Iter, Sal: corpo.Sal, Nonce: corpo.Nonce, Cifra: corpo.Cifra,
	})
	if err != nil {
		erroJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	// Só os campos que identificam; a senha nunca sai do servidor.
	tipo := make([]map[string]string, len(gravs))
	for i, g := range gravs {
		tipo[i] = map[string]string{"nome": g.Nome, "endereco": g.Endereco, "usuario": g.Usuario}
	}
	escreverJSON(w, http.StatusOK, map[string]any{"gravadores": tipo})
}

// importar confere e cadastra os gravadores em paralelo.
func (s *servidor) importar(ctx context.Context, c *cofre.Cofre, lista []gravadorImport) {
	im := &s.importa
	existentes := map[string]string{} // endereço -> ID já cadastrado
	for _, g := range c.Gravadores() {
		existentes[g.Endereco] = g.ID
	}

	trabalho := make(chan gravadorImport)
	var wg sync.WaitGroup
	for range paraleloImportacao {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for gi := range trabalho {
				res := s.importarUm(ctx, c, gi, existentes)
				im.mu.Lock()
				im.resultado = append(im.resultado, res)
				im.feitos++
				im.mu.Unlock()
			}
		}()
	}
	for _, gi := range lista {
		if ctx.Err() != nil {
			break
		}
		trabalho <- gi
	}
	close(trabalho)
	wg.Wait()
}

func (s *servidor) importarUm(ctx context.Context, c *cofre.Cofre, gi gravadorImport, existentes map[string]string) resultadoImport {
	res := resultadoImport{Nome: gi.Nome, Endereco: gi.Endereco}
	g := cofre.Gravador{
		Nome:      gi.Nome,
		Endereco:  gi.Endereco,
		PortaHTTP: gi.PortaHTTP,
		PortaRTSP: gi.PortaRTSP,
		Usuario:   gi.Usuario,
		Senha:     gi.Senha,
		Modelo:    gi.Modelo,
		Protocolo: gi.Protocolo,
		Seguro:    gi.Seguro,
	}
	if g.PortaHTTP == 0 {
		g.PortaHTTP = 80
	}
	if g.PortaRTSP == 0 {
		g.PortaRTSP = 554
	}
	if id, ok := existentes[g.Endereco]; ok {
		g.ID = id
	} else {
		g.ID = cofre.NovoID()
	}
	g.CriadoEm = time.Now()
	if err := cofre.Validar(&g); err != nil {
		res.Situacao, res.Detalhe = "erro", err.Error()
		return res
	}

	ctxUm, cancel := context.WithTimeout(ctx, esperaImportacao)
	defer cancel()
	var info *aparelho.Info
	var err error
	if g.EhONVIF() {
		info, err = s.cadastrarONVIF(ctxUm, &g)
	} else {
		// Aparelho em modo seguro (API só por HTTPS) é promovido e salvo
		// com Seguro = true.
		info, g, err = aparelho.IdentificarAuto(ctxUm, g)
	}
	if err != nil {
		var opErr *net.OpError
		switch {
		case errors.Is(err, digest.ErrSemPermissao), errors.Is(err, digest.ErrSenhaRecusada):
			res.Situacao, res.Detalhe = "senha", "o gravador recusou o login ou o usuário não tem acesso à API"
		case ctxUm.Err() != nil:
			res.Situacao, res.Detalhe = "fora", "sem resposta no tempo-limite"
		case errors.As(err, &opErr):
			res.Situacao, res.Detalhe = "fora", "não respondeu na rede"
		default:
			res.Situacao, res.Detalhe = "erro", aovivo.Mensagem(err, g)
		}
		return res
	}
	g.Canais, g.Modelo = info.Canais, info.Modelo
	if g.Modelo == "" {
		g.Modelo = gi.Modelo
	}

	novo := existentes[g.Endereco] == ""
	err = c.Alterar(func(d *cofre.Dados) error {
		for i := range d.Gravadores {
			if d.Gravadores[i].ID == g.ID {
				d.Gravadores[i] = g
				return nil
			}
		}
		d.Gravadores = append(d.Gravadores, g)
		return nil
	})
	if err != nil {
		res.Situacao, res.Detalhe = "erro", err.Error()
		return res
	}
	if novo {
		res.Situacao = "cadastrado"
	} else {
		res.Situacao = "atualizado"
	}
	return res
}

func (s *servidor) handleImportacao(w http.ResponseWriter, r *http.Request) {
	im := &s.importa
	im.mu.Lock()
	defer im.mu.Unlock()
	res := append([]resultadoImport(nil), im.resultado...)
	sort.SliceStable(res, func(i, j int) bool { return ordemSituacao(res[i].Situacao) < ordemSituacao(res[j].Situacao) })
	var duracao int64
	if !im.inicio.IsZero() {
		fim := im.fim
		if fim.IsZero() {
			fim = time.Now()
		}
		duracao = fim.Sub(im.inicio).Milliseconds()
	}
	escreverJSON(w, http.StatusOK, map[string]any{
		"rodando": im.rodando, "total": im.total, "feitos": im.feitos,
		"resultado": res, "duracaoMs": duracao,
	})
}

func (s *servidor) handlePararImportacao(w http.ResponseWriter, r *http.Request) {
	im := &s.importa
	im.mu.Lock()
	if im.rodando && im.cancelar != nil {
		im.cancelar()
	}
	im.mu.Unlock()
	s.handleImportacao(w, r)
}

// handleExportar devolve a lista de gravadores do cofre no mesmo formato
// do import (com as senhas: ADR 0013, uso interno). Serve para levar os
// cadastros de um Visor para outro.
func (s *servidor) handleExportar(w http.ResponseWriter, r *http.Request) {
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	var corpo struct {
		Senha string   `json:"senha"`
		IDs   []string `json:"ids"` // seleção: só esses gravadores (vazio = todos)
	}
	if !lerJSON(w, r, &corpo) {
		return
	}
	if len([]rune(corpo.Senha)) < cofre.MinSenha {
		erroJSON(w, http.StatusBadRequest, cofre.ErrSenhaCurta.Error())
		return
	}
	sel := map[string]bool{}
	for _, id := range corpo.IDs {
		sel[id] = true
	}
	lista := make([]gravadorImport, 0)
	for _, g := range c.Gravadores() {
		if len(corpo.IDs) > 0 && !sel[g.ID] {
			continue
		}
		lista = append(lista, gravadorImport{
			Nome: g.Nome, Endereco: g.Endereco, PortaHTTP: g.PortaHTTP, PortaRTSP: g.PortaRTSP,
			Usuario: g.Usuario, Senha: g.Senha, Modelo: g.Modelo, Protocolo: g.Protocolo, Seguro: g.Seguro,
		})
	}
	if len(corpo.IDs) > 0 && len(lista) == 0 {
		erroJSON(w, http.StatusBadRequest, "selecione ao menos um gravador para exportar")
		return
	}
	env, err := cifrarLista(corpo.Senha, lista)
	if err != nil {
		erroJSON(w, http.StatusInternalServerError, "não foi possível cifrar a lista")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="gravadores-visor.json"`)
	w.Write(env)
}

// ordemSituacao: os que precisam de atenção primeiro.
func ordemSituacao(s string) int {
	switch s {
	case "erro":
		return 0
	case "senha":
		return 1
	case "fora":
		return 2
	case "semApi":
		return 3
	case "atualizado":
		return 4
	default: // cadastrado
		return 5
	}
}
