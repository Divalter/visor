package onvif

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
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
	c := Novo("x", 1, "admin", "certa", false)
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

const envIni = `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:tt="http://www.onvif.org/ver10/schema"><s:Body>`
const envFim = `</s:Body></s:Envelope>`

// nvr imita um gravador de duas câmeras com serviços fora do caminho
// padrão. Guarda o caminho e o corpo de cada pedido.
func nvr(t *testing.T, pedidos *[]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		corpo := string(b)
		*pedidos = append(*pedidos, r.URL.Path+" "+corpo)
		if !strings.Contains(corpo, "GetSystemDateAndTime") && !strings.Contains(corpo, "PasswordDigest") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.WriteString(w, envIni)
		switch {
		case strings.Contains(corpo, "GetSystemDateAndTime"):
			io.WriteString(w, `<tds:GetSystemDateAndTimeResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:SystemDateAndTime>`+
				`<tt:UTCDateTime><tt:Time><tt:Hour>13</tt:Hour><tt:Minute>0</tt:Minute><tt:Second>30</tt:Second></tt:Time><tt:Date><tt:Year>2026</tt:Year><tt:Month>12</tt:Month><tt:Day>14</tt:Day></tt:Date></tt:UTCDateTime>`+
				`<tt:LocalDateTime><tt:Time><tt:Hour>10</tt:Hour><tt:Minute>0</tt:Minute><tt:Second>30</tt:Second></tt:Time><tt:Date><tt:Year>2026</tt:Year><tt:Month>12</tt:Month><tt:Day>14</tt:Day></tt:Date></tt:LocalDateTime>`+
				`</tds:SystemDateAndTime></tds:GetSystemDateAndTimeResponse>`)
		case strings.Contains(corpo, "GetCapabilities"):
			io.WriteString(w, `<tds:GetCapabilitiesResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:Capabilities>`+
				`<tt:Media><tt:XAddr>http://10.0.0.9/onvif/Media</tt:XAddr></tt:Media><tt:PTZ><tt:XAddr>http://10.0.0.9/onvif/PTZ</tt:XAddr></tt:PTZ>`+
				`</tds:Capabilities></tds:GetCapabilitiesResponse>`)
		case strings.Contains(corpo, "GetProfiles"):
			perfil := func(tok, fonte string, l, a int, ptz bool) string {
				p := ""
				if ptz {
					p = `<tt:PTZConfiguration token="z"/>`
				}
				return `<trt:Profiles token="` + tok + `"><tt:Name>` + tok + `</tt:Name><tt:VideoSourceConfiguration token="v"><tt:SourceToken>` + fonte +
					`</tt:SourceToken></tt:VideoSourceConfiguration><tt:VideoEncoderConfiguration token="e"><tt:Resolution><tt:Width>` +
					strconv.Itoa(l) + `</tt:Width><tt:Height>` + strconv.Itoa(a) + `</tt:Height></tt:Resolution></tt:VideoEncoderConfiguration>` + p + `</trt:Profiles>`
			}
			io.WriteString(w, `<trt:GetProfilesResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl">`+
				perfil("p1b", "f1", 640, 360, false)+perfil("p1a", "f1", 1920, 1080, false)+perfil("p2a", "f2", 1280, 720, true)+
				`</trt:GetProfilesResponse>`)
		case strings.Contains(corpo, "GetSnapshotUri"):
			io.WriteString(w, `<trt:GetSnapshotUriResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl"><trt:MediaUri><tt:Uri>http://10.0.0.9/onvif-http/snapshot?Profile_1</tt:Uri></trt:MediaUri></trt:GetSnapshotUriResponse>`)
		case strings.Contains(corpo, "ContinuousMove"):
			io.WriteString(w, `<tptz:ContinuousMoveResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"/>`)
		case strings.Contains(corpo, "<Stop"):
			io.WriteString(w, `<tptz:StopResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"/>`)
		}
		io.WriteString(w, envFim)
	}))
}

func TestServicosPerfisFotoPTZ(t *testing.T) {
	var pedidos []string
	s := nvr(t, &pedidos)
	defer s.Close()
	ctx := context.Background()
	c := Novo("x", 1, "u", "s", false)
	c.Base = s.URL
	c.Agora = func() time.Time { return time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC) }

	if err := c.Sincronizar(ctx); err != nil || c.Deslocamento != 30*time.Second {
		t.Fatalf("deslocamento %v %v", c.Deslocamento, err)
	}
	if strings.Contains(pedidos[0], "Security") {
		t.Fatal("a hora deve ser pedida sem login")
	}
	if _, local, _ := c.Hora(ctx); local.Hour() != 10 {
		t.Fatalf("hora local %v", local)
	}
	if err := c.Servicos(ctx); err != nil || c.Media != "/onvif/Media" || c.PTZ != "/onvif/PTZ" {
		t.Fatalf("%q %q %v", c.Media, c.PTZ, err)
	}
	if !strings.Contains(pedidos[len(pedidos)-1], "<wsu:Created>2026-12-14T13:00:30Z<") {
		t.Fatal("o token deve levar a hora do aparelho")
	}
	ps, err := c.Perfis(ctx)
	if err != nil || len(ps) != 3 || !strings.HasPrefix(pedidos[len(pedidos)-1], "/onvif/Media ") {
		t.Fatalf("%+v %v", ps, err)
	}
	cams := Cameras(ps)
	if len(cams) != 2 || cams[0].Principal.Token != "p1a" || cams[0].Extra.Token != "p1b" ||
		cams[1].Principal.Token != "p2a" || cams[1].Extra.Token != "" || cams[1].Principal.PTZ == nil || cams[0].Principal.PTZ != nil {
		t.Fatalf("%+v", cams)
	}
	u, err := c.EnderecoFoto(ctx, "p1a")
	if err != nil || u != "http://10.0.0.9/onvif-http/snapshot?Profile_1" {
		t.Fatalf("%q %v", u, err)
	}
	if err := c.Mover(ctx, "p2a", -0.5, 0, 0); err != nil || !strings.Contains(pedidos[len(pedidos)-1], `x="-0.50" y="0.00"`) ||
		!strings.HasPrefix(pedidos[len(pedidos)-1], "/onvif/PTZ ") {
		t.Fatalf("mover: %v %s", err, pedidos[len(pedidos)-1])
	}
	if err := c.Parar(ctx, "p2a"); err != nil {
		t.Fatal(err)
	}
	c.PTZ = ""
	if err := c.Mover(ctx, "p2a", 1, 0, 0); !errors.Is(err, ErrSemPTZ) {
		t.Fatal(err)
	}
}

func TestCaminhoRTSP(t *testing.T) {
	c, err := CaminhoRTSP("rtsp://adm:segredo@10.0.0.9:554/Streaming/Channels/101?transportmode=unicast&profile=Profile_1")
	if err != nil || c != "/Streaming/Channels/101?transportmode=unicast&profile=Profile_1" {
		t.Fatalf("%q %v", c, err)
	}
	if _, err := CaminhoRTSP("http://adm:segredo@x/y"); err == nil || strings.Contains(err.Error(), "segredo") {
		t.Fatalf("%v", err)
	}
}

// Aparelho que só aceita o Digest do HTTP: a segunda tentativa vai sem o
// token e com o Digest; senha errada para depois dela.
func TestDigestHTTP(t *testing.T) {
	md := func(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }
	pedidos := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedidos++
		b, _ := io.ReadAll(r.Body)
		quer := md(md("u:r:certa") + ":n1:" + md("POST:"+r.URL.RequestURI()))
		if a := r.Header.Get("Authorization"); !strings.Contains(a, `response="`+quer+`"`) || strings.Contains(string(b), "Security") {
			w.Header().Set("WWW-Authenticate", `Digest realm="r", nonce="n1"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.WriteString(w, envIni+`<tds:GetDeviceInformationResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:Model>NVR</tds:Model></tds:GetDeviceInformationResponse>`+envFim)
	}))
	defer s.Close()
	c := Novo("x", 1, "u", "certa", false)
	c.Base = s.URL
	if d, err := c.Informacoes(context.Background()); err != nil || d.Modelo != "NVR" || pedidos != 2 {
		t.Fatalf("%+v %v %d", d, err, pedidos)
	}
	pedidos = 0
	c.Senha = "errada"
	if _, err := c.Informacoes(context.Background()); !errors.Is(err, ErrRecusado) || pedidos != 2 {
		t.Fatalf("%v %d", err, pedidos)
	}
}

// Gravador cujo serviço de mídia antigo vem vazio e as câmeras estão só no
// Media2 (achado por GetServices).
func TestMedia2(t *testing.T) {
	var pedidos []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		corpo := string(b)
		pedidos = append(pedidos, r.URL.Path+" "+corpo[strings.Index(corpo, "<s:Body>")+8:])
		io.WriteString(w, envIni)
		switch {
		case strings.Contains(corpo, "GetCapabilities"):
			io.WriteString(w, `<tds:GetCapabilitiesResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:Capabilities><tt:Media><tt:XAddr>http://h/onvif/Media</tt:XAddr></tt:Media></tds:Capabilities></tds:GetCapabilitiesResponse>`)
		case strings.Contains(corpo, "GetServices"):
			io.WriteString(w, `<tds:GetServicesResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl">`+
				`<tds:Service><tds:Namespace>http://www.onvif.org/ver10/media/wsdl</tds:Namespace><tds:XAddr>http://h/onvif/Media</tds:XAddr></tds:Service>`+
				`<tds:Service><tds:Namespace>http://www.onvif.org/ver20/media/wsdl</tds:Namespace><tds:XAddr>http://h/onvif/Media2</tds:XAddr></tds:Service>`+
				`<tds:Service><tds:Namespace>http://www.onvif.org/ver20/ptz/wsdl</tds:Namespace><tds:XAddr>http://h/onvif/PTZ</tds:XAddr></tds:Service>`+
				`</tds:GetServicesResponse>`)
		case strings.Contains(corpo, "GetProfiles") && r.URL.Path == "/onvif/Media":
			io.WriteString(w, `<trt:GetProfilesResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl"/>`)
		case strings.Contains(corpo, "GetProfiles") && r.URL.Path == "/onvif/Media2":
			io.WriteString(w, `<tr2:GetProfilesResponse xmlns:tr2="http://www.onvif.org/ver20/media/wsdl">`+
				`<tr2:Profiles token="M1" fixed="true"><tr2:Name>principal</tr2:Name><tr2:Configurations><tr2:VideoSource token="v"><tt:SourceToken>VS1</tt:SourceToken></tr2:VideoSource>`+
				`<tr2:VideoEncoder token="e"><tt:Resolution><tt:Width>2560</tt:Width><tt:Height>1440</tt:Height></tt:Resolution></tr2:VideoEncoder><tr2:PTZ token="p"/></tr2:Configurations></tr2:Profiles>`+
				`<tr2:Profiles token="M2"><tr2:Name>extra</tr2:Name><tr2:Configurations><tr2:VideoSource token="v"><tt:SourceToken>VS1</tt:SourceToken></tr2:VideoSource>`+
				`<tr2:VideoEncoder token="e"><tt:Resolution><tt:Width>640</tt:Width><tt:Height>360</tt:Height></tt:Resolution></tr2:VideoEncoder></tr2:Configurations></tr2:Profiles>`+
				`</tr2:GetProfilesResponse>`)
		case strings.Contains(corpo, "GetStreamUri") && r.URL.Path == "/onvif/Media2":
			io.WriteString(w, `<tr2:GetStreamUriResponse xmlns:tr2="http://www.onvif.org/ver20/media/wsdl"><tr2:Uri>rtsp://h:554/Streaming/Channels/101</tr2:Uri></tr2:GetStreamUriResponse>`)
		}
		io.WriteString(w, envFim)
	}))
	defer s.Close()
	ctx := context.Background()
	c := Novo("x", 1, "u", "s", false)
	c.Base = s.URL
	if err := c.Servicos(ctx); err != nil || c.Media != "/onvif/Media" || c.Media2 != "/onvif/Media2" || c.PTZ != "/onvif/PTZ" {
		t.Fatalf("%q %q %q %v", c.Media, c.Media2, c.PTZ, err)
	}
	ps, err := c.Perfis(ctx)
	if err != nil || !c.UsarMedia2 {
		t.Fatalf("%+v %v", ps, err)
	}
	cams := Cameras(ps)
	if len(cams) != 1 || cams[0].Principal.Token != "M1" || cams[0].Extra.Token != "M2" || cams[0].Principal.PTZ == nil {
		t.Fatalf("%+v", cams)
	}
	u, err := c.EnderecoRTSP(ctx, "M1")
	if err != nil || u != "rtsp://h:554/Streaming/Channels/101" || !strings.Contains(pedidos[len(pedidos)-1], `<Protocol>RTSP</Protocol><ProfileToken>M1<`) {
		t.Fatalf("%q %v %s", u, err, pedidos[len(pedidos)-1])
	}
}

// Perfis sem resolução declarada (como num gravador de teste): fica o
// primeiro como principal, marcado como empate para a tela resolver.
func TestCamerasEmpate(t *testing.T) {
	cams := Cameras([]Perfil{{Token: "a1", Fonte: "s1"}, {Token: "a2", Fonte: "s2"}, {Token: "b1", Fonte: "s1"}, {Token: "b2", Fonte: "s2"}})
	if len(cams) != 2 || !cams[0].Empate || cams[0].Principal.Token != "a1" || cams[0].Extra.Token != "b1" {
		t.Fatalf("%+v", cams)
	}
	cams[0].Trocar()
	if cams[0].Principal.Token != "b1" || cams[0].Extra.Token != "a1" {
		t.Fatalf("%+v", cams[0])
	}
	if c := Cameras([]Perfil{{Token: "x", Fonte: "s", Largura: 1920, Altura: 1080}, {Token: "y", Fonte: "s", Largura: 640, Altura: 360}}); c[0].Empate {
		t.Fatal("com resolução não há empate")
	}
}

// GetRecordings (serviço de gravações): lista sem busca; se vier vazio,
// cai na busca.
func TestGravacoesPorLista(t *testing.T) {
	buscas := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		corpo := string(b)
		io.WriteString(w, envIni)
		switch {
		case strings.Contains(corpo, "GetRecordings"):
			io.WriteString(w, `<trc:GetRecordingsResponse xmlns:trc="http://www.onvif.org/ver10/recording/wsdl">`+
				`<trc:RecordingItem><tt:RecordingToken>R01</tt:RecordingToken><tt:Configuration><tt:Source><tt:SourceId>VideoSourceToken001</tt:SourceId><tt:Name>c1</tt:Name></tt:Source></tt:Configuration>`+
				`<tt:Tracks><tt:Track><tt:TrackToken>V</tt:TrackToken><tt:Configuration><tt:TrackType>Video</tt:TrackType></tt:Configuration></tt:Track></tt:Tracks></trc:RecordingItem>`+
				`</trc:GetRecordingsResponse>`)
		case strings.Contains(corpo, "FindRecordings"):
			buscas++
			io.WriteString(w, `<tse:FindRecordingsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"><tse:SearchToken>S</tse:SearchToken></tse:FindRecordingsResponse>`)
		case strings.Contains(corpo, "GetRecordingSearchResults"):
			io.WriteString(w, `<tse:GetRecordingSearchResultsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"><tse:ResultList><tt:SearchState>Completed</tt:SearchState></tse:ResultList></tse:GetRecordingSearchResultsResponse>`)
		}
		io.WriteString(w, envFim)
	}))
	defer s.Close()
	c := Novo("x", 1, "u", "s", false)
	c.Base, c.Gravacao, c.Busca = s.URL, "/onvif/recording_service", "/onvif/search_service"
	gs, err := c.Gravacoes(context.Background())
	if err != nil || len(gs) != 1 || gs[0].Token != "R01" || gs[0].Fonte != "VideoSourceToken001" || gs[0].Trilhas[0].Tipo != "Video" || buscas != 0 {
		t.Fatalf("%+v %v %d", gs, err, buscas)
	}
	c.Gravacao = ""
	if gs, err := c.Gravacoes(context.Background()); err != nil || len(gs) != 0 || buscas != 1 {
		t.Fatalf("sem o serviço de gravações: %+v %v %d", gs, err, buscas)
	}
}

// Trechos colados (fim e começo no mesmo segundo, como no gravador de
// teste) viram um só; os separados ficam.
func TestJuntarColados(t *testing.T) {
	h := func(s string) time.Time { return horaONVIF("2026-12-14T" + s + "Z") }
	evs := []evento{
		{h("17:00:08"), "V", true}, {h("17:02:23"), "V", false}, {h("17:02:23"), "V", true}, {h("17:03:16"), "V", false},
		{h("17:03:56"), "V", true}, {h("17:10:07"), "V", false},
	}
	fs := juntar(evs, map[string]bool{"V": true}, h("17:00:00"), h("18:00:00"))
	if len(fs) != 2 || !fs[0].De.Equal(h("17:00:08")) || !fs[0].Ate.Equal(h("17:03:16")) || !fs[1].De.Equal(h("17:03:56")) {
		t.Fatalf("%v", fs)
	}
}
