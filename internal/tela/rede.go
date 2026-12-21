package tela

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"sync"
	"time"

	"visor/internal/descoberta"
)

// Busca de gravadores na rede local (WS-Discovery, ADR 0005).

// destinoBusca é para onde vai o Probe; os testes trocam por um endereço local.
var destinoBusca = descoberta.Multicast

// esperaBusca é quanto a busca escuta as respostas.
var esperaBusca = 3 * time.Second

// uma busca por vez: evita encher a rede de Probes com cliques repetidos.
var buscando sync.Mutex

type achadoRede struct {
	descoberta.Aparelho
	Cadastrado string `json:"cadastrado,omitempty"` // id do gravador, se o IP já está no cofre
}

func (s *servidor) handleBuscarRede(w http.ResponseWriter, r *http.Request) {
	if !buscando.TryLock() {
		erroJSON(w, http.StatusConflict, "Já há uma busca na rede em andamento.")
		return
	}
	defer buscando.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), esperaBusca+2*time.Second)
	defer cancel()
	as, err := descoberta.Buscar(ctx, destinoBusca, esperaBusca)
	if err != nil {
		erroJSON(w, http.StatusBadGateway, "Não foi possível buscar na rede: "+err.Error())
		return
	}
	cadastrados := map[string]string{}
	if c := s.grav.aberto(); c != nil {
		for _, g := range c.Gravadores() {
			cadastrados[g.Endereco] = g.ID
		}
	}
	out := make([]achadoRede, 0, len(as))
	for _, a := range as {
		out = append(out, achadoRede{Aparelho: a, Cadastrado: cadastrados[a.IP]})
	}
	escreverJSON(w, http.StatusOK, map[string]any{"aparelhos": out})
}

// ---------- Varredura de redes escolhidas ----------

// paraleloVarredura é quantos endereços são examinados ao mesmo tempo.
var paraleloVarredura = 256

// sondaVarredura é como cada endereço é examinado; os testes trocam as portas.
var sondaVarredura = descoberta.Sonda{}

type varredura struct {
	mu       sync.Mutex
	rodando  bool
	redes    string
	total    int
	feitos   int
	achados  []descoberta.Achado
	inicio   time.Time
	fim      time.Time
	parada   bool
	cancelar context.CancelFunc
}

type achadoVarredura struct {
	descoberta.Achado
	Cadastrado string `json:"cadastrado,omitempty"`
}

// handleRedesLocais lista as redes IPv4 das interfaces deste computador,
// para sugerir o que varrer.
func (s *servidor) handleRedesLocais(w http.ResponseWriter, r *http.Request) {
	if s.redes != nil {
		escreverJSON(w, http.StatusOK, map[string]any{"redes": s.redes})
		return
	}
	redes := []string{}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				if p, err := netip.ParsePrefix(n.String()); err == nil {
					redes = append(redes, p.Masked().String())
				}
			}
		}
	}
	escreverJSON(w, http.StatusOK, map[string]any{"redes": redes})
}

func (s *servidor) handleVarrer(w http.ResponseWriter, r *http.Request) {
	var corpo struct {
		Redes string `json:"redes"`
	}
	if !lerJSON(w, r, &corpo) {
		return
	}
	alvos, err := descoberta.Alvos(corpo.Redes, descoberta.LimiteVarredura)
	if err != nil {
		erroJSON(w, http.StatusBadRequest, err.Error())
		return
	}
	v := &s.varre
	v.mu.Lock()
	if v.rodando {
		v.mu.Unlock()
		erroJSON(w, http.StatusConflict, "Já há uma varredura em andamento.")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	v.rodando, v.redes, v.total, v.feitos, v.achados = true, corpo.Redes, len(alvos), 0, nil
	v.inicio, v.fim, v.parada, v.cancelar = time.Now(), time.Time{}, false, cancel
	v.mu.Unlock()
	s.log.Printf("varredura de %d endereços: %s", len(alvos), corpo.Redes)

	s.trabalhos.Add(1)
	go func() {
		defer s.trabalhos.Done()
		defer cancel()
		descoberta.Varrer(ctx, alvos, sondaVarredura, paraleloVarredura,
			func(a descoberta.Achado) {
				v.mu.Lock()
				v.achados = append(v.achados, a)
				v.mu.Unlock()
			},
			func(n int) {
				v.mu.Lock()
				v.feitos = n
				v.mu.Unlock()
			})
		v.mu.Lock()
		v.rodando, v.fim = false, time.Now()
		v.mu.Unlock()
	}()
	s.handleVarredura(w, r)
}

func (s *servidor) handleVarredura(w http.ResponseWriter, r *http.Request) {
	cadastrados := map[string]string{}
	if c := s.grav.aberto(); c != nil {
		for _, g := range c.Gravadores() {
			cadastrados[g.Endereco] = g.ID
		}
	}
	v := &s.varre
	v.mu.Lock()
	defer v.mu.Unlock()
	achados := make([]achadoVarredura, 0, len(v.achados))
	for _, a := range v.achados {
		achados = append(achados, achadoVarredura{Achado: a, Cadastrado: cadastrados[a.IP]})
	}
	sort.Slice(achados, func(i, j int) bool {
		a, _ := netip.ParseAddr(achados[i].IP)
		b, _ := netip.ParseAddr(achados[j].IP)
		return a.Less(b)
	})
	var duracao int64
	if !v.inicio.IsZero() {
		fim := v.fim
		if fim.IsZero() {
			fim = time.Now()
		}
		duracao = fim.Sub(v.inicio).Milliseconds()
	}
	escreverJSON(w, http.StatusOK, map[string]any{
		"rodando": v.rodando, "redes": v.redes, "total": v.total, "feitos": v.feitos,
		"achados": achados, "parada": v.parada, "duracaoMs": duracao,
	})
}

func (s *servidor) handlePararVarredura(w http.ResponseWriter, r *http.Request) {
	v := &s.varre
	v.mu.Lock()
	if v.rodando && v.cancelar != nil {
		v.cancelar()
		v.parada = true
	}
	v.mu.Unlock()
	s.handleVarredura(w, r)
}
