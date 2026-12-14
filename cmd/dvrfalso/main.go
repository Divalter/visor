// Comando dvrfalso sobe um gravador fictício (API HTTP com Digest e RTSP)
// que toca o vídeo de um .dav, para ensaiar a tela sem gravador de verdade.
// Só escuta em 127.0.0.1. Ferramenta de desenvolvimento; não vai no pacote.
//
//	go run ./cmd/dvrfalso -dav amostra.dav [-http 18080] [-rtsp 18554] [-canais 4]
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"davlivre/internal/falso"
)

func main() {
	dav := flag.String("dav", "", "arquivo .dav com o vídeo (obrigatório)")
	limite := flag.Int64("limite", 24<<20, "quantos bytes do .dav ler (o vídeo toca em laço)")
	portaHTTP := flag.Int("http", 18080, "porta da API HTTP")
	portaRTSP := flag.Int("rtsp", 18554, "porta do RTSP")
	canais := flag.Int("canais", 4, "quantas câmeras o gravador tem (todas mostram o mesmo vídeo)")
	usuario := flag.String("usuario", "admin", "usuário")
	senha := flag.String("senha", "senha-de-ensaio", "senha")
	flag.Parse()
	if *dav == "" {
		flag.Usage()
		os.Exit(2)
	}
	f, err := os.Open(*dav)
	if err != nil {
		log.Fatal(err)
	}
	b, err := io.ReadAll(io.LimitReader(f, *limite))
	f.Close()
	if err != nil {
		log.Fatal(err)
	}
	qs, codec, err := falso.QuadrosDeDAV(b)
	if err != nil {
		log.Fatal(err)
	}
	g := &falso.Gravador{Usuario: *usuario, Senha: *senha, Modelo: "GRAVADOR-FICTICIO", Codec: codec, Quadros: qs, Ritmo: 1}
	hoje := time.Now()
	ini := time.Date(hoje.Year(), hoje.Month(), hoje.Day(), 8, 0, 0, 0, time.UTC)
	for i := 1; i <= *canais; i++ {
		g.Canais = append(g.Canais, "Câmera "+strconv.Itoa(i))
		for h := range 3 { // três trechos de 1 h por câmera, de manhã
			g.Trechos = append(g.Trechos, falso.Trecho{
				Canal: i, Inicio: ini.Add(time.Duration(h) * time.Hour), Fim: ini.Add(time.Duration(h+1) * time.Hour),
				Caminho: fmt.Sprintf("/mnt/sd/%02d/%d.dav", i, h), Dados: b,
			})
		}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*portaRTSP)))
	if err != nil {
		log.Fatal(err)
	}
	go g.ServirRTSP(ln)
	log.Printf("gravador fictício: %d quadros (%v), HTTP 127.0.0.1:%d, RTSP 127.0.0.1:%d, usuário %q",
		len(qs), codec, *portaHTTP, *portaRTSP, *usuario)
	srv := &http.Server{Addr: net.JoinHostPort("127.0.0.1", strconv.Itoa(*portaHTTP)), Handler: g.HTTP(), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
