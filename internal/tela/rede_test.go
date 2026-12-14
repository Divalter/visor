package tela

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"davlivre/internal/descoberta"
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

func TestVarrerRede(t *testing.T) {
	// "Gravador" em 127.0.0.1: só a porta RTSP aberta.
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	var rtsp int
	fmt.Sscan(p, &rtsp)
	fechada, _ := net.Listen("tcp4", "127.0.0.1:0")
	_, pf, _ := net.SplitHostPort(fechada.Addr().String())
	var nada int
	fmt.Sscan(pf, &nada)
	fechada.Close()
	antes := sondaVarredura
	sondaVarredura = descoberta.Sonda{PortaHTTP: nada, PortaRTSP: rtsp, Outras: []int{}, PortaWSD: nada, Espera: 200 * time.Millisecond}
	t.Cleanup(func() { sondaVarredura = antes })

	c, _ := subir(t)
	if res, b := c.postar("/api/rede/varrer", map[string]string{"redes": "10.0.0.0/8"}); res.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), "limite") {
		t.Fatalf("/8: %d %s", res.StatusCode, b)
	}
	if res, b := c.postar("/api/rede/varrer", map[string]string{"redes": "127.0.0.1-3"}); res.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	var v struct {
		Rodando bool                `json:"rodando"`
		Total   int                 `json:"total"`
		Feitos  int                 `json:"feitos"`
		Achados []descoberta.Achado `json:"achados"`
	}
	fim := time.Now().Add(10 * time.Second)
	for {
		_, b := c.pedir("GET", "/api/rede/varredura", nil, nil)
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		if !v.Rodando || time.Now().After(fim) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if v.Rodando || v.Total != 3 || v.Feitos != 3 || len(v.Achados) != 1 || v.Achados[0].IP != "127.0.0.1" {
		t.Fatalf("%+v", v)
	}
	if res, b := c.pedir("GET", "/api/rede/locais", nil, nil); res.StatusCode != http.StatusOK || !strings.Contains(string(b), `"redes"`) {
		t.Fatalf("locais: %d %s", res.StatusCode, b)
	}
}
