package descoberta

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestAlvos(t *testing.T) {
	casos := []struct {
		texto        string
		n            int
		primeiro, ul string
	}{
		{"192.168.1.2", 1, "192.168.1.2", "192.168.1.2"},
		{"192.168.1.0/24", 254, "192.168.1.1", "192.168.1.254"},
		{"192.168.0.1/16", 65534, "192.168.0.1", "192.168.255.254"},
		{"192.168.1.1-50", 50, "192.168.1.1", "192.168.1.50"},
		{"192.168.1.250-192.168.2.5", 12, "192.168.1.250", "192.168.2.5"},
		{"10.*.0.2", 256, "10.0.0.2", "10.255.0.2"},
		{"10.*.0.0/24", 256 * 254, "10.0.0.1", "10.255.0.254"},
		{"10.0.0.5/32", 1, "10.0.0.5", "10.0.0.5"},
		{"10.0.0.4/31", 2, "10.0.0.4", "10.0.0.5"},
		// Repetidos saem uma vez só, na ordem dada.
		{"192.168.1.2, 192.168.1.0/30;192.168.1.2\n192.168.9.2", 3, "192.168.1.2", "192.168.9.2"},
	}
	for _, c := range casos {
		as, err := Alvos(c.texto, LimiteVarredura)
		if err != nil {
			t.Errorf("%q: %v", c.texto, err)
			continue
		}
		if len(as) != c.n || as[0].String() != c.primeiro || as[len(as)-1].String() != c.ul {
			t.Errorf("%q: %d (%v…%v), esperado %d (%s…%s)", c.texto, len(as), as[0], as[len(as)-1], c.n, c.primeiro, c.ul)
		}
	}
	for _, ruim := range []string{"", "10.0.0.0/8", "0.0.0.0/0", "10.0.0/24", "10.0.0.300", "10.0.0.9-10.0.0.1", "10.0.0.0/33", "a.b.c.d", "10.0.0.0/16 10.1.0.0/24"} {
		if _, err := Alvos(ruim, LimiteVarredura); err == nil {
			t.Errorf("%q: aceitou", ruim)
		}
	}
	_, err := Alvos("10.0.0.0/8", LimiteVarredura)
	if err == nil || !strings.Contains(err.Error(), "16.777.214") {
		t.Errorf("mensagem do /8: %v", err)
	}
}

func porta(t *testing.T, addr string) int {
	_, p, _ := net.SplitHostPort(addr)
	var n int
	for _, c := range p {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestSondar(t *testing.T) {
	// API HTTP que pede Digest, sem receber credencial nenhuma.
	var credencial string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		credencial += r.Header.Get("Authorization")
		w.Header().Set("WWW-Authenticate", `Digest realm="Login to ABC123", qop="auth", nonce="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer api.Close()
	rtsp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer rtsp.Close()
	go func() {
		for {
			c, err := rtsp.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	escopo := "onvif://www.onvif.org/name/Loja onvif://www.onvif.org/hardware/NVD-1404"
	wsd := responder(t, func(id string) string {
		return match(id, "urn:uuid:9", escopo, "http://127.0.0.1/onvif/device_service")
	})
	fechada, _ := net.Listen("tcp4", "127.0.0.1:0")
	pFechada := porta(t, fechada.Addr().String())
	fechada.Close()

	s := Sonda{PortaHTTP: porta(t, api.Listener.Addr().String()), PortaRTSP: porta(t, rtsp.Addr().String()),
		Outras: []int{pFechada}, PortaWSD: porta(t, wsd), Espera: 300 * time.Millisecond}
	a, ok := Sondar(context.Background(), netip.MustParseAddr("127.0.0.1"), s)
	if !ok {
		t.Fatal("não achou")
	}
	if credencial != "" {
		t.Errorf("mandou credencial: %q", credencial)
	}
	if a.Realm != "Login to ABC123" || a.HTTP != 401 || len(a.Portas) != 2 || a.Modelo != "NVD-1404" || a.Nome != "Loja" {
		t.Errorf("%+v", a)
	}

	// Nada aberto: não é aparelho.
	s2 := Sonda{PortaHTTP: pFechada, PortaRTSP: pFechada, Outras: []int{}, PortaWSD: pFechada, Espera: 200 * time.Millisecond}
	if _, ok := Sondar(context.Background(), netip.MustParseAddr("127.0.0.1"), s2); ok {
		t.Error("achou aparelho sem porta aberta")
	}

	// Varrer junta os achados e conta todos os endereços.
	alvos, _ := Alvos("127.0.0.1, 127.0.0.1-127.0.0.1", LimiteVarredura)
	var achados []Achado
	ultimo := 0
	Varrer(context.Background(), alvos, s, 4, func(a Achado) { achados = append(achados, a) }, func(n int) { ultimo = n })
	if len(achados) != 1 || ultimo != 1 {
		t.Errorf("achados %d, feitos %d", len(achados), ultimo)
	}
}
