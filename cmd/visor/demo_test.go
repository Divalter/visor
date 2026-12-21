package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"visor/internal/cofre"
	"visor/internal/tela"
)

func TestPrepararDemo(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })

	var op tela.Opcoes
	limpar, err := prepararDemo(&op, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(limpar)

	if op.CofreAberto == nil {
		t.Fatal("cofre não ficou aberto")
	}
	gs := op.CofreAberto.Gravadores()
	if len(gs) != len(demoRecs) {
		t.Fatalf("gravadores: %d, queria %d", len(gs), len(demoRecs))
	}

	for _, g := range gs {
		if g.Endereco != "127.0.0.1" || g.PortaHTTP == 0 || g.PortaRTSP == 0 {
			t.Fatalf("%s sem portas locais: %+v", g.Nome, g)
		}
		if g.Senha == "" {
			t.Fatalf("%s sem senha no cofre", g.Nome)
		}
		if g.Detalhes == nil || len(g.Detalhes.Canais) == 0 {
			t.Fatalf("%s sem detalhes/canais", g.Nome)
		}
		// A API HTTP fictícia responde (sem precisar de nada da rede real).
		u := fmt.Sprintf("http://127.0.0.1:%d/cgi-bin/magicBox.cgi?action=getDeviceType", g.PortaHTTP)
		res, err := http.Get(u)
		if err != nil {
			t.Fatalf("%s não respondeu: %v", g.Nome, err)
		}
		res.Body.Close()
	}

	if len(op.RedesLocais) == 0 {
		t.Fatal("as redes reais do computador apareceriam na tela")
	}
	// Nenhum dado real: só IPs de loopback e nomes fictícios combinados.
	if gs[0].Nome == "" || !strings.HasPrefix(gs[0].Endereco, "127.") {
		t.Fatalf("esperava dados fictícios em loopback: %+v", gs[0])
	}
}
