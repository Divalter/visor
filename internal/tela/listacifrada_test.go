package tela

import "testing"

func TestListaCifradaIdaEVolta(t *testing.T) {
	antes := cofreIteracoesTeste()
	defer antes()
	lista := []gravadorImport{
		{Nome: "Loja 1", Endereco: "10.0.0.1", Usuario: "admin", Senha: "s3nh@-secreta", Modelo: "x"},
		{Nome: "Loja 2", Endereco: "10.0.0.2", Usuario: "op", Senha: "outra"},
	}
	env, err := cifrarLista("minha-senha-forte", lista)
	if err != nil {
		t.Fatal(err)
	}
	if string(env) == "" {
		t.Fatal("envelope vazio")
	}
	// A senha do DVR não pode aparecer no arquivo cifrado.
	if contemBytes(env, "s3nh@-secreta") {
		t.Fatal("senha do DVR vazou no envelope cifrado")
	}
	var lc listaCifrada
	mustUnmarshal(t, env, &lc)
	if lc.Formato != formatoListaCifrada || lc.Iter <= 0 {
		t.Fatalf("envelope: %+v", lc)
	}
	volta, err := decifrarLista("minha-senha-forte", lc)
	if err != nil {
		t.Fatal(err)
	}
	if len(volta) != 2 || volta[0].Senha != "s3nh@-secreta" || volta[1].Usuario != "op" {
		t.Fatalf("decifrado: %+v", volta)
	}
	if _, err := decifrarLista("senha-errada", lc); err == nil {
		t.Fatal("senha errada deveria falhar")
	}
}
