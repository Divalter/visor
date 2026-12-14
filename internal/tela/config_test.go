package tela

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davlivre/internal/cofre"
)

func TestConfigGravador(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })

	fg, portaHTTP, portaRTSP := gravadorFalso(t)
	fg.Config = map[string]string{
		"NTP.Enable": "false", "NTP.Address": "a.ntp.br", "NTP.TimeZone": "0",
		"Locales.DSTEnable": "true",
		"RTSP.Enable":       "true", "RTSP.Port": "554",
		"DDNS[0].Enable": "false", "DDNS[0].Password": "segredo-ddns",
	}
	c, op := subir(t)
	c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"})
	_, b := c.postar("/api/gravadores", map[string]any{"nome": "Loja", "endereco": "127.0.0.1", "portaHttp": portaHTTP,
		"portaRtsp": portaRTSP, "usuario": "admin", "senha": "certa"})
	var r struct{ Gravador gravadorPublico }
	json.Unmarshal(b, &r)
	id := r.Gravador.ID
	base := "/api/gravadores/" + id

	// Ler: a senha do DDNS não vem.
	res, b := c.pedir("GET", base+"/config?grupos=NTP,DDNS,Locales", nil, nil)
	if res.StatusCode != http.StatusOK || strings.Contains(string(b), "segredo-ddns") || !strings.Contains(string(b), `"NTP.Address":"a.ntp.br"`) {
		t.Fatalf("ler: %d %s", res.StatusCode, b)
	}
	if res, _ := c.pedir("GET", base+"/config?grupos=Users", nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("grupo fora da lista: %d", res.StatusCode)
	}

	// Gravar NTP e verão: só o que muda, com cópia e conferência.
	if res, _ := c.postar(base+"/config", map[string]any{"mudancas": map[string]string{"NTP.Enable": "true"}}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("sem confirmar: %d", res.StatusCode)
	}
	res, b = c.postar(base+"/config", map[string]any{"confirmado": true, "mudancas": map[string]string{
		"NTP.Enable": "true", "NTP.Address": "10.250.1.2", "NTP.TimeZone": "0", "Locales.DSTEnable": "false"}})
	var g struct {
		Mudancas  []Mudanca
		Conferido bool
		Copia     string
	}
	json.Unmarshal(b, &g)
	if res.StatusCode != http.StatusOK || !g.Conferido || len(g.Mudancas) != 3 || fg.Config["NTP.Address"] != "10.250.1.2" {
		t.Fatalf("gravar: %d %s", res.StatusCode, b)
	}
	copia, err := os.ReadFile(g.Copia)
	if err != nil || !strings.Contains(string(copia), "NTP.Address=a.ntp.br") || filepath.Dir(filepath.Dir(filepath.Dir(g.Copia))) != filepath.Dir(op.Cofre) {
		t.Fatalf("cópia: %v %s", err, copia)
	}

	// Chave que o aparelho não tem, senha e grupo fora da lista: recusados.
	for _, m := range []map[string]string{{"NTP.Inventada": "1"}, {"DDNS[0].Password": "x"}, {"Users.admin": "x"}} {
		if res, _ := c.postar(base+"/config", map[string]any{"confirmado": true, "mudancas": m}); res.StatusCode != http.StatusBadRequest {
			t.Fatalf("%v: %d", m, res.StatusCode)
		}
	}

	// Protocolo: pede a confirmação reforçada; com ela, grava e o cadastro
	// acompanha a porta nova.
	res, b = c.postar(base+"/config", map[string]any{"confirmado": true, "mudancas": map[string]string{"RTSP.Port": "8554"}})
	if res.StatusCode != http.StatusConflict || !strings.Contains(string(b), `"risco":true`) || fg.Config["RTSP.Port"] != "554" {
		t.Fatalf("risco: %d %s", res.StatusCode, b)
	}
	if res, b := c.postar(base+"/config", map[string]any{"confirmado": true, "confirmarRisco": true, "mudancas": map[string]string{"RTSP.Port": "8554"}}); res.StatusCode != http.StatusOK {
		t.Fatalf("risco confirmado: %d %s", res.StatusCode, b)
	}
	if e := c.estado(); e.Gravadores[0].PortaRTSP != 8554 {
		t.Fatalf("porta no cadastro: %+v", e.Gravadores[0])
	}

	// Nome da câmera: no aparelho e no cadastro.
	if res, b := c.postar(base+"/config", map[string]any{"confirmado": true, "mudancas": map[string]string{"ChannelTitle[0].Name": "Entrada"}}); res.StatusCode != http.StatusOK {
		t.Fatalf("nome: %d %s", res.StatusCode, b)
	}
	if e := c.estado(); e.Gravadores[0].Canais[0].Nome != "Entrada" || fg.Canais[0] != "Entrada" {
		t.Fatalf("nome no cadastro: %+v", e.Gravadores[0].Canais)
	}

	// Hora, capacidades e reinício.
	if res, b := c.postar(base+"/hora", map[string]any{}); res.StatusCode != http.StatusOK || fg.HoraAcertada == "" {
		t.Fatalf("hora: %d %s", res.StatusCode, b)
	}
	if res, b := c.pedir("GET", base+"/caps/1", nil, nil); res.StatusCode != http.StatusOK || !strings.Contains(string(b), "H.265") {
		t.Fatalf("caps: %d %s", res.StatusCode, b)
	}
	if res, _ := c.postar(base+"/reiniciar", map[string]any{}); res.StatusCode != http.StatusBadRequest || fg.Reinicios != 0 {
		t.Fatalf("reiniciar sem confirmar: %d", res.StatusCode)
	}
	if res, _ := c.postar(base+"/reiniciar", map[string]any{"confirmado": true}); res.StatusCode != http.StatusNoContent || fg.Reinicios != 1 {
		t.Fatalf("reiniciar: %d", res.StatusCode)
	}
}
