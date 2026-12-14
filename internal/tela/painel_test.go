package tela

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davlivre/internal/cofre"
)

func TestPainel(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })

	_, portaHTTP, portaRTSP := gravadorFalso(t)
	c, op := subir(t)
	c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"})
	_, b := c.postar("/api/gravadores", map[string]any{"nome": "Loja", "endereco": "127.0.0.1", "portaHttp": portaHTTP,
		"portaRtsp": portaRTSP, "usuario": "admin", "senha": "certa"})
	var r struct{ Gravador gravadorPublico }
	json.Unmarshal(b, &r)
	id := r.Gravador.ID
	if id == "" {
		t.Fatalf("cadastro: %s", b)
	}
	// Um segundo gravador fora do ar (porta fechada).
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	fechada := l.Addr().(*net.TCPAddr).Port
	l.Close()
	_, b = c.postar("/api/gravadores", map[string]any{"nome": "Fora", "endereco": "127.0.0.1", "portaHttp": fechada,
		"portaRtsp": portaRTSP, "usuario": "admin", "senha": "x", "semCgi": true, "qtdCanais": 1})

	// Situação: o da porta HTTP aberta responde.
	res, b := c.pedir("GET", "/api/gravadores/situacao", nil, nil)
	var st struct{ Situacao map[string]situacao }
	if json.Unmarshal(b, &st); res.StatusCode != http.StatusOK || !st.Situacao[id].Online {
		t.Fatalf("situação: %d %s", res.StatusCode, b)
	}

	// Testar conexão sem login.
	res, b = c.postar("/api/rede/testar", map[string]any{"endereco": "127.0.0.1", "portaHttp": portaHTTP, "portaRtsp": portaRTSP})
	if res.StatusCode != http.StatusOK || !strings.Contains(string(b), `"parece":true`) {
		t.Fatalf("testar: %d %s", res.StatusCode, b)
	}

	// Foto do mosaico: uma salva, uma câmera inexistente com erro.
	res, b = c.postar("/api/fotos", map[string]any{"cameras": []map[string]any{{"gravador": id, "canal": 1}, {"gravador": id, "canal": 9}}})
	var f struct {
		Pasta  string
		Salvas []string
		Erros  []string
	}
	json.Unmarshal(b, &f)
	if res.StatusCode != http.StatusOK || len(f.Salvas) != 1 || len(f.Erros) != 1 || !strings.HasPrefix(f.Pasta, op.PastaGravacoes) {
		t.Fatalf("fotos: %d %s", res.StatusCode, b)
	}
	if st, err := os.Stat(filepath.Join(f.Pasta, f.Salvas[0])); err != nil || st.Size() == 0 {
		t.Fatalf("foto no disco: %v", err)
	}
	if res, _ := c.postar("/api/fotos", map[string]any{"cameras": []any{}}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("sem câmeras: %d", res.StatusCode)
	}
}
