package onvif

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// O digest segue a fórmula do UsernameToken Profile, conferida à parte.
func TestToken(t *testing.T) {
	nonce := []byte("0123456789abcdef")
	criado := time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC)
	h := sha1.Sum([]byte("0123456789abcdef" + "2026-12-14T13:00:00Z" + "s3nha"))
	tok := Token("a<b", "s3nha", nonce, criado)
	for _, parte := range []string{base64.StdEncoding.EncodeToString(h[:]), "<wsse:Username>a&lt;b</wsse:Username>",
		base64.StdEncoding.EncodeToString(nonce), "<wsu:Created>2026-12-14T13:00:00Z</wsu:Created>", "#PasswordDigest"} {
		if !strings.Contains(tok, parte) {
			t.Fatalf("falta %s em %s", parte, tok)
		}
	}
}

// aparelho confere o token com a senha e responde como um ONVIF real.
func aparelho(t *testing.T, senha string) *httptest.Server {
	re := regexp.MustCompile(`#PasswordDigest">([^<]+)</wsse:Password><wsse:Nonce[^>]*>([^<]+)</wsse:Nonce><wsu:Created>([^<]+)<`)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		m := re.FindStringSubmatch(string(b))
		ok := false
		if m != nil {
			nonce, _ := base64.StdEncoding.DecodeString(m[2])
			h := sha1.Sum(append(append(nonce, m[3]...), senha...))
			ok = m[1] == base64.StdEncoding.EncodeToString(h[:])
		}
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><s:Fault><s:Code><s:Subcode><s:Value>ter:NotAuthorized</s:Value></s:Subcode></s:Code></s:Fault></s:Body></s:Envelope>`)
			return
		}
		corpo := string(b)
		switch {
		case strings.Contains(corpo, "GetDeviceInformation"):
			io.WriteString(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><tds:GetDeviceInformationResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:Manufacturer>Fic</tds:Manufacturer><tds:Model>DVR-X</tds:Model><tds:FirmwareVersion>1.0</tds:FirmwareVersion><tds:SerialNumber>S1</tds:SerialNumber></tds:GetDeviceInformationResponse></s:Body></s:Envelope>`)
		case strings.Contains(corpo, "GetProfiles"):
			io.WriteString(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetProfilesResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl"><trt:Profiles token="P0"><tt:Name xmlns:tt="http://www.onvif.org/ver10/schema">Principal</tt:Name></trt:Profiles></trt:GetProfilesResponse></s:Body></s:Envelope>`)
		case strings.Contains(corpo, "GetStreamUri"):
			io.WriteString(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><trt:GetStreamUriResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl"><trt:MediaUri><tt:Uri xmlns:tt="http://www.onvif.org/ver10/schema">rtsp://h:554/cam/realmonitor?channel=1&amp;subtype=0</tt:Uri></trt:MediaUri></trt:GetStreamUriResponse></s:Body></s:Envelope>`)
		}
	}))
}

func TestCliente(t *testing.T) {
	s := aparelho(t, "certa")
	defer s.Close()
	c := Novo("x", 1, "admin", "certa")
	c.Base = s.URL
	d, err := c.Informacoes(context.Background())
	if err != nil || d.Modelo != "DVR-X" || d.Firmware != "1.0" {
		t.Fatalf("%+v %v", d, err)
	}
	ps, err := c.Perfis(context.Background())
	if err != nil || len(ps) != 1 || ps[0].Token != "P0" {
		t.Fatalf("%+v %v", ps, err)
	}
	u, err := c.EnderecoRTSP(context.Background(), "P0")
	if err != nil || u != "rtsp://h:554/cam/realmonitor?channel=1&subtype=0" {
		t.Fatalf("%q %v", u, err)
	}
	c.Senha = "errada"
	if _, err := c.Informacoes(context.Background()); !errors.Is(err, ErrRecusado) {
		t.Fatalf("senha errada: %v", err)
	}
}
