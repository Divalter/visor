package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"davlivre/internal/amostra"
)

func TestInfoEConverter(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "entrada.dav")
	os.WriteFile(p, amostra.Arquivo(amostra.Config{Segundos: 3, Audio: amostra.AudioMuLaw, BuracoEm: 1, BuracoDe: 4}), 0o600)

	var out, errOut bytes.Buffer
	if c := rodar([]string{"info", p}, &out, &errOut); c != 0 {
		t.Fatalf("info: %d %s", c, errOut.String())
	}
	for _, esperado := range []string{"Canal 1: H.264 1920×1080, 25 quadros/s", "Duração   7s", "G.711 μ-law, 8000 Hz", "Buracos   1 sem gravação"} {
		if !strings.Contains(out.String(), esperado) {
			t.Fatalf("faltou %q em:\n%s", esperado, out.String())
		}
	}

	out.Reset()
	if c := rodar([]string{"info", "--json", p}, &out, &errOut); c != 0 {
		t.Fatalf("info --json: %d", c)
	}
	var j map[string]struct{ Canais []struct{ Quadros int } }
	if err := json.Unmarshal(out.Bytes(), &j); err != nil || j[p].Canais[0].Quadros != 75 {
		t.Fatalf("json: %v %s", err, out.String())
	}

	out.Reset()
	errOut.Reset()
	saida := filepath.Join(dir, "saida")
	if c := rodar([]string{"converter", "-o", saida, "--audio", p}, &out, &errOut); c != 0 {
		t.Fatalf("converter: %d %s", c, errOut.String())
	}
	for _, n := range []string{"entrada-c1.mp4", "entrada-c1.wav"} {
		if _, err := os.Stat(filepath.Join(saida, n)); err != nil {
			t.Fatalf("faltou %s: %s", n, out.String())
		}
	}
	// Fora do terminal não há barra de progresso.
	if strings.Contains(errOut.String(), "%") {
		t.Fatalf("progresso fora do terminal: %q", errOut.String())
	}
}

func TestErros(t *testing.T) {
	var out, errOut bytes.Buffer
	if c := rodar(nil, &out, &errOut); c != 2 {
		t.Fatalf("sem argumentos: %d", c)
	}
	if c := rodar([]string{"info", "/nao/existe.dav"}, &out, &errOut); c != 1 {
		t.Fatalf("arquivo inexistente: %d", c)
	}
	p := filepath.Join(t.TempDir(), "x.dav")
	os.WriteFile(p, []byte("nada"), 0o600)
	errOut.Reset()
	if c := rodar([]string{"converter", p}, &out, &errOut); c != 1 || !strings.Contains(errOut.String(), "não parece ser um .dav") {
		t.Fatalf("não é dav: %d %s", c, errOut.String())
	}
}

func TestFormatos(t *testing.T) {
	if Tamanho(1536) != "1,5 KB" || Tamanho(10) != "10 bytes" {
		t.Fatal(Tamanho(1536))
	}
	if Duracao(3723*time.Second) != "1h02min03s" || Duracao(61*time.Second) != "1min01s" {
		t.Fatal(Duracao(3723 * time.Second))
	}
}
