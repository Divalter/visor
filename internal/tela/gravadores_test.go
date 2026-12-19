package tela

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"visor/internal/amostra"
	"visor/internal/cofre"
	"visor/internal/falso"
	"visor/internal/h26x"
)

// subir abre a tela com um cofre e uma pasta de gravações de teste e devolve
// um cliente já com a sessão.
func subir(t *testing.T) (*cliente, Opcoes) {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	op := Opcoes{
		Cofre: filepath.Join(t.TempDir(), "cofre"), PastaGravacoes: filepath.Join(t.TempDir(), "gravacoes"),
		Log: io.Discard,
	}
	ctx, cancel := context.WithCancel(context.Background())
	pronto := make(chan string, 1)
	fim := make(chan error, 1)
	op2 := op
	op2.Pronto = func(u string) { pronto <- u }
	go func() { fim <- Servir(ctx, op2) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-fim:
		case <-time.After(10 * time.Second):
			t.Error("a tela não encerrou")
		}
	})
	u, _ := url.Parse(<-pronto)
	jar, _ := cookiejar.New(nil)
	c := &cliente{t: t, base: "http://" + u.Host, http: &http.Client{Jar: jar}}
	if res, _ := c.pedir("GET", "/?"+u.RawQuery, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("entrada: %d", res.StatusCode)
	}
	return c, op
}

var mudar = map[string]string{"X-Visor": "1"}

func (c *cliente) estado() estado {
	c.t.Helper()
	_, b := c.pedir("GET", "/api/estado", nil, nil)
	var e estado
	if err := json.Unmarshal(b, &e); err != nil {
		c.t.Fatalf("estado: %s", b)
	}
	return e
}

func (c *cliente) postar(caminho string, v any) (*http.Response, []byte) {
	c.t.Helper()
	b, _ := json.Marshal(v)
	return c.pedir("POST", caminho, b, mudar)
}

// gravadorFalso sobe a API HTTP e o RTSP de um gravador fictício.
func gravadorFalso(t *testing.T) (*falso.Gravador, int, int) {
	t.Helper()
	var qs []falso.Quadro
	for i := range 12 {
		b := amostra.Quadro(false, i%6 == 0, i, 640, 360)
		qs = append(qs, falso.Sintetico([][]byte{b}, h26x.H264, 0)[0])
		qs[i].Ms = int64(i) * 40
	}
	ini := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	fg := &falso.Gravador{
		Usuario: "admin", Senha: "certa", Modelo: "NVR-TESTE", Canais: []string{"Portão", "Fundos"},
		Codec: h26x.H264, Quadros: qs, Ritmo: 4,
		Trechos: []falso.Trecho{{Canal: 1, Inicio: ini, Fim: ini.Add(time.Hour), Caminho: "/mnt/dvr/a.dav",
			Dados: amostra.Arquivo(amostra.Config{Segundos: 2})}},
	}
	srv := httptest.NewServer(fg.HTTP())
	t.Cleanup(srv.Close)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go fg.ServirRTSP(ln)
	_, ph, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	_, pr, _ := net.SplitHostPort(ln.Addr().String())
	a, _ := strconv.Atoi(ph)
	b, _ := strconv.Atoi(pr)
	return fg, a, b
}

func TestGravadores(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })

	fg, portaHTTP, portaRTSP := gravadorFalso(t)
	c, op := subir(t)

	if e := c.estado(); e.Cofre.Existe || e.Cofre.Aberto || e.PastaGravacoes != op.PastaGravacoes {
		t.Fatalf("cofre inicial: %+v", e)
	}
	if res, _ := c.postar("/api/gravadores", map[string]any{}); res.StatusCode != http.StatusConflict {
		t.Fatalf("cadastro com o cofre fechado: %d", res.StatusCode)
	}
	if res, _ := c.postar("/api/cofre/criar", map[string]string{"senha": "curta"}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("senha curta: %d", res.StatusCode)
	}
	if res, b := c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("criar cofre: %d %s", res.StatusCode, b)
	}

	// Senha errada do gravador: nada é salvo, e só uma tentativa assinada.
	cad := map[string]any{"nome": "Loja 1", "endereco": "127.0.0.1", "portaHttp": portaHTTP, "portaRtsp": portaRTSP,
		"usuario": "admin", "senha": "errada"}
	if res, b := c.postar("/api/gravadores", cad); res.StatusCode != http.StatusBadGateway || !strings.Contains(string(b), "recusou") {
		t.Fatalf("senha errada: %d %s", res.StatusCode, b)
	}
	if fg.Recusas() != 1 {
		t.Fatalf("tentativas recusadas: %d", fg.Recusas())
	}
	cad["senha"] = "certa"
	res, b := c.postar("/api/gravadores", cad)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("cadastro: %d %s", res.StatusCode, b)
	}
	var r struct{ Gravador gravadorPublico }
	json.Unmarshal(b, &r)
	g := r.Gravador
	if g.Modelo != "NVR-TESTE" || len(g.Canais) != 2 || g.Canais[0].Nome != "Portão" {
		t.Fatalf("gravador: %+v", g)
	}
	_, b = c.pedir("GET", "/api/estado", nil, nil)
	if strings.Contains(string(b), "certa") || strings.Contains(string(b), "senha") {
		t.Fatalf("a senha apareceu no estado: %s", b)
	}

	// Mesmo endereço e porta não cadastra duas vezes (e nem bate no aparelho).
	dup := map[string]any{"nome": "Loja 1 de novo", "endereco": "127.0.0.1", "portaHttp": portaHTTP, "portaRtsp": portaRTSP,
		"usuario": "admin", "senha": "certa"}
	recusasAntes := fg.Recusas()
	if res, b := c.postar("/api/gravadores", dup); res.StatusCode != http.StatusConflict || !strings.Contains(string(b), "Loja 1") {
		t.Fatalf("duplicado: %d %s", res.StatusCode, b)
	}
	if fg.Recusas() != recusasAntes {
		t.Fatalf("duplicado bateu no aparelho: %d→%d", recusasAntes, fg.Recusas())
	}

	// Alterar sem mandar a senha mantém a atual.
	cad["nome"], cad["senha"] = "Loja Um", ""
	if res, b := c.pedir("PUT", "/api/gravadores/"+g.ID, must(json.Marshal(cad)), mudar); res.StatusCode != http.StatusOK {
		t.Fatalf("alterar: %d %s", res.StatusCode, b)
	}
	if e := c.estado(); len(e.Gravadores) != 1 || e.Gravadores[0].Nome != "Loja Um" {
		t.Fatalf("depois de alterar: %+v", e.Gravadores)
	}

	// Foto, relógio e PTZ.
	res, b = c.pedir("GET", "/api/gravadores/"+g.ID+"/foto/2", nil, nil)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/jpeg" || b[0] != 0xff {
		t.Fatalf("foto: %d", res.StatusCode)
	}
	if res, _ := c.pedir("GET", "/api/gravadores/"+g.ID+"/foto/9", nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("foto de canal inexistente: %d", res.StatusCode)
	}
	if res, b := c.pedir("GET", "/api/gravadores/"+g.ID+"/relogio", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("relógio: %d %s", res.StatusCode, b)
	}
	if res, b := c.postar("/api/gravadores/"+g.ID+"/ptz", map[string]any{"canal": 1, "codigo": "Left", "iniciar": true, "velocidade": 5}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("ptz: %d %s", res.StatusCode, b)
	}
	if res, _ := c.postar("/api/gravadores/"+g.ID+"/ptz", map[string]any{"canal": 1, "codigo": "Explodir"}); res.StatusCode != http.StatusBadGateway {
		t.Fatalf("ptz inválido: %d", res.StatusCode)
	}
	if _, ptz := fg.Registro(); len(ptz) != 1 || ptz[0] != "start 1 Left 5" {
		t.Fatalf("ptz recebido: %v", ptz)
	}

	// Busca e download: o trecho vira um arquivo da lista, já lido.
	res, b = c.pedir("GET", "/api/gravadores/"+g.ID+"/busca?canal=1&de=2026-12-14T09:00&ate=2026-12-14T12:00", nil, nil)
	var busca struct{ Trechos []map[string]any }
	json.Unmarshal(b, &busca)
	if res.StatusCode != http.StatusOK || len(busca.Trechos) != 1 {
		t.Fatalf("busca: %d %s", res.StatusCode, b)
	}
	res, b = c.postar("/api/gravadores/"+g.ID+"/baixar", busca.Trechos[0])
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("baixar: %d %s", res.StatusCode, b)
	}
	var baixado struct{ ID string }
	json.Unmarshal(b, &baixado)
	a := c.esperar(baixado.ID, Pronto)
	if a.Nome != "Loja-Um-c1-20261214-100000.dav" || a.Info == nil || a.Info.Canais[0].Quadros != 50 {
		t.Fatalf("baixado: %+v", a)
	}
	if res, b := c.pedir("GET", "/api/arquivos/"+baixado.ID+"/original", nil, nil); res.StatusCode != http.StatusOK || len(b) != int(a.Tamanho) {
		t.Fatalf("original: %d %d", res.StatusCode, len(b))
	}

	// Ao vivo: abre o fluxo, pede a câmera e espera o segmento de início.
	fluxo := "0123456789abcdef0123"
	if res, _ := c.postar("/api/aovivo/"+fluxo+"/assistir", map[string]any{"quadro": 1, "gravador": g.ID, "canal": 1}); res.StatusCode != http.StatusNotFound {
		t.Fatalf("assistir sem fluxo: %d", res.StatusCode)
	}
	req, _ := http.NewRequest("GET", c.base+"/api/aovivo/"+fluxo, nil)
	fres, err := c.http.Do(req)
	if err != nil || fres.StatusCode != http.StatusOK {
		t.Fatalf("fluxo: %v", err)
	}
	defer fres.Body.Close()
	if res, b := c.postar("/api/aovivo/"+fluxo+"/assistir", map[string]any{"quadro": 7, "gravador": g.ID, "canal": 2, "extra": true}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("assistir: %d %s", res.StatusCode, b)
	}
	lerAte(t, fres.Body, 7, 'I')
	lerAte(t, fres.Body, 7, 'F')

	// Gravação de um trecho ao vivo.
	res, b = c.postar("/api/gravacoes", map[string]any{"gravador": g.ID, "canal": 1})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("gravar: %d %s", res.StatusCode, b)
	}
	var grav struct{ ID, Destino string }
	json.Unmarshal(b, &grav)
	if res, _ := c.postar("/api/gravacoes", map[string]any{"gravador": g.ID, "canal": 1}); res.StatusCode != http.StatusConflict {
		t.Fatalf("gravar duas vezes: %d", res.StatusCode)
	}
	limite := time.Now().Add(10 * time.Second)
	for {
		e := c.estado()
		if len(e.Gravacoes) == 1 && e.Gravacoes[0].Quadros > 6 {
			break
		}
		if time.Now().After(limite) {
			t.Fatalf("a gravação não andou: %+v", e.Gravacoes)
		}
		time.Sleep(50 * time.Millisecond)
	}
	res, b = c.postar("/api/gravacoes/"+grav.ID+"/parar", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("parar gravação: %d %s", res.StatusCode, b)
	}
	if st, err := os.Stat(grav.Destino); err != nil || st.Size() == 0 || filepath.Dir(grav.Destino) != op.PastaGravacoes {
		t.Fatalf("arquivo gravado: %v", err)
	}
	if e := c.estado(); len(e.Gravacoes) != 1 || !e.Gravacoes[0].Terminada {
		t.Fatalf("gravação terminada: %+v", e.Gravacoes)
	}

	// Trancar e abrir o cofre.
	if res, _ := c.postar("/api/cofre/fechar", nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("fechar cofre: %d", res.StatusCode)
	}
	if e := c.estado(); !e.Cofre.Existe || e.Cofre.Aberto || len(e.Gravadores) != 0 {
		t.Fatalf("cofre fechado: %+v", e.Cofre)
	}
	if res, _ := c.postar("/api/cofre/abrir", map[string]string{"senha": "senha-errada!"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("senha mestra errada: %d", res.StatusCode)
	}
	if res, _ := c.postar("/api/cofre/abrir", map[string]string{"senha": "senha-mestra-1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("abrir cofre: %d", res.StatusCode)
	}
	if res, _ := c.pedir("DELETE", "/api/gravadores/"+g.ID, nil, mudar); res.StatusCode != http.StatusNoContent {
		t.Fatalf("descadastrar: %d", res.StatusCode)
	}
	if e := c.estado(); len(e.Gravadores) != 0 {
		t.Fatalf("depois de descadastrar: %+v", e.Gravadores)
	}
}

func TestCofreResetar(t *testing.T) {
	c, _ := subir(t)
	if res, _ := c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("criar: %d", res.StatusCode)
	}
	// Sem a confirmação "APAGAR": recusa e nada é apagado.
	if res, _ := c.postar("/api/cofre/resetar", map[string]string{"confirmacao": "sim"}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("resetar sem confirmação deveria recusar: %d", res.StatusCode)
	}
	if e := c.estado(); !e.Cofre.Existe {
		t.Fatal("o cofre não devia ter sido apagado")
	}
	// Com "APAGAR": apaga e o cofre some (app não fica travado).
	if res, _ := c.postar("/api/cofre/resetar", map[string]string{"confirmacao": "APAGAR"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("resetar: %d", res.StatusCode)
	}
	if e := c.estado(); e.Cofre.Existe || e.Cofre.Aberto {
		t.Fatalf("o cofre devia ter sumido: %+v", e.Cofre)
	}
	// Dá para criar um cofre novo do zero.
	if res, _ := c.postar("/api/cofre/criar", map[string]string{"senha": "outra-senha-1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("recriar após resetar: %d", res.StatusCode)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// lerAte lê mensagens do fluxo até chegar uma do quadro e tipo pedidos.
func lerAte(t *testing.T, r io.Reader, quadro uint32, tipo byte) {
	t.Helper()
	fim := make(chan error, 1)
	go func() {
		cab := make([]byte, 9)
		for {
			if _, err := io.ReadFull(r, cab); err != nil {
				fim <- err
				return
			}
			n := binary.BigEndian.Uint32(cab[5:])
			if _, err := io.CopyN(io.Discard, r, int64(n)); err != nil {
				fim <- err
				return
			}
			if binary.BigEndian.Uint32(cab) == quadro && cab[4] == tipo {
				fim <- nil
				return
			}
		}
	}()
	select {
	case err := <-fim:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal(fmt.Sprintf("não chegou a mensagem %c do quadro %d", tipo, quadro))
	}
}

// Aparelho que não libera a API HTTP: o cadastro pede a quantidade de
// câmeras e confere a senha por RTSP; o ao vivo funciona.
func TestCadastroSemCGI(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })

	fg, portaHTTP, portaRTSP := gravadorFalso(t)
	fg.SemAutoridade = []string{"cgi-bin"}
	c, _ := subir(t)
	c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"})

	cad := map[string]any{"nome": "Antigo", "endereco": "127.0.0.1", "portaHttp": portaHTTP, "portaRtsp": portaRTSP,
		"usuario": "admin", "senha": "certa"}
	res, b := c.postar("/api/gravadores", cad)
	var r struct {
		SemCgi bool
		Error  string
	}
	json.Unmarshal(b, &r)
	if res.StatusCode != http.StatusBadGateway || !r.SemCgi || !strings.Contains(r.Error, "informe quantas câmeras") {
		t.Fatalf("sem CGI: %d %s", res.StatusCode, b)
	}

	// Senha errada no RTSP: recusada, sem salvar.
	cad["qtdCanais"], cad["senha"] = 4, "errada"
	if res, b := c.postar("/api/gravadores", cad); res.StatusCode != http.StatusBadGateway || !strings.Contains(string(b), "recusou") {
		t.Fatalf("senha errada: %d %s", res.StatusCode, b)
	}
	cad["senha"] = "certa"
	res, b = c.postar("/api/gravadores", cad)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("cadastro por RTSP: %d %s", res.StatusCode, b)
	}
	e := c.estado()
	if len(e.Gravadores) != 1 || !e.Gravadores[0].SemCGI || len(e.Gravadores[0].Canais) != 4 || e.Gravadores[0].Canais[3].Nome != "Câmera 4" {
		t.Fatalf("gravador: %+v", e.Gravadores)
	}

	fluxo := "fedcba9876543210fedc"
	req, _ := http.NewRequest("GET", c.base+"/api/aovivo/"+fluxo, nil)
	fres, err := c.http.Do(req)
	if err != nil || fres.StatusCode != http.StatusOK {
		t.Fatalf("fluxo: %v", err)
	}
	defer fres.Body.Close()
	if res, b := c.postar("/api/aovivo/"+fluxo+"/assistir", map[string]any{"quadro": 1, "gravador": e.Gravadores[0].ID, "canal": 3}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("assistir: %d %s", res.StatusCode, b)
	}
	lerAte(t, fres.Body, 1, 'F')
}

// TestModoSeguro: API e RTSP na mesma porta TLS e a 554 muda: cadastra, toca ao
// vivo, e a marca de seguro volta para a tela (senão editar a perderia).
func TestModoSeguro(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })

	fg, _, _ := gravadorFalso(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go fg.ServirSeguro(ln)
	c, _ := subir(t)
	c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"})
	res, b := c.postar("/api/gravadores", map[string]any{"nome": "Seguro", "endereco": "127.0.0.1", "seguro": true,
		"portaHttp": ln.Addr().(*net.TCPAddr).Port, "portaRtsp": 554,
		"usuario": "admin", "senha": "certa"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("cadastro: %d %s", res.StatusCode, b)
	}
	e := c.estado()
	if len(e.Gravadores) != 1 || !e.Gravadores[0].Seguro {
		t.Fatalf("gravador: %+v", e.Gravadores)
	}

	fluxo := "fedcba9876543210fed0"
	req, _ := http.NewRequest("GET", c.base+"/api/aovivo/"+fluxo, nil)
	fres, err := c.http.Do(req)
	if err != nil || fres.StatusCode != http.StatusOK {
		t.Fatalf("fluxo: %v", err)
	}
	defer fres.Body.Close()
	if res, b := c.postar("/api/aovivo/"+fluxo+"/assistir", map[string]any{"quadro": 1, "gravador": e.Gravadores[0].ID, "canal": 1}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("assistir: %d %s", res.StatusCode, b)
	}
	lerAte(t, fres.Body, 1, 'F')
}
