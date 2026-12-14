package tela

import (
	"context"
	"net/http"
	"sync"
	"time"

	"davlivre/internal/descoberta"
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
