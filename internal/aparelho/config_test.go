package aparelho

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	g := novoFalso()
	g.Config = map[string]string{"NTP.Enable": "false", "NTP.Address": "a.ntp.br", "NTP.TimeZone": "0", "Network.Hostname": "dvr"}
	a := Novo(subir(t, g))
	ctx := context.Background()

	ntp, err := a.LerConfig(ctx, "NTP")
	if err != nil || ntp["NTP.Address"] != "a.ntp.br" || len(ntp) != 3 {
		t.Fatalf("ler: %v %v", ntp, err)
	}
	if _, err := a.LerConfig(ctx, "Users"); err == nil {
		t.Fatal("grupo fora da lista foi lido")
	}
	// Valor com espaço e "&" chega inteiro; o espaço vai como %20.
	if err := a.GravarConfig(ctx, map[string]string{"NTP.Enable": "true", "NTP.Address": "hora interna & cia"}); err != nil {
		t.Fatal(err)
	}
	if g.Config["NTP.Address"] != "hora interna & cia" || g.Config["NTP.Enable"] != "true" {
		t.Fatalf("gravado: %v", g.Config)
	}
	pedidos, _ := g.Registro()
	if u := pedidos[len(pedidos)-1]; !strings.Contains(u, "NTP.Address=hora%20interna%20%26%20cia") {
		t.Fatalf("pedido: %s", u)
	}
	for _, ruim := range []string{"Users.admin.Password", "NTP.Enable&x=1", "../NTP", "NTP. Enable"} {
		if err := a.GravarConfig(ctx, map[string]string{ruim: "1"}); err == nil {
			t.Fatalf("aceitou a chave %q", ruim)
		}
	}
	// Chave que o aparelho não tem: ele responde erro, e o erro sobe.
	if err := a.GravarConfig(ctx, map[string]string{"NTP.Inventada": "1"}); err == nil {
		t.Fatal("chave inexistente não deu erro")
	}

	// Nome de câmera.
	if err := a.GravarConfig(ctx, map[string]string{"ChannelTitle[1].Name": "Doca Norte"}); err != nil {
		t.Fatal(err)
	}
	if cs, _ := a.Canais(ctx); cs[1].Nome != "Doca Norte" {
		t.Fatalf("canais: %v", cs)
	}

	if err := a.AcertarHora(ctx, time.Date(2026, 12, 14, 9, 5, 7, 0, time.UTC)); err != nil || g.HoraAcertada != "2026-12-14 09:05:07" {
		t.Fatalf("hora: %q %v", g.HoraAcertada, err)
	}
	if err := a.Reiniciar(ctx); err != nil || g.Reinicios != 1 {
		t.Fatalf("reiniciar: %v", err)
	}
	if c, err := a.CapsCodificacao(ctx, 1); err != nil || c["caps.MainFormat[0].Video.CompressionTypes"] != "H.264,H.265" {
		t.Fatalf("caps: %v %v", c, err)
	}
	if !EhSegredo("DDNS[0].Password") || EhSegredo("NTP.Address") {
		t.Fatal("EhSegredo")
	}
}

// TestConfigCamera: os grupos de câmera (movimento, imagem, alertas) são
// permitidos e as chaves com índice duplo (VideoColor[0][0], TimeSection[0][0])
// passam pela validação e chegam ao aparelho.
func TestConfigCamera(t *testing.T) {
	g := novoFalso()
	g.Config = map[string]string{
		"MotionDetect[0].Enable":                          "false",
		"MotionDetect[0].MotionDetectWindow[0].Sensitive": "60",
		"MotionDetect[0].MotionDetectWindow[0].Region[0]": "4194303",
		"MotionDetect[0].EventHandler.RecordEnable":       "true",
		"MotionDetect[0].EventHandler.TimeSection[0][0]":  "1 00:00:00-23:59:59",
		"VideoColor[0][0].Brightness":                     "50",
		"LossDetect[0].Enable":                            "false",
		"BlindDetect[0].Enable":                           "false",
	}
	a := Novo(subir(t, g))
	ctx := context.Background()

	for _, grupo := range []string{"MotionDetect", "VideoColor", "LossDetect", "BlindDetect"} {
		if !GrupoPermitido(grupo) {
			t.Fatalf("grupo %s não permitido", grupo)
		}
		if _, err := a.LerConfig(ctx, grupo); err != nil {
			t.Fatalf("ler %s: %v", grupo, err)
		}
	}
	// Índice duplo e caminho aninhado são aceitos e aplicados.
	mud := map[string]string{
		"MotionDetect[0].Enable":                         "true",
		"MotionDetect[0].EventHandler.TimeSection[0][0]": "1 08:00:00-18:00:00",
		"VideoColor[0][0].Brightness":                    "70",
	}
	if err := a.GravarConfig(ctx, mud); err != nil {
		t.Fatal(err)
	}
	if g.Config["MotionDetect[0].Enable"] != "true" || g.Config["VideoColor[0][0].Brightness"] != "70" ||
		g.Config["MotionDetect[0].EventHandler.TimeSection[0][0]"] != "1 08:00:00-18:00:00" {
		t.Fatalf("gravado: %v", g.Config)
	}
}
