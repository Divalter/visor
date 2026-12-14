package tela

import (
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestNomeArquivo(t *testing.T) {
	for _, c := range [][2]string{
		{"Lab fictício", "Lab-fictício"},
		{"Portão/../../etc", "Portão----etc"},
		{"\x00\n", "gravador"},
		{strings.Repeat("a", 100), strings.Repeat("a", 60)},
	} {
		if got := nomeArquivo(c[0]); got != c[1] {
			t.Errorf("%q → %q, esperado %q", c[0], got, c[1])
		}
	}
}

func TestBuscarRede(t *testing.T) {
	// Aparelho fictício respondendo ao Probe por UDP local.
	u, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	re := regexp.MustCompile(`<w:MessageID>([^<]+)</w:MessageID>`)
	go func() {
		buf := make([]byte, 8192)
		for {
			n, de, err := u.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if m := re.FindSubmatch(buf[:n]); m != nil {
				u.WriteToUDP([]byte(`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery">`+
					`<e:Header><a:RelatesTo>`+string(m[1])+`</a:RelatesTo></e:Header><e:Body><d:ProbeMatches><d:ProbeMatch>`+
					`<a:EndpointReference><a:Address>urn:uuid:1</a:Address></a:EndpointReference>`+
					`<d:Scopes>onvif://www.onvif.org/hardware/NVR-TESTE</d:Scopes><d:XAddrs>http://127.0.0.1/onvif/device_service</d:XAddrs>`+
					`</d:ProbeMatch></d:ProbeMatches></e:Body></e:Envelope>`), de)
			}
		}
	}()
	antesD, antesE := destinoBusca, esperaBusca
	destinoBusca, esperaBusca = u.LocalAddr().String(), 200*time.Millisecond
	t.Cleanup(func() { destinoBusca, esperaBusca = antesD, antesE })

	c, _ := subir(t)
	if res, _ := c.pedir("POST", "/api/rede/buscar", nil, nil); res.StatusCode == http.StatusOK {
		t.Fatal("aceitou sem o cabeçalho de mudança")
	}
	res, b := c.postar("/api/rede/buscar", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	var r struct {
		Aparelhos []achadoRede `json:"aparelhos"`
	}
	if err := json.Unmarshal(b, &r); err != nil || len(r.Aparelhos) != 1 || r.Aparelhos[0].IP != "127.0.0.1" || r.Aparelhos[0].Modelo != "NVR-TESTE" {
		t.Fatalf("%s %v", b, err)
	}
}
