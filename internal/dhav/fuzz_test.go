package dhav_test

import (
	"bytes"
	"testing"

	"davlivre/internal/amostra"
	"davlivre/internal/dhav"
	"davlivre/internal/h26x"
)

// Arquivo estragado nunca pode derrubar o programa.
func FuzzLeitor(f *testing.F) {
	f.Add(amostra.Arquivo(amostra.Config{Segundos: 1, QPS: 5, Audio: amostra.AudioAAC}))
	f.Add(amostra.Arquivo(amostra.Config{Segundos: 1, QPS: 5, H265: true, Prefixo: true, LixoACada: 3, SemFecho: 2}))
	f.Add([]byte("DHAV"))
	f.Fuzz(func(t *testing.T, b []byte) {
		l := dhav.NovoLeitor(bytes.NewReader(b))
		for range 10000 {
			r, err := l.Proximo()
			if err != nil {
				break
			}
			for _, c := range []h26x.Codec{h26x.H264, h26x.H265} {
				p, _ := h26x.Coletar(c, h26x.SepararNAL(r.Carga))
				if p != nil {
					p.AVCC()
					p.HVCC()
				}
			}
		}
		dhav.LerInfo(bytes.NewReader(b), int64(len(b)), nil)
	})
}
