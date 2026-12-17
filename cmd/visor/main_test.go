package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"visor/internal/amostra"
	"visor/internal/falso"
	"visor/internal/h26x"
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

func TestDiagnosticar(t *testing.T) {
	var qs []falso.Quadro
	for i := range 6 {
		qs = append(qs, falso.Sintetico([][]byte{amostra.Quadro(false, i == 0, i, 640, 360)}, h26x.H264, 0)[0])
		qs[i].Ms = int64(i) * 40
	}
	senha := "s3nh@:secreta"
	fg := &falso.Gravador{Usuario: "admin", Senha: senha, Codec: h26x.H264, Quadros: qs, Ritmo: 4,
		SemAutoridade: []string{"getDeviceType"}}
	srv := httptest.NewServer(fg.HTTP())
	defer srv.Close()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go fg.ServirRTSP(ln)
	_, ph, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	_, pr, _ := net.SplitHostPort(ln.Addr().String())

	t.Setenv("VISOR_SENHA", senha)
	var out, errOut bytes.Buffer
	if c := rodar([]string{"diagnosticar", "--porta-http", ph, "--porta-rtsp", pr, "--legado", "127.0.0.1"}, &out, &errOut); c != 0 {
		t.Fatalf("código %d: %s", c, errOut.String())
	}
	s := out.String()
	for _, esperado := range []string{"Invalid Authority", "RTSP /cam/realmonitor: OK, vídeo H.264", "RTSP legado", "com símbolos"} {
		if !strings.Contains(s, esperado) {
			t.Fatalf("faltou %q em:\n%s", esperado, s)
		}
	}
	if strings.Contains(s+errOut.String(), "secreta") {
		t.Fatalf("a senha apareceu:\n%s", s)
	}
}

// TestDiagnosticarCameras: --cameras lista as câmeras do NVR e o estado
// online, e NUNCA imprime a senha de câmera que vem em texto puro.
func TestDiagnosticarCameras(t *testing.T) {
	senha := "s3nh@:secreta"
	fg := &falso.Gravador{Usuario: "admin", Senha: senha}
	srv := httptest.NewServer(fg.HTTP())
	defer srv.Close()
	_, ph, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))

	t.Setenv("VISOR_SENHA", senha)
	var out, errOut bytes.Buffer
	if c := rodar([]string{"diagnosticar", "--cameras", "--porta-http", ph, "127.0.0.1"}, &out, &errOut); c != 0 {
		t.Fatalf("código %d: %s", c, errOut.String())
	}
	s := out.String()
	for _, esperado := range []string{"10.1.1.11", "VIP-1230", "Connected", "Password=***"} {
		if !strings.Contains(s, esperado) {
			t.Fatalf("faltou %q em:\n%s", esperado, s)
		}
	}
	// A senha da câmera (e a do gravador) não pode vazar.
	if strings.Contains(s+errOut.String(), "SEGREDO-CAM") || strings.Contains(s+errOut.String(), "secreta") {
		t.Fatalf("vazou senha:\n%s", s)
	}
}

func TestDiagnosticarConfigCamera(t *testing.T) {
	senha := "s3nh@:secreta"
	fg := &falso.Gravador{Usuario: "admin", Senha: senha, Config: map[string]string{
		"MotionDetect[0].Enable":                          "false",
		"MotionDetect[0].MotionDetectWindow[0].Sensitive": "60",
		"MotionDetect[0].MotionDetectWindow[0].Region[0]": "4194303",
		"MotionDetect[0].MotionDetectWindow[0].Region[1]": "4194303",
		"MotionDetect[1].Enable":                          "true", // outro canal: não deve aparecer
		"VideoColor[0][0].Brightness":                     "50",
		"LossDetect[0].Enable":                            "false",
		"BlindDetect[0].Enable":                           "false",
	}}
	srv := httptest.NewServer(fg.HTTP())
	defer srv.Close()
	_, ph, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))

	t.Setenv("VISOR_SENHA", senha)
	var out, errOut bytes.Buffer
	if c := rodar([]string{"diagnosticar", "--config-camera", "--canal", "1", "--porta-http", ph, "127.0.0.1"}, &out, &errOut); c != 0 {
		t.Fatalf("código %d: %s", c, errOut.String())
	}
	s := out.String()
	for _, esperado := range []string{"SÓ LEITURA", "MotionDetect[0]", "2 linhas Region, até 22 colunas", "VideoColor[0][0].Brightness", "LossDetect[0]", "BlindDetect[0]"} {
		if !strings.Contains(s, esperado) {
			t.Fatalf("faltou %q em:\n%s", esperado, s)
		}
	}
	if strings.Contains(s, "MotionDetect[1]") {
		t.Fatalf("vazou outro canal:\n%s", s)
	}
	if strings.Contains(s+errOut.String(), "secreta") {
		t.Fatalf("vazou senha:\n%s", s)
	}
}

func TestDiagnosticarEscritaConfig(t *testing.T) {
	senha := "s3nh@:secreta"
	fg := &falso.Gravador{Usuario: "admin", Senha: senha, Config: map[string]string{
		"MotionDetect[0].MotionDetectWindow[0].Sensitive": "60",
	}}
	srv := httptest.NewServer(fg.HTTP())
	defer srv.Close()
	_, ph, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))

	t.Setenv("VISOR_SENHA", senha)
	var out, errOut bytes.Buffer
	if c := rodar([]string{"diagnosticar", "--config-camera-escrita", "--canal", "1", "--porta-http", ph, "127.0.0.1"}, &out, &errOut); c != 0 {
		t.Fatalf("código %d: %s", c, errOut.String())
	}
	s := out.String()
	for _, esperado := range []string{"valor antes: 60", "valor depois: 60", "setConfig aceito e conferência bate"} {
		if !strings.Contains(s, esperado) {
			t.Fatalf("faltou %q em:\n%s", esperado, s)
		}
	}
	if fg.Config["MotionDetect[0].MotionDetectWindow[0].Sensitive"] != "60" {
		t.Fatalf("o valor mudou: %q", fg.Config["MotionDetect[0].MotionDetectWindow[0].Sensitive"])
	}
	if strings.Contains(s+errOut.String(), "secreta") {
		t.Fatalf("vazou senha:\n%s", s)
	}
}

// TestDiagnosticarHTTPS: com --https, o teste de vídeo vai por RTSP sobre TLS.
func TestDiagnosticarHTTPS(t *testing.T) {
	qs := falso.Sintetico([][]byte{amostra.Quadro(false, true, 0, 640, 360)}, h26x.H264, 40)
	fg := &falso.Gravador{Usuario: "admin", Senha: "secreta", Codec: h26x.H264, Quadros: qs, Ritmo: 4}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go fg.ServirSeguro(ln)
	_, ph, _ := net.SplitHostPort(ln.Addr().String())
	mudo, err := net.Listen("tcp", "127.0.0.1:0") // a porta RTSP pura, fechada
	if err != nil {
		t.Fatal(err)
	}
	_, pr, _ := net.SplitHostPort(mudo.Addr().String())
	mudo.Close()

	t.Setenv("VISOR_SENHA", "secreta")
	var out, errOut bytes.Buffer
	if c := rodar([]string{"diagnosticar", "--https", "--porta-http", ph, "--porta-rtsp", pr, "127.0.0.1"}, &out, &errOut); c != 0 {
		t.Fatalf("código %d: %s", c, errOut.String())
	}
	s := out.String()
	for _, esperado := range []string{"HTTPS getDeviceType: resposta", "RTSP sobre TLS (porta " + ph + ") /cam/realmonitor: OK, vídeo H.264"} {
		if !strings.Contains(s, esperado) {
			t.Fatalf("faltou %q em:\n%s", esperado, s)
		}
	}
	if strings.Contains(s+errOut.String(), "secreta") {
		t.Fatalf("a senha apareceu:\n%s", s)
	}

	// Sem login: nada de senha, e separa o TLS do RTSP puro.
	t.Setenv("VISOR_SENHA", "")
	antes := fg.Recusas()
	out.Reset()
	if c := rodar([]string{"diagnosticar", "--https", "--sem-login", "--porta-http", ph, "--porta-rtsp", pr, "127.0.0.1"}, &out, &errOut); c != 0 {
		t.Fatalf("código %d: %s", c, errOut.String())
	}
	s = out.String()
	for _, esperado := range []string{"API: 401", "Digest realm", "RTSP sobre TLS (porta " + ph + "): responde e pede login", "RTSP puro (porta " + pr + "): erro"} {
		if !strings.Contains(s, esperado) {
			t.Fatalf("faltou %q em:\n%s", esperado, s)
		}
	}
	if n := fg.Recusas(); n != antes {
		t.Fatalf("o diagnóstico sem login gastou %d tentativas", n-antes)
	}
}
