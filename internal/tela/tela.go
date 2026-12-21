// Package tela serve a tela local do Visor: um servidor HTTP só em
// 127.0.0.1, com a interface embutida no binário (ADR 0004).
package tela

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"visor/internal/aovivo"
	"visor/internal/cofre"
	"visor/internal/converter"
	"visor/internal/dhav"
)

//go:embed all:dist
var dist embed.FS

const nomeCookie = "visor_sessao"

// Opcoes da tela.
type Opcoes struct {
	Endereco string        // "127.0.0.1:0" se vazio
	Arquivos []string      // .dav abertos pela linha de comando
	Ocioso   time.Duration // desliga depois desse tempo sem uso (0 = 30 min)
	// Cofre é o arquivo dos gravadores cadastrados ("" = o padrão).
	Cofre string
	// PastaGravacoes recebe os trechos gravados ao vivo ("" = ~/Vídeos/visor).
	PastaGravacoes string
	// CofreAberto, se definido, é um cofre já destrancado para a tela usar de
	// cara (modo demonstração): entra direto no app, sem pedir a senha-mestra.
	CofreAberto *cofre.Cofre
	// RedesLocais, se definido, substitui as redes deste computador mostradas
	// na tela (modo demonstração: nada da rede real aparece).
	RedesLocais []string
	Pronto      func(url string)
	Log         io.Writer
}

// Estados de um arquivo na tela.
const (
	Baixando    = "baixando" // vindo do gravador
	Lendo       = "lendo"
	Pronto      = "pronto"
	Convertendo = "convertendo"
	Convertido  = "convertido"
	ComErro     = "erro"
)

type arquivo struct {
	ID        string               `json:"id"`
	Nome      string               `json:"nome"`
	Tamanho   int64                `json:"tamanho"`
	Estado    string               `json:"estado"`
	Progresso float64              `json:"progresso"`
	Info      *dhav.Info           `json:"info,omitempty"`
	Resultado *converter.Resultado `json:"resultado,omitempty"`
	Erro      string               `json:"erro,omitempty"`

	caminho  string
	enviado  bool // cópia na pasta temporária (apagar ao sair)
	saidaDir string
	cancelar context.CancelFunc
}

type servidor struct {
	mu        sync.Mutex
	arquivos  map[string]*arquivo
	ordem     []string
	pasta     string
	host      string
	entrada   string // token de uso único da URL inicial
	sessao    string // valor do cookie
	ouvintes  map[chan struct{}]bool
	ultimoUso time.Time
	ocupados  int // conexões de eventos abertas e conversões em andamento
	encerrar  context.CancelFunc
	log       *log.Logger
	assets    fs.FS
	trabalhos sync.WaitGroup
	ctx       context.Context
	grav      *parteGravadores
	redes     []string // redes fixas a mostrar (modo demo); nil = as reais
	varre     varredura
	importa   importacao
}

func aleatorio(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Servir sobe a tela e bloqueia até ela ser encerrada (pela própria tela,
// por ociosidade ou pelo ctx). A pasta temporária é apagada no fim.
func Servir(ctx context.Context, op Opcoes) error {
	if op.Endereco == "" {
		op.Endereco = "127.0.0.1:0"
	}
	if op.Ocioso == 0 {
		op.Ocioso = 30 * time.Minute
	}
	if op.Log == nil {
		op.Log = os.Stderr
	}
	host, _, err := net.SplitHostPort(op.Endereco)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("a tela só pode escutar no próprio computador (127.0.0.1), não em %q", host)
	}
	ln, err := net.Listen("tcp", op.Endereco)
	if err != nil {
		return err
	}
	pasta, err := os.MkdirTemp("", "visor-tela-")
	if err != nil {
		ln.Close()
		return err
	}
	defer os.RemoveAll(pasta)

	lg := log.New(op.Log, "", log.LstdFlags)
	if op.Cofre == "" {
		if op.Cofre, err = cofre.CaminhoPadrao(); err != nil {
			ln.Close()
			return err
		}
		if mudou, err := migrarPasta(filepath.Dir(op.Cofre)); err != nil {
			lg.Printf("não foi possível mudar a pasta do cofre de %s para %s: %v", nomeAntigo, filepath.Dir(op.Cofre), err)
		} else if mudou {
			lg.Printf("cofre movido da pasta antiga (%s) para %s", nomeAntigo, filepath.Dir(op.Cofre))
		}
	}
	if op.PastaGravacoes == "" {
		op.PastaGravacoes = pastaGravacoesPadrao()
		if mudou, err := migrarPasta(op.PastaGravacoes); err != nil {
			lg.Printf("não foi possível mudar a pasta das gravações para %s: %v", op.PastaGravacoes, err)
		} else if mudou {
			lg.Printf("gravações movidas da pasta antiga (%s) para %s", nomeAntigo, op.PastaGravacoes)
		}
	}
	if abs, err := filepath.Abs(op.PastaGravacoes); err == nil {
		op.PastaGravacoes = abs
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	assets, _ := fs.Sub(dist, "dist")
	s := &servidor{
		arquivos: map[string]*arquivo{}, pasta: pasta, host: ln.Addr().String(),
		entrada: aleatorio(32), sessao: aleatorio(32), ouvintes: map[chan struct{}]bool{},
		ultimoUso: time.Now(), encerrar: cancel, log: log.New(op.Log, "", log.LstdFlags),
		assets: assets, ctx: ctx,
	}
	s.grav = &parteGravadores{caminhoCofre: op.Cofre, pastaGrav: op.PastaGravacoes, fluxos: map[string]*aovivo.Fluxo{}}
	if op.CofreAberto != nil {
		s.grav.cofre = op.CofreAberto // modo demo: já entra destrancado
	}
	s.redes = op.RedesLocais
	s.grav.gerente = aovivo.Novo(s.grav.resolver)
	s.grav.gerente.ONVIF = s.reproducaoONVIF
	defer s.grav.fechar()
	for _, c := range op.Arquivos {
		if err := s.adicionarLocal(c); err != nil {
			s.log.Printf("não abri %s: %v", c, err)
		}
	}

	srv := &http.Server{Handler: s.rotas(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		desligar, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		srv.Shutdown(desligar)
	}()
	go s.vigiarOcioso(ctx, op.Ocioso)
	go s.vigiarGravacoes(ctx)

	u := fmt.Sprintf("http://%s/?t=%s", s.host, s.entrada)
	if op.Pronto != nil {
		op.Pronto(u)
	}
	err = srv.Serve(ln)
	cancel()
	s.trabalhos.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *servidor) vigiarOcioso(ctx context.Context, limite time.Duration) {
	t := time.NewTicker(min(limite/4, time.Minute))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			parado := s.ocupados == 0 && time.Since(s.ultimoUso) > limite
			s.mu.Unlock()
			if parado {
				s.log.Printf("tela sem uso há %s: encerrando", limite)
				s.encerrar()
				return
			}
		}
	}
}

// vigiarGravacoes atualiza a tela a cada segundo enquanto há gravação (a
// contagem de quadros muda sem outro aviso).
func (s *servidor) vigiarGravacoes(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if len(s.grav.gerente.Gravacoes()) > 0 {
				s.avisar()
			}
		}
	}
}

func (s *servidor) usar(delta int) {
	s.mu.Lock()
	s.ultimoUso = time.Now()
	s.ocupados += delta
	s.mu.Unlock()
}

// avisar acorda quem está ouvindo os eventos.
func (s *servidor) avisar() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.ouvintes {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (s *servidor) rotas() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/estado", s.handleEstado)
	m.HandleFunc("GET /api/eventos", s.handleEventos)
	m.HandleFunc("POST /api/arquivos", s.handleEnviar)
	m.HandleFunc("POST /api/arquivos/{id}/converter", s.handleConverter)
	m.HandleFunc("POST /api/arquivos/{id}/cancelar", s.handleCancelar)
	m.HandleFunc("DELETE /api/arquivos/{id}", s.handleRemover)
	m.HandleFunc("GET /api/arquivos/{id}/saidas/{n}", s.handleSaida)
	m.HandleFunc("GET /api/arquivos/{id}/original", s.handleOriginal)
	m.HandleFunc("POST /api/encerrar", s.handleEncerrar)
	s.rotasGravadores(m)
	s.rotasConfig(m)
	s.rotasPainel(m)
	m.HandleFunc("GET /", s.handleTela)
	return s.protecao(m)
}

// protecao: só o próprio endereço, só com a sessão e, para mudanças, só
// com o cabeçalho que outra origem não consegue mandar sem pedir licença.
func (s *servidor) protecao(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; style-src 'self'; script-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if r.Host != s.host {
			http.Error(w, "endereço não permitido", http.StatusMisdirectedRequest)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+s.host {
			http.Error(w, "origem não permitida", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/" && r.URL.Query().Has("t") {
			s.entrar(w, r)
			return
		}
		c, err := r.Cookie(nomeCookie)
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.sessao)) != 1 {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, "Sessão inválida. Abra o endereço que o Visor mostrou no terminal.\n")
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Visor") != "1" {
			http.Error(w, "pedido sem o cabeçalho da tela", http.StatusForbidden)
			return
		}
		s.usar(0)
		next.ServeHTTP(w, r)
	})
}

// entrar troca o token de uso único da URL pelo cookie de sessão.
func (s *servidor) entrar(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	ok := s.entrada != "" && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(s.entrada)) == 1
	if ok {
		s.entrada = ""
	}
	s.mu.Unlock()
	if !ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "Este endereço já foi usado. Se a tela está aberta em outra aba, use aquela; se não, rode o Visor de novo.\n")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: nomeCookie, Value: s.sessao, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *servidor) handleTela(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if strings.HasPrefix(p, "api/") {
		erroJSON(w, http.StatusNotFound, "rota não encontrada")
		return
	}
	if p == "" {
		p = "index.html"
	}
	b, err := fs.ReadFile(s.assets, p)
	if err != nil {
		p = "index.html"
		b, err = fs.ReadFile(s.assets, p)
		if err != nil {
			http.Error(w, "a tela não foi compilada neste binário (rode scripts/build.sh)", http.StatusNotFound)
			return
		}
	}
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	http.ServeContent(w, r, p, time.Time{}, strings.NewReader(string(b)))
}

func escreverJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func erroJSON(w http.ResponseWriter, status int, msg string) {
	escreverJSON(w, status, map[string]string{"error": msg})
}

type estado struct {
	Arquivos       []*arquivo        `json:"arquivos"`
	Cofre          estadoCofre       `json:"cofre"`
	Gravadores     []gravadorPublico `json:"gravadores"`
	Gravacoes      []gravacaoPublica `json:"gravacoes"`
	PastaGravacoes string            `json:"pastaGravacoes"`
	Sistema        string            `json:"sistema"` // linux, windows…
}

func (s *servidor) foto() []byte {
	e := estado{Arquivos: []*arquivo{}, Sistema: runtime.GOOS}
	s.estadoGravadores(&e)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.ordem {
		e.Arquivos = append(e.Arquivos, s.arquivos[id])
	}
	b, _ := json.Marshal(e)
	return b
}

func (s *servidor) handleEstado(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(s.foto())
}

// handleEventos manda o estado inteiro a cada mudança (no máximo 4 vezes
// por segundo).
func (s *servidor) handleEventos(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		erroJSON(w, http.StatusInternalServerError, "sem suporte a eventos")
		return
	}
	c := make(chan struct{}, 1)
	s.mu.Lock()
	s.ouvintes[c] = true
	s.mu.Unlock()
	s.usar(1)
	defer func() {
		s.mu.Lock()
		delete(s.ouvintes, c)
		s.mu.Unlock()
		s.usar(-1)
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	manter := time.NewTicker(25 * time.Second)
	defer manter.Stop()
	for {
		fmt.Fprintf(w, "data: %s\n\n", s.foto())
		fl.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-manter.C:
		case <-c:
			time.Sleep(250 * time.Millisecond)
		}
	}
}

func (s *servidor) novo(nome, caminho string, tam int64, enviado bool) *arquivo {
	a := &arquivo{ID: aleatorio(8), Nome: nome, Tamanho: tam, Estado: Lendo, caminho: caminho, enviado: enviado}
	a.saidaDir = filepath.Join(s.pasta, "saidas", a.ID)
	s.mu.Lock()
	s.arquivos[a.ID] = a
	s.ordem = append(s.ordem, a.ID)
	s.mu.Unlock()
	s.trabalhos.Add(1)
	go s.lerInfo(a)
	return a
}

func (s *servidor) adicionarLocal(caminho string) error {
	st, err := os.Stat(caminho)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("não é um arquivo")
	}
	abs, err := filepath.Abs(caminho)
	if err != nil {
		return err
	}
	s.novo(filepath.Base(abs), abs, st.Size(), false)
	return nil
}

func (s *servidor) lerInfo(a *arquivo) {
	defer s.trabalhos.Done()
	f, err := os.Open(a.caminho)
	if err == nil {
		defer f.Close()
		var info *dhav.Info
		info, err = dhav.LerInfo(f, a.Tamanho, func(lidos int64) {
			s.mu.Lock()
			a.Progresso = float64(lidos) / float64(max(a.Tamanho, 1))
			s.mu.Unlock()
			s.avisar()
		})
		s.mu.Lock()
		a.Info = info
		s.mu.Unlock()
	}
	s.mu.Lock()
	a.Progresso = 0
	if err != nil {
		a.Estado, a.Erro = ComErro, mensagem(err)
	} else {
		a.Estado = Pronto
	}
	s.mu.Unlock()
	s.avisar()
}

func mensagem(err error) string {
	if errors.Is(err, dhav.ErrNaoEhDAV) || errors.Is(err, converter.ErrSemVideo) {
		return err.Error()
	}
	if errors.Is(err, context.Canceled) {
		return "conversão cancelada"
	}
	return "falha ao ler o arquivo: " + err.Error()
}

// handleEnviar recebe um .dav no corpo do pedido (sem multipart, para
// arquivos grandes irem direto para o disco).
func (s *servidor) handleEnviar(w http.ResponseWriter, r *http.Request) {
	nome := filepath.Base(filepath.Clean("/" + r.URL.Query().Get("nome")))
	if nome == "/" || nome == "." || nome == "" {
		erroJSON(w, http.StatusBadRequest, "nome do arquivo ausente")
		return
	}
	dir := filepath.Join(s.pasta, "enviados", aleatorio(8))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		erroJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	destino := filepath.Join(dir, nome)
	f, err := os.OpenFile(destino, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		erroJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	n, err := io.Copy(f, r.Body)
	if err2 := f.Close(); err == nil {
		err = err2
	}
	if err != nil {
		os.RemoveAll(dir)
		erroJSON(w, http.StatusBadRequest, "o envio do arquivo não terminou: "+err.Error())
		return
	}
	a := s.novo(nome, destino, n, true)
	s.avisar()
	escreverJSON(w, http.StatusCreated, map[string]string{"id": a.ID})
}

func (s *servidor) pegar(w http.ResponseWriter, r *http.Request) *arquivo {
	s.mu.Lock()
	a := s.arquivos[r.PathValue("id")]
	s.mu.Unlock()
	if a == nil {
		erroJSON(w, http.StatusNotFound, "arquivo não encontrado")
	}
	return a
}

func (s *servidor) handleConverter(w http.ResponseWriter, r *http.Request) {
	a := s.pegar(w, r)
	if a == nil {
		return
	}
	var pedido struct {
		Audio bool `json:"audio"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&pedido); err != nil {
			erroJSON(w, http.StatusBadRequest, "pedido inválido")
			return
		}
	}
	s.mu.Lock()
	if a.Estado != Pronto && a.Estado != Convertido && !(a.Estado == ComErro && a.Info != nil) {
		s.mu.Unlock()
		erroJSON(w, http.StatusConflict, "o arquivo não está pronto para converter")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	a.Estado, a.Progresso, a.Erro, a.Resultado, a.cancelar = Convertendo, 0, "", nil, cancel
	s.ocupados++
	s.mu.Unlock()
	s.avisar()

	s.trabalhos.Add(1)
	go func() {
		defer s.trabalhos.Done()
		defer cancel()
		defer s.usar(-1)
		os.RemoveAll(a.saidaDir)
		err := os.MkdirAll(a.saidaDir, 0o700)
		var res *converter.Resultado
		if err == nil {
			res, err = converter.Converter(ctx, a.caminho, converter.Opcoes{
				Pasta: a.saidaDir, Audio: pedido.Audio, Temp: s.pasta,
				Progresso: func(lidos, total int64) {
					s.mu.Lock()
					a.Progresso = float64(lidos) / float64(max(total, 1))
					s.mu.Unlock()
					s.avisar()
				},
			})
		}
		s.mu.Lock()
		a.cancelar = nil
		a.Progresso = 0
		a.Resultado = res
		if err != nil {
			a.Estado, a.Erro = ComErro, mensagem(err)
		} else {
			a.Estado = Convertido
		}
		s.mu.Unlock()
		s.avisar()
	}()
	escreverJSON(w, http.StatusAccepted, map[string]string{"estado": Convertendo})
}

func (s *servidor) handleCancelar(w http.ResponseWriter, r *http.Request) {
	a := s.pegar(w, r)
	if a == nil {
		return
	}
	s.mu.Lock()
	if a.cancelar != nil {
		a.cancelar()
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) handleRemover(w http.ResponseWriter, r *http.Request) {
	a := s.pegar(w, r)
	if a == nil {
		return
	}
	s.mu.Lock()
	if a.Estado == Convertendo || a.Estado == Lendo || a.Estado == Baixando {
		s.mu.Unlock()
		erroJSON(w, http.StatusConflict, "espere terminar (ou cancele) antes de tirar o arquivo da lista")
		return
	}
	delete(s.arquivos, a.ID)
	for i, id := range s.ordem {
		if id == a.ID {
			s.ordem = append(s.ordem[:i], s.ordem[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	os.RemoveAll(a.saidaDir)
	if a.enviado {
		os.RemoveAll(filepath.Dir(a.caminho))
	}
	s.avisar()
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) handleSaida(w http.ResponseWriter, r *http.Request) {
	a := s.pegar(w, r)
	if a == nil {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	s.mu.Lock()
	var saida *converter.Saida
	if err == nil && a.Resultado != nil && n >= 0 && n < len(a.Resultado.Saidas) {
		c := a.Resultado.Saidas[n]
		saida = &c
	}
	s.mu.Unlock()
	if saida == nil {
		erroJSON(w, http.StatusNotFound, "saída não encontrada")
		return
	}
	f, err := os.Open(saida.Caminho)
	if err != nil {
		erroJSON(w, http.StatusNotFound, "saída não encontrada")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		erroJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	if saida.Tipo == "audio" {
		w.Header().Set("Content-Type", "audio/wav")
	} else {
		w.Header().Set("Content-Type", "video/mp4")
	}
	disp := "inline"
	if r.URL.Query().Has("baixar") {
		disp = "attachment"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename*=UTF-8''%s", disp, url.PathEscape(saida.Nome)))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, saida.Nome, st.ModTime(), f)
}

// handleOriginal entrega o próprio .dav (útil para o que veio do gravador).
func (s *servidor) handleOriginal(w http.ResponseWriter, r *http.Request) {
	a := s.pegar(w, r)
	if a == nil {
		return
	}
	s.mu.Lock()
	pronto := a.Estado != Baixando
	s.mu.Unlock()
	if !pronto {
		erroJSON(w, http.StatusConflict, "o arquivo ainda está chegando")
		return
	}
	f, err := os.Open(a.caminho)
	if err != nil {
		erroJSON(w, http.StatusNotFound, "arquivo não encontrado")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		erroJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(a.Nome))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, a.Nome, st.ModTime(), f)
}

func (s *servidor) handleEncerrar(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	go func() {
		time.Sleep(100 * time.Millisecond)
		s.encerrar()
	}()
}
