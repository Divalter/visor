package tela

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"visor/internal/amostra"
)

type cliente struct {
	t    *testing.T
	base string
	http *http.Client
}

func (c *cliente) pedir(metodo, caminho string, corpo []byte, cab map[string]string) (*http.Response, []byte) {
	c.t.Helper()
	req, err := http.NewRequest(metodo, c.base+caminho, bytes.NewReader(corpo))
	if err != nil {
		c.t.Fatal(err)
	}
	for k, v := range cab {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, b
}

func (c *cliente) esperar(id, estado string) *arquivo {
	c.t.Helper()
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		_, b := c.pedir("GET", "/api/estado", nil, nil)
		var e struct{ Arquivos []*arquivo }
		if err := json.Unmarshal(b, &e); err != nil {
			c.t.Fatalf("estado: %s", b)
		}
		for _, a := range e.Arquivos {
			if a.ID == id && a.Estado == estado {
				return a
			}
			if a.ID == id && a.Estado == ComErro {
				c.t.Fatalf("erro: %s", a.Erro)
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.t.Fatalf("o arquivo não chegou a %q", estado)
	return nil
}

func TestTela(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pronto := make(chan string, 1)
	fim := make(chan error, 1)
	go func() {
		fim <- Servir(ctx, Opcoes{Pronto: func(u string) { pronto <- u }, Log: io.Discard, Cofre: filepath.Join(t.TempDir(), "cofre")})
	}()
	entrada := <-pronto
	u, _ := url.Parse(entrada)
	base := "http://" + u.Host

	jar, _ := cookiejar.New(nil)
	c := &cliente{t: t, base: base, http: &http.Client{Jar: jar}}
	anonimo := &cliente{t: t, base: base, http: &http.Client{}}

	if res, _ := anonimo.pedir("GET", "/api/estado", nil, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sem sessão: %d", res.StatusCode)
	}
	if res, _ := c.pedir("GET", "/?t=errado", nil, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token errado: %d", res.StatusCode)
	}
	if res, _ := c.pedir("GET", "/?"+u.RawQuery, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("entrada: %d", res.StatusCode)
	}
	// O token da URL é de uso único.
	if res, _ := anonimo.pedir("GET", "/?"+u.RawQuery, nil, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token reutilizado: %d", res.StatusCode)
	}
	res, b := c.pedir("GET", "/", nil, nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("tela: %d %s", res.StatusCode, b)
	}
	// Outro nome de host (religação de DNS) e outra origem são recusados.
	req, _ := http.NewRequest("GET", base+"/api/estado", nil)
	req.Host = "malicioso.exemplo:80"
	if r2, err := c.http.Do(req); err != nil || r2.StatusCode != http.StatusMisdirectedRequest {
		t.Fatalf("host: %v %v", r2.StatusCode, err)
	}
	dav := amostra.Arquivo(amostra.Config{Segundos: 2})
	if res, _ := c.pedir("POST", "/api/arquivos?nome=camera.dav", dav, map[string]string{"X-Visor": "1", "Origin": "http://malicioso.exemplo"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("origem: %d", res.StatusCode)
	}
	if res, _ := c.pedir("POST", "/api/arquivos?nome=camera.dav", dav, nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("sem cabeçalho: %d", res.StatusCode)
	}

	res, b = c.pedir("POST", "/api/arquivos?nome=../../camera.dav", dav, map[string]string{"X-Visor": "1"})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("envio: %d %s", res.StatusCode, b)
	}
	var criado struct{ ID string }
	json.Unmarshal(b, &criado)
	a := c.esperar(criado.ID, Pronto)
	if a.Nome != "camera.dav" || a.Info == nil || len(a.Info.Canais) != 1 || a.Info.Canais[0].Quadros != 50 {
		t.Fatalf("arquivo: %+v", a)
	}

	res, b = c.pedir("POST", "/api/arquivos/"+criado.ID+"/converter", []byte(`{"audio":true}`), map[string]string{"X-Visor": "1"})
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("converter: %d %s", res.StatusCode, b)
	}
	a = c.esperar(criado.ID, Convertido)
	if a.Resultado == nil || len(a.Resultado.Saidas) != 1 || a.Resultado.Saidas[0].Nome != "camera-c1.mp4" {
		t.Fatalf("resultado: %+v", a.Resultado)
	}
	res, b = c.pedir("GET", "/api/arquivos/"+criado.ID+"/saidas/0", nil, map[string]string{"Range": "bytes=4-7"})
	if res.StatusCode != http.StatusPartialContent || string(b) != "ftyp" || res.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("saída: %d %q", res.StatusCode, b)
	}
	if res, _ := c.pedir("GET", "/api/arquivos/"+criado.ID+"/saidas/9", nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("saída inexistente: %d", res.StatusCode)
	}

	pasta := filepath.Join(os.Getenv("TMPDIR"))
	ents, _ := os.ReadDir(pasta)
	if len(ents) != 1 {
		t.Fatalf("pasta temporária: %v", ents)
	}

	if res, _ := c.pedir("POST", "/api/encerrar", nil, map[string]string{"X-Visor": "1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("encerrar: %d", res.StatusCode)
	}
	select {
	case err := <-fim:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a tela não encerrou")
	}
	ents, _ = os.ReadDir(pasta)
	if len(ents) != 0 {
		t.Fatalf("sobrou na pasta temporária: %v", ents)
	}
}

func TestSoNoProprioComputador(t *testing.T) {
	err := Servir(context.Background(), Opcoes{Endereco: "0.0.0.0:0", Log: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("erro %v", err)
	}
}

func TestOcioso(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	fim := make(chan error, 1)
	go func() {
		fim <- Servir(context.Background(), Opcoes{Ocioso: 200 * time.Millisecond, Log: io.Discard, Cofre: filepath.Join(t.TempDir(), "cofre")})
	}()
	select {
	case <-fim:
	case <-time.After(5 * time.Second):
		t.Fatal("não desligou sozinha")
	}
}

func TestMigrarPasta(t *testing.T) {
	base := t.TempDir()
	antiga := filepath.Join(base, "davlivre")
	nova := filepath.Join(base, "visor")
	os.MkdirAll(antiga, 0o700)
	os.WriteFile(filepath.Join(antiga, "cofre"), []byte("x"), 0o600)
	if mudou, err := migrarPasta(nova); !mudou || err != nil {
		t.Fatalf("não migrou: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(nova, "cofre")); err != nil || string(b) != "x" {
		t.Fatalf("conteúdo: %q %v", b, err)
	}
	// Com as duas existindo, nada muda.
	os.MkdirAll(antiga, 0o700)
	if mudou, _ := migrarPasta(nova); mudou {
		t.Fatal("mexeu com a nova já existente")
	}
	// Sem a antiga, nada muda.
	if mudou, _ := migrarPasta(filepath.Join(t.TempDir(), "visor")); mudou {
		t.Fatal("migrou do nada")
	}
}
