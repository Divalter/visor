package tela

// Configuração do gravador pela tela (ADR 0008): um gravador por vez; ler,
// guardar cópia, gravar só o que mudou, conferir lendo de novo.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"visor/internal/aparelho"
	"visor/internal/cofre"
)

func (s *servidor) rotasConfig(m *http.ServeMux) {
	m.HandleFunc("GET /api/gravadores/{id}/config", s.handleLerConfig)
	m.HandleFunc("POST /api/gravadores/{id}/config", s.handleGravarConfig)
	m.HandleFunc("GET /api/gravadores/{id}/caps/{canal}", s.handleCaps)
	m.HandleFunc("POST /api/gravadores/{id}/hora", s.handleAcertarHora)
	m.HandleFunc("POST /api/gravadores/{id}/reiniciar", s.handleReiniciar)
}

// semSegredos troca o valor das senhas por "" (e diz quais eram).
func semSegredos(c map[string]string) (map[string]string, []string) {
	out := make(map[string]string, len(c))
	var segredos []string
	for k, v := range c {
		if aparelho.EhSegredo(k) {
			out[k] = ""
			segredos = append(segredos, k)
			continue
		}
		out[k] = v
	}
	sort.Strings(segredos)
	return out, segredos
}

func (s *servidor) handleLerConfig(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravadorAPI(w, r)
	if !ok {
		return
	}
	if g.SemCGI {
		erroJSON(w, http.StatusConflict, "este gravador só libera o vídeo (sem API): não dá para configurar por aqui")
		return
	}
	grupos := strings.Split(r.URL.Query().Get("grupos"), ",")
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	a := aparelho.Novo(g)
	configs := map[string]map[string]string{}
	erros := map[string]string{}
	var segredos []string
	for _, gr := range grupos {
		if !aparelho.GrupoPermitido(gr) {
			erroJSON(w, http.StatusBadRequest, "grupo de configuração não permitido: "+gr)
			return
		}
		c, err := a.LerConfig(ctx, gr)
		if err != nil {
			erros[gr] = mensagemAparelho(err, g)
			continue
		}
		var sg []string
		configs[gr], sg = semSegredos(c)
		segredos = append(segredos, sg...)
	}
	escreverJSON(w, http.StatusOK, map[string]any{"configs": configs, "erros": erros, "segredos": segredos})
}

func (s *servidor) handleCaps(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravadorAPI(w, r)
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
	c, err := aparelho.Novo(g).CapsCodificacao(ctx, canal)
	if err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	escreverJSON(w, http.StatusOK, c)
}

// arriscada diz se mudar a chave pode cortar o acesso ao gravador ou
// expô-lo: pede confirmação reforçada.
func arriscada(k string) bool {
	switch aparelho.GrupoDe(k) {
	case "Network":
		return k != "Network.Hostname" && k != "Network.Domain"
	case "RTSP", "UPnP", "DDNS", "SSHD", "UserGlobal":
		return true
	}
	return false
}

var chaveIP = regexp.MustCompile(`^Network\.([A-Za-z0-9_]+)\.IPAddress$`)

// Mudanca é uma chave que muda: antes → depois.
type Mudanca struct {
	Chave  string `json:"chave"`
	Antes  string `json:"antes"`
	Depois string `json:"depois"`
}

// handleGravarConfig grava as mudanças pedidas. Regras (ADR 0008):
//   - só grupos da lista e só chaves que o aparelho já tem;
//   - senhas não se gravam por aqui;
//   - lê antes e guarda cópia; grava só o que mudou; lê de novo e confere;
//   - rede e protocolos exigem confirmarRisco.
func (s *servidor) handleGravarConfig(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravadorAPI(w, r)
	if !ok {
		return
	}
	if g.SemCGI {
		erroJSON(w, http.StatusConflict, "este gravador só libera o vídeo (sem API): não dá para configurar por aqui")
		return
	}
	var p struct {
		Mudancas       map[string]string `json:"mudancas"`
		Confirmado     bool              `json:"confirmado"`
		ConfirmarRisco bool              `json:"confirmarRisco"`
	}
	if !lerJSON(w, r, &p) {
		return
	}
	if !p.Confirmado {
		erroJSON(w, http.StatusBadRequest, "confirme a alteração")
		return
	}
	grupos := map[string]bool{}
	for k := range p.Mudancas {
		if !aparelho.GrupoPermitido(aparelho.GrupoDe(k)) {
			erroJSON(w, http.StatusBadRequest, "chave não permitida: "+k)
			return
		}
		if aparelho.EhSegredo(k) {
			erroJSON(w, http.StatusBadRequest, "senhas não são alteradas por aqui: "+k)
			return
		}
		grupos[aparelho.GrupoDe(k)] = true
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	a := aparelho.Novo(g)

	// Lê o estado atual de cada grupo envolvido.
	antes := map[string]string{}
	nomes := make([]string, 0, len(grupos))
	for gr := range grupos {
		nomes = append(nomes, gr)
		c, err := a.LerConfig(ctx, gr)
		if err != nil {
			erroJSON(w, http.StatusBadGateway, "lendo "+gr+": "+mensagemAparelho(err, g))
			return
		}
		for k, v := range c {
			antes[k] = v
		}
	}
	sort.Strings(nomes)
	var mudancas []Mudanca
	gravar := map[string]string{}
	risco := false
	novoIP := ""
	for k, v := range p.Mudancas {
		atual, existe := antes[k]
		if !existe {
			erroJSON(w, http.StatusBadRequest, "o gravador não tem a configuração "+k)
			return
		}
		if atual == v {
			continue
		}
		gravar[k] = v
		mudancas = append(mudancas, Mudanca{Chave: k, Antes: atual, Depois: v})
		risco = risco || arriscada(k)
		if chaveIP.MatchString(k) && atual == g.Endereco {
			novoIP = v
		}
	}
	sort.Slice(mudancas, func(i, j int) bool { return mudancas[i].Chave < mudancas[j].Chave })
	if len(gravar) == 0 {
		escreverJSON(w, http.StatusOK, map[string]any{"mudancas": []Mudanca{}, "conferido": true})
		return
	}
	if risco && !p.ConfirmarRisco {
		escreverJSON(w, http.StatusConflict, map[string]any{"risco": true, "mudancas": mudancas,
			"error": "Essas mudanças (rede ou protocolos) podem tirar o gravador do ar ou expô-lo. Confirme de novo para gravar."})
		return
	}

	copia, err := s.guardarCopia(g, nomes, antes)
	if err != nil {
		erroJSON(w, http.StatusInternalServerError, "não foi possível guardar a cópia da configuração atual: "+err.Error())
		return
	}
	if err := a.GravarConfig(ctx, gravar); err != nil {
		escreverJSON(w, http.StatusBadGateway, map[string]any{"copia": copia,
			"error": "o gravador não aceitou a mudança (nada foi gravado, ou só parte; confira lendo de novo): " + mensagemAparelho(err, g)})
		return
	}
	s.log.Printf("configuração de %s (%s): %d chaves gravadas; cópia em %s", g.Nome, g.Endereco, len(gravar), copia)

	// Confere: lê de novo (no IP novo, se ele mudou).
	var avisos []string
	conferir := g
	if novoIP != "" {
		conferir.Endereco = novoIP
	}
	depois, err := lerDeNovo(ctx, conferir, nomes, novoIP != "")
	divergencias := []Mudanca{}
	conferido := err == nil
	if err != nil {
		if novoIP != "" {
			avisos = append(avisos, fmt.Sprintf("O gravador não respondeu no IP novo (%s). Confira no local; o cadastro continua com o IP antigo.", novoIP))
		} else {
			avisos = append(avisos, "Gravado, mas não deu para conferir lendo de novo: "+mensagemAparelho(err, g))
		}
	} else {
		for _, m := range mudancas {
			if d := depois[m.Chave]; d != m.Depois {
				divergencias = append(divergencias, Mudanca{Chave: m.Chave, Antes: m.Depois, Depois: d})
			}
		}
		if len(divergencias) > 0 {
			avisos = append(avisos, "O gravador aceitou, mas alguns valores ficaram diferentes do pedido (ele pode ter ajustado ao que a câmera suporta).")
		}
	}

	// O cadastro acompanha: nomes das câmeras, IP e porta RTSP.
	s.atualizarCadastro(g.ID, gravar, novoIP, conferido)
	escreverJSON(w, http.StatusOK, map[string]any{"mudancas": mudancas, "conferido": conferido && len(divergencias) == 0,
		"divergencias": divergencias, "avisos": avisos, "copia": copia})
}

// lerDeNovo lê os grupos; com IP novo, tenta por até 40 s (o aparelho
// pode demorar a subir a rede).
func lerDeNovo(ctx context.Context, g cofre.Gravador, grupos []string, esperar bool) (map[string]string, error) {
	limite := time.Now()
	if esperar {
		limite = limite.Add(40 * time.Second)
	}
	for {
		out := map[string]string{}
		var err error
		a := aparelho.Novo(g)
		for _, gr := range grupos {
			var c map[string]string
			if c, err = a.LerConfig(ctx, gr); err != nil {
				break
			}
			for k, v := range c {
				out[k] = v
			}
		}
		if err == nil {
			return out, nil
		}
		// Senha recusada não se repete (bloquearia o usuário).
		if !esperar || time.Now().After(limite) || errors.Is(err, aparelho.ErrSemAutoridade) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

var chaveTitulo = regexp.MustCompile(`^ChannelTitle\[([0-9]+)\]\.Name$`)

func (s *servidor) atualizarCadastro(id string, gravado map[string]string, novoIP string, conferido bool) {
	c := s.grav.aberto()
	if c == nil {
		return
	}
	mudouRede := false
	c.Alterar(func(d *cofre.Dados) error {
		for i := range d.Gravadores {
			gv := &d.Gravadores[i]
			if gv.ID != id {
				continue
			}
			for k, v := range gravado {
				if m := chaveTitulo.FindStringSubmatch(k); m != nil {
					n, _ := strconv.Atoi(m[1])
					for j := range gv.Canais {
						if gv.Canais[j].Numero == n+1 {
							gv.Canais[j].Nome = strings.Join(strings.Fields(strings.ReplaceAll(v, "|", " ")), " ")
						}
					}
				}
				// No modo seguro o cadastro guarda a porta do RTSP sobre TLS,
				// que não é a RTSP.Port.
				if k == "RTSP.Port" && !gv.Seguro {
					if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
						gv.PortaRTSP, mudouRede = p, true
					}
				}
			}
			if novoIP != "" && conferido {
				gv.Endereco, mudouRede = novoIP, true
			}
		}
		return nil
	})
	if mudouRede {
		s.grav.gerente.Esquecer(id)
	}
	s.avisar()
}

// guardarCopia grava a configuração lida antes da mudança (sem senhas) em
// <pasta do cofre>/copias/<gravador>/, só para o usuário.
func (s *servidor) guardarCopia(g cofre.Gravador, grupos []string, antes map[string]string) (string, error) {
	dir := filepath.Join(filepath.Dir(s.grav.caminhoCofre), "copias", g.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	chaves := make([]string, 0, len(antes))
	for k := range antes {
		chaves = append(chaves, k)
	}
	sort.Strings(chaves)
	var b strings.Builder
	fmt.Fprintf(&b, "# visor: configuração de %q (%s) antes da mudança, %s\n# grupos: %s\n",
		g.Nome, g.Endereco, time.Now().Format("2006-01-02 15:04:05"), strings.Join(grupos, ", "))
	for _, k := range chaves {
		v := antes[k]
		if aparelho.EhSegredo(k) {
			v = "(senha omitida)"
		}
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	nome := filepath.Join(dir, time.Now().Format("20060102-150405.000")+"-"+strings.Join(grupos, "-")+".txt")
	return nome, os.WriteFile(nome, []byte(b.String()), 0o600)
}

func (s *servidor) handleAcertarHora(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravadorAPI(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	a := aparelho.Novo(g)
	agora := time.Now()
	parede := time.Date(agora.Year(), agora.Month(), agora.Day(), agora.Hour(), agora.Minute(), agora.Second(), 0, time.UTC)
	if err := a.AcertarHora(ctx, parede); err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	rel, desl, err := a.Relogio(ctx)
	if err != nil {
		escreverJSON(w, http.StatusOK, map[string]any{"aviso": "Hora gravada, mas não deu para conferir."})
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{"relogio": rel, "deslocamentoMs": desl.Milliseconds()})
}

func (s *servidor) handleReiniciar(w http.ResponseWriter, r *http.Request) {
	g, ok := s.pegarGravadorAPI(w, r)
	if !ok {
		return
	}
	var p struct {
		Confirmado bool `json:"confirmado"`
	}
	if !lerJSON(w, r, &p) {
		return
	}
	if !p.Confirmado {
		erroJSON(w, http.StatusBadRequest, "confirme o reinício")
		return
	}
	for _, gr := range s.grav.gerente.Gravacoes() {
		if gr.Chave.Gravador == g.ID {
			s.pararGravacao(gr.ID)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := aparelho.Novo(g).Reiniciar(ctx); err != nil {
		erroJSON(w, http.StatusBadGateway, mensagemAparelho(err, g))
		return
	}
	s.log.Printf("reinício pedido a %s (%s)", g.Nome, g.Endereco)
	s.grav.gerente.Esquecer(g.ID)
	w.WriteHeader(http.StatusNoContent)
}
