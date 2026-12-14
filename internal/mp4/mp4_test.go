package mp4_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"davlivre/internal/mp4"
)

func u32(b []byte, i int) uint32 { return binary.BigEndian.Uint32(b[i:]) }

func TestEscreverELer(t *testing.T) {
	e, err := mp4.NovoEscritor(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v := e.NovaFaixaVideo(false, 640, 480, []byte{1, 0x42, 0, 0x1e, 0xff, 0xe0, 0}, 3600)
	a := e.NovaFaixaAAC([]byte{0x14, 0x08}, 16000, 1)
	amostras := [][]byte{[]byte("chave-0"), []byte("p1"), []byte("p2"), []byte("chave-3")}
	for i, s := range amostras {
		if err := e.Escrever(v, s, int64(i)*3600, i%3 == 0); err != nil {
			t.Fatal(err)
		}
		if err := e.Escrever(a, []byte("aac"), int64(i)*1024, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Escrever(v, []byte("x"), 100, false); err != mp4.ErrTempoParaTras {
		t.Fatalf("tempo para trás: %v", err)
	}
	var out bytes.Buffer
	if err := e.Finalizar(&out); err != nil {
		t.Fatal(err)
	}
	b := out.Bytes()
	cs, err := mp4.LerCaixas(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 3 || cs[0].Tipo != "ftyp" || cs[1].Tipo != "moov" || cs[2].Tipo != "mdat" {
		t.Fatalf("ordem das caixas: %v", cs)
	}

	traks := mp4.Achar(b, "moov", "trak")
	if len(traks) != 2 {
		t.Fatalf("faixas: %d", len(traks))
	}
	// Vídeo: 4 amostras de 3600 (90 kHz) = 160 ms; quadros-chave 1 e 4.
	stts := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stts")[0].Conteudo
	if u32(stts, 4) != 1 || u32(stts, 8) != 4 || u32(stts, 12) != 3600 {
		t.Fatalf("stts: %x", stts)
	}
	stss := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stss")
	if len(stss) != 1 || u32(stss[0].Conteudo, 4) != 2 || u32(stss[0].Conteudo, 8) != 1 || u32(stss[0].Conteudo, 12) != 4 {
		t.Fatalf("stss: %v", stss)
	}
	// Os deslocamentos apontam para os bytes certos.
	stco := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stco")
	stsz := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stsz")
	for i, s := range amostras {
		pos := u32(stco[0].Conteudo, 8+4*i)
		tam := u32(stsz[0].Conteudo, 12+4*i)
		if !bytes.Equal(b[pos:pos+tam], s) {
			t.Fatalf("amostra %d: %q", i, b[pos:pos+tam])
		}
		pa := u32(stco[1].Conteudo, 8+4*i)
		if string(b[pa:pa+3]) != "aac" {
			t.Fatalf("áudio %d", i)
		}
	}
	mdhd := mp4.Achar(b, "moov", "trak", "mdia", "mdhd")
	if u32(mdhd[0].Conteudo, 12) != 90000 || u32(mdhd[0].Conteudo, 16) != 4*3600 {
		t.Fatalf("mdhd vídeo: %x", mdhd[0].Conteudo)
	}
	if u32(mdhd[1].Conteudo, 12) != 16000 {
		t.Fatalf("mdhd áudio: %x", mdhd[1].Conteudo)
	}
	stsd := mp4.Achar(b, "moov", "trak", "mdia", "minf", "stbl", "stsd")
	if string(stsd[0].Conteudo[12:16]) != "avc1" || string(stsd[1].Conteudo[12:16]) != "mp4a" {
		t.Fatalf("stsd")
	}
}

func TestADTS(t *testing.T) {
	// AAC-LC, 16 kHz (índice 8), mono, 10 bytes de dados, dois quadros.
	q := []byte{0xff, 0xf1, 1<<6 | 8<<2, 1 << 6, byte(17 >> 3), byte(17&7<<5 | 0x1f), 0xfc}
	q = append(q, []byte("0123456789")...)
	qs, err := mp4.SepararADTS(append(q, q...))
	if err != nil || len(qs) != 2 {
		t.Fatalf("quadros %d, erro %v", len(qs), err)
	}
	if qs[0].Taxa != 16000 || qs[0].Canais != 1 || string(qs[0].Dados) != "0123456789" {
		t.Fatalf("quadro: %+v", qs[0])
	}
	if !bytes.Equal(qs[0].ASC, []byte{0x14, 0x08}) {
		t.Fatalf("ASC: %x", qs[0].ASC)
	}
	if _, err := mp4.SepararADTS([]byte("não é aac")); err == nil {
		t.Fatal("devia recusar")
	}
}
