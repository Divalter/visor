// Package falso é um gravador fictício para testes e ensaios: responde à
// API HTTP (com Digest) e serve vídeo por RTSP a partir de quadros dados
// (sintéticos ou lidos de um .dav). Não é usado pelo programa em si.
package falso

import (
	"bytes"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"visor/internal/dhav"
	"visor/internal/h26x"
)

// Quadro é uma unidade de acesso de vídeo (as NALs de um quadro).
type Quadro struct {
	NALs  [][]byte
	Chave bool
	Ms    int64
}

// Trecho é uma gravação no "disco" do gravador fictício.
type Trecho struct {
	Canal   int
	Inicio  time.Time
	Fim     time.Time
	Caminho string
	Dados   []byte
	Evento  string // código do alarme que gravou o trecho (vazio = gravação comum)
	// Tamanho anunciado na busca (0 = o de Dados).
	Tamanho int64
}

// Gravador fictício.
type Gravador struct {
	Usuario string
	Senha   string
	SoBasic bool
	Modelo  string
	// Identificação opcional (getVendor, getSoftwareVersion, getHardwareVersion).
	Fabricante string
	Firmware   string // como vem do aparelho: "2.800.0,build:2022-01-10"
	Hardware   string
	Canais     []string // nomes; canal 1 = Canais[0]
	// Serie é o número de série ("" = FALSO0001). CamerasIP, se preenchido,
	// é a resposta de getCameraAll no lugar da câmera única dos testes.
	Serie     string
	CamerasIP string
	Relogio   func() time.Time
	Codec     h26x.Codec
	Quadros   []Quadro // o vídeo de todos os canais
	// QuadrosCanal troca o vídeo de um canal (1 = primeiro); os demais
	// seguem com Quadros.
	QuadrosCanal map[int][]Quadro
	Trechos      []Trecho
	// Ritmo multiplica a velocidade do vídeo (1 = tempo real).
	Ritmo float64
	// SemAutoridade lista pedidos ("magicBox.cgi?action=getDeviceType") que
	// o usuário não pode fazer: respondem "Invalid Authority", como os
	// aparelhos reais.
	SemAutoridade []string
	// Config guarda a configuração ("NTP.Enable" → "false"), lida por
	// getConfig e mudada por setConfig. ChannelTitle vem de Canais.
	Config map[string]string
	// Hora acertada por setCurrentTime e reinícios pedidos.
	HoraAcertada string
	Reinicios    int

	mu        sync.Mutex
	nonce     string
	Pedidos   []string // caminhos pedidos (para os testes conferirem)
	PTZ       []string
	Recusados int // logins recusados
	sessoes   int
	conns     map[net.Conn]bool
}

func (g *Gravador) registrar(lista *[]string, s string) {
	g.mu.Lock()
	*lista = append(*lista, s)
	g.mu.Unlock()
}

// Registro devolve uma cópia dos pedidos e comandos PTZ recebidos.
func (g *Gravador) Registro() (pedidos, ptz []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.Pedidos...), append([]string(nil), g.PTZ...)
}

func (g *Gravador) desafio() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.nonce == "" {
		b := make([]byte, 12)
		rand.Read(b)
		g.nonce = hex.EncodeToString(b)
	}
	if g.SoBasic {
		return `Basic realm="Device_CGI"`
	}
	return fmt.Sprintf(`Digest realm="Login to FALSO", qop="auth", nonce="%s", opaque="abc123"`, g.nonce)
}

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// autenticado confere o cabeçalho Authorization para o método e a uri.
func (g *Gravador) autenticado(auth, metodo, uri string) bool {
	if auth == "" {
		return false
	}
	esquema, resto, _ := strings.Cut(auth, " ")
	if g.SoBasic {
		if !strings.EqualFold(esquema, "Basic") {
			return false
		}
		req := http.Request{Header: http.Header{"Authorization": {auth}}}
		u, s, ok := req.BasicAuth()
		return ok && u == g.Usuario && s == g.Senha
	}
	if !strings.EqualFold(esquema, "Digest") {
		return false
	}
	p := map[string]string{}
	for _, parte := range strings.Split(resto, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(parte), "=")
		p[k] = strings.Trim(v, `"`)
	}
	g.mu.Lock()
	nonce := g.nonce
	g.mu.Unlock()
	if p["username"] != g.Usuario || p["nonce"] != nonce || p["uri"] != uri {
		return false
	}
	ha1 := md5hex(g.Usuario + ":" + p["realm"] + ":" + g.Senha)
	ha2 := md5hex(metodo + ":" + uri)
	var esperado string
	if p["qop"] == "auth" {
		esperado = md5hex(ha1 + ":" + nonce + ":" + p["nc"] + ":" + p["cnonce"] + ":auth:" + ha2)
	} else {
		esperado = md5hex(ha1 + ":" + nonce + ":" + ha2)
	}
	return p["response"] == esperado
}

// HTTP devolve o handler da API do gravador.
func (g *Gravador) HTTP() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); !g.autenticado(a, r.Method, r.URL.RequestURI()) {
			if a != "" {
				g.mu.Lock()
				g.Recusados++
				g.mu.Unlock()
			}
			w.Header().Set("WWW-Authenticate", g.desafio())
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		g.registrar(&g.Pedidos, r.URL.RequestURI())
		for _, p := range g.SemAutoridade {
			if strings.Contains(r.URL.RequestURI(), p) {
				io.WriteString(w, "Error\r\nErrorID=0, Detail=Invalid Authority!\r\n")
				return
			}
		}
		q := r.URL.Query()
		texto := func(s string) { io.WriteString(w, s) }
		switch r.URL.Path {
		case "/cgi-bin/magicBox.cgi":
			switch q.Get("action") {
			case "getDeviceType":
				texto("type=" + g.Modelo + "\r\n")
			case "getSystemInfo":
				texto("deviceType=" + g.Modelo + "\r\nserialNumber=" + g.serie() + "\r\n")
			case "reboot":
				g.mu.Lock()
				g.Reinicios++
				g.mu.Unlock()
				texto("OK\r\n")
			case "getProductDefinition":
				texto("table.MaxRemoteInputChannels=0\r\n")
			case "getVendor":
				texto("vendor=" + g.Fabricante + "\r\n")
			case "getSoftwareVersion":
				texto("version=" + g.Firmware + "\r\n")
			case "getHardwareVersion":
				texto("version=" + g.Hardware + "\r\n")
			case "getSerialNo":
				texto("sn=" + g.serie() + "\r\n")
			}
		case "/cgi-bin/configManager.cgi":
			g.config(w, r)
		case "/cgi-bin/devVideoInput.cgi":
			fmt.Fprintf(w, "result=%d\r\n", len(g.Canais))
		case "/cgi-bin/global.cgi":
			if q.Get("action") == "setCurrentTime" {
				g.mu.Lock()
				g.HoraAcertada = q.Get("time")
				g.mu.Unlock()
				texto("OK\r\n")
				return
			}
			texto("result=" + g.agora().Format("2006-01-02 15:04:05") + "\r\n")
		case "/cgi-bin/encode.cgi":
			texto("caps.MainFormat[0].Video.CompressionTypes=H.264,H.265\r\ncaps.MainFormat[0].Video.ResolutionTypes=1920x1080,1280x720\r\ncaps.MainFormat[0].Video.BitRateOptions=512,8192\r\ncaps.MainFormat[0].Video.FPSMax=30\r\n" +
				"caps.ExtraFormat[0].Video.CompressionTypes=H.264\r\ncaps.ExtraFormat[0].Video.ResolutionTypes=704x480,352x240\r\ncaps.ExtraFormat[0].Video.BitRateOptions=128,1024\r\ncaps.ExtraFormat[0].Video.FPSMax=30\r\n")
		case "/cgi-bin/netApp.cgi":
			texto("netInterface[0].Name=eth0\r\nnetInterface[0].Valid=true\r\n")
		case "/cgi-bin/snapshot.cgi":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write(Foto(q.Get("channel")))
		case "/cgi-bin/ptz.cgi":
			g.registrar(&g.PTZ, q.Get("action")+" "+q.Get("channel")+" "+q.Get("code")+" "+q.Get("arg2"))
			texto("OK\r\n")
		case "/cgi-bin/mediaFileFind.cgi":
			g.busca(w, q)
		case "/cgi-bin/LogicDeviceManager.cgi":
			switch q.Get("action") {
			case "getCameraAll":
				if g.CamerasIP != "" {
					texto(g.CamerasIP)
					return
				}
				// Chave=valor, como o firmware real; uma câmera com senha em
				// texto puro (o diagnóstico tem que mascará-la).
				texto("camera[0].UniqueChannel=0\r\ncamera[0].Enable=true\r\ncamera[0].Type=Remote\r\n" +
					"camera[0].DeviceInfo.Address=10.1.1.11\r\ncamera[0].DeviceInfo.Port=37777\r\n" +
					"camera[0].DeviceInfo.UserName=admin\r\ncamera[0].DeviceInfo.Password=SEGREDO-CAM\r\n" +
					"camera[0].DeviceInfo.ProtocolType=Private\r\ncamera[0].DeviceInfo.DeviceClass=IPC\r\n" +
					"camera[0].DeviceInfo.DeviceType=VIP-1230\r\ncamera[0].DeviceInfo.SerialNo=CAM0001\r\n" +
					"camera[0].DeviceInfo.Mac=aa:bb:cc:dd:ee:ff\r\ncamera[0].DeviceInfo.VideoInputs[0].Name=Entrada\r\n")
			case "getCameraState":
				texto("states[0].Channel=0\r\nstates[0].ConnectionState=Connected\r\n")
			}
		default:
			if c, ok := strings.CutPrefix(r.URL.Path, "/cgi-bin/RPC_Loadfile"); ok {
				for _, t := range g.Trechos {
					if t.Caminho == c {
						w.Write(t.Dados)
						return
					}
				}
			}
			http.NotFound(w, r)
		}
	})
}

func (g *Gravador) serie() string {
	if g.Serie != "" {
		return g.Serie
	}
	return "FALSO0001"
}

func (g *Gravador) agora() time.Time {
	if g.Relogio != nil {
		return g.Relogio()
	}
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

// busca imita mediaFileFind: as buscas ficam por objeto, em páginas.
type busca struct {
	achados []Trecho
	pos     int
}

var (
	buscasMu     sync.Mutex
	buscas       = map[string]*busca{}
	proximaBusca = 1000
)

func (g *Gravador) busca(w http.ResponseWriter, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	buscasMu.Lock()
	defer buscasMu.Unlock()
	switch get("action") {
	case "factory.create":
		proximaBusca++
		id := strconv.Itoa(proximaBusca)
		buscas[id] = &busca{}
		fmt.Fprintf(w, "result=%s\r\n", id)
	case "findFile":
		b := buscas[get("object")]
		if b == nil {
			io.WriteString(w, "Error\r\nBad Request!\r\n")
			return
		}
		canal, _ := strconv.Atoi(get("condition.Channel"))
		de, _ := time.Parse("2006-01-02 15:04:05", get("condition.StartTime"))
		ate, _ := time.Parse("2006-01-02 15:04:05", get("condition.EndTime"))
		soEventos := get("condition.Flags[0]") == "Event"
		for _, t := range g.Trechos {
			if t.Canal == canal && t.Fim.After(de) && t.Inicio.Before(ate) && (!soEventos || t.Evento != "") {
				b.achados = append(b.achados, t)
			}
		}
		sort.Slice(b.achados, func(i, j int) bool { return b.achados[i].Inicio.Before(b.achados[j].Inicio) })
		io.WriteString(w, "OK\r\n")
	case "findNextFile":
		b := buscas[get("object")]
		if b == nil {
			io.WriteString(w, "Error\r\nBad Request!\r\n")
			return
		}
		n, _ := strconv.Atoi(get("count"))
		fim := min(b.pos+n, len(b.achados))
		fmt.Fprintf(w, "found=%d\r\n", fim-b.pos)
		for i, t := range b.achados[b.pos:fim] {
			tam := t.Tamanho
			if tam == 0 {
				tam = int64(len(t.Dados))
			}
			fmt.Fprintf(w, "items[%d].Channel=%d\r\nitems[%d].StartTime=%s\r\nitems[%d].EndTime=%s\r\nitems[%d].FilePath=%s\r\nitems[%d].Length=%d\r\nitems[%d].Type=dav\r\n",
				i, t.Canal-1, i, t.Inicio.Format("2006-01-02 15:04:05"), i, t.Fim.Format("2006-01-02 15:04:05"), i, t.Caminho, i, tam, i)
			if t.Evento != "" {
				fmt.Fprintf(w, "items[%d].Events[0]=%s\r\n", i, t.Evento)
			}
		}
		b.pos = fim
	case "close", "destroy":
		delete(buscas, get("object"))
		io.WriteString(w, "OK\r\n")
	}
}

// Foto gera um JPEG pequeno (a cor muda com o canal).
func Foto(canal string) []byte {
	n, _ := strconv.Atoi(canal)
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for y := range 36 {
		for x := range 64 {
			img.Set(x, y, color.RGBA{uint8(40 * n), uint8(x * 4), uint8(y * 7), 255})
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, nil)
	return b.Bytes()
}

// QuadrosDeDAV lê um .dav e devolve os quadros de vídeo do primeiro canal.
func QuadrosDeDAV(b []byte) ([]Quadro, h26x.Codec, error) {
	l := dhav.NovoLeitor(bytes.NewReader(b))
	var qs []Quadro
	codec := h26x.Nenhum
	var relogio dhav.Relogio
	canal := -1
	for {
		r, err := l.Proximo()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		if !r.EhVideo() || (canal >= 0 && r.Canal != canal) {
			continue
		}
		canal = r.Canal
		if codec == h26x.Nenhum {
			switch {
			case r.Video == dhav.VideoH265:
				codec = h26x.H265
			case r.Video == dhav.VideoH264:
				codec = h26x.H264
			default:
				codec = h26x.Detectar(r.Carga)
			}
		}
		var nals [][]byte
		chave := false
		for _, n := range h26x.SepararNAL(r.Carga) {
			if h26x.EhDelimitador(codec, n) {
				continue
			}
			chave = chave || h26x.EhChave(codec, n)
			nals = append(nals, append([]byte(nil), n...))
		}
		qs = append(qs, Quadro{NALs: nals, Chave: chave, Ms: relogio.Ms(r.Data, r.Contador)})
	}
	if len(qs) == 0 {
		return nil, 0, errors.New("nenhum quadro de vídeo no .dav")
	}
	return qs, codec, nil
}

// config imita configManager.cgi: getConfig de um grupo e setConfig de
// várias chaves (só as que já existem; senão, erro, como os aparelhos).
func (g *Gravador) config(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Config == nil {
		g.Config = map[string]string{}
	}
	for i, n := range g.Canais {
		g.Config[fmt.Sprintf("ChannelTitle[%d].Name", i)] = n
	}
	switch q.Get("action") {
	case "getConfig":
		nome := q.Get("name")
		var chaves []string
		for k := range g.Config {
			if k == nome || strings.HasPrefix(k, nome+".") || strings.HasPrefix(k, nome+"[") {
				chaves = append(chaves, k)
			}
		}
		if len(chaves) == 0 {
			io.WriteString(w, "Error\r\nBad Request!\r\n")
			return
		}
		sort.Strings(chaves)
		for _, k := range chaves {
			fmt.Fprintf(w, "table.%s=%s\r\n", k, g.Config[k])
		}
	case "setConfig":
		for k := range q {
			if k == "action" {
				continue
			}
			if _, ok := g.Config[k]; !ok {
				io.WriteString(w, "Error\r\nBad Request!\r\n")
				return
			}
		}
		for k, v := range q {
			if k == "action" {
				continue
			}
			g.Config[k] = v[0]
			var i int
			if _, err := fmt.Sscanf(k, "ChannelTitle[%d].Name", &i); err == nil && i < len(g.Canais) {
				g.Canais[i] = v[0]
			}
		}
		io.WriteString(w, "OK\r\n")
	}
}
