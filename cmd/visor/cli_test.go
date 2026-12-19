package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"visor/internal/falso"
)

const senhaFalsa = "s3nh@#:x"

// subirFalso sobe um gravador falso e devolve o endereço e a porta HTTP.
func subirFalso(t *testing.T) (host, porta string, g *falso.Gravador) {
	t.Helper()
	ini := time.Date(2026, 12, 11, 10, 0, 0, 0, time.Local)
	g = &falso.Gravador{
		Usuario: "admin", Senha: senhaFalsa, Modelo: "DVR-FICTICIO",
		Canais:  []string{"Portão", "Doca"},
		Relogio: func() time.Time { return time.Now().Add(-90 * time.Second).Truncate(time.Second) },
		Trechos: []falso.Trecho{
			{Canal: 1, Inicio: ini, Fim: ini.Add(5 * time.Minute), Caminho: "/mnt/dvr/001/dav/a.dav", Dados: []byte("DHAV-a")},
			{Canal: 1, Inicio: ini.Add(time.Hour), Fim: ini.Add(time.Hour + time.Minute), Caminho: "/mnt/dvr/001/dav/mov.dav", Dados: []byte("DHAV-m"), Evento: "VideoMotion"},
		},
		Config: map[string]string{
			"Encode[0].MainFormat[0].Video.Compression": "H.265",
			"Encode[0].MainFormat[0].Video.resolution":  "1920x1080",
			"Network.DefaultInterface":                  "eth0",
			"Network.eth0.PhysicalAddress":              "00:11:22:33:44:55",
			"Network.Password":                          "nao-deve-vazar",
		},
	}
	s := httptest.NewServer(g.HTTP())
	t.Cleanup(s.Close)
	h, p, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	return h, p, g
}

// rodarCLI roda um comando com VISOR_SENHA no ambiente e confere que a senha
// nunca aparece na saída.
func rodarCLI(t *testing.T, args ...string) (codigo int, saida, erro string) {
	t.Helper()
	t.Setenv("VISOR_SENHA", senhaFalsa)
	var out, errOut bytes.Buffer
	codigo = rodar(args, &out, &errOut)
	saida, erro = out.String(), errOut.String()
	if strings.Contains(saida, senhaFalsa) || strings.Contains(erro, senhaFalsa) {
		t.Fatalf("a SENHA vazou na saída de %v:\n%s\n%s", args, saida, erro)
	}
	return codigo, saida, erro
}

func comConexao(host, porta string, args ...string) []string {
	return append(args, "--porta-http", porta, "--usuario", "admin", host)
}

func TestCLIIdentificarECanais(t *testing.T) {
	host, porta, _ := subirFalso(t)

	c, saida, erro := rodarCLI(t, comConexao(host, porta, "identificar", "--json")...)
	if c != 0 {
		t.Fatalf("identificar: %d %s", c, erro)
	}
	var id struct {
		Modelo string `json:"modelo"`
		Canais []struct {
			Numero int    `json:"numero"`
			Nome   string `json:"nome"`
		} `json:"canais"`
	}
	if err := json.Unmarshal([]byte(saida), &id); err != nil {
		t.Fatalf("json: %v\n%s", err, saida)
	}
	if id.Modelo != "DVR-FICTICIO" || len(id.Canais) != 2 {
		t.Fatalf("identificação inesperada: %+v", id)
	}

	c, saida, erro = rodarCLI(t, comConexao(host, porta, "canais")...)
	if c != 0 || !strings.Contains(saida, "Portão") {
		t.Fatalf("canais: %d %q %s", c, saida, erro)
	}
}

func TestCLIGravacoesEAlertas(t *testing.T) {
	host, porta, _ := subirFalso(t)
	janela := []string{"--canal", "1", "--de", "2026-12-10", "--ate", "2026-12-13", "--json"}

	c, saida, erro := rodarCLI(t, comConexao(host, porta, append([]string{"gravacoes"}, janela...)...)...)
	if c != 0 {
		t.Fatalf("gravacoes: %d %s", c, erro)
	}
	var trechos []struct {
		Caminho string `json:"caminho"`
		Evento  string `json:"evento"`
	}
	if err := json.Unmarshal([]byte(saida), &trechos); err != nil || len(trechos) != 2 {
		t.Fatalf("gravacoes json: %v len=%d\n%s", err, len(trechos), saida)
	}

	c, saida, erro = rodarCLI(t, comConexao(host, porta, append([]string{"alertas"}, janela...)...)...)
	if c != 0 {
		t.Fatalf("alertas: %d %s", c, erro)
	}
	if err := json.Unmarshal([]byte(saida), &trechos); err != nil || len(trechos) != 1 || trechos[0].Evento != "VideoMotion" {
		t.Fatalf("alertas json: %v %+v\n%s", err, trechos, saida)
	}
}

func TestCLIConfigOcultaSenha(t *testing.T) {
	host, porta, _ := subirFalso(t)

	c, saida, erro := rodarCLI(t, comConexao(host, porta, "config", "ler", "--grupo", "Network", "--json")...)
	if c != 0 {
		t.Fatalf("config ler: %d %s", c, erro)
	}
	if !strings.Contains(saida, "DefaultInterface") {
		t.Fatalf("faltou a interface: %s", saida)
	}
	if strings.Contains(saida, "nao-deve-vazar") || strings.Contains(strings.ToLower(saida), "password") {
		t.Fatalf("campo de senha vazou na config: %s", saida)
	}

	// Gravar um campo de senha é recusado.
	c, _, erro = rodarCLI(t, comConexao(host, porta, "config", "gravar", "Network.Password=x")...)
	if c == 0 || !strings.Contains(erro, "senha") {
		t.Fatalf("deveria recusar gravar senha: %d %s", c, erro)
	}
}

func TestCLIPtzEHora(t *testing.T) {
	host, porta, g := subirFalso(t)

	c, _, erro := rodarCLI(t, comConexao(host, porta, "ptz", "--mover", "cima", "--canal", "1", "--duracao", "1ms")...)
	if c != 0 {
		t.Fatalf("ptz: %d %s", c, erro)
	}
	_, ptz := g.Registro()
	if len(ptz) < 2 || !strings.Contains(ptz[0], "start 1 Up") || !strings.Contains(ptz[len(ptz)-1], "stop 1 Up") {
		t.Fatalf("ptz não iniciou/parou como esperado: %v", ptz)
	}

	c, saida, erro := rodarCLI(t, comConexao(host, porta, "hora", "--json")...)
	if c != 0 || !strings.Contains(saida, "relogio") {
		t.Fatalf("hora: %d %q %s", c, saida, erro)
	}
}

func TestCLIReiniciarPedeConfirmacao(t *testing.T) {
	host, porta, g := subirFalso(t)
	c, _, erro := rodarCLI(t, comConexao(host, porta, "reiniciar")...)
	if c == 0 || !strings.Contains(erro, "--confirmar") {
		t.Fatalf("reiniciar sem --confirmar deveria falhar: %d %s", c, erro)
	}
	if g.Reinicios != 0 {
		t.Fatalf("não devia ter reiniciado: %d", g.Reinicios)
	}
}

func TestCLISemAlvoFalha(t *testing.T) {
	var out, errOut bytes.Buffer
	if c := rodar([]string{"identificar"}, &out, &errOut); c == 0 {
		t.Fatalf("sem ENDEREÇO nem --gravador deveria falhar")
	}
	if !strings.Contains(errOut.String(), "ENDEREÇO") {
		t.Fatalf("mensagem inesperada: %s", errOut.String())
	}
}

func TestCLIAjudaPorComando(t *testing.T) {
	// "visor ptz -h" mostra a ajuda focada do ptz (não o paredão geral).
	var out, errOut bytes.Buffer
	rodar([]string{"ptz", "-h"}, &out, &errOut)
	a := errOut.String()
	for _, esperado := range []string{"--mover", "Uso:", "Exemplos:", "VISOR_SENHA"} {
		if !strings.Contains(a, esperado) {
			t.Fatalf("ajuda do ptz sem %q:\n%s", esperado, a)
		}
	}
	if strings.Contains(a, "COMECE ASSIM") {
		t.Fatalf("ajuda do ptz não devia trazer o paredão geral:\n%s", a)
	}

	// O topo (sem argumentos) traz a visão geral didática.
	out.Reset()
	errOut.Reset()
	rodar(nil, &out, &errOut)
	geral := out.String() + errOut.String()
	for _, esperado := range []string{"COMECE ASSIM", "descobrir", "ptz", "visor COMANDO -h"} {
		if !strings.Contains(geral, esperado) {
			t.Fatalf("visão geral sem %q:\n%s", esperado, geral)
		}
	}
}

func TestCLICofreResetar(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cofre")
	if err := os.WriteFile(p, []byte("conteudo cifrado qualquer"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Sem --confirmar: não apaga.
	var out, errOut bytes.Buffer
	if c := rodar([]string{"cofre", "resetar", "--cofre", p}, &out, &errOut); c == 0 {
		t.Fatalf("sem --confirmar deveria falhar")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("o cofre não devia ter sido apagado sem --confirmar")
	}

	// Com --confirmar: apaga.
	out.Reset()
	errOut.Reset()
	if c := rodar([]string{"cofre", "resetar", "--cofre", p, "--confirmar"}, &out, &errOut); c != 0 {
		t.Fatalf("resetar: %d %s", c, errOut.String())
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("o cofre devia ter sido apagado")
	}
}

func TestCLIDescobrirRedeVazia(t *testing.T) {
	var out, errOut bytes.Buffer
	// Rede de teste (TEST-NET-3), não roteável: ninguém responde, rápido.
	c := rodar([]string{"descobrir", "--rede", "203.0.113.0/30", "--espera", "50ms", "--json"}, &out, &errOut)
	if c != 0 {
		t.Fatalf("descobrir: %d %s", c, errOut.String())
	}
	var achados []any
	if err := json.Unmarshal(out.Bytes(), &achados); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	_ = strconv.Itoa(len(achados))
}
