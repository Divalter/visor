package converter_test

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davlivre/internal/amostra"
	"davlivre/internal/converter"
	"davlivre/internal/mp4"
)

func gravar(t *testing.T, cfg amostra.Config) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "camera.dav")
	if err := os.WriteFile(p, amostra.Arquivo(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func converter_(t *testing.T, cfg amostra.Config, op converter.Opcoes) (*converter.Resultado, string) {
	t.Helper()
	p := gravar(t, cfg)
	if op.Temp == "" {
		op.Temp = t.TempDir()
	}
	r, err := converter.Converter(context.Background(), p, op)
	if err != nil {
		t.Fatal(err)
	}
	return r, filepath.Dir(p)
}

func ler(t *testing.T, s converter.Saida) []byte {
	t.Helper()
	b, err := os.ReadFile(s.Caminho)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func u32(b []byte, i int) uint32 { return binary.BigEndian.Uint32(b[i:]) }

func TestH264ComAAC(t *testing.T) {
	r, pasta := converter_(t, amostra.Config{Segundos: 4, GOP: 50, Audio: amostra.AudioAAC, LixoACada: 13}, converter.Opcoes{})
	if len(r.Saidas) != 1 || len(r.Avisos) != 0 {
		t.Fatalf("saídas %+v, avisos %v", r.Saidas, r.Avisos)
	}
	s := r.Saidas[0]
	if s.Nome != "camera-c1.mp4" || s.Codec != "avc1.640028" || s.Largura != 1920 || s.Altura != 1080 || s.Quadros != 100 || !s.ComAudio {
		t.Fatalf("saída: %+v", s)
	}
	if s.DuracaoMs != 4000 {
		t.Fatalf("duração %d", s.DuracaoMs)
	}
	if r.Descartados == 0 {
		t.Fatal("o lixo devia aparecer como descartado")
	}
	b := ler(t, s)
	cs, _ := mp4.LerCaixas(b, 0)
	if cs[1].Tipo != "moov" {
		t.Fatal("moov devia vir antes do mdat")
	}
	// avcC igual ao SPS/PPS gerado.
	avcc := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stsd")[0].Conteudo
	if !strings.Contains(string(avcc), string(amostra.SPS264(1920, 1080))) {
		t.Fatal("avcC sem o SPS")
	}
	// Quadros-chave: 1 e 51 (GOP de 50).
	stss := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stss")[0].Conteudo
	if u32(stss, 4) != 2 || u32(stss, 8) != 1 || u32(stss, 12) != 51 {
		t.Fatalf("stss: %x", stss)
	}
	// Amostras sem SPS/PPS nem delimitador: a 1ª NAL do quadro-chave é a IDR.
	stco := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stco")[0].Conteudo
	pos := u32(stco, 8)
	if b[pos+4] != 0x65 {
		t.Fatalf("primeira NAL da amostra: %x", b[pos+4])
	}
	if _, err := os.Stat(filepath.Join(pasta, "camera-c1.mp4.parcial")); !os.IsNotExist(err) {
		t.Fatal("sobrou arquivo parcial")
	}
}

func TestH265DoisCanaisWAVEBuraco(t *testing.T) {
	r, _ := converter_(t, amostra.Config{
		H265: true, Segundos: 4, Canais: []int{0, 1}, Audio: amostra.AudioMuLaw, BuracoEm: 2, BuracoDe: 5,
	}, converter.Opcoes{Audio: true})
	if len(r.Saidas) != 4 {
		t.Fatalf("saídas: %+v", r.Saidas)
	}
	nomes := map[string]converter.Saida{}
	for _, s := range r.Saidas {
		nomes[s.Nome] = s
	}
	v := nomes["camera-c2.mp4"]
	if v.Codec != "hvc1.1.6.L93.90" || v.DuracaoMs != 9000 {
		t.Fatalf("vídeo: %+v", v)
	}
	b := ler(t, v)
	stsd := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stsd")[0].Conteudo
	if string(stsd[12:16]) != "hvc1" {
		t.Fatalf("entrada %q", stsd[12:16])
	}
	// O buraco vira tempo: uma das durações do stts é de 5 s + 1 quadro.
	stts := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stts")[0].Conteudo
	achou := false
	for i := 0; i < int(u32(stts, 4)); i++ {
		if u32(stts, 12+8*i) == (5000+40)*90 {
			achou = true
		}
	}
	if !achou {
		t.Fatalf("stts sem o buraco: %x", stts)
	}
	w, ok := nomes["camera-c1.wav"]
	if !ok || w.Tipo != "audio" || w.Codec != "G.711 μ-law" {
		t.Fatalf("wav: %+v", nomes)
	}
	// ~9 s de áudio a 8 kHz, com o silêncio do buraco.
	if w.DuracaoMs < 8800 || w.DuracaoMs > 9100 {
		t.Fatalf("duração do wav %d", w.DuracaoMs)
	}
	wb := ler(t, w)
	if string(wb[:4]) != "RIFF" || binary.LittleEndian.Uint32(wb[24:]) != 8000 || int(binary.LittleEndian.Uint32(wb[40:])) != len(wb)-44 {
		t.Fatalf("cabeçalho do wav: %x", wb[:44])
	}
}

func TestSemAudioAvisa(t *testing.T) {
	r, _ := converter_(t, amostra.Config{Segundos: 1, Audio: amostra.AudioALaw}, converter.Opcoes{})
	if len(r.Saidas) != 1 || len(r.Avisos) != 1 || !strings.Contains(r.Avisos[0], "--audio") {
		t.Fatalf("saídas %+v, avisos %v", r.Saidas, r.Avisos)
	}
}

func TestMudancaDeResolucaoGeraParte2(t *testing.T) {
	r, _ := converter_(t, amostra.Config{Segundos: 4, MudaEm: 2, GOP: 30}, converter.Opcoes{})
	if len(r.Saidas) != 2 {
		t.Fatalf("saídas: %+v", r.Saidas)
	}
	if r.Saidas[0].Nome != "camera-c1.mp4" || r.Saidas[0].Largura != 1920 {
		t.Fatalf("parte 1: %+v", r.Saidas[0])
	}
	if r.Saidas[1].Nome != "camera-c1-p2.mp4" || r.Saidas[1].Largura != 1280 || r.Saidas[1].Altura != 720 {
		t.Fatalf("parte 2: %+v", r.Saidas[1])
	}
	if r.Saidas[0].Quadros+r.Saidas[1].Quadros != 100 {
		t.Fatalf("quadros %d + %d", r.Saidas[0].Quadros, r.Saidas[1].Quadros)
	}
}

func TestMJPEGNaoConverte(t *testing.T) {
	p := gravar(t, amostra.Config{Segundos: 1, Codec: amostra.CodecMJPEG})
	r, err := converter.Converter(context.Background(), p, converter.Opcoes{Temp: t.TempDir()})
	if !errors.Is(err, converter.ErrSemVideo) {
		t.Fatalf("erro %v", err)
	}
	if len(r.Avisos) != 1 || !strings.Contains(r.Avisos[0], "MJPEG") {
		t.Fatalf("avisos %v", r.Avisos)
	}
}

func TestCancelarNaoDeixaArquivo(t *testing.T) {
	p := gravar(t, amostra.Config{Segundos: 2})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := converter.Converter(ctx, p, converter.Opcoes{Temp: t.TempDir()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("erro %v", err)
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("sobrou: %v", ents)
	}
}

func TestG711(t *testing.T) {
	if converter.MuLaw(0xff) != 0 || converter.MuLaw(0x00) != -32124 || converter.MuLaw(0x80) != 32124 {
		t.Fatal("μ-law")
	}
	if converter.ALaw(0xd5) != 8 || converter.ALaw(0x55) != -8 || converter.ALaw(0xaa) != 32256 {
		t.Fatalf("A-law: %d %d %d", converter.ALaw(0xd5), converter.ALaw(0x55), converter.ALaw(0xaa))
	}
}
