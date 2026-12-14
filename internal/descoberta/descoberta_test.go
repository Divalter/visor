package descoberta

import (
	"context"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"
)

// responder é um aparelho fictício: responde a cada Probe com as respostas dadas.
func responder(t *testing.T, resps ...func(id string) string) string {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	re := regexp.MustCompile(`<w:MessageID>([^<]+)</w:MessageID>`)
	go func() {
		buf := make([]byte, 8192)
		for {
			n, de, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			m := re.FindSubmatch(buf[:n])
			if m == nil || !strings.Contains(string(buf[:n]), "/discovery/Probe<") {
				continue
			}
			for _, r := range resps {
				c.WriteToUDP([]byte(r(string(m[1]))), de)
			}
		}
	}()
	return c.LocalAddr().String()
}

func match(id, epr, scopes, xaddrs string) string {
	return `<?xml version="1.0"?><SOAP-ENV:Envelope xmlns:SOAP-ENV="http://www.w3.org/2003/05/soap-envelope" ` +
		`xmlns:wsa="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery">` +
		`<SOAP-ENV:Header><wsa:RelatesTo>` + id + `</wsa:RelatesTo></SOAP-ENV:Header><SOAP-ENV:Body><d:ProbeMatches><d:ProbeMatch>` +
		`<wsa:EndpointReference><wsa:Address>` + epr + `</wsa:Address></wsa:EndpointReference>` +
		`<d:Types>dn:NetworkVideoTransmitter tds:Device</d:Types><d:Scopes>` + scopes + `</d:Scopes>` +
		`<d:XAddrs>` + xaddrs + `</d:XAddrs></d:ProbeMatch></d:ProbeMatches></SOAP-ENV:Body></SOAP-ENV:Envelope>`
}

func TestBuscar(t *testing.T) {
	escopo := "onvif://www.onvif.org/type/video_encoder onvif://www.onvif.org/name/Gravador%20Teste onvif://www.onvif.org/hardware/NVD-1404 onvif://www.onvif.org/location/"
	dst := responder(t,
		func(id string) string {
			return match(id, "urn:uuid:aaa", escopo, "http://10.9.8.7/onvif/device_service http://[fe80::1]/onvif/device_service")
		},
		func(id string) string { return match("uuid:de-outra-busca", "urn:uuid:bbb", "", "http://10.0.0.1/") },
		func(string) string { return "isso não é xml" },
		func(id string) string { return match(id, "urn:uuid:ccc", "onvif://www.onvif.org/name/Cam", "") },
	)
	inicio := time.Now()
	as, err := Buscar(context.Background(), dst, 300*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(inicio); d < 250*time.Millisecond || d > 2*time.Second {
		t.Fatalf("esperou %v", d)
	}
	// Cada aparelho responde aos dois Probes: tem que vir uma vez só.
	if len(as) != 2 {
		t.Fatalf("%d aparelhos: %+v", len(as), as)
	}
	a, b := as[0], as[1]
	if a.IP != "10.9.8.7" || a.Nome != "Gravador Teste" || a.Modelo != "NVD-1404" || len(a.Enderecos) != 2 {
		t.Fatalf("primeiro: %+v", a)
	}
	if b.IP != "127.0.0.1" || b.Nome != "Cam" {
		t.Fatalf("sem XAddrs, o IP é de quem respondeu: %+v", b)
	}
}

func TestBuscarCancelado(t *testing.T) {
	dst := responder(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	inicio := time.Now()
	as, err := Buscar(ctx, dst, 5*time.Second)
	if err != nil || len(as) != 0 || time.Since(inicio) > time.Second {
		t.Fatalf("%v %v em %v", as, err, time.Since(inicio))
	}
}

func TestProbe(t *testing.T) {
	p := string(probe("uuid:x", "dn:NetworkVideoTransmitter"))
	for _, s := range []string{"<w:MessageID>uuid:x</w:MessageID>", "discovery/Probe<", "<d:Types>dn:NetworkVideoTransmitter</d:Types>"} {
		if !strings.Contains(p, s) {
			t.Fatalf("falta %s", s)
		}
	}
	if strings.Contains(string(probe("uuid:x", "")), "Types") {
		t.Fatal("Probe sem tipo levou Types")
	}
	if !regexp.MustCompile(`^uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(novoID()) {
		t.Fatal(novoID())
	}
}
