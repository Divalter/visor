// Package descoberta procura gravadores e câmeras na rede local pelo
// WS-Discovery (padrão OASIS usado pelo ONVIF): manda um Probe em multicast
// (239.255.255.250:3702, TTL 1, não sai da rede local) e junta as respostas.
package descoberta

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Multicast é o endereço padrão do WS-Discovery.
const Multicast = "239.255.255.250:3702"

// Aparelho encontrado na rede.
type Aparelho struct {
	IP         string   `json:"ip"`
	Nome       string   `json:"nome,omitempty"`
	Modelo     string   `json:"modelo,omitempty"`
	Fabricante string   `json:"fabricante,omitempty"`
	Enderecos  []string `json:"enderecos,omitempty"` // XAddrs (serviço ONVIF)
	Tipos      string   `json:"tipos,omitempty"`
	id         string
}

const maxAparelhos = 512

func novoID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return "uuid:" + h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// probe monta a mensagem; tipos vazio pede todos os aparelhos.
func probe(id, tipos string) []byte {
	t := ""
	if tipos != "" {
		t = "<d:Types>" + tipos + "</d:Types>"
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>` +
		`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" ` +
		`xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
		`<e:Header><w:MessageID>` + id + `</w:MessageID>` +
		`<w:To e:mustUnderstand="true">urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
		`<w:Action e:mustUnderstand="true">http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>` +
		`<e:Body><d:Probe>` + t + `</d:Probe></e:Body></e:Envelope>`)
}

type resposta struct {
	RelatesTo string `xml:"Header>RelatesTo"`
	Matches   []struct {
		Endereco string `xml:"EndpointReference>Address"`
		Tipos    string `xml:"Types"`
		Scopes   string `xml:"Scopes"`
		XAddrs   string `xml:"XAddrs"`
	} `xml:"Body>ProbeMatches>ProbeMatch"`
}

// Buscar manda o Probe para destino (Multicast, ou um endereço só nos
// testes) e espera as respostas até o fim de espera ou do ctx.
func Buscar(ctx context.Context, destino string, espera time.Duration) ([]Aparelho, error) {
	dst, err := net.ResolveUDPAddr("udp4", destino)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.SetReadDeadline(time.Now()) })
	defer stop()

	ids := map[string]bool{}
	// Dois pedidos: só transmissores de vídeo (o que câmeras e gravadores
	// costumam anunciar) e um sem tipo, para quem anuncia outro.
	for _, tipos := range []string{"dn:NetworkVideoTransmitter", ""} {
		id := novoID()
		ids[id] = true
		if _, err := conn.WriteToUDP(probe(id, tipos), dst); err != nil {
			return nil, errors.New("não foi possível mandar a busca na rede: " + err.Error())
		}
	}
	conn.SetReadDeadline(time.Now().Add(espera))
	achados := map[string]*Aparelho{}
	buf := make([]byte, 64<<10)
	for len(achados) < maxAparelhos {
		n, de, err := conn.ReadFromUDP(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break
			}
			return nil, err
		}
		var r resposta
		if xml.Unmarshal(buf[:n], &r) != nil || (r.RelatesTo != "" && !ids[strings.TrimSpace(r.RelatesTo)]) {
			continue
		}
		for _, m := range r.Matches {
			a := lerMatch(de.IP.String(), m.Endereco, m.Tipos, m.Scopes, m.XAddrs)
			chave := a.id
			if chave == "" {
				chave = a.IP
			}
			if velho := achados[chave]; velho != nil {
				velho.Enderecos = juntar(velho.Enderecos, a.Enderecos)
				continue
			}
			achados[chave] = &a
		}
	}
	out := make([]Aparelho, 0, len(achados))
	for _, a := range achados {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := net.ParseIP(out[i].IP).To4(), net.ParseIP(out[j].IP).To4()
		if a != nil && b != nil {
			return string(a) < string(b)
		}
		return out[i].IP < out[j].IP
	})
	return out, nil
}

func juntar(a, b []string) []string {
	for _, x := range b {
		tem := false
		for _, y := range a {
			tem = tem || x == y
		}
		if !tem {
			a = append(a, x)
		}
	}
	return a
}

// lerMatch tira IP, nome e modelo de uma resposta. O IP vem dos XAddrs
// quando há; senão, de quem respondeu.
func lerMatch(origem, epr, tipos, scopes, xaddrs string) Aparelho {
	a := Aparelho{IP: origem, Tipos: strings.Join(strings.Fields(tipos), " "), id: strings.TrimSpace(epr)}
	for _, x := range strings.Fields(xaddrs) {
		u, err := url.Parse(x)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		a.Enderecos = append(a.Enderecos, x)
		if ip := net.ParseIP(u.Hostname()); ip != nil && ip.To4() != nil && a.IP == origem {
			a.IP = ip.String()
		}
	}
	for _, s := range strings.Fields(scopes) {
		resto, ok := strings.CutPrefix(s, "onvif://www.onvif.org/")
		if !ok {
			continue
		}
		campo, valor, _ := strings.Cut(resto, "/")
		if v, err := url.PathUnescape(valor); err == nil {
			valor = v
		}
		valor = strings.TrimSpace(valor)
		switch strings.ToLower(campo) {
		case "name":
			a.Nome = valor
		case "hardware":
			a.Modelo = valor
		case "mfr", "manufacturer":
			a.Fabricante = valor
		}
	}
	if len(a.Nome) > 120 {
		a.Nome = a.Nome[:120]
	}
	if len(a.Modelo) > 120 {
		a.Modelo = a.Modelo[:120]
	}
	return a
}
