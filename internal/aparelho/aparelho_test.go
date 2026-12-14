package aparelho

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"davlivre/internal/cofre"
	"davlivre/internal/digest"
	"davlivre/internal/falso"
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
