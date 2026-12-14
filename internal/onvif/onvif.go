// Package onvif é um cliente ONVIF mínimo (padrão aberto, especificação
// pública: ONVIF Core e Media). Autenticação WS-Security UsernameToken com
// PasswordDigest (OASIS WSS UsernameToken Profile 1.0):
//
//	Digest = Base64(SHA1(nonce + created + senha))
package onvif

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrRecusado: o aparelho recusou o usuário ou a senha no ONVIF.
var ErrRecusado = errors.New("o aparelho recusou o usuário ou a senha no ONVIF")

// Cliente fala com o serviço de dispositivo de um aparelho.
type Cliente struct {
	Base    string // http://host:porta
	Usuario string
	Senha   string
	HTTP    *http.Client
	// Agora permite aos testes fixar a hora de criação do token.
	Agora func() time.Time
}

// Novo cria o cliente para http://host:porta.
func Novo(host string, porta int, usuario, senha string) *Cliente {
	return &Cliente{
		Base: fmt.Sprintf("http://%s:%d", host, porta), Usuario: usuario, Senha: senha,
		HTTP: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		Agora: time.Now,
	}
}

// Token monta o cabeçalho WS-Security.
func Token(usuario, senha string, nonce []byte, criado time.Time) string {
	c := criado.UTC().Format("2006-01-02T15:04:05Z")
	h := sha1.New()
	h.Write(nonce)
	io.WriteString(h, c)
	io.WriteString(h, senha)
	digest := base64.StdEncoding.EncodeToString(h.Sum(nil))
	var u bytes.Buffer
	xml.EscapeText(&u, []byte(usuario))
	return `<wsse:Security s:mustUnderstand="1" xmlns:wsse="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd" xmlns:wsu="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">` +
		`<wsse:UsernameToken><wsse:Username>` + u.String() + `</wsse:Username>` +
		`<wsse:Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">` + digest + `</wsse:Password>` +
		`<wsse:Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(nonce) + `</wsse:Nonce>` +
		`<wsu:Created>` + c + `</wsu:Created></wsse:UsernameToken></wsse:Security>`
}

// chamar manda o corpo SOAP (com o token) e devolve a resposta.
func (c *Cliente) chamar(ctx context.Context, caminho, corpo string) ([]byte, error) {
	nonce := make([]byte, 16)
	rand.Read(nonce)
	env := `<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">` +
		`<s:Header>` + Token(c.Usuario, c.Senha, nonce, c.Agora()) + `</s:Header><s:Body>` + corpo + `</s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+caminho, strings.NewReader(env))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusUnauthorized || bytes.Contains(b, []byte("NotAuthorized")) || bytes.Contains(b, []byte("FailedAuthentication")) {
		return nil, ErrRecusado
	}
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("o aparelho respondeu %s no ONVIF: %s", res.Status, falha(b))
	}
	return b, nil
}

// falha resume o motivo de um SOAP Fault.
func falha(b []byte) string {
	var f struct {
		Texto []string `xml:"Body>Fault>Reason>Text"`
	}
	if xml.Unmarshal(b, &f) == nil && len(f.Texto) > 0 {
		return strings.Join(f.Texto, "; ")
	}
	t := strings.TrimSpace(string(b))
	if len(t) > 160 {
		t = t[:160] + "…"
	}
	return t
}

// Dispositivo é o que GetDeviceInformation devolve.
type Dispositivo struct {
	Fabricante string `xml:"Body>GetDeviceInformationResponse>Manufacturer"`
	Modelo     string `xml:"Body>GetDeviceInformationResponse>Model"`
	Firmware   string `xml:"Body>GetDeviceInformationResponse>FirmwareVersion"`
	Serie      string `xml:"Body>GetDeviceInformationResponse>SerialNumber"`
}

// Informacoes pede GetDeviceInformation (exige login).
func (c *Cliente) Informacoes(ctx context.Context) (*Dispositivo, error) {
	b, err := c.chamar(ctx, "/onvif/device_service", `<GetDeviceInformation xmlns="http://www.onvif.org/ver10/device/wsdl"/>`)
	if err != nil {
		return nil, err
	}
	var d Dispositivo
	if err := xml.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("resposta ONVIF ilegível: %w", err)
	}
	return &d, nil
}

// Perfil é um perfil de mídia (um stream de uma câmera).
type Perfil struct {
	Token string `xml:"token,attr"`
	Nome  string `xml:"Name"`
}

// Perfis pede GetProfiles ao serviço de mídia.
func (c *Cliente) Perfis(ctx context.Context) ([]Perfil, error) {
	b, err := c.chamar(ctx, "/onvif/media_service", `<GetProfiles xmlns="http://www.onvif.org/ver10/media/wsdl"/>`)
	if err != nil {
		return nil, err
	}
	var r struct {
		Perfis []Perfil `xml:"Body>GetProfilesResponse>Profiles"`
	}
	if err := xml.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("resposta ONVIF ilegível: %w", err)
	}
	return r.Perfis, nil
}

// EnderecoRTSP pede GetStreamUri (RTP sobre RTSP) para o perfil.
func (c *Cliente) EnderecoRTSP(ctx context.Context, perfil string) (string, error) {
	var tok bytes.Buffer
	xml.EscapeText(&tok, []byte(perfil))
	b, err := c.chamar(ctx, "/onvif/media_service", `<GetStreamUri xmlns="http://www.onvif.org/ver10/media/wsdl">`+
		`<StreamSetup><Stream xmlns="http://www.onvif.org/ver10/schema">RTP-Unicast</Stream>`+
		`<Transport xmlns="http://www.onvif.org/ver10/schema"><Protocol>RTSP</Protocol></Transport></StreamSetup>`+
		`<ProfileToken>`+tok.String()+`</ProfileToken></GetStreamUri>`)
	if err != nil {
		return "", err
	}
	var r struct {
		URI string `xml:"Body>GetStreamUriResponse>MediaUri>Uri"`
	}
	if err := xml.Unmarshal(b, &r); err != nil || r.URI == "" {
		return "", fmt.Errorf("resposta ONVIF sem endereço RTSP")
	}
	return r.URI, nil
}
