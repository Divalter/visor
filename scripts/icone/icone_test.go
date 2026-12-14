package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestDesenho(t *testing.T) {
	img := Desenhar(256)
	if c := img.NRGBAAt(0, 0); c.A != 0 {
		t.Fatalf("canto devia ser transparente: %v", c)
	}
	if c := img.NRGBAAt(30, 128); c.A != 255 || c.R < 0x90 || c.G > 0x30 {
		t.Fatalf("fundo devia ser vermelho: %v", c)
	}
	if c := img.NRGBAAt(44, 128); c.R != 255 || c.G != 255 {
		t.Fatalf("contorno da câmera devia ser branco: %v", c)
	}
	if c := img.NRGBAAt(100, 128); c.G > 0x30 {
		t.Fatalf("dentro da câmera devia ser vermelho: %v", c)
	}
}

func TestSyso(t *testing.T) {
	var imagens [][]byte
	for _, n := range tamanhos {
		imagens = append(imagens, codificar(Desenhar(n)))
	}
	if _, err := png.Decode(bytes.NewReader(imagens[len(imagens)-1])); err != nil {
		t.Fatalf("256 devia ser PNG: %v", err)
	}
	if n := binary.LittleEndian.Uint32(imagens[0][8:]); n != 32 {
		t.Fatalf("DIB de 16 com altura %d, quer 32", n)
	}
	f, err := pe.NewFile(bytes.NewReader(Syso(imagens)))
	if err != nil {
		t.Fatal(err)
	}
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" {
		t.Fatalf("objeto inesperado: %+v", f.FileHeader)
	}
	s := f.Sections[0]
	if len(s.Relocs) != len(tamanhos)+1 {
		t.Fatalf("%d relocs, quer %d", len(s.Relocs), len(tamanhos)+1)
	}
	dados, _ := s.Data()
	le := binary.LittleEndian
	if le.Uint16(dados[14:]) != 2 || le.Uint32(dados[16:]) != rtIcone || le.Uint32(dados[24:]) != rtGrupoIcone {
		t.Fatal("raiz da árvore de recursos errada")
	}
	// Cada reloc aponta uma entrada de dado cujo deslocamento cai dentro da seção.
	for _, r := range s.Relocs {
		if r.Type != 3 || r.SymbolTableIndex != 0 {
			t.Fatalf("reloc inesperado: %+v", r)
		}
		off, tam := le.Uint32(dados[r.VirtualAddress:]), le.Uint32(dados[r.VirtualAddress+4:])
		if int(off+tam) > len(dados) || off%8 != 0 {
			t.Fatalf("dado fora da seção: %d+%d", off, tam)
		}
	}
	if len(f.Symbols) != 1 || f.Symbols[0].Name != ".rsrc" {
		t.Fatalf("símbolos: %+v", f.Symbols)
	}
}
