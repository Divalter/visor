package tela

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"visor/internal/cofre"
)

func TestImportar(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })
	esperaAntes := esperaImportacao
	esperaImportacao = 3 * time.Second
	t.Cleanup(func() { esperaImportacao = esperaAntes })

	fg, portaHTTP, portaRTSP := gravadorFalso(t)
	c, _ := subir(t)

	// Antes de abrir o cofre, a importação é recusada.
	if res, _ := c.postar("/api/gravadores/importar", map[string]any{"versao": 1, "gravadores": []any{}}); res.StatusCode != http.StatusConflict {
		t.Fatalf("importar com o cofre fechado: %d", res.StatusCode)
	}
	if res, b := c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("criar cofre: %d %s", res.StatusCode, b)
	}

	// Um válido e um fora do ar (outro IP de loopback, sem ninguém ouvindo).
	lista := map[string]any{"versao": 1, "gravadores": []map[string]any{
		{"nome": "Loja 1", "endereco": "127.0.0.1", "portaHttp": portaHTTP, "portaRtsp": portaRTSP, "usuario": "admin", "senha": "certa", "modelo": "x"},
		{"nome": "Loja 2", "endereco": "127.0.0.2", "portaHttp": portaHTTP, "portaRtsp": portaRTSP, "usuario": "admin", "senha": "certa"},
	}}
	if res, b := c.postar("/api/gravadores/importar", lista); res.StatusCode != http.StatusOK {
		t.Fatalf("importar: %d %s", res.StatusCode, b)
	}
	prog := esperarImportacao(t, c)
	if prog.Total != 2 || prog.Feitos != 2 {
		t.Fatalf("progresso: %+v", prog)
	}
	sit := map[string]string{}
	for _, r := range prog.Resultado {
		sit[r.Endereco] = r.Situacao
		if strings.Contains(r.Detalhe, "certa") {
			t.Fatalf("a senha vazou no relatório: %+v", r)
		}
	}
	if sit["127.0.0.1"] != "cadastrado" || sit["127.0.0.2"] != "fora" {
		t.Fatalf("situações: %+v", sit)
	}

	// O válido entrou no cofre, com as câmeras lidas do aparelho.
	e := c.estado()
	if len(e.Gravadores) != 1 || e.Gravadores[0].Nome != "Loja 1" || len(e.Gravadores[0].Canais) != 2 {
		t.Fatalf("gravadores depois da importação: %+v", e.Gravadores)
	}
	_, b := c.pedir("GET", "/api/estado", nil, nil)
	if strings.Contains(string(b), "certa") {
		t.Fatalf("a senha apareceu no estado: %s", b)
	}

	// Reimportar o mesmo IP com senha errada: situação "senha" e nada muda.
	recAntes := fg.Recusas()
	lista2 := map[string]any{"versao": 1, "gravadores": []map[string]any{
		{"nome": "Loja 1", "endereco": "127.0.0.1", "portaHttp": portaHTTP, "portaRtsp": portaRTSP, "usuario": "admin", "senha": "errada"},
	}}
	if res, _ := c.postar("/api/gravadores/importar", lista2); res.StatusCode != http.StatusOK {
		t.Fatal("reimportar")
	}
	prog = esperarImportacao(t, c)
	if len(prog.Resultado) != 1 || prog.Resultado[0].Situacao != "senha" {
		t.Fatalf("reimportação: %+v", prog.Resultado)
	}
	if fg.Recusas() != recAntes+1 {
		t.Fatalf("tentativas recusadas: %d (era %d)", fg.Recusas(), recAntes)
	}
	if e := c.estado(); len(e.Gravadores) != 1 {
		t.Fatalf("o cofre mudou com a senha errada: %+v", e.Gravadores)
	}

	// Exportar exige senha e devolve um arquivo cifrado (sem a senha do DVR em claro).
	if res, _ := c.postar("/api/gravadores/exportar", map[string]string{"senha": "curta"}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("export com senha curta: %d", res.StatusCode)
	}
	res, b := c.postar("/api/gravadores/exportar", map[string]string{"senha": "senha-do-arquivo-1"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("exportar: %d %s", res.StatusCode, b)
	}
	if strings.Contains(string(b), "certa") {
		t.Fatalf("a senha do DVR vazou no export: %s", b)
	}
	var env map[string]any
	if err := json.Unmarshal(b, &env); err != nil || env["formato"] != "visor-lista-cifrada" {
		t.Fatalf("export não é cifrado: %s", b)
	}

	// Importar o arquivo cifrado com a senha errada falha; com a certa, funciona.
	env["senha"] = "errada"
	if res, _ := c.postar("/api/gravadores/importar", env); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("import cifrado com senha errada: %d", res.StatusCode)
	}
	env["senha"] = "senha-do-arquivo-1"
	if res, b := c.postar("/api/gravadores/importar", env); res.StatusCode != http.StatusOK {
		t.Fatalf("import cifrado: %d %s", res.StatusCode, b)
	}
	prog = esperarImportacao(t, c)
	if len(prog.Resultado) != 1 || prog.Resultado[0].Endereco != "127.0.0.1" {
		t.Fatalf("ida e volta cifrada: %+v", prog.Resultado)
	}
}

func esperarImportacao(t *testing.T, c *cliente) struct {
	Rodando   bool
	Total     int
	Feitos    int
	Resultado []resultadoImport
} {
	t.Helper()
	var prog struct {
		Rodando   bool
		Total     int
		Feitos    int
		Resultado []resultadoImport
	}
	prazo := time.Now().Add(15 * time.Second)
	for time.Now().Before(prazo) {
		_, b := c.pedir("GET", "/api/gravadores/importar", nil, nil)
		if err := json.Unmarshal(b, &prog); err != nil {
			t.Fatalf("progresso: %s", b)
		}
		if !prog.Rodando && prog.Feitos >= prog.Total {
			return prog
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("a importação não terminou a tempo")
	return prog
}

// Uma lista grande (acima do teto antigo de 64 KiB) não pode virar "pedido
// inválido": importar/exportar são endpoints de lote.
func TestImportarListaGrande(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })
	esperaAntes := esperaImportacao
	esperaImportacao = time.Second
	t.Cleanup(func() { esperaImportacao = esperaAntes })

	c, _ := subir(t)
	if res, b := c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("criar cofre: %d %s", res.StatusCode, b)
	}
	var gravs []map[string]any
	for i := range 700 { // ~700 * ~90 B > 64 KiB
		gravs = append(gravs, map[string]any{
			"nome": "Loja de teste número", "endereco": "127.0.0.2", "usuario": "operador", "senha": "umaSenhaQualquer", "modelo": "MHDX 1016",
		})
		_ = i
	}
	res, b := c.postar("/api/gravadores/importar", map[string]any{"versao": 1, "gravadores": gravs})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("lista grande recusada: %d %s", res.StatusCode, b)
	}
	esperarImportacao(t, c)
}

// Importar e exportar só os selecionados; a prévia do arquivo cifrado
// mostra quem há sem devolver a senha.
func TestImportarExportarSelecao(t *testing.T) {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	t.Cleanup(func() { cofre.Iteracoes = antes })
	esperaAntes := esperaImportacao
	esperaImportacao = 3 * time.Second
	t.Cleanup(func() { esperaImportacao = esperaAntes })

	_, portaHTTP, portaRTSP := gravadorFalso(t)
	c, _ := subir(t)
	if res, b := c.postar("/api/cofre/criar", map[string]string{"senha": "senha-mestra-1"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("criar cofre: %d %s", res.StatusCode, b)
	}

	// Dois na lista, mas seleciona só o índice 0 (Loja A, no ar).
	lista := map[string]any{"versao": 1, "indices": []int{0}, "gravadores": []map[string]any{
		{"nome": "Loja A", "endereco": "127.0.0.1", "portaHttp": portaHTTP, "portaRtsp": portaRTSP, "usuario": "admin", "senha": "certa"},
		{"nome": "Loja B", "endereco": "127.0.0.2", "portaHttp": portaHTTP, "portaRtsp": portaRTSP, "usuario": "admin", "senha": "certa"},
	}}
	if res, b := c.postar("/api/gravadores/importar", lista); res.StatusCode != http.StatusOK {
		t.Fatalf("importar seleção: %d %s", res.StatusCode, b)
	}
	prog := esperarImportacao(t, c)
	if prog.Total != 1 || len(prog.Resultado) != 1 || prog.Resultado[0].Endereco != "127.0.0.1" {
		t.Fatalf("só o índice 0 deveria importar: %+v", prog)
	}
	e := c.estado()
	if len(e.Gravadores) != 1 || e.Gravadores[0].Nome != "Loja A" {
		t.Fatalf("cofre após a seleção: %+v", e.Gravadores)
	}
	idA := e.Gravadores[0].ID

	// Exportar só o selecionado e conferir pela prévia (sem senha).
	res, b := c.postar("/api/gravadores/exportar", map[string]any{"senha": "senha-do-arquivo-1", "ids": []string{idA}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("exportar seleção: %d %s", res.StatusCode, b)
	}
	var env map[string]any
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("envelope: %s", b)
	}
	env["senha"] = "senha-do-arquivo-1"
	resP, bP := c.postar("/api/gravadores/importar/previa", env)
	if resP.StatusCode != http.StatusOK {
		t.Fatalf("prévia: %d %s", resP.StatusCode, bP)
	}
	if strings.Contains(string(bP), "certa") || strings.Contains(string(bP), "senha") {
		t.Fatalf("a prévia não pode trazer senha: %s", bP)
	}
	var previa struct{ Gravadores []map[string]string }
	if err := json.Unmarshal(bP, &previa); err != nil {
		t.Fatalf("prévia json: %s", bP)
	}
	if len(previa.Gravadores) != 1 || previa.Gravadores[0]["nome"] != "Loja A" || previa.Gravadores[0]["endereco"] != "127.0.0.1" {
		t.Fatalf("prévia inesperada: %+v", previa.Gravadores)
	}

	// Exportar com id que não existe: nada a exportar → 400.
	if res, _ := c.postar("/api/gravadores/exportar", map[string]any{"senha": "senha-do-arquivo-1", "ids": []string{"nao-existe"}}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("exportar seleção vazia deveria dar 400: %d", res.StatusCode)
	}
}
