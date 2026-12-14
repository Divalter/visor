package tela

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"davlivre/internal/aparelho"
	"davlivre/internal/descoberta"
)

// Situação dos gravadores, teste de conexão sem login e foto do mosaico.

func (s *servidor) rotasPainel(m *http.ServeMux) {
	m.HandleFunc("GET /api/gravadores/situacao", s.handleSituacao)
	m.HandleFunc("POST /api/rede/testar", s.handleTestar)
	m.HandleFunc("POST /api/fotos", s.handleFotos)
}

// esperaSituacao é o tempo de cada conexão de teste.
var esperaSituacao = 2 * time.Second

type situacao struct {
	Online bool  `json:"online"`
	Ms     int64 `json:"ms,omitempty"` // tempo para abrir a conexão
}

// handleSituacao diz quais gravadores respondem: só abre e fecha uma
// conexão TCP na porta HTTP (ou RTSP, se o gravador for só vídeo). Sem login.
func (s *servidor) handleSituacao(w http.ResponseWriter, r *http.Request) {
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	gs := c.Gravadores()
	out := make(map[string]situacao, len(gs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, g := range gs {
		porta := g.PortaHTTP
		if g.SemCGI || porta == 0 {
			porta = g.PortaRTSP
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := net.Dialer{Timeout: esperaSituacao}
			ini := time.Now()
			conn, err := d.DialContext(r.Context(), "tcp", net.JoinHostPort(g.Endereco, strconv.Itoa(porta)))
			st := situacao{}
			if err == nil {
				conn.Close()
				st = situacao{Online: true, Ms: max(1, time.Since(ini).Milliseconds())}
			}
			mu.Lock()
			out[g.ID] = st
			mu.Unlock()
		}()
	}
	wg.Wait()
	escreverJSON(w, http.StatusOK, map[string]any{"situacao": out})
}

// handleTestar examina um endereço como a varredura faz (portas, ONVIF,
// realm), sem login, para o cadastro.
func (s *servidor) handleTestar(w http.ResponseWriter, r *http.Request) {
	var corpo struct {
		Endereco  string `json:"endereco"`
		PortaHTTP int    `json:"portaHttp"`
		PortaRTSP int    `json:"portaRtsp"`
	}
	if !lerJSON(w, r, &corpo) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	ip, err := netip.ParseAddr(corpo.Endereco)
	if err != nil {
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", corpo.Endereco)
		if err != nil || len(ips) == 0 {
			erroJSON(w, http.StatusBadRequest, fmt.Sprintf("não achei o endereço %q na rede", corpo.Endereco))
			return
		}
		ip = ips[0]
	}
	if !ip.Is4() {
		erroJSON(w, http.StatusBadRequest, "use um endereço IPv4")
		return
	}
	sonda := sondaVarredura
	sonda.PortaHTTP, sonda.PortaRTSP = corpo.PortaHTTP, corpo.PortaRTSP
	if sonda.Espera == 0 {
		sonda.Espera = 2 * time.Second
	}
	ini := time.Now()
	a, ok := descoberta.Sondar(ctx, ip, sonda)
	escreverJSON(w, http.StatusOK, map[string]any{"achado": a, "parece": ok, "ms": time.Since(ini).Milliseconds()})
}

// handleFotos tira uma foto de cada câmera pedida e salva tudo numa pasta
// em <pasta das gravações>/fotos/<data-hora>.
func (s *servidor) handleFotos(w http.ResponseWriter, r *http.Request) {
	c := s.grav.aberto()
	if c == nil {
		erroJSON(w, http.StatusConflict, "abra o cofre primeiro")
		return
	}
	var corpo struct {
		Cameras []struct {
			Gravador string `json:"gravador"`
			Canal    int    `json:"canal"`
		} `json:"cameras"`
	}
	if !lerJSON(w, r, &corpo) {
		return
	}
	if len(corpo.Cameras) == 0 || len(corpo.Cameras) > 16 {
		erroJSON(w, http.StatusBadRequest, "escolha de 1 a 16 câmeras")
		return
	}
	pasta := filepath.Join(s.grav.pastaGrav, "fotos", time.Now().Format("2006-01-02_15-04-05"))
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		erroJSON(w, http.StatusInternalServerError, "não foi possível criar a pasta: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		salvas []string
		erros  []string
	)
	for _, cam := range corpo.Cameras {
		g, err := c.Gravador(cam.Gravador)
		if err != nil || !canalValido(g, cam.Canal) {
			erros = append(erros, fmt.Sprintf("câmera %s/%d não encontrada", cam.Gravador, cam.Canal))
			continue
		}
		if g.SemCGI {
			erros = append(erros, fmt.Sprintf("%s: gravador só de vídeo, sem foto", g.Nome))
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := aparelho.Novo(g).Foto(ctx, cam.Canal)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				erros = append(erros, fmt.Sprintf("%s câmera %d: %s", g.Nome, cam.Canal, mensagemAparelho(err, g)))
				return
			}
			nome := fmt.Sprintf("%s-c%d.jpg", nomeArquivo(g.Nome), cam.Canal)
			if err := os.WriteFile(filepath.Join(pasta, nome), b, 0o600); err != nil {
				erros = append(erros, err.Error())
				return
			}
			salvas = append(salvas, nome)
		}()
	}
	wg.Wait()
	if len(salvas) == 0 {
		os.Remove(pasta)
	}
	escreverJSON(w, http.StatusOK, map[string]any{"pasta": pasta, "salvas": salvas, "erros": erros})
}
