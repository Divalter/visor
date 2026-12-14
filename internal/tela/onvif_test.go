package tela

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"visor/internal/cofre"
)

// onvifFalso imita um gravador de outra marca, só com ONVIF: duas câmeras,
// a segunda com PTZ. Guarda os pedidos SOAP para o teste conferir.
type onvifFalso struct {
	senha    string
	mu       sync.Mutex
	pedidos  []string
	recusas  int
	semLogin int // pedidos sem token (a hora)
}

func (o *onvifFalso) registro() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.pedidos...)
}

var reToken = regexp.MustCompile(`#PasswordDigest">([^<]+)</wsse:Password><wsse:Nonce[^>]*>([^<]+)</wsse:Nonce><wsu:Created>([^<]+)<`)

func (o *onvifFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == "/onvif-http/snapshot" {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write([]byte{0xff, 0xd8, 0xff, 0xd9})
		return
	}
	b, _ := io.ReadAll(r.Body)
	corpo := string(b)
	o.mu.Lock()
	defer o.mu.Unlock()
	env := func(s string) {
		io.WriteString(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:tt="http://www.onvif.org/ver10/schema"><s:Body>`+s+`</s:Body></s:Envelope>`)
	}
	if strings.Contains(corpo, "GetSystemDateAndTime") {
		o.semLogin++
		env(`<tds:GetSystemDateAndTimeResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:SystemDateAndTime>` +
			`<tt:UTCDateTime><tt:Time><tt:Hour>13</tt:Hour><tt:Minute>0</tt:Minute><tt:Second>0</tt:Second></tt:Time><tt:Date><tt:Year>2026</tt:Year><tt:Month>12</tt:Month><tt:Day>14</tt:Day></tt:Date></tt:UTCDateTime>` +
			`<tt:LocalDateTime><tt:Time><tt:Hour>10</tt:Hour><tt:Minute>0</tt:Minute><tt:Second>0</tt:Second></tt:Time><tt:Date><tt:Year>2026</tt:Year><tt:Month>12</tt:Month><tt:Day>14</tt:Day></tt:Date></tt:LocalDateTime>` +
			`</tds:SystemDateAndTime></tds:GetSystemDateAndTimeResponse>`)
		return
	}
	m := reToken.FindStringSubmatch(corpo)
	ok := false
	if m != nil {
		nonce, _ := base64.StdEncoding.DecodeString(m[2])
		h := sha1.Sum(append(append(nonce, m[3]...), o.senha...))
		ok = m[1] == base64.StdEncoding.EncodeToString(h[:])
	}
	if !ok {
		o.recusas++
		w.WriteHeader(http.StatusBadRequest)
		env(`<s:Fault><s:Code><s:Subcode><s:Value>ter:NotAuthorized</s:Value></s:Subcode></s:Code></s:Fault>`)
		return
	}
	i := strings.Index(corpo, "<s:Body>")
	o.pedidos = append(o.pedidos, r.URL.Path+" "+corpo[i+8:])
	perfil := regexp.MustCompile(`<ProfileToken>([^<]+)<`).FindStringSubmatch(corpo)
	switch {
	case strings.Contains(corpo, "GetDeviceInformation"):
		env(`<tds:GetDeviceInformationResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:Manufacturer>Outra</tds:Manufacturer><tds:Model>NVR-8</tds:Model><tds:FirmwareVersion>1</tds:FirmwareVersion><tds:SerialNumber>X1</tds:SerialNumber></tds:GetDeviceInformationResponse>`)
	case strings.Contains(corpo, "GetServices"):
		sv := func(ns, p string) string {
			return `<tds:Service><tds:Namespace>` + ns + `</tds:Namespace><tds:XAddr>http://192.168.1.64` + p + `</tds:XAddr></tds:Service>`
		}
		env(`<tds:GetServicesResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl">` +
			sv("http://www.onvif.org/ver10/media/wsdl", "/onvif/Media") + sv("http://www.onvif.org/ver20/ptz/wsdl", "/onvif/PTZ") +
			sv("http://www.onvif.org/ver10/search/wsdl", "/onvif/search") + sv("http://www.onvif.org/ver10/replay/wsdl", "/onvif/replay") +
			`</tds:GetServicesResponse>`)
	case strings.Contains(corpo, "FindRecordings"):
		env(`<tse:FindRecordingsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"><tse:SearchToken>S1</tse:SearchToken></tse:FindRecordingsResponse>`)
	case strings.Contains(corpo, "GetRecordingSearchResults"):
		rec := func(tok, fonte string) string {
			return `<tt:RecordingInformation><tt:RecordingToken>` + tok + `</tt:RecordingToken><tt:Source><tt:SourceId>` + fonte +
				`</tt:SourceId><tt:Name>c</tt:Name></tt:Source><tt:EarliestRecording>2026-12-01T00:00:00Z</tt:EarliestRecording>` +
				`<tt:LatestRecording>2026-12-14T13:00:00Z</tt:LatestRecording><tt:Track><tt:TrackToken>V1</tt:TrackToken><tt:TrackType>Video</tt:TrackType>` +
				`<tt:DataFrom>2026-12-01T00:00:00Z</tt:DataFrom><tt:DataTo>2026-12-14T13:00:00Z</tt:DataTo></tt:Track><tt:Track><tt:TrackToken>A1</tt:TrackToken>` +
				`<tt:TrackType>Audio</tt:TrackType></tt:Track><tt:RecordingStatus>Recording</tt:RecordingStatus></tt:RecordingInformation>`
		}
		env(`<tse:GetRecordingSearchResultsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"><tse:ResultList><tt:SearchState>Completed</tt:SearchState>` +
			rec("Rec2", "VS2") + rec("Rec1", "VS1") + `</tse:ResultList></tse:GetRecordingSearchResultsResponse>`)
	case strings.Contains(corpo, "FindEvents"):
		env(`<tse:FindEventsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"><tse:SearchToken>E1</tse:SearchToken></tse:FindEventsResponse>`)
	case strings.Contains(corpo, "GetEventSearchResults"):
		ev := func(trilha, hora, v string) string {
			return `<tt:Result><tt:RecordingToken>Rec1</tt:RecordingToken><tt:TrackToken>` + trilha + `</tt:TrackToken><tt:Time>` + hora +
				`</tt:Time><tt:Event><wsnt:Topic xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2" Dialect="x">tns1:RecordingHistory/Track/State</wsnt:Topic>` +
				`<wsnt:Message xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2"><tt:Message UtcTime="` + hora + `"><tt:Data><tt:SimpleItem Name="IsDataPresent" Value="` + v +
				`"/></tt:Data></tt:Message></wsnt:Message></tt:Event><tt:StartStateEvent>false</tt:StartStateEvent></tt:Result>`
		}
		env(`<tse:GetEventSearchResultsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"><tse:ResultList><tt:SearchState>Completed</tt:SearchState>` +
			ev("V1", "2026-12-14T13:00:00Z", "true") + ev("V1", "2026-12-14T12:30:00Z", "false") + ev("A1", "2026-12-14T12:40:00Z", "true") +
			ev("V1", "2026-12-14T12:00:00Z", "true") + `</tse:ResultList></tse:GetEventSearchResultsResponse>`)
	case strings.Contains(corpo, "EndSearch"):
		env(`<tse:EndSearchResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"/>`)
	case strings.Contains(corpo, "GetReplayUri"):
		env(`<trp:GetReplayUriResponse xmlns:trp="http://www.onvif.org/ver10/replay/wsdl"><trp:Uri>rtsp://192.168.1.64:554/Streaming/tracks/101</trp:Uri></trp:GetReplayUriResponse>`)
	case strings.Contains(corpo, "GetCapabilities"):
		env(`<tds:GetCapabilitiesResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:Capabilities>` +
			`<tt:Media><tt:XAddr>http://192.168.1.64/onvif/Media</tt:XAddr></tt:Media><tt:PTZ><tt:XAddr>http://192.168.1.64/onvif/PTZ</tt:XAddr></tt:PTZ>` +
			`</tds:Capabilities></tds:GetCapabilitiesResponse>`)
	case strings.Contains(corpo, "GetProfiles"):
		p := func(tok, fonte string, l int, ptz bool) string {
			z := ""
			if ptz {
				z = `<tt:PTZConfiguration token="z"/>`
			}
			return `<trt:Profiles token="` + tok + `"><tt:Name>` + tok + `</tt:Name><tt:VideoSourceConfiguration token="v"><tt:SourceToken>` + fonte +
				`</tt:SourceToken></tt:VideoSourceConfiguration><tt:VideoEncoderConfiguration token="e"><tt:Resolution><tt:Width>` + strconv.Itoa(l) +
				`</tt:Width><tt:Height>` + strconv.Itoa(l/2) + `</tt:Height></tt:Resolution></tt:VideoEncoderConfiguration>` + z + `</trt:Profiles>`
		}
		env(`<trt:GetProfilesResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl">` +
			p("Profile_101", "VS1", 1920, false) + p("Profile_102", "VS1", 640, false) + p("Profile_201", "VS2", 1280, true) +
			`</trt:GetProfilesResponse>`)
	case strings.Contains(corpo, "GetStreamUri"):
		n := strings.TrimPrefix(perfil[1], "Profile_")
		env(`<trt:GetStreamUriResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl"><trt:MediaUri><tt:Uri>rtsp://192.168.1.64:554/Streaming/Channels/` + n +
			`?transportmode=unicast&amp;profile=` + perfil[1] + `</tt:Uri></trt:MediaUri></trt:GetStreamUriResponse>`)
	case strings.Contains(corpo, "GetSnapshotUri"):
		env(`<trt:GetSnapshotUriResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl"><trt:MediaUri><tt:Uri>http://192.168.1.64/onvif-http/snapshot?` + perfil[1] + `</tt:Uri></trt:MediaUri></trt:GetSnapshotUriResponse>`)
	case strings.Contains(corpo, "ContinuousMove"):
		env(`<tptz:ContinuousMoveResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"/>`)
	case strings.Contains(corpo, "<Stop"):
		env(`<tptz:StopResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"/>`)
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

func TestCadastroONVIF(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })

	fg, _, portaRTSP := gravadorFalso(t)
	of := &onvifFalso{senha: "certa"}
	srv := httptest.NewServer(of)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	portaONVIF, _ := strconv.Atoi(u.Port())

	c, _ := subir(t)
	c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"})

	// Senha errada: um pedido com login só, nada salvo.
	cad := map[string]any{"nome": "Outra marca", "endereco": "127.0.0.1", "portaHttp": portaONVIF, "portaRtsp": portaRTSP,
		"usuario": "admin", "senha": "errada", "protocolo": "onvif"}
	if res, b := c.postar("/api/gravadores", cad); res.StatusCode != http.StatusBadGateway || !strings.Contains(string(b), "ONVIF") {
		t.Fatalf("senha errada: %d %s", res.StatusCode, b)
	}
	if of.recusas != 1 || len(c.estado().Gravadores) != 0 {
		t.Fatalf("recusas %d", of.recusas)
	}
	cad["senha"] = "certa"
	res, b := c.postar("/api/gravadores", cad)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("cadastro: %d %s", res.StatusCode, b)
	}
	var r struct{ Gravador gravadorPublico }
	json.Unmarshal(b, &r)
	g := r.Gravador
	if g.Protocolo != "onvif" || g.Modelo != "Outra NVR-8" || len(g.Canais) != 2 || g.Canais[0].PTZ || !g.Canais[1].PTZ {
		t.Fatalf("gravador: %+v", g)
	}
	// Os caminhos e perfis ficam só no cofre.
	if _, b := c.pedir("GET", "/api/estado", nil, nil); strings.Contains(string(b), "Streaming") || strings.Contains(string(b), "Profile_") {
		t.Fatalf("caminhos no estado: %s", b)
	}

	// Ao vivo pelo stream extra da câmera 1: o caminho que o aparelho
	// indicou, no endereço do cadastro.
	fluxo := "0123456789abcdef0123"
	req, _ := http.NewRequest("GET", c.base+"/api/aovivo/"+fluxo, nil)
	fres, err := c.http.Do(req)
	if err != nil || fres.StatusCode != http.StatusOK {
		t.Fatalf("fluxo: %v", err)
	}
	defer fres.Body.Close()
	if res, b := c.postar("/api/aovivo/"+fluxo+"/assistir", map[string]any{"quadro": 1, "gravador": g.ID, "canal": 1, "extra": true}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("assistir: %d %s", res.StatusCode, b)
	}
	lerAte(t, fres.Body, 1, 'F')
	pedidos, _ := fg.Registro()
	if !strings.Contains(strings.Join(pedidos, "\n"), "/Streaming/Channels/102?transportmode=unicast&profile=Profile_102") {
		t.Fatalf("pedidos RTSP: %v", pedidos)
	}

	// Foto, relógio e PTZ pelo ONVIF.
	res, b = c.pedir("GET", "/api/gravadores/"+g.ID+"/foto/2", nil, nil)
	if res.StatusCode != http.StatusOK || len(b) < 2 || b[0] != 0xff {
		t.Fatalf("foto: %d %s", res.StatusCode, b)
	}
	if res, b := c.pedir("GET", "/api/gravadores/"+g.ID+"/relogio", nil, nil); res.StatusCode != http.StatusOK || !strings.Contains(string(b), "2026-12-14T10:00:00") {
		t.Fatalf("relógio: %d %s", res.StatusCode, b)
	}
	if res, b := c.postar("/api/gravadores/"+g.ID+"/ptz", map[string]any{"canal": 2, "codigo": "Left", "iniciar": true, "velocidade": 4}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("ptz: %d %s", res.StatusCode, b)
	}
	if res, b := c.postar("/api/gravadores/"+g.ID+"/ptz", map[string]any{"canal": 2, "codigo": "Left", "iniciar": false}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("ptz parar: %d %s", res.StatusCode, b)
	}
	todos := strings.Join(of.registro(), "\n")
	for _, quer := range []string{
		`/onvif/PTZ <ContinuousMove xmlns="http://www.onvif.org/ver20/ptz/wsdl"><ProfileToken>Profile_201</ProfileToken><Velocity><PanTilt xmlns="http://www.onvif.org/ver10/schema" x="-0.50" y="0.00"/>`,
		`/onvif/PTZ <Stop`, `/onvif/Media <GetSnapshotUri`, `/onvif/Media <GetProfiles`,
	} {
		if !strings.Contains(todos, quer) {
			t.Fatalf("falta %s em\n%s", quer, todos)
		}
	}

	// Busca: a câmera 1 (fonte VS1) é a gravação Rec1; os eventos de dados
	// na trilha de vídeo viram trechos, na hora do gravador (UTC−3).
	res, b = c.pedir("GET", "/api/gravadores/"+g.ID+"/busca?canal=1&de=2026-12-14T08:00&ate=2026-12-14T11:00", nil, nil)
	var rb struct {
		Trechos []struct{ Inicio, Fim time.Time }
	}
	json.Unmarshal(b, &rb)
	ts := rb.Trechos
	if res.StatusCode != http.StatusOK || len(ts) != 2 || ts[0].Inicio.Format("15:04") != "09:00" || ts[0].Fim.Format("15:04") != "09:30" ||
		ts[1].Inicio.Format("15:04") != "10:00" || ts[1].Fim.Format("15:04") != "11:00" {
		t.Fatalf("busca: %d %s", res.StatusCode, b)
	}
	if !strings.Contains(strings.Join(of.registro(), "\n"), "<StartPoint>2026-12-14T11:00:00Z</StartPoint><EndPoint>2026-12-14T14:00:00Z</EndPoint>") {
		t.Fatal("a busca deve ir em UTC")
	}

	// Reprodução: endereço do GetReplayUri, Range em UTC e Require.
	if res, b := c.postar("/api/aovivo/"+fluxo+"/assistir", map[string]any{"quadro": 2, "gravador": g.ID, "canal": 1, "de": "2026-12-14T09:00", "ate": "2026-12-14T09:30"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("assistir gravação: %d %s", res.StatusCode, b)
	}
	lerAte(t, fres.Body, 2, 'F')
	pedidos, _ = fg.Registro()
	todosRTSP := strings.Join(pedidos, "\n")
	if !strings.Contains(todosRTSP, "/Streaming/tracks/101") || !strings.Contains(todosRTSP, "PLAY clock=20261214T120000Z-20261214T123000Z onvif-replay") {
		t.Fatalf("pedidos RTSP: %v", pedidos)
	}

	// Download e configuração ainda não.
	if res, b := c.postar("/api/gravadores/"+g.ID+"/baixar", map[string]any{"canal": 1, "caminho": "x"}); res.StatusCode != http.StatusNotImplemented || !strings.Contains(string(b), "ONVIF") {
		t.Fatalf("baixar: %d %s", res.StatusCode, b)
	}
}
