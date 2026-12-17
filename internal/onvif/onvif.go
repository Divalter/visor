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
	"crypto/tls"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"visor/internal/digest"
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
	// Deslocamento é o relógio do aparelho menos o deste computador: o
	// token leva a hora do aparelho, que recusa horas muito diferentes.
	Deslocamento time.Duration
	// Caminhos dos serviços (de GetCapabilities). Vazio = o padrão.
	Media, PTZ string
	// Media2 é o caminho do serviço de mídia novo (ONVIF Media2, ver20),
	// de GetServices. UsarMedia2: os perfis vieram dele, e os endereços
	// de vídeo e foto também são pedidos a ele.
	Media2     string
	UsarMedia2 bool
	// Busca, Reproducao e Gravacao: caminhos dos serviços de busca, de
	// reprodução e de gravações (Profile G), de GetServices.
	Busca, Reproducao, Gravacao string
}

const (
	nsMedia1 = "http://www.onvif.org/ver10/media/wsdl"
	nsMedia2 = "http://www.onvif.org/ver20/media/wsdl"
	nsPTZ    = "http://www.onvif.org/ver20/ptz/wsdl"
	nsBusca  = "http://www.onvif.org/ver10/search/wsdl"
	nsReplay = "http://www.onvif.org/ver10/replay/wsdl"
	nsRec    = "http://www.onvif.org/ver10/recording/wsdl"
	nsTT     = "http://www.onvif.org/ver10/schema"
)

const caminhoDispositivo = "/onvif/device_service"

// Novo cria o cliente para host:porta. Com seguro, fala HTTPS (TLS),
// aceitando o certificado próprio do aparelho sem conferir (aparelho da
// rede local, de cert autoassinado).
func Novo(host string, porta int, usuario, senha string, seguro bool) *Cliente {
	esquema := "http"
	cli := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	if seguro {
		esquema = "https"
		cli.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	}
	return &Cliente{
		Base: fmt.Sprintf("%s://%s:%d", esquema, host, porta), Usuario: usuario, Senha: senha,
		HTTP:  cli,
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
	return c.enviar(ctx, caminho, Token(c.Usuario, c.Senha, nonce, c.Agora().Add(c.Deslocamento)), corpo)
}

// enviar manda o envelope SOAP, com ou sem cabeçalho de segurança. Se o
// aparelho recusar no HTTP com um desafio Digest (o ONVIF Core também
// aceita a autenticação Digest do HTTP, RFC 7616), repete uma vez só,
// assinando com o Digest e sem o token. Basic nunca: mandaria a senha.
func (c *Cliente) enviar(ctx context.Context, caminho, cabecalho, corpo string) ([]byte, error) {
	res, b, err := c.postar(ctx, caminho, cabecalho, corpo, "")
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusUnauthorized && cabecalho != "" && c.Usuario != "" {
		d, e := digest.LerDesafios(res.Header.Values("WWW-Authenticate"))
		if e == nil && d.Esquema == "Digest" {
			u, _ := url.Parse(c.Base + caminho)
			res, b, err = c.postar(ctx, caminho, "", corpo, d.Autorizacao(http.MethodPost, u.RequestURI(), c.Usuario, c.Senha, 1))
			if err != nil {
				return nil, err
			}
		}
	}
	if res.StatusCode == http.StatusUnauthorized || bytes.Contains(b, []byte("NotAuthorized")) || bytes.Contains(b, []byte("FailedAuthentication")) {
		return nil, ErrRecusado
	}
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("o aparelho respondeu %s no ONVIF: %s", res.Status, falha(b))
	}
	return b, nil
}

func (c *Cliente) postar(ctx context.Context, caminho, cabecalho, corpo, autorizacao string) (*http.Response, []byte, error) {
	env := `<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">` +
		`<s:Header>` + cabecalho + `</s:Header><s:Body>` + corpo + `</s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+caminho, strings.NewReader(env))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	if autorizacao != "" {
		req.Header.Set("Authorization", autorizacao)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, nil, err
	}
	return res, b, nil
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
	Hardware   string `xml:"Body>GetDeviceInformationResponse>HardwareId"`
}

// Informacoes pede GetDeviceInformation (exige login).
func (c *Cliente) Informacoes(ctx context.Context) (*Dispositivo, error) {
	b, err := c.chamar(ctx, caminhoDispositivo, `<GetDeviceInformation xmlns="http://www.onvif.org/ver10/device/wsdl"/>`)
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
	Token   string `xml:"token,attr"`
	Nome    string `xml:"Name"`
	Fonte   string `xml:"VideoSourceConfiguration>SourceToken"`
	Largura int    `xml:"VideoEncoderConfiguration>Resolution>Width"`
	Altura  int    `xml:"VideoEncoderConfiguration>Resolution>Height"`
	// PTZ: o perfil tem configuração de PTZ.
	PTZ *struct{} `xml:"PTZConfiguration"`
}

func (c *Cliente) media() string {
	if c.Media != "" {
		return c.Media
	}
	return caminhoDispositivo
}

func escapar(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// caminhoDe tira o caminho de um XAddr. O endereço que o aparelho anuncia
// pode ser o da rede interna dele: só o caminho é usado.
func caminhoDe(xaddr string) string {
	u, err := url.Parse(strings.TrimSpace(xaddr))
	if err != nil || u.Path == "" {
		return ""
	}
	return u.RequestURI()
}

// Servicos guarda os caminhos dos serviços de mídia (antigo e novo) e de
// PTZ: pede GetCapabilities (Core, todas as versões) e GetServices (Core
// 2.x em diante, o único que lista o Media2). Erro só se os dois falharem.
func (c *Cliente) Servicos(ctx context.Context) error {
	b, err1 := c.chamar(ctx, caminhoDispositivo, `<GetCapabilities xmlns="http://www.onvif.org/ver10/device/wsdl"><Category>All</Category></GetCapabilities>`)
	if err1 == nil {
		var r struct {
			Media string `xml:"Body>GetCapabilitiesResponse>Capabilities>Media>XAddr"`
			PTZ   string `xml:"Body>GetCapabilitiesResponse>Capabilities>PTZ>XAddr"`
		}
		if err := xml.Unmarshal(b, &r); err != nil {
			err1 = fmt.Errorf("resposta ONVIF ilegível: %w", err)
		} else {
			c.Media, c.PTZ = caminhoDe(r.Media), caminhoDe(r.PTZ)
		}
	}
	if errors.Is(err1, ErrRecusado) {
		return err1
	}
	b, err2 := c.chamar(ctx, caminhoDispositivo, `<GetServices xmlns="http://www.onvif.org/ver10/device/wsdl"><IncludeCapability>false</IncludeCapability></GetServices>`)
	if err2 == nil {
		var r struct {
			Servicos []struct {
				NS    string `xml:"Namespace"`
				XAddr string `xml:"XAddr"`
			} `xml:"Body>GetServicesResponse>Service"`
		}
		if err := xml.Unmarshal(b, &r); err != nil {
			err2 = fmt.Errorf("resposta ONVIF ilegível: %w", err)
		}
		for _, s := range r.Servicos {
			p := caminhoDe(s.XAddr)
			switch strings.TrimSpace(s.NS) {
			case nsMedia1:
				if c.Media == "" {
					c.Media = p
				}
			case nsMedia2:
				c.Media2 = p
			case nsPTZ:
				if c.PTZ == "" {
					c.PTZ = p
				}
			case nsBusca:
				c.Busca = p
			case nsReplay:
				c.Reproducao = p
			case nsRec:
				c.Gravacao = p
			}
		}
	}
	if err1 != nil && err2 != nil {
		return err1
	}
	return nil
}

// Pedir manda um corpo SOAP qualquer e devolve a resposta crua (para o
// diagnóstico).
func (c *Cliente) Pedir(ctx context.Context, caminho, corpo string) ([]byte, error) {
	return c.chamar(ctx, caminho, corpo)
}

// Perfis pede GetProfiles ao serviço de mídia. Se ele não der nenhum e o
// aparelho tiver o Media2, pede a este (e passa a usá-lo).
func (c *Cliente) Perfis(ctx context.Context) ([]Perfil, error) {
	ps, err := c.perfis1(ctx)
	if errors.Is(err, ErrRecusado) || (err == nil && len(ps) > 0) || c.Media2 == "" {
		return ps, err
	}
	ps2, err2 := c.perfis2(ctx)
	if err2 == nil && len(ps2) > 0 {
		c.UsarMedia2 = true
		return ps2, nil
	}
	if err != nil {
		return nil, err
	}
	return ps, err2
}

func (c *Cliente) perfis1(ctx context.Context) ([]Perfil, error) {
	b, err := c.chamar(ctx, c.media(), `<GetProfiles xmlns="`+nsMedia1+`"/>`)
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

// perfis2 pede GetProfiles ao Media2 (ONVIF Media2 Service, ver20).
func (c *Cliente) perfis2(ctx context.Context) ([]Perfil, error) {
	b, err := c.chamar(ctx, c.Media2, `<GetProfiles xmlns="`+nsMedia2+`"><Type>All</Type></GetProfiles>`)
	if err != nil {
		return nil, err
	}
	var r struct {
		Perfis []struct {
			Token   string    `xml:"token,attr"`
			Nome    string    `xml:"Name"`
			Fonte   string    `xml:"Configurations>VideoSource>SourceToken"`
			Largura int       `xml:"Configurations>VideoEncoder>Resolution>Width"`
			Altura  int       `xml:"Configurations>VideoEncoder>Resolution>Height"`
			PTZ     *struct{} `xml:"Configurations>PTZ"`
		} `xml:"Body>GetProfilesResponse>Profiles"`
	}
	if err := xml.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("resposta ONVIF ilegível: %w", err)
	}
	ps := make([]Perfil, 0, len(r.Perfis))
	for _, p := range r.Perfis {
		ps = append(ps, Perfil{Token: p.Token, Nome: p.Nome, Fonte: p.Fonte, Largura: p.Largura, Altura: p.Altura, PTZ: p.PTZ})
	}
	return ps, nil
}

func (c *Cliente) uri(ctx context.Context, corpo, resposta string) (string, error) {
	caminho := c.media()
	if c.UsarMedia2 {
		caminho = c.Media2
	}
	return c.uriEm(ctx, caminho, corpo, resposta)
}

// uriEm pede um endereço e o tira da resposta (MediaUri>Uri ou Uri).
func (c *Cliente) uriEm(ctx context.Context, caminho, corpo, resposta string) (string, error) {
	b, err := c.chamar(ctx, caminho, corpo)
	if err != nil {
		return "", err
	}
	var r struct {
		Corpo struct {
			Resp []struct {
				XMLName xml.Name
				URI     string `xml:"MediaUri>Uri"` // Media
				URI2    string `xml:"Uri"`          // Media2
			} `xml:",any"`
		} `xml:"Body"`
	}
	if err := xml.Unmarshal(b, &r); err == nil {
		for _, x := range r.Corpo.Resp {
			if x.XMLName.Local != resposta {
				continue
			}
			if u := strings.TrimSpace(x.URI + x.URI2); u != "" {
				return u, nil
			}
		}
	}
	return "", fmt.Errorf("resposta ONVIF sem endereço (%s)", resposta)
}

// EnderecoRTSP pede GetStreamUri (RTP sobre RTSP) para o perfil.
func (c *Cliente) EnderecoRTSP(ctx context.Context, perfil string) (string, error) {
	if c.UsarMedia2 {
		return c.uri(ctx, `<GetStreamUri xmlns="`+nsMedia2+`"><Protocol>RTSP</Protocol><ProfileToken>`+
			escapar(perfil)+`</ProfileToken></GetStreamUri>`, "GetStreamUriResponse")
	}
	return c.uri(ctx, `<GetStreamUri xmlns="http://www.onvif.org/ver10/media/wsdl">`+
		`<StreamSetup><Stream xmlns="http://www.onvif.org/ver10/schema">RTP-Unicast</Stream>`+
		`<Transport xmlns="http://www.onvif.org/ver10/schema"><Protocol>RTSP</Protocol></Transport></StreamSetup>`+
		`<ProfileToken>`+escapar(perfil)+`</ProfileToken></GetStreamUri>`, "GetStreamUriResponse")
}

// EnderecoFoto pede GetSnapshotUri (um JPEG por HTTP) para o perfil.
func (c *Cliente) EnderecoFoto(ctx context.Context, perfil string) (string, error) {
	ns := nsMedia1
	if c.UsarMedia2 {
		ns = nsMedia2
	}
	return c.uri(ctx, `<GetSnapshotUri xmlns="`+ns+`"><ProfileToken>`+
		escapar(perfil)+`</ProfileToken></GetSnapshotUri>`, "GetSnapshotUriResponse")
}

// CaminhoRTSP tira de um endereço rtsp:// (ou rtsps://) só o caminho com a consulta
// (sem host, porta nem usuário e senha embutidos).
func CaminhoRTSP(endereco string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(endereco))
	if err != nil || u.Scheme != "rtsp" && u.Scheme != "rtsps" {
		return "", fmt.Errorf("endereço de vídeo inesperado: %q", semUsuario(endereco))
	}
	return u.RequestURI(), nil
}

// semUsuario apaga usuário e senha embutidos num endereço.
func semUsuario(endereco string) string {
	if u, err := url.Parse(endereco); err == nil && u.User != nil {
		u.User = nil
		return u.String()
	}
	return endereco
}

// Hora pede GetSystemDateAndTime, que dispensa login. Devolve a hora UTC
// e a hora local do aparelho (sem fuso; igual à UTC se ele não informar).
func (c *Cliente) Hora(ctx context.Context) (utc, local time.Time, err error) {
	b, err := c.enviar(ctx, caminhoDispositivo, "", `<GetSystemDateAndTime xmlns="http://www.onvif.org/ver10/device/wsdl"/>`)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	type dataHora struct {
		Ano  int `xml:"Date>Year"`
		Mes  int `xml:"Date>Month"`
		Dia  int `xml:"Date>Day"`
		Hora int `xml:"Time>Hour"`
		Min  int `xml:"Time>Minute"`
		Seg  int `xml:"Time>Second"`
	}
	var r struct {
		UTC   *dataHora `xml:"Body>GetSystemDateAndTimeResponse>SystemDateAndTime>UTCDateTime"`
		Local *dataHora `xml:"Body>GetSystemDateAndTimeResponse>SystemDateAndTime>LocalDateTime"`
	}
	if err := xml.Unmarshal(b, &r); err != nil || r.UTC == nil || r.UTC.Ano == 0 {
		return time.Time{}, time.Time{}, errors.New("resposta ONVIF sem a hora do aparelho")
	}
	t := func(d *dataHora) time.Time {
		return time.Date(d.Ano, time.Month(d.Mes), d.Dia, d.Hora, d.Min, d.Seg, 0, time.UTC)
	}
	utc = t(r.UTC)
	local = utc
	if r.Local != nil && r.Local.Ano != 0 {
		local = t(r.Local)
	}
	return utc, local, nil
}

// Sincronizar acerta Deslocamento pela hora do aparelho.
func (c *Cliente) Sincronizar(ctx context.Context) error {
	antes := c.Agora()
	utc, _, err := c.Hora(ctx)
	if err != nil {
		return err
	}
	meio := antes.Add(c.Agora().Sub(antes) / 2)
	c.Deslocamento = utc.Sub(meio.UTC()).Round(time.Second)
	return nil
}

// ErrSemPTZ: o aparelho não oferece o serviço de PTZ.
var ErrSemPTZ = errors.New("esse gravador não oferece PTZ pelo ONVIF")

// Mover começa um movimento contínuo: pan e tilt em x e y, zoom em z, de
// -1 a 1 (ContinuousMove do serviço de PTZ).
func (c *Cliente) Mover(ctx context.Context, perfil string, x, y, z float64) error {
	if c.PTZ == "" {
		return ErrSemPTZ
	}
	vel := ""
	if x != 0 || y != 0 {
		vel += fmt.Sprintf(`<PanTilt xmlns="http://www.onvif.org/ver10/schema" x="%.2f" y="%.2f"/>`, x, y)
	}
	if z != 0 {
		vel += fmt.Sprintf(`<Zoom xmlns="http://www.onvif.org/ver10/schema" x="%.2f"/>`, z)
	}
	_, err := c.chamar(ctx, c.PTZ, `<ContinuousMove xmlns="http://www.onvif.org/ver20/ptz/wsdl"><ProfileToken>`+
		escapar(perfil)+`</ProfileToken><Velocity>`+vel+`</Velocity></ContinuousMove>`)
	return err
}

// Parar para o pan, o tilt e o zoom.
func (c *Cliente) Parar(ctx context.Context, perfil string) error {
	if c.PTZ == "" {
		return ErrSemPTZ
	}
	_, err := c.chamar(ctx, c.PTZ, `<Stop xmlns="http://www.onvif.org/ver20/ptz/wsdl"><ProfileToken>`+
		escapar(perfil)+`</ProfileToken><PanTilt>true</PanTilt><Zoom>true</Zoom></Stop>`)
	return err
}

// Camera junta os perfis de uma mesma fonte de vídeo: o maior é o
// principal e o menor, o extra (vazio se a fonte só tem um perfil).
type Camera struct {
	Fonte            string
	Principal, Extra Perfil
	// Empate: os dois perfis declaram a mesma resolução (ou nenhuma), e o
	// principal ficou sendo o que apareceu primeiro.
	Empate bool
}

// Trocar inverte o principal e o extra.
func (c *Camera) Trocar() { c.Principal, c.Extra = c.Extra, c.Principal }

// Cameras agrupa os perfis pela fonte de vídeo, na ordem em que aparecem.
// Perfil sem fonte informada vira uma câmera só dele.
func Cameras(perfis []Perfil) []Camera {
	var cams []Camera
	pos := map[string]int{}
	area := func(p Perfil) int { return p.Largura * p.Altura }
	for _, p := range perfis {
		if p.Token == "" {
			continue
		}
		i, ok := pos[p.Fonte]
		if !ok || p.Fonte == "" {
			pos[p.Fonte] = len(cams)
			cams = append(cams, Camera{Fonte: p.Fonte, Principal: p})
			continue
		}
		c := &cams[i]
		switch {
		case area(p) > area(c.Principal):
			if c.Extra.Token == "" {
				c.Extra = c.Principal
			}
			c.Principal = p
		case c.Extra.Token == "" || area(p) < area(c.Extra):
			c.Extra = p
		}
	}
	for i := range cams {
		c := &cams[i]
		c.Empate = c.Extra.Token != "" && area(c.Principal) == area(c.Extra)
	}
	return cams
}
