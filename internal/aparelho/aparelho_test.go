package aparelho

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"visor/internal/cofre"
	"visor/internal/digest"
	"visor/internal/falso"
)

func subir(t *testing.T, g *falso.Gravador) cofre.Gravador {
	t.Helper()
	s := httptest.NewServer(g.HTTP())
	t.Cleanup(s.Close)
	host, porta, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	p, _ := strconv.Atoi(porta)
	return cofre.Gravador{Endereco: host, PortaHTTP: p, Usuario: "admin", Senha: "s3nh@#:x"}
}

func novoFalso() *falso.Gravador {
	dia := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	g := &falso.Gravador{
		Usuario: "admin", Senha: "s3nh@#:x", Modelo: "DVR-FICTICIO",
		Canais: []string{"Portão", "Doca", "Estoque|Fundos"},
		Relogio: func() time.Time {
			return time.Now().UTC().Add(-3 * time.Hour).Add(90 * time.Second).Truncate(time.Second)
		},
	}
	// 150 trechos de 5 min no canal 2 (mais de uma página de 100).
	for i := range 150 {
		ini := dia.Add(time.Duration(i) * 5 * time.Minute)
		g.Trechos = append(g.Trechos, falso.Trecho{
			Canal: 2, Inicio: ini, Fim: ini.Add(5 * time.Minute),
			Caminho: fmt.Sprintf("/mnt/dvr/2026-12-11/001/dav/%03d.dav", i), Dados: append([]byte("DHAV"), byte(i)),
		})
	}
	// Canal 1: dois trechos de alarme (com evento) e um comum, para os alertas.
	al := dia.Add(8 * time.Hour)
	g.Trechos = append(g.Trechos,
		falso.Trecho{Canal: 1, Inicio: al, Fim: al.Add(time.Minute), Caminho: "/mnt/dvr/2026-12-11/000/dav/mov.dav", Dados: []byte("DHAV"), Evento: "VideoMotion"},
		falso.Trecho{Canal: 1, Inicio: al.Add(time.Hour), Fim: al.Add(time.Hour + time.Minute), Caminho: "/mnt/dvr/2026-12-11/000/dav/obstr.dav", Dados: []byte("DHAV"), Evento: "VideoBlind"},
		falso.Trecho{Canal: 1, Inicio: al.Add(2 * time.Hour), Fim: al.Add(2*time.Hour + time.Minute), Caminho: "/mnt/dvr/2026-12-11/000/dav/comum.dav", Dados: []byte("DHAV")},
	)
	return g
}

func TestIdentificarECanais(t *testing.T) {
	g := novoFalso()
	a := Novo(subir(t, g))
	info, err := a.Identificar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Modelo != "DVR-FICTICIO" || info.Serie != "FALSO0001" || len(info.Canais) != 3 || info.Canais[1] != (cofre.Canal{Numero: 2, Nome: "Doca"}) || info.Canais[2].Nome != "Estoque Fundos" {
		t.Fatalf("info: %+v", info)
	}
	if info.SoBasic || info.Relogio.IsZero() {
		t.Fatalf("relógio/basic: %+v", info)
	}
}

// Login provado e nomes negados: o cadastro segue, com nomes genéricos e
// um aviso.
func TestSemAutoridade(t *testing.T) {
	g := novoFalso()
	g.SemAutoridade = []string{"getSystemInfo", "ChannelTitle"}
	info, err := Novo(subir(t, g)).Identificar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Modelo != "DVR-FICTICIO" || len(info.Canais) != 3 || info.Canais[2].Nome != "Câmera 3" || len(info.Avisos) != 1 {
		t.Fatalf("info: %+v", info)
	}
	// "Invalid Authority" no primeiro pedido (no MHDX 1016, senha errada):
	// para ali, sem gastar outro login.
	g.SemAutoridade = []string{"getDeviceType"}
	g.Pedidos = nil
	_, err = Novo(subir(t, g)).Identificar(context.Background())
	if !errors.Is(err, ErrSemAutoridade) || !errors.Is(err, digest.ErrSemPermissao) {
		t.Fatalf("erro %v", err)
	}
	if p, _ := g.Registro(); len(p) != 1 {
		t.Fatalf("pedidos depois do Invalid Authority: %v", p)
	}
}

func TestSenhaErradaUmaTentativaSo(t *testing.T) {
	g := novoFalso()
	gr := subir(t, g)
	gr.Senha = "errada"
	_, err := Novo(gr).Identificar(context.Background())
	if !errors.Is(err, digest.ErrSenhaRecusada) {
		t.Fatalf("erro %v", err)
	}
	if g.Recusados != 1 {
		t.Fatalf("tentativas assinadas: %d (deve ser 1)", g.Recusados)
	}
}

func TestSoBasic(t *testing.T) {
	g := novoFalso()
	g.SoBasic = true
	a := Novo(subir(t, g))
	info, err := a.Identificar(context.Background())
	if err != nil || !info.SoBasic {
		t.Fatalf("%+v %v", info, err)
	}
}

func TestBuscarAlertas(t *testing.T) {
	g := novoFalso()
	a := Novo(subir(t, g))
	ctx := context.Background()
	de := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	ate := de.Add(24 * time.Hour)
	// Sem filtro: os 3 trechos do canal 1 (dois de alarme + um comum).
	todos, err := a.Buscar(ctx, 1, de, ate)
	if err != nil || len(todos) != 3 {
		t.Fatalf("buscar canal 1: %d %v", len(todos), err)
	}
	// Só alertas: os 2 com evento, com o código preenchido.
	al, err := a.BuscarAlertas(ctx, 1, de, ate)
	if err != nil {
		t.Fatal(err)
	}
	if len(al) != 2 || al[0].Evento != "VideoMotion" || al[1].Evento != "VideoBlind" {
		t.Fatalf("alertas: %+v", al)
	}
	// Mandou o filtro Flags=Event ao aparelho.
	pedidos, _ := g.Registro()
	achou := false
	for _, p := range pedidos {
		if strings.Contains(p, "Flags") && strings.Contains(p, "=Event") {
			achou = true
		}
	}
	if !achou {
		t.Fatalf("sem Flags=Event nos pedidos: %v", pedidos)
	}
}

func TestBuscarBaixarFotoPTZ(t *testing.T) {
	g := novoFalso()
	a := Novo(subir(t, g))
	ctx := context.Background()
	de := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	ts, err := a.Buscar(ctx, 2, de, de.Add(24*time.Hour-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 150 || ts[149].Caminho != "/mnt/dvr/2026-12-11/001/dav/149.dav" || ts[0].Tamanho != 5 {
		t.Fatalf("trechos: %d %+v", len(ts), ts[0])
	}
	pedidos, _ := g.Registro()
	achou := false
	for _, p := range pedidos {
		if strings.Contains(p, "StartTime=2026-12-11%2000:00:00") {
			achou = true
		}
		if strings.Contains(p, "+") {
			t.Fatalf("espaço virou '+': %s", p)
		}
	}
	if !achou || !strings.Contains(pedidos[len(pedidos)-1], "action=destroy") {
		t.Fatalf("pedidos: %v", pedidos)
	}

	var b bytes.Buffer
	n, err := a.Baixar(ctx, ts[7].Caminho, &b, nil)
	if err != nil || n != 5 || b.String() != "DHAV\x07" {
		t.Fatalf("baixar: %d %q %v", n, b.String(), err)
	}
	if _, err := a.Baixar(ctx, "/../../etc/passwd", &b, nil); err == nil {
		t.Fatal("caminho com .. aceito")
	}
	if _, err := a.Baixar(ctx, "/nao/existe.dav", &b, nil); !errors.Is(err, digest.ErrNaoEncontrado) {
		t.Fatalf("inexistente: %v", err)
	}

	foto, err := a.Foto(ctx, 3)
	if err != nil || foto[0] != 0xff || foto[1] != 0xd8 {
		t.Fatalf("foto: %v", err)
	}

	if err := a.PTZ(ctx, 1, "Left", true, 5); err != nil {
		t.Fatal(err)
	}
	if err := a.PTZ(ctx, 1, "Left", false, 5); err != nil {
		t.Fatal(err)
	}
	if err := a.PTZ(ctx, 1, "Explodir", true, 5); err == nil {
		t.Fatal("código PTZ inválido aceito")
	}
	_, ptz := g.Registro()
	if len(ptz) != 2 || ptz[0] != "start 1 Left 5" || ptz[1] != "stop 1 Left 5" {
		t.Fatalf("ptz: %v", ptz)
	}
}

func TestValores(t *testing.T) {
	v, err := Valores("table.ChannelTitle[0].Name = Portão\r\n\r\nresult=OK\r\n")
	if err != nil || v["table.ChannelTitle[0].Name"] != "Portão" || v["result"] != "OK" {
		t.Fatalf("%v %v", v, err)
	}
	if _, err := Valores("Error\r\nErrorID=5, Detail=Server internal error!\r\n"); err == nil {
		t.Fatal("Error devia virar erro")
	}
}

// TestIdentificarAutoHTTPS: um aparelho em modo seguro responde 404 na API
// por HTTP (porta "80"), mas atende por HTTPS. IdentificarAuto deve detectar
// isso, cadastrar por TLS e devolver o gravador marcado Seguro.
func TestIdentificarAutoHTTPS(t *testing.T) {
	g := novoFalso()
	// Servidor HTTPS com a API de verdade (cert próprio do httptest).
	tls := httptest.NewTLSServer(g.HTTP())
	t.Cleanup(tls.Close)
	hostTLS, portaTLS, _ := net.SplitHostPort(strings.TrimPrefix(tls.URL, "https://"))
	pTLS, _ := strconv.Atoi(portaTLS)
	// Servidor HTTP que só dá 404 (API desligada no modo seguro).
	so404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	t.Cleanup(so404.Close)
	host404, porta404, _ := net.SplitHostPort(strings.TrimPrefix(so404.URL, "http://"))
	p404, _ := strconv.Atoi(porta404)
	if host404 != hostTLS {
		t.Skipf("httptest em hosts diferentes: %s e %s", host404, hostTLS)
	}
	// Seam: a tentativa segura vai para a porta do servidor TLS.
	orig := portaSeguraDe
	portaSeguraDe = func(int) int { return pTLS }
	t.Cleanup(func() { portaSeguraDe = orig })

	grav := cofre.Gravador{Endereco: host404, PortaHTTP: p404, Usuario: "admin", Senha: "s3nh@#:x"}
	info, salvo, err := IdentificarAuto(context.Background(), grav)
	if err != nil {
		t.Fatalf("IdentificarAuto: %v", err)
	}
	if !salvo.Seguro || salvo.PortaHTTP != pTLS {
		t.Fatalf("gravador não promovido ao HTTPS: %+v", salvo)
	}
	if info == nil || info.Modelo != "DVR-FICTICIO" || len(info.Canais) != 3 {
		t.Fatalf("info por HTTPS veio errada: %+v", info)
	}

	// Sem o seam (porta 443 inacessível), um gravador já marcado Seguro não
	// é testado por HTTP: a primeira tentativa já é TLS.
	jaSeguro := cofre.Gravador{Endereco: hostTLS, PortaHTTP: pTLS, Usuario: "admin", Senha: "s3nh@#:x", Seguro: true}
	if _, _, err := IdentificarAuto(context.Background(), jaSeguro); err != nil {
		t.Fatalf("gravador já seguro por HTTPS: %v", err)
	}
}

func TestVersaoFirmware(t *testing.T) {
	v, d := versaoFirmware("2.212.0000.0.R,build:2013-11-14")
	if v != "2.212.0000.0.R" || d != "2013-11-14" {
		t.Fatalf("versão/data: %q %q", v, d)
	}
	if v, d := versaoFirmware("1.0.0"); v != "1.0.0" || d != "" {
		t.Fatalf("sem build: %q %q", v, d)
	}
}

func TestDetalhes(t *testing.T) {
	g := novoFalso()
	g.Fabricante = "FabFicticia"
	g.Firmware = "2.800.0000.0.R,build:2022-01-10"
	g.Hardware = "1.00"
	g.Config = map[string]string{
		"Network.DefaultInterface":                  "eth0",
		"Network.eth0.PhysicalAddress":              "00:11:22:33:44:55",
		"Network.eth0.IPAddress":                    "10.0.0.9",
		"Encode[0].MainFormat[0].Video.resolution":  "1920x1080",
		"Encode[0].MainFormat[0].Video.Compression": "H.265",
		"Encode[0].MainFormat[0].Video.FPS":         "20",
		"Encode[0].MainFormat[0].AudioEnable":       "true",
		"Encode[1].MainFormat[0].Video.resolution":  "1280x720",
		"Encode[1].MainFormat[0].Video.Compression": "H.264",
		"MotionDetect[0].Enable":                    "true",
		"MotionDetect[1].Enable":                    "false",
	}
	d, err := Novo(subir(t, g)).Detalhes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if d.Modelo != "DVR-FICTICIO" || d.Fabricante != "FabFicticia" {
		t.Fatalf("modelo/fabricante: %+v", d)
	}
	if d.Firmware != "2.800.0000.0.R" || d.FirmwareData != "2022-01-10" {
		t.Fatalf("firmware: %+v", d)
	}
	if d.Hardware != "1.00" || d.Serie != "FALSO0001" || d.MAC != "00:11:22:33:44:55" {
		t.Fatalf("hardware/série/mac: %+v", d)
	}
	if len(d.Canais) != 2 || d.Canais[0] != (cofre.EstadoCanal{Numero: 1, Resolucao: "1920x1080", Codec: "H.265", FPS: 20, Audio: true, Movimento: true}) {
		t.Fatalf("canais: %+v", d.Canais)
	}
	if d.Canais[1] != (cofre.EstadoCanal{Numero: 2, Resolucao: "1280x720", Codec: "H.264"}) {
		t.Fatalf("canal 2: %+v", d.Canais[1])
	}
	// Câmera remota (getCameraAll): dados sim, senha nunca.
	if len(d.Cameras) != 1 {
		t.Fatalf("câmeras remotas: %+v", d.Cameras)
	}
	c := d.Cameras[0]
	if c != (cofre.CameraRemota{Canal: 1, Nome: "Entrada", IP: "10.1.1.11", Modelo: "VIP-1230", Serie: "CAM0001", MAC: "aa:bb:cc:dd:ee:ff", Protocolo: "Private", Habilitada: true}) {
		t.Fatalf("câmera remota: %+v", c)
	}
}
