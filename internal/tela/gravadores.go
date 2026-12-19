package tela

// Gravadores na tela: cofre, cadastro, ao vivo, PTZ, busca, download e
// gravação de trechos (ADRs 0005, 0006 e 0007). A senha dos gravadores
// nunca vai para o navegador.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"visor/internal/aovivo"
	"visor/internal/aparelho"
	"visor/internal/cofre"
	"visor/internal/digest"
	"visor/internal/onvif"
	"visor/internal/rtsp"
)

// gravadorPublico é o cadastro sem a senha.
type gravadorPublico struct {
	ID        string        `json:"id"`
	Nome      string        `json:"nome"`
	Endereco  string        `json:"endereco"`
	PortaHTTP int           `json:"portaHttp"`
	PortaRTSP int           `json:"portaRtsp"`
	Usuario   string        `json:"usuario"`
	Canais    []cofre.Canal `json:"canais"`
	Modelo    string        `json:"modelo,omitempty"`
	SemCGI    bool          `json:"semCgi,omitempty"`
	Seguro    bool          `json:"seguro,omitempty"`
	Protocolo string        `json:"protocolo,omitempty"`
	// Detalhes: última identificação lida do aparelho (guardada no cofre),
	// para a tela já mostrar algo antes de reler.
	Detalhes *cofre.DetalhesAparelho `json:"detalhes,omitempty"`
}

func publico(g cofre.Gravador) gravadorPublico {
	// Os caminhos e perfis do ONVIF ficam só no cofre.
	canais := make([]cofre.Canal, 0, len(g.Canais))
	for _, k := range g.Canais {
		canais = append(canais, cofre.Canal{Numero: k.Numero, Nome: k.Nome, PTZ: k.PTZ})
	}
	return gravadorPublico{ID: g.ID, Nome: g.Nome, Endereco: g.Endereco, PortaHTTP: g.PortaHTTP,
		PortaRTSP: g.PortaRTSP, Usuario: g.Usuario, Canais: canais, Modelo: g.Modelo, SemCGI: g.SemCGI,
		Seguro: g.Seguro, Protocolo: g.Protocolo, Detalhes: g.Detalhes}
}

type estadoCofre struct {
	Existe bool `json:"existe"`
	Aberto bool `json:"aberto"`
}

// gravacaoPublica é um trecho ao vivo sendo (ou já) gravado no computador.
type gravacaoPublica struct {
	ID        string    `json:"id"`
	Gravador  string    `json:"gravador"`
	Canal     int       `json:"canal"`
	Destino   string    `json:"destino"`
	Inicio    time.Time `json:"inicio"`
	Quadros   int       `json:"quadros"`
	Parada    bool      `json:"parada"`
	Motivo    string    `json:"motivo,omitempty"`
	Terminada bool      `json:"terminada"`
	DuracaoMs int64     `json:"duracaoMs,omitempty"`
	Erro      string    `json:"erro,omitempty"`
}

// parteGravadores é o estado dos gravadores dentro do servidor da tela.
type parteGravadores struct {
	caminhoCofre string
	pastaGrav    string
	gerente      *aovivo.Gerente
	relogios     relogiosONVIF

	mu         sync.Mutex
	cofre      *cofre.Cofre // nil = fechado
	fluxos     map[string]*aovivo.Fluxo
	terminadas []gravacaoPublica
}

func (p *parteGravadores) aberto() *cofre.Cofre {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cofre
}

// resolver entrega o cadastro (com a senha) ao gerente do ao vivo.
func (p *parteGravadores) resolver(id string) (cofre.Gravador, error) {
	c := p.aberto()
	if c == nil {
		return cofre.Gravador{}, errors.New("o cofre está fechado")
	}
	return c.Gravador(id)
}

func (p *parteGravadores) fechar() {
	p.gerente.Fechar()
	p.mu.Lock()
	if p.cofre != nil {
		p.cofre.Fechar()
		p.cofre = nil
	}
	p.mu.Unlock()
}

func (s *servidor) estadoGravadores(e *estado) {
	p := s.grav
	e.Cofre = estadoCofre{Existe: cofre.Existe(p.caminhoCofre)}
	e.Gravadores = []gravadorPublico{}
	e.Gravacoes = []gravacaoPublica{}
	e.PastaGravacoes = p.pastaGrav
	if c := p.aberto(); c != nil {
		e.Cofre.Aberto = true
		for _, g := range c.Gravadores() {
			e.Gravadores = append(e.Gravadores, publico(g))
		}
	}
	for _, gr := range p.gerente.Gravacoes() {
		q, parada, motivo := gr.Estado()
		e.Gravacoes = append(e.Gravacoes, gravacaoPublica{ID: gr.ID, Gravador: gr.Chave.Gravador, Canal: gr.Chave.Canal,
			Destino: gr.Destino, Inicio: gr.Inicio, Quadros: q, Parada: parada, Motivo: motivo})
	}
	p.mu.Lock()
	e.Gravacoes = append(e.Gravacoes, p.terminadas...)
	p.mu.Unlock()
}

func (s *servidor) rotasGravadores(m *http.ServeMux) {
	m.HandleFunc("POST /api/cofre/criar", s.handleCofreCriar)
	m.HandleFunc("POST /api/cofre/abrir", s.handleCofreAbrir)
	m.HandleFunc("POST /api/cofre/fechar", s.handleCofreFechar)
	m.HandleFunc("POST /api/cofre/resetar", s.handleCofreResetar)
	m.HandleFunc("POST /api/cofre/trocar-senha", s.handleCofreTrocar)
	m.HandleFunc("POST /api/gravadores", s.handleCadastrar)
	m.HandleFunc("PUT /api/gravadores/{id}", s.handleCadastrar)
	m.HandleFunc("DELETE /api/gravadores/{id}", s.handleDescadastrar)
	m.HandleFunc("GET /api/gravadores/{id}/foto/{canal}", s.handleFoto)
	m.HandleFunc("GET /api/gravadores/{id}/relogio", s.handleRelogio)
	m.HandleFunc("GET /api/gravadores/{id}/detalhes", s.handleDetalhes)
	m.HandleFunc("POST /api/gravadores/{id}/ptz", s.handlePTZ)
	m.HandleFunc("GET /api/gravadores/{id}/busca", s.handleBusca)
	m.HandleFunc("GET /api/gravadores/{id}/alertas", s.handleAlertas)
	m.HandleFunc("POST /api/gravadores/{id}/baixar", s.handleBaixarTrecho)
	m.HandleFunc("GET /api/aovivo/{fluxo}", s.handleFluxo)
	m.HandleFunc("POST /api/aovivo/{fluxo}/assistir", s.handleAssistir)
	m.HandleFunc("POST /api/aovivo/{fluxo}/parar", s.handlePararQuadro)
	m.HandleFunc("POST /api/gravacoes", s.handleGravar)
	m.HandleFunc("POST /api/gravacoes/{id}/parar", s.handlePararGravacao)
	m.HandleFunc("DELETE /api/gravacoes/{id}", s.handleEsquecerGravacao)
	m.HandleFunc("POST /api/rede/buscar", s.handleBuscarRede)
	m.HandleFunc("GET /api/rede/locais", s.handleRedesLocais)
	m.HandleFunc("POST /api/rede/varrer", s.handleVarrer)
	m.HandleFunc("GET /api/rede/varredura", s.handleVarredura)
	m.HandleFunc("POST /api/rede/varredura/parar", s.handlePararVarredura)
	m.HandleFunc("POST /api/gravadores/importar", s.handleImportar)
	m.HandleFunc("POST /api/gravadores/importar/previa", s.handlePreviaImportacao)
	m.HandleFunc("GET /api/gravadores/importar", s.handleImportacao)
	m.HandleFunc("POST /api/gravadores/importar/parar", s.handlePararImportacao)
	m.HandleFunc("POST /api/gravadores/exportar", s.handleExportar)
}

// lerJSON decodifica o corpo (até 64 KB) em v.
func lerJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return lerJSONLimite(w, r, v, 64<<10)
}

// lerJSONLimite lê o corpo com um teto de bytes. Importar/exportar listas
// grandes (centenas de gravadores) usam um teto bem maior.
func lerJSONLimite(w http.ResponseWriter, r *http.Request, v any, limite int64) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, limite)).Decode(v); err != nil {
		erroJSON(w, http.StatusBadRequest, "pedido inválido")
		return false
	}
	return true
}

func mensagemCofre(err error) (int, string) {
	switch {
	case errors.Is(err, cofre.ErrSenhaErrada):
		return http.StatusForbidden, err.Error()
	case errors.Is(err, cofre.ErrSenhaCurta), errors.Is(err, cofre.ErrJaExiste), errors.Is(err, cofre.ErrNaoExiste),
		errors.Is(err, cofre.ErrNaoEhCofre):
		return http.StatusBadRequest, err.Error()
	}
	return http.StatusInternalServerError, "falha no cofre: " + err.Error()
}

func (s *servidor) handleCofreCriar(w http.ResponseWriter, r *http.Request) {
	var p struct{ Senha string }
	if !lerJSON(w, r, &p) {
		return
	}
	c, err := cofre.Criar(s.grav.caminhoCofre, p.Senha)
	if err != nil {
		st, msg := mensagemCofre(err)
		erroJSON(w, st, msg)
		return
	}
	s.trocarCofre(c)
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) handleCofreAbrir(w http.ResponseWriter, r *http.Request) {
	var p struct{ Senha string }
	if !lerJSON(w, r, &p) {
		return
	}
	c, err := cofre.Abrir(s.grav.caminhoCofre, p.Senha)
	if err != nil {
		st, msg := mensagemCofre(err)
		erroJSON(w, st, msg)
		return
	}
	s.trocarCofre(c)
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) trocarCofre(c *cofre.Cofre) {
	p := s.grav
	p.mu.Lock()
	velho := p.cofre
	p.cofre = c
	p.mu.Unlock()
	if velho != nil {
		velho.Fechar()
	}
	s.avisar()
}

// trancarCofre fecha o cofre aberto e derruba as câmeras (as gravações em
// curso são salvas). Seguro mesmo com o cofre já trancado.
func (s *servidor) trancarCofre() {
	p := s.grav
	for _, gr := range p.gerente.Gravacoes() {
		s.pararGravacao(gr.ID)
	}
	p.mu.Lock()
	c := p.cofre
	p.cofre = nil
	p.mu.Unlock()
	if c != nil {
		for _, g := range c.Gravadores() {
			p.gerente.Esquecer(g.ID)
		}
		c.Fechar()
	}
}

// handleCofreFechar tranca o cofre e derruba as câmeras (as gravações em
// curso são salvas).
func (s *servidor) handleCofreFechar(w http.ResponseWriter, r *http.Request) {
	s.trancarCofre()
	s.avisar()
	w.WriteHeader(http.StatusNoContent)
}

// handleCofreResetar APAGA o cofre. É para quando a senha-mestra foi perdida:
// sem ela, não dá para abrir o cofre, e o app ficaria travado. Apagar não
// revela nada (o conteúdo já é ilegível sem a senha) e deixa criar um cofre
// novo do zero. Os cadastros somem — tem que importar/cadastrar de novo. Para
// evitar acidente, exige a confirmação "APAGAR".
func (s *servidor) handleCofreResetar(w http.ResponseWriter, r *http.Request) {
	var p struct{ Confirmacao string }
	if !lerJSON(w, r, &p) {
		return
	}
	if p.Confirmacao != "APAGAR" {
		erroJSON(w, http.StatusBadRequest, `para apagar o cofre, confirme com "APAGAR"`)
		return
	}
	s.trancarCofre()
	if err := cofre.Resetar(s.grav.caminhoCofre); err != nil {
		erroJSON(w, http.StatusInternalServerError, "não deu para apagar o cofre: "+err.Error())
		return
	}
	s.avisar()
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) handleCofreTrocar(w http.ResponseWriter, r *http.Request) {
	var p struct{ Atual, Nova string }
	if !lerJSON(w, r, &p) {
		return
	}
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	if err := c.TrocarSenha(p.Atual, p.Nova); err != nil {
		st, msg := mensagemCofre(err)
		erroJSON(w, st, msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// mensagemAparelho traduz o erro de um pedido HTTP ao gravador.
// mesmoAparelho diz se dois cadastros apontam para o mesmo aparelho: mesmo
// endereço (ignorando maiúsc./minúsc. e espaços) e mesma porta HTTP.
func mesmoAparelho(a, b cofre.Gravador) bool {
	return strings.EqualFold(strings.TrimSpace(a.Endereco), strings.TrimSpace(b.Endereco)) && a.PortaHTTP == b.PortaHTTP
}

func mensagemAparelho(err error, g cofre.Gravador) string {
	var ne net.Error
	switch {
	case errors.Is(err, onvif.ErrRecusado):
		return "O gravador recusou o usuário ou a senha no ONVIF. Em alguns aparelhos o ONVIF vem desligado de fábrica e tem usuários próprios, criados na configuração de rede dele; confira antes de tentar de novo."
	case errors.Is(err, onvif.ErrSemPTZ):
		return "Esse gravador não oferece PTZ pelo ONVIF."
	case errors.Is(err, onvif.ErrSemGravacoes):
		return "Esse gravador não oferece busca e reprodução de gravações pelo ONVIF."
	case errors.Is(err, errSemGravacaoCamera):
		return "O gravador não tem uma gravação ligada a essa câmera pelo ONVIF. Se o cadastro é de antes da busca pelo ONVIF, salve o cadastro de novo."
	case errors.Is(err, digest.ErrSenhaRecusada):
		return "O gravador recusou o usuário ou a senha."
	case errors.Is(err, digest.ErrSemPermissao):
		return "Esse usuário não tem permissão para isso no gravador."
	case errors.Is(err, digest.ErrNaoEncontrado):
		return "O gravador não tem esse recurso."
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "O gravador não respondeu a tempo."
	case errors.As(err, new(*net.OpError)):
		return "Não foi possível conectar em " + net.JoinHostPort(g.Endereco, strconv.Itoa(g.PortaHTTP)) + "."
	}
	return err.Error()
}

// handleCadastrar cadastra (POST) ou altera (PUT) um gravador. Antes de
// salvar, confere a senha e lê modelo e canais no próprio aparelho.
func (s *servidor) handleCadastrar(w http.ResponseWriter, r *http.Request) {
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	var pedido struct {
		cofre.Gravador
		// QtdCanais é informado pelo usuário quando o aparelho não libera a
		// API HTTP: o cadastro então é conferido só por RTSP.
		QtdCanais int `json:"qtdCanais"`
	}
	if !lerJSON(w, r, &pedido) {
		return
	}
	g := pedido.Gravador
	g.SemCGI, g.Canais, g.Modelo, g.ONVIF = false, nil, "", nil
	id := r.PathValue("id")
	if id != "" {
		antigo, err := c.Gravador(id)
		if err != nil {
			erroJSON(w, http.StatusNotFound, "gravador não encontrado")
			return
		}
		if g.Senha == "" {
			g.Senha = antigo.Senha // senha em branco = manter a atual
		}
		g.ID, g.CriadoEm = id, antigo.CriadoEm
	} else {
		g.ID, g.CriadoEm = cofre.NovoID(), time.Now()
	}
	if g.Senha == "" {
		erroJSON(w, http.StatusBadRequest, "informe a senha do gravador")
		return
	}
	if err := cofre.Validar(&g); err != nil {
		erroJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	// Não cadastrar o mesmo aparelho duas vezes (mesmo endereço e porta).
	for _, outro := range c.Gravadores() {
		if outro.ID != g.ID && mesmoAparelho(outro, g) {
			erroJSON(w, http.StatusConflict, fmt.Sprintf("Este endereço (%s, porta %d) já está cadastrado como %q. Edite o gravador existente em vez de cadastrar de novo.",
				g.Endereco, g.PortaHTTP, outro.Nome))
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var info *aparelho.Info
	var err error
	if g.EhONVIF() {
		info, err = s.cadastrarONVIF(ctx, &g)
	} else {
		// IdentificarAuto pode promover o gravador a HTTPS (modo seguro) e
		// devolver o gravador ajustado, que é o que será salvo.
		info, g, err = aparelho.IdentificarAuto(ctx, g)
	}
	if errors.Is(err, digest.ErrSemPermissao) && !g.EhONVIF() {
		if pedido.QtdCanais < 1 || pedido.QtdCanais > 256 {
			escreverJSON(w, http.StatusBadGateway, map[string]any{"semCgi": true, "error": "O gravador respondeu \"Invalid Authority\". " +
				"Nesses aparelhos isso costuma ser SENHA ERRADA: confira o usuário e a senha antes de tentar de novo (tentativas erradas bloqueiam o usuário). " +
				"Se a senha estiver certa, o usuário não tem acesso à API: informe quantas câmeras o gravador tem para usar só o vídeo (ao vivo e reprodução)."})
			return
		}
		info, err = conferirRTSP(ctx, g, pedido.QtdCanais)
		if errors.Is(err, digest.ErrSenhaRecusada) {
			// A API HTTP já aceitou essa senha: o mais provável é falta de
			// permissão de ver vídeo. O detalhe ajuda a separar os casos.
			s.log.Printf("cadastro %s: %v", g.Endereco, err)
			erroJSON(w, http.StatusBadGateway, "O gravador recusou o login também no vídeo: a senha deve estar errada (ou o usuário não pode ver o ao vivo). Confira antes de tentar de novo. Detalhe: "+err.Error())
			return
		}
		if err != nil {
			erroJSON(w, http.StatusBadGateway, aovivo.Mensagem(err, g))
			return
		}
		g.SemCGI = true
	}
	if err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	g.Canais, g.Modelo = info.Canais, info.Modelo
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
		st, msg := mensagemCofre(err)
		erroJSON(w, st, msg)
		return
	}
	if id != "" {
		s.grav.gerente.Esquecer(id)
	}
	s.avisar()
	escreverJSON(w, http.StatusOK, map[string]any{"gravador": publico(g), "info": info})
}

// conferirRTSP confere o login abrindo (e fechando) o vídeo da câmera 1:
// uma tentativa só. Os canais ganham nomes genéricos.
func conferirRTSP(ctx context.Context, g cofre.Gravador, qtd int) (*aparelho.Info, error) {
	s, err := rtsp.Conectar(ctx, rtsp.Opcoes{
		Host: g.Endereco, Porta: g.PortaVideo(), TLS: g.Seguro, Caminho: "/cam/realmonitor?channel=1&subtype=0",
		Usuario: g.Usuario, Senha: g.Senha,
	})
	switch {
	case errors.Is(err, rtsp.ErrNaoAchado), errors.Is(err, rtsp.ErrSemVideo):
		// A câmera 1 pode estar vazia; o login passou, e é o que importa aqui.
	case err != nil:
		return nil, err
	default:
		s.Fechar()
	}
	info := &aparelho.Info{Avisos: []string{
		"O gravador não libera a API (CGI) para esse usuário: o ao vivo e a reprodução por período funcionam (RTSP); a busca e o download de gravações, o PTZ, a foto e os nomes das câmeras não.",
	}}
	for i := 1; i <= qtd; i++ {
		info.Canais = append(info.Canais, cofre.Canal{Numero: i, Nome: fmt.Sprintf("Câmera %d", i)})
	}
	return info, nil
}

func (s *servidor) handleDescadastrar(w http.ResponseWriter, r *http.Request) {
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	id := r.PathValue("id")
	for _, gr := range s.grav.gerente.Gravacoes() {
		if gr.Chave.Gravador == id {
			s.pararGravacao(gr.ID)
		}
	}
	err := c.Alterar(func(d *cofre.Dados) error {
		for i := range d.Gravadores {
			if d.Gravadores[i].ID == id {
				d.Gravadores = append(d.Gravadores[:i], d.Gravadores[i+1:]...)
				return nil
			}
		}
		return cofre.ErrNaoAchado
	})
	if err != nil {
		if errors.Is(err, cofre.ErrNaoAchado) {
			erroJSON(w, http.StatusNotFound, "gravador não encontrado")
			return
		}
		st, msg := mensagemCofre(err)
		erroJSON(w, st, msg)
		return
	}
	s.grav.gerente.Esquecer(id)
	s.avisar()
	w.WriteHeader(http.StatusNoContent)
}

// pegarGravador devolve o cadastro do {id} da rota (ou responde o erro).
func (s *servidor) pegarGravador(w http.ResponseWriter, r *http.Request) (cofre.Gravador, bool) {
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return cofre.Gravador{}, false
	}
	g, err := c.Gravador(r.PathValue("id"))
	if err != nil {
		erroJSON(w, http.StatusNotFound, "gravador não encontrado")
		return cofre.Gravador{}, false
	}
	return g, true
}

func canalValido(g cofre.Gravador, canal int) bool {
	for _, c := range g.Canais {
		if c.Numero == canal {
			return true
		}
	}
	return false
}

func (s *servidor) handleFoto(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravador(w, r)
	if !ok {
		return
	}
	canal, err := strconv.Atoi(r.PathValue("canal"))
	if err != nil || !canalValido(g, canal) {
		erroJSON(w, http.StatusBadRequest, "canal inválido")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	b, err := s.fotoCamera(ctx, g, canal)
	if err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Has("baixar") {
		nome := fmt.Sprintf("%s-c%d-%s.jpg", nomeArquivo(g.Nome), canal, time.Now().Format("20060102-150405"))
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+nome)
	}
	w.Write(b)
}

func (s *servidor) handleRelogio(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravador(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	rel, desl, err := s.relogio(ctx, g)
	if err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{"relogio": rel, "deslocamentoMs": desl.Milliseconds()})
}

// handleDetalhes relê a identificação do aparelho ao vivo, guarda no cofre e
// devolve. Se o aparelho não responder, devolve o que está guardado (quando
// há) com "atualizado":false, para a tela ainda mostrar algo.
func (s *servidor) handleDetalhes(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravador(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	d, err := s.detalhesAparelho(ctx, g)
	if err != nil {
		if g.Detalhes != nil {
			escreverJSON(w, http.StatusOK, map[string]any{"detalhes": g.Detalhes, "atualizado": false,
				"aviso": "Mostrando os dados guardados: " + mensagemAparelho(err, g)})
			return
		}
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	d.AtualizadoEm = time.Now()
	// Guarda no cofre. Se a gravação falhar, a resposta ainda vai (com o que
	// foi lido); o cofre só não memoriza desta vez.
	if c := s.grav.aberto(); c != nil {
		if err := c.Alterar(func(dd *cofre.Dados) error {
			for i := range dd.Gravadores {
				if dd.Gravadores[i].ID == g.ID {
					dd.Gravadores[i].Detalhes = d
					return nil
				}
			}
			return nil
		}); err != nil {
			s.log.Printf("detalhes %s: não guardou no cofre: %v", g.Endereco, err)
		} else {
			s.avisar()
		}
	}
	escreverJSON(w, http.StatusOK, map[string]any{"detalhes": d, "atualizado": true})
}

func (s *servidor) handlePTZ(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravador(w, r)
	if !ok {
		return
	}
	var p struct {
		Canal      int    `json:"canal"`
		Codigo     string `json:"codigo"`
		Iniciar    bool   `json:"iniciar"`
		Velocidade int    `json:"velocidade"`
	}
	if !lerJSON(w, r, &p) {
		return
	}
	if !canalValido(g, p.Canal) {
		erroJSON(w, http.StatusBadRequest, "canal inválido")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.ptz(ctx, g, p.Canal, p.Codigo, p.Iniciar, p.Velocidade); err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// horaTela lê a hora mandada pela tela ("2026-12-14T10:00" ou com segundos),
// que é a hora do gravador, sem fuso.
func horaTela(v string) (time.Time, error) {
	for _, f := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", time.RFC3339} {
		if t, err := time.Parse(f, v); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC), nil
		}
	}
	return time.Time{}, fmt.Errorf("hora inválida: %q", v)
}

func (s *servidor) handleBusca(w http.ResponseWriter, r *http.Request) {
	s.responderBusca(w, r, false)
}

// handleAlertas busca só as gravações que um alarme disparou (movimento,
// obstrução, perda etc.). Só nos gravadores Intelbras (API HTTP).
func (s *servidor) handleAlertas(w http.ResponseWriter, r *http.Request) {
	s.responderBusca(w, r, true)
}

func (s *servidor) responderBusca(w http.ResponseWriter, r *http.Request, soEventos bool) {
	g, ok := s.pegarGravador(w, r)
	if !ok {
		return
	}
	if soEventos && (g.EhONVIF() || g.SemCGI) {
		erroJSON(w, http.StatusBadRequest, "alertas gravados só nos gravadores Intelbras (API HTTP)")
		return
	}
	q := r.URL.Query()
	canal, err := strconv.Atoi(q.Get("canal"))
	if err != nil || !canalValido(g, canal) {
		erroJSON(w, http.StatusBadRequest, "canal inválido")
		return
	}
	de, err1 := horaTela(q.Get("de"))
	ate, err2 := horaTela(q.Get("ate"))
	if err1 != nil || err2 != nil || !ate.After(de) {
		erroJSON(w, http.StatusBadRequest, "informe o início e o fim da busca (o fim depois do início)")
		return
	}
	if ate.Sub(de) > 31*24*time.Hour {
		erroJSON(w, http.StatusBadRequest, "busque no máximo 31 dias de cada vez")
		return
	}
	limite := 60 * time.Second
	if g.EhONVIF() {
		limite = 4 * time.Minute // a busca pelo ONVIF pode demorar
	}
	ctx, cancel := context.WithTimeout(r.Context(), limite)
	defer cancel()
	var trechos []aparelho.Trecho
	switch {
	case soEventos:
		trechos, err = aparelho.Novo(g).BuscarAlertas(ctx, canal, de, ate)
	case g.EhONVIF():
		trechos, err = s.buscarONVIF(ctx, g, canal, de, ate)
	default:
		trechos, err = aparelho.Novo(g).Buscar(ctx, canal, de, ate)
	}
	if err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	if trechos == nil {
		trechos = []aparelho.Trecho{}
	}
	escreverJSON(w, http.StatusOK, map[string]any{"trechos": trechos})
}

// nomeArquivo deixa só letras, números, "-" e "_" (para nomes de arquivo).
func nomeArquivo(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= 60 {
			break
		}
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r) // acentos ficam: "Portão", não "Porto"
			n++
		case r == ' ' || r == '.':
			b.WriteRune('-')
			n++
		}
	}
	if b.Len() == 0 {
		return "gravador"
	}
	return b.String()
}

// handleBaixarTrecho baixa uma gravação do aparelho para a lista de
// arquivos da tela: dali ela é lida, convertida e assistida como qualquer .dav.
func (s *servidor) handleBaixarTrecho(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravadorAPI(w, r)
	if !ok {
		return
	}
	var t aparelho.Trecho
	if !lerJSON(w, r, &t) {
		return
	}
	if !canalValido(g, t.Canal) || t.Caminho == "" {
		erroJSON(w, http.StatusBadRequest, "trecho inválido")
		return
	}
	nome := fmt.Sprintf("%s-c%d-%s.dav", nomeArquivo(g.Nome), t.Canal, t.Inicio.Format("20060102-150405"))
	dir := filepath.Join(s.pasta, "baixados", aleatorio(8))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		erroJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	destino := filepath.Join(dir, nome)
	ctx, cancel := context.WithCancel(s.ctx)
	a := &arquivo{ID: aleatorio(8), Nome: nome, Tamanho: t.Tamanho, Estado: Baixando, caminho: destino,
		enviado: true, cancelar: cancel}
	a.saidaDir = filepath.Join(s.pasta, "saidas", a.ID)
	s.mu.Lock()
	s.arquivos[a.ID] = a
	s.ordem = append(s.ordem, a.ID)
	s.ocupados++
	s.mu.Unlock()
	s.avisar()

	s.trabalhos.Add(1)
	go func() {
		defer s.trabalhos.Done()
		defer cancel()
		f, err := os.OpenFile(destino, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		var n int64
		if err == nil {
			n, err = aparelho.Novo(g).Baixar(ctx, t.Caminho, f, func(lidos int64) {
				s.mu.Lock()
				if a.Tamanho > 0 {
					a.Progresso = min(float64(lidos)/float64(a.Tamanho), 1)
				}
				s.mu.Unlock()
				s.avisar()
			})
			if e := f.Close(); err == nil {
				err = e
			}
		}
		if err == nil && n == 0 {
			err = errors.New("o gravador mandou um arquivo vazio")
		}
		s.usar(-1)
		s.mu.Lock()
		a.cancelar = nil
		a.Progresso = 0
		if err != nil {
			a.Estado = ComErro
			if errors.Is(err, context.Canceled) {
				a.Erro = "download cancelado"
			} else {
				a.Erro = "falha ao baixar: " + mensagemAparelho(err, g)
			}
			s.mu.Unlock()
			s.avisar()
			return
		}
		a.Tamanho, a.Estado = n, Lendo
		s.mu.Unlock()
		s.avisar()
		s.trabalhos.Add(1)
		s.lerInfo(a)
	}()
	escreverJSON(w, http.StatusAccepted, map[string]string{"id": a.ID})
}

// handleFluxo abre a saída de vídeo de uma aba: mensagens binárias
// [quadro u32][tipo u8][tamanho u32][dados], até a aba fechar.
func (s *servidor) handleFluxo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("fluxo")
	if len(id) < 16 || len(id) > 64 {
		erroJSON(w, http.StatusBadRequest, "identificador de fluxo inválido")
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		erroJSON(w, http.StatusInternalServerError, "sem suporte a fluxo")
		return
	}
	p := s.grav
	f := p.gerente.NovoFluxo()
	p.mu.Lock()
	if velho := p.fluxos[id]; velho != nil {
		velho.Fechar()
	}
	p.fluxos[id] = f
	p.mu.Unlock()
	s.usar(1)
	defer func() {
		p.mu.Lock()
		if p.fluxos[id] == f {
			delete(p.fluxos, id)
		}
		p.mu.Unlock()
		s.usar(-1)
	}()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	fl.Flush()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	pararAo := context.AfterFunc(s.ctx, cancel)
	defer pararAo()
	f.Transmitir(ctx, w, fl.Flush)
}

func (s *servidor) pegarFluxo(w http.ResponseWriter, r *http.Request) *aovivo.Fluxo {
	s.grav.mu.Lock()
	f := s.grav.fluxos[r.PathValue("fluxo")]
	s.grav.mu.Unlock()
	if f == nil {
		erroJSON(w, http.StatusNotFound, "fluxo de vídeo não aberto")
	}
	return f
}

func (s *servidor) handleAssistir(w http.ResponseWriter, r *http.Request) {
	f := s.pegarFluxo(w, r)
	if f == nil {
		return
	}
	var p struct {
		Quadro   uint32 `json:"quadro"`
		Gravador string `json:"gravador"`
		Canal    int    `json:"canal"`
		Extra    bool   `json:"extra"`
		De       string `json:"de"`
		Ate      string `json:"ate"`
	}
	if !lerJSON(w, r, &p) {
		return
	}
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	g, err := c.Gravador(p.Gravador)
	if err != nil || !canalValido(g, p.Canal) {
		erroJSON(w, http.StatusBadRequest, "gravador ou canal inválido")
		return
	}
	ch := aovivo.Chave{Gravador: g.ID, Canal: p.Canal, Extra: p.Extra}
	if p.De != "" {
		de, err1 := horaTela(p.De)
		ate, err2 := horaTela(p.Ate)
		if err1 != nil || err2 != nil || !ate.After(de) {
			erroJSON(w, http.StatusBadRequest, "trecho inválido")
			return
		}
		ch.De, ch.Ate, ch.Extra = de, ate, false
	}
	if err := f.Assistir(p.Quadro, ch); err != nil {
		erroJSON(w, http.StatusConflict, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) handlePararQuadro(w http.ResponseWriter, r *http.Request) {
	f := s.pegarFluxo(w, r)
	if f == nil {
		return
	}
	var p struct {
		Quadro uint32 `json:"quadro"`
	}
	if !lerJSON(w, r, &p) {
		return
	}
	f.Parar(p.Quadro)
	w.WriteHeader(http.StatusNoContent)
}

// handleGravar começa a gravar uma câmera ao vivo num MP4 na pasta de
// gravações (que fica depois de fechar a tela).
func (s *servidor) handleGravar(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Gravador string `json:"gravador"`
		Canal    int    `json:"canal"`
	}
	if !lerJSON(w, r, &p) {
		return
	}
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	g, err := c.Gravador(p.Gravador)
	if err != nil || !canalValido(g, p.Canal) {
		erroJSON(w, http.StatusBadRequest, "gravador ou canal inválido")
		return
	}
	for _, gr := range s.grav.gerente.Gravacoes() {
		if gr.Chave.Gravador == g.ID && gr.Chave.Canal == p.Canal {
			erroJSON(w, http.StatusConflict, "essa câmera já está sendo gravada")
			return
		}
	}
	nome := fmt.Sprintf("%s-c%d-%s.mp4", nomeArquivo(g.Nome), p.Canal, time.Now().Format("20060102-150405"))
	gr, err := s.grav.gerente.Gravar(aovivo.Chave{Gravador: g.ID, Canal: p.Canal}, filepath.Join(s.grav.pastaGrav, nome))
	if err != nil {
		erroJSON(w, http.StatusInternalServerError, "não foi possível começar a gravar: "+err.Error())
		return
	}
	s.usar(1)
	s.avisar()
	escreverJSON(w, http.StatusCreated, map[string]string{"id": gr.ID, "destino": gr.Destino})
}

// pararGravacao encerra e guarda o resultado na lista de terminadas.
func (s *servidor) pararGravacao(id string) (gravacaoPublica, bool) {
	var achada *aovivo.Gravacao
	for _, gr := range s.grav.gerente.Gravacoes() {
		if gr.ID == id {
			achada = gr
		}
	}
	if achada == nil {
		return gravacaoPublica{}, false
	}
	q, _, motivo := achada.Estado()
	pub := gravacaoPublica{ID: id, Gravador: achada.Chave.Gravador, Canal: achada.Chave.Canal, Destino: achada.Destino,
		Inicio: achada.Inicio, Quadros: q, Parada: true, Motivo: motivo, Terminada: true}
	res, err := s.grav.gerente.PararGravacao(id)
	s.usar(-1)
	if err != nil {
		pub.Erro = err.Error()
	} else {
		pub.Quadros, pub.DuracaoMs = res.Quadros, res.DuracaoMs
	}
	s.grav.mu.Lock()
	s.grav.terminadas = append(s.grav.terminadas, pub)
	s.grav.mu.Unlock()
	s.avisar()
	return pub, true
}

func (s *servidor) handlePararGravacao(w http.ResponseWriter, r *http.Request) {
	pub, ok := s.pararGravacao(r.PathValue("id"))
	if !ok {
		erroJSON(w, http.StatusNotFound, "essa gravação não está em curso")
		return
	}
	escreverJSON(w, http.StatusOK, pub)
}

// handleEsquecerGravacao tira uma gravação terminada da lista (o arquivo fica).
func (s *servidor) handleEsquecerGravacao(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.grav.mu.Lock()
	for i, t := range s.grav.terminadas {
		if t.ID == id {
			s.grav.terminadas = append(s.grav.terminadas[:i], s.grav.terminadas[i+1:]...)
			break
		}
	}
	s.grav.mu.Unlock()
	s.avisar()
	w.WriteHeader(http.StatusNoContent)
}

// pastaGravacoesPadrao: ~/Vídeos/visor (ou ~/Videos, ou ~/visor).
func pastaGravacoesPadrao() string {
	casa, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "visor-gravacoes")
	}
	if d := os.Getenv("XDG_VIDEOS_DIR"); d != "" {
		return filepath.Join(d, "visor")
	}
	for _, v := range []string{"Vídeos", "Videos"} {
		if st, err := os.Stat(filepath.Join(casa, v)); err == nil && st.IsDir() {
			return filepath.Join(casa, v, "visor")
		}
	}
	return filepath.Join(casa, "visor")
}
