package mp4_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	. "davlivre/internal/mp4"
)

func TestFragmentado(t *testing.T) {
	g := NovoFragmentado(false, 640, 360, []byte{1, 0x4d, 0, 0x28, 0xff, 0xe1, 0, 0}, "avc1.4d0028")
	ini := g.Inicio()
	if cs, err := LerCaixas(ini, 0); err != nil || len(cs) != 2 || cs[0].Tipo != "ftyp" || cs[1].Tipo != "moov" {
		t.Fatalf("início: %v %v", cs, err)
	}
	if len(Achar(ini, "moov", "mvex", "trex")) != 1 || len(Achar(ini, "moov", "trak", "mdia", "minf", "stbl", "stsd")) != 1 {
		t.Fatal("faltam caixas no início")
	}
	if stsc := Achar(ini, "moov", "trak", "mdia", "minf", "stbl", "stsc"); len(stsc) != 1 || u32(stsc[0].Conteudo, 4) != 0 {
		t.Fatal("stsc do início deveria estar vazio")
	}
	if g.Codec() != "avc1.4d0028" {
		t.Fatal(g.Codec())
	}

	for i, chave := range []bool{true, false} {
		dados := bytes.Repeat([]byte{byte(0xa0 + i)}, 100+i)
		fr := g.Fragmento(dados, int64(i)*3000+1<<33, 3000, chave)
		cs, err := LerCaixas(fr, 0)
		if err != nil || len(cs) != 2 || cs[0].Tipo != "moof" || cs[1].Tipo != "mdat" {
			t.Fatalf("fragmento: %v %v", cs, err)
		}
		if !bytes.Equal(cs[1].Conteudo, dados) {
			t.Fatal("mdat diferente")
		}
		mfhd := Achar(fr, "moof", "mfhd")[0].Conteudo
		if u32(mfhd, 4) != uint32(i+1) {
			t.Fatalf("sequência %d", u32(mfhd, 4))
		}
		tfdt := Achar(fr, "moof", "traf", "tfdt")[0].Conteudo
		if binary.BigEndian.Uint64(tfdt[4:]) != uint64(int64(i)*3000+1<<33) {
			t.Fatal("tfdt")
		}
		trun := Achar(fr, "moof", "traf", "trun")[0].Conteudo
		off := u32(trun, 8)
		if !bytes.Equal(fr[off:off+uint32(len(dados))], dados) {
			t.Fatalf("data-offset %d não aponta para os dados", off)
		}
		if u32(trun, 12) != 3000 || u32(trun, 16) != uint32(len(dados)) {
			t.Fatal("duração ou tamanho")
		}
		if fl := u32(trun, 20); (fl == 0x02000000) != chave {
			t.Fatalf("flags %#x para chave=%v", fl, chave)
		}
	}
}
