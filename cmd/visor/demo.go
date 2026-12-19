// Modo demonstração (`visor abrir --demo`): sobe gravadores fictícios com
// vídeo sintético e um cofre temporário já aberto, para capturas de tela da
// interface sem expor nada real (IPs, nomes de loja, senhas). Nada toca a
// rede de verdade — tudo roda em 127.0.0.1 e é apagado ao sair.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"visor/internal/amostra"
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

	// Um clipe sintético curto (H.264 640×360), reaproveitado por todos.
	var quadros []falso.Quadro
	for i := 0; i < 24; i++ {
		q := falso.Sintetico([][]byte{amostra.Quadro(false, i%12 == 0, i, 640, 360)}, h26x.H264, 0)[0]
		q.Ms = int64(i) * 40
		quadros = append(quadros, q)
	}

	c, err := cofre.Criar(filepath.Join(dir, "cofre"), "demonstracao")
	if err != nil {
		limpar()
		return nil, err
	}

	seed := make([]cofre.Gravador, 0, len(demoRecs))
	for _, d := range demoRecs {
		fg := &falso.Gravador{
			Usuario: "admin", Senha: "demo", Modelo: "NVD 1408", Fabricante: "Intelbras",
			Firmware: "4.000.0000000.5,build:2024-08-14", Hardware: "1.00",
			Canais: d.canais, Codec: h26x.H264, Quadros: quadros, Ritmo: 4,
			Relogio: func() time.Time { return time.Now() },
			Trechos: demoTrechos(len(d.canais)),
			Config: map[string]string{
				"Encode[0].MainFormat[0].Video.Compression": "H.265",
				"Encode[0].MainFormat[0].Video.resolution":  "2880x1620",
				"Encode[0].MainFormat[0].Video.FPS":         "15",
				"Encode[0].MainFormat[0].AudioEnable":       "true",
				"MotionDetect[0].Enable":                    "true",
			},
		}
		portaHTTP, portaRTSP, parar, err := subirFalsoDemo(fg)
		if err != nil {
			limpar()
			return nil, err
		}
		limpezas = append(limpezas, parar)

		canais := make([]cofre.Canal, len(d.canais))
		estado := make([]cofre.EstadoCanal, len(d.canais))
		for i, nome := range d.canais {
			canais[i] = cofre.Canal{Numero: i + 1, Nome: nome, PTZ: i == 2}
			estado[i] = cofre.EstadoCanal{Numero: i + 1, Resolucao: "2880x1620", Codec: "H.265", FPS: 15, Audio: i == 0, Movimento: i < 2}
		}
		seed = append(seed, cofre.Gravador{
			ID: cofre.NovoID(), Nome: d.nome, Endereco: "127.0.0.1",
			PortaHTTP: portaHTTP, PortaRTSP: portaRTSP, Usuario: "admin", Senha: "demo",
			Modelo: "NVD 1408", Canais: canais, CriadoEm: time.Now(),
			Detalhes: &cofre.DetalhesAparelho{
				Modelo: "NVD 1408", Fabricante: "Intelbras", Firmware: "4.000.0000000.5",
				Hardware: "1.00", Serie: d.serie, MAC: d.mac, Canais: estado,
				Cameras: []cofre.CameraRemota{{Canal: 1, Nome: d.canais[0], IP: "10.1.1.11", Modelo: "VIP 1230 B", PoE: true, Habilitada: true}},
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
	fmt.Fprintf(errOut, "modo demo: %d gravadores fictícios no ar (127.0.0.1); nada real.\n", len(seed))
	return limpar, nil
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

// demoTrechos cria gravações recentes fictícias: várias no canal 1 (nas
// últimas horas) e duas disparadas por alarme (para a aba Alertas).
func demoTrechos(nCanais int) []falso.Trecho {
	agora := time.Now()
	var ts []falso.Trecho
	dav := amostra.Arquivo(amostra.Config{Segundos: 2})
	for i := 0; i < 8; i++ {
		ini := agora.Add(-time.Duration(8-i) * 30 * time.Minute).Truncate(time.Minute)
		ts = append(ts, falso.Trecho{
			Canal: 1, Inicio: ini, Fim: ini.Add(30 * time.Minute),
			Caminho: fmt.Sprintf("/mnt/dvr/%s/001/dav/%02d.dav", ini.Format("2006-01-02"), i), Dados: dav,
		})
	}
	// Dois alertas, se houver canais para eles.
	alerta := func(canal int, quando time.Duration, evento string) falso.Trecho {
		ini := agora.Add(-quando).Truncate(time.Minute)
		return falso.Trecho{Canal: canal, Inicio: ini, Fim: ini.Add(time.Minute),
			Caminho: fmt.Sprintf("/mnt/dvr/%s/%03d/dav/alm.dav", ini.Format("2006-01-02"), canal-1), Dados: dav, Evento: evento}
	}
	ts = append(ts, alerta(1, 95*time.Minute, "VideoMotion"))
	if nCanais >= 2 {
		ts = append(ts, alerta(2, 40*time.Minute, "VideoBlind"))
	}
	return ts
}
