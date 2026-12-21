// Modo demonstração (`visor abrir --demo`): sobe gravadores fictícios com
// cenas desenhadas por código (internal/cena) e um cofre temporário já
// aberto, para capturas de tela da interface sem expor nada real (IPs,
// redes, nomes de loja, senhas). Nada toca a
// rede de verdade — tudo roda em 127.0.0.1 e é apagado ao sair.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"visor/internal/amostra"
	"visor/internal/cena"
	"visor/internal/cofre"
	"visor/internal/falso"
	"visor/internal/h26x"
	"visor/internal/tela"
)

type demoRec struct {
	nome   string
	serie  string
	mac    string
	canais []string
}

var demoRecs = []demoRec{
	{"Matriz", "VSR4A0021007", "00:1a:3f:2b:10:07", []string{"Entrada", "Estacionamento", "Recepção", "Corredor"}},
	{"Loja Centro", "VSR4A0019042", "00:1a:3f:2b:09:2a", []string{"Caixa 1", "Caixa 2", "Vitrine", "Estoque"}},
	{"Depósito", "VSR4A0024113", "00:1a:3f:2b:18:71", []string{"Doca", "Portão", "Pátio"}},
}

// prepararDemo preenche op (Cofre/CofreAberto/PastaGravacoes) e devolve uma
// função que derruba os servidores fictícios e apaga os arquivos temporários.
func prepararDemo(op *tela.Opcoes, errOut io.Writer) (func(), error) {
	dir, err := os.MkdirTemp("", "visor-demo-")
	if err != nil {
		return nil, err
	}
	var limpezas []func()
	limpar := func() {
		for i := len(limpezas) - 1; i >= 0; i-- {
			limpezas[i]()
		}
		os.RemoveAll(dir)
	}

	c, err := cofre.Criar(filepath.Join(dir, "cofre"), "demonstracao")
	if err != nil {
		limpar()
		return nil, err
	}

	// As cenas de todas as câmeras, desenhadas em paralelo.
	var espera sync.WaitGroup
	videos := map[string][]falso.Quadro{}
	var mu sync.Mutex
	for _, d := range demoRecs {
		for _, nome := range d.canais {
			espera.Add(1)
			go func() {
				defer espera.Done()
				v := demoVideo(nome)
				mu.Lock()
				videos[nome] = v
				mu.Unlock()
			}()
		}
	}
	espera.Wait()

	seed := make([]cofre.Gravador, 0, len(demoRecs))
	for _, d := range demoRecs {
		fg := &falso.Gravador{
			Usuario: "admin", Senha: "demo", Modelo: "NVD 1408", Fabricante: "Intelbras",
			Firmware: "4.000.0000000.5,build:2024-08-14", Hardware: "1.00",
			Canais: d.canais, Codec: h26x.H264, Ritmo: 1,
			Quadros: videos[d.canais[0]], QuadrosCanal: map[int][]falso.Quadro{},
			Relogio: horaDemo,
			Trechos: demoTrechos(len(d.canais)),
			Serie:   d.serie,
			Config:  demoConfig(d),
		}
		fg.CamerasIP = demoCameras(d)
		for i, nome := range d.canais {
			fg.QuadrosCanal[i+1] = videos[nome]
		}
		portaHTTP, portaRTSP, parar, err := subirFalsoDemo(fg)
		if err != nil {
			limpar()
			return nil, err
		}
		limpezas = append(limpezas, parar)

		// O cadastro já nasce com o que a identificação leria do aparelho
		// (mesmos dados de demoConfig e demoCameras), para os ícones de
		// tecnologias aparecerem de cara.
		cfg := fg.Config
		canais := make([]cofre.Canal, len(d.canais))
		estado := make([]cofre.EstadoCanal, len(d.canais))
		cameras := make([]cofre.CameraRemota, len(d.canais))
		for i, nome := range d.canais {
			p := fmt.Sprintf("Encode[%d].MainFormat[0].", i)
			fps, _ := strconv.Atoi(cfg[p+"Video.FPS"])
			canais[i] = cofre.Canal{Numero: i + 1, Nome: nome, PTZ: demoPTZ(i)}
			estado[i] = cofre.EstadoCanal{
				Numero: i + 1, Resolucao: cfg[p+"Video.resolution"], Codec: cfg[p+"Video.Compression"], FPS: fps,
				Audio: cfg[p+"AudioEnable"] == "true", Movimento: cfg[fmt.Sprintf("MotionDetect[%d].Enable", i)] == "true",
			}
			cameras[i] = cofre.CameraRemota{Canal: i + 1, Nome: nome, IP: fmt.Sprintf("10.1.1.%d", 11+i),
				Modelo: demoModelos[i%len(demoModelos)], PoE: true, Habilitada: true}
		}
		seed = append(seed, cofre.Gravador{
			ID: cofre.NovoID(), Nome: d.nome, Endereco: "127.0.0.1",
			PortaHTTP: portaHTTP, PortaRTSP: portaRTSP, Usuario: "admin", Senha: "demo",
			Modelo: "NVD 1408", Canais: canais, CriadoEm: time.Now(),
			Detalhes: &cofre.DetalhesAparelho{
				Modelo: "NVD 1408", Fabricante: "Intelbras", Firmware: "4.000.0000000.5",
				Hardware: "1.00", Serie: d.serie, MAC: d.mac, Canais: estado, Cameras: cameras,
			},
		})
	}
	if err := c.Alterar(func(dd *cofre.Dados) error { dd.Gravadores = seed; return nil }); err != nil {
		limpar()
		return nil, err
	}

	op.Cofre = filepath.Join(dir, "cofre")
	op.CofreAberto = c
	op.PastaGravacoes = filepath.Join(dir, "gravacoes")
	op.RedesLocais = []string{"192.168.1.0/24"} // fictícia: a rede real não aparece
	fmt.Fprintf(errOut, "modo demo: %d gravadores fictícios no ar (127.0.0.1); nada real.\n", len(seed))
	return limpar, nil
}

// Modelos fictícios das câmeras (por posição no gravador).
var demoModelos = []string{"VIP 3230 B", "VIP 3430 D", "VIP 5450 SD", "VIP 1230 B"}

// demoPTZ diz se a câmera (0 = primeira) é a móvel do gravador.
func demoPTZ(i int) bool { return i == 2 }

// demoConfig é a configuração que o gravador fictício devolve: hora, rede e
// a codificação de cada câmera.
func demoConfig(d demoRec) map[string]string {
	c := map[string]string{
		"NTP.Enable": "true", "NTP.Address": "a.ntp.br", "NTP.Port": "123", "NTP.UpdatePeriod": "60",
		"NTP.TimeZone": "22", "NTP.TimeZoneDesc": "Brasilia",
		"Locales.DSTEnable": "false", "Locales.TimeFormat": "dd-MM-yyyy HH:mm:ss",
		"Network.DefaultInterface": "eth0", "Network.Hostname": "NVD",
		"Network.eth0.PhysicalAddress": d.mac, "Network.eth0.IPAddress": "192.168.1.10",
		"Network.eth0.SubnetMask": "255.255.255.0", "Network.eth0.DefaultGateway": "192.168.1.1",
		"RTSP.Enable": "true", "RTSP.Port": "554",
	}
	for i := range d.canais {
		res, fps := "2880x1620", "15"
		if i%2 == 1 {
			res, fps = "1920x1080", "20"
		}
		p := fmt.Sprintf("Encode[%d].MainFormat[0].", i)
		c[p+"Video.Compression"], c[p+"Video.resolution"], c[p+"Video.FPS"] = "H.265", res, fps
		c[p+"AudioEnable"] = fmt.Sprint(i == 0)
		c[fmt.Sprintf("MotionDetect[%d].Enable", i)] = fmt.Sprint(i != 3)
	}
	return c
}

// demoCameras é a lista de câmeras IP do gravador fictício (getCameraAll),
// sem senha nenhuma.
func demoCameras(d demoRec) string {
	var b strings.Builder
	for i, nome := range d.canais {
		p := fmt.Sprintf("camera[%d].", i)
		fmt.Fprintf(&b, "%sUniqueChannel=%d\r\n%sEnable=true\r\n%sType=Remote\r\n", p, i, p, p)
		fmt.Fprintf(&b, "%sDeviceInfo.Address=10.1.1.%d\r\n%sDeviceInfo.Port=37777\r\n%sDeviceInfo.ProtocolType=Private\r\n", p, 11+i, p, p)
		fmt.Fprintf(&b, "%sDeviceInfo.DeviceClass=IPC\r\n%sDeviceInfo.DeviceType=%s\r\n", p, p, demoModelos[i%len(demoModelos)])
		fmt.Fprintf(&b, "%sDeviceInfo.SerialNo=VSC%s%02d\r\n%sDeviceInfo.Mac=%s:%02x\r\n", p, d.serie[4:], i+1, p, d.mac[:14], 0x21+i)
		fmt.Fprintf(&b, "%sDeviceInfo.PoE=true\r\n%sDeviceInfo.VideoInputs[0].Name=%s\r\n", p, p, nome)
	}
	return b.String()
}

// demoVideo é o vídeo (H.264 de verdade, cena desenhada) de uma câmera.
func demoVideo(nome string) []falso.Quadro {
	var qs []falso.Quadro
	for _, q := range cena.Video(nome) {
		qs = append(qs, falso.Quadro{NALs: q.NALs, Chave: q.Chave, Ms: q.Ms})
	}
	return qs
}

// subirFalsoDemo sobe a API HTTP e o RTSP de um gravador fictício em portas
// livres de 127.0.0.1 e devolve as portas e uma função que derruba tudo.
func subirFalsoDemo(fg *falso.Gravador) (portaHTTP, portaRTSP int, parar func(), err error) {
	lh, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, 0, nil, err
	}
	srv := &http.Server{Handler: fg.HTTP(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(lh)
	lr, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		srv.Close()
		return 0, 0, nil, err
	}
	go fg.ServirRTSP(lr)
	parar = func() {
		srv.Close()
		lr.Close()
		fg.Derrubar()
	}
	return lh.Addr().(*net.TCPAddr).Port, lr.Addr().(*net.TCPAddr).Port, parar, nil
}

// horaDemo é o relógio dos gravadores fictícios: a hora local deste
// computador, sem fuso (como um gravador a mostra).
func horaDemo() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), n.Hour(), n.Minute(), n.Second(), 0, time.UTC)
}

// demoTrechos cria as gravações fictícias de um gravador: cada câmera grava
// em trechos de meia hora desde ontem, com uns buracos, e algumas têm
// gravações disparadas por alarme (para a aba Alertas).
func demoTrechos(nCanais int) []falso.Trecho {
	agora := horaDemo().Truncate(30 * time.Minute)
	var ts []falso.Trecho
	dav := amostra.Arquivo(amostra.Config{Segundos: 2})
	for canal := 1; canal <= nCanais; canal++ {
		for i := 64; i >= 1; i-- {
			// Buracos diferentes em cada câmera, sempre os mesmos.
			if (i*7+canal*13)%11 < 2 || (canal == 3 && i > 20 && i < 31) {
				continue
			}
			ini := agora.Add(-time.Duration(i) * 30 * time.Minute)
			ts = append(ts, falso.Trecho{
				Canal: canal, Inicio: ini, Fim: ini.Add(30 * time.Minute), Dados: dav,
				Tamanho: int64(380+(i*37+canal*91)%140) << 20,
				Caminho: fmt.Sprintf("/mnt/dvr/%s/%03d/dav/%s.dav", ini.Format("2006-01-02"), canal-1, ini.Format("15.04.05")),
			})
		}
	}
	alerta := func(canal int, antes time.Duration, evento string) {
		if canal > nCanais {
			return
		}
		ini := agora.Add(-antes)
		ts = append(ts, falso.Trecho{Canal: canal, Inicio: ini, Fim: ini.Add(48 * time.Second), Dados: dav, Evento: evento,
			Tamanho: int64(9+canal*3) << 20,
			Caminho: fmt.Sprintf("/mnt/dvr/%s/%03d/dav/alm-%s.dav", ini.Format("2006-01-02"), canal-1, ini.Format("15.04.05"))})
	}
	alerta(1, 22*time.Minute, "VideoMotion")
	alerta(2, 47*time.Minute, "VideoMotion")
	alerta(1, 95*time.Minute, "VideoBlind")
	alerta(4, 2*time.Hour+10*time.Minute, "VideoBlind")
	alerta(2, 3*time.Hour+25*time.Minute, "VideoMotion")
	alerta(3, 5*time.Hour+40*time.Minute, "VideoLoss")
	alerta(1, 7*time.Hour+5*time.Minute, "VideoMotion")
	return ts
}
