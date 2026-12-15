package tela

import (
	"bytes"
	"encoding/json"
	"testing"

	"visor/internal/cofre"
)

func cofreIteracoesTeste() func() {
	antes := cofre.Iteracoes
	cofre.Iteracoes = 1000
	return func() { cofre.Iteracoes = antes }
}

func contemBytes(b []byte, s string) bool { return bytes.Contains(b, []byte(s)) }

func mustUnmarshal(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
}
