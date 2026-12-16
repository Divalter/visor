package cofre

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func init() { Iteracoes = 1000 }

func TestCriarAbrirAlterar(t *testing.T) {
	p := filepath.Join(t.TempDir(), "visor", "cofre")
	if _, err := Criar(p, "curta"); !errors.Is(err, ErrSenhaCurta) {
		t.Fatalf("senha curta: %v", err)
	}
	c, err := Criar(p, "senha-mestra-boa")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Criar(p, "senha-mestra-boa"); !errors.Is(err, ErrJaExiste) {
		t.Fatalf("criar de novo: %v", err)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("permissão %v", st.Mode())
	}
	err = c.Alterar(func(d *Dados) error {
		d.Gravadores = append(d.Gravadores, Gravador{ID: "g1", Nome: "Lab", Endereco: "10.0.0.5", Usuario: "admin", Senha: "s3gr3d0@#"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Nada em claro no disco.
	b, _ := os.ReadFile(p)
	for _, s := range []string{"10.0.0.5", "admin", "s3gr3d0", "Lab"} {
		if strings.Contains(string(b), s) {
			t.Fatalf("%q aparece em claro no arquivo", s)
		}
	}
	c.Fechar()
	if err := c.Alterar(func(*Dados) error { return nil }); err == nil {
		t.Fatal("cofre fechado não pode alterar")
	}

	if _, err := Abrir(p, "senha-errada-xx"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("senha errada: %v", err)
	}
	c, err = Abrir(p, "senha-mestra-boa")
	if err != nil {
		t.Fatal(err)
	}
	g, err := c.Gravador("g1")
	if err != nil || g.Senha != "s3gr3d0@#" {
		t.Fatalf("gravador: %+v %v", g, err)
	}
	// Uma alteração que falha não muda nada.
	c.Alterar(func(d *Dados) error {
		d.Gravadores = nil
		return errors.New("não")
	})
	if len(c.Gravadores()) != 1 {
		t.Fatal("alteração com erro mudou os dados")
	}
}

func TestAdulterado(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cofre")
	if _, err := Criar(p, "senha-mestra-boa"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, i := range []int{20, len(b) - 1} { // no sal e no texto cifrado
		x := append([]byte(nil), b...)
		x[i] ^= 1
		os.WriteFile(p, x, 0o600)
		if _, err := Abrir(p, "senha-mestra-boa"); !errors.Is(err, ErrSenhaErrada) {
			t.Fatalf("byte %d adulterado: %v", i, err)
		}
	}
	os.WriteFile(p, []byte("outra coisa qualquer, bem maior que o cabeçalho do cofre"), 0o600)
	if _, err := Abrir(p, "x"); !errors.Is(err, ErrNaoEhCofre) {
		t.Fatalf("não é cofre: %v", err)
	}
}

func TestTrocarSenhaEAnterior(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cofre")
	c, _ := Criar(p, "senha-mestra-boa")
	c.Alterar(func(d *Dados) error { d.Gravadores = append(d.Gravadores, Gravador{ID: "a"}); return nil })
	if _, err := os.Stat(p + ".anterior"); err != nil {
		t.Fatal("devia haver cópia anterior")
	}
	if err := c.TrocarSenha("errada-errada", "nova-senha-mestra"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("troca com senha errada: %v", err)
	}
	if err := c.TrocarSenha("senha-mestra-boa", "nova-senha-mestra"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p + ".anterior"); !os.IsNotExist(err) {
		t.Fatal("a cópia com a senha antiga devia sumir")
	}
	if _, err := Abrir(p, "senha-mestra-boa"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatal("senha antiga ainda abre")
	}
	c2, err := Abrir(p, "nova-senha-mestra")
	if err != nil || len(c2.Gravadores()) != 1 {
		t.Fatalf("senha nova: %v", err)
	}
	// Queda entre os renomes: só a cópia anterior existe.
	c2.Alterar(func(d *Dados) error { return nil })
	os.Remove(p)
	if _, err := Abrir(p, "nova-senha-mestra"); err != nil {
		t.Fatalf("abrir pela cópia anterior: %v", err)
	}
}

func TestValidar(t *testing.T) {
	g := Gravador{Nome: " Lab ", Endereco: "10.0.0.5", Usuario: "admin"}
	if err := Validar(&g); err != nil || g.PortaHTTP != 80 || g.PortaRTSP != 554 || g.Nome != "Lab" {
		t.Fatalf("%+v %v", g, err)
	}
	for _, e := range []string{"", "http://10.0.0.5", "a b"} {
		g := Gravador{Nome: "x", Endereco: e, Usuario: "u"}
		if Validar(&g) == nil {
			t.Fatalf("endereço %q aceito", e)
		}
	}
}

func TestPortaVideo(t *testing.T) {
	for _, c := range []struct {
		porta  int
		seguro bool
		quer   int
	}{
		{0, false, 554}, {554, false, 554}, {8554, false, 8554},
		{0, true, 322}, {554, true, 322}, {322, true, 322}, {8322, true, 8322},
	} {
		if p := (Gravador{PortaRTSP: c.porta, Seguro: c.seguro}).PortaVideo(); p != c.quer {
			t.Errorf("porta %d, seguro %v: %d, esperado %d", c.porta, c.seguro, p, c.quer)
		}
	}
}
