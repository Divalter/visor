package tela

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"

	"visor/internal/cofre"
)

// Lista de gravadores cifrada para levar de um Visor a outro (ADR 0013). O
// export pede uma senha e guarda a lista cifrada; o import pede a mesma
// senha. Mesma cifra do cofre: PBKDF2-SHA256 + AES-256-GCM, só stdlib. O
// arquivo é um JSON com os campos abaixo; o conteúdo claro é o mesmo
// formato do import em texto ({"versao":1,"gravadores":[...]}).

const formatoListaCifrada = "visor-lista-cifrada"

type listaCifrada struct {
	Formato string `json:"formato"`
	Versao  int    `json:"versao"`
	Iter    int    `json:"iter"`
	Sal     string `json:"sal"`   // base64
	Nonce   string `json:"nonce"` // base64
	Cifra   string `json:"cifra"` // base64 (AES-GCM da lista clara)
}

var errSenhaLista = errors.New("senha incorreta ou arquivo inválido")

func gcmDe(senha string, sal []byte, iter int) (cipher.AEAD, error) {
	chave, err := pbkdf2.Key(sha256.New, senha, sal, iter, 32)
	if err != nil {
		return nil, err
	}
	bloco, err := aes.NewCipher(chave)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(bloco)
}

// cifrarLista cifra a lista com a senha e devolve o envelope JSON.
func cifrarLista(senha string, gravs []gravadorImport) ([]byte, error) {
	claro, err := json.Marshal(map[string]any{"versao": 1, "gravadores": gravs})
	if err != nil {
		return nil, err
	}
	sal := make([]byte, 16)
	if _, err := rand.Read(sal); err != nil {
		return nil, err
	}
	gcm, err := gcmDe(senha, sal, cofre.Iteracoes)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	cifra := gcm.Seal(nil, nonce, claro, []byte(formatoListaCifrada))
	b64 := base64.StdEncoding.EncodeToString
	return json.MarshalIndent(listaCifrada{
		Formato: formatoListaCifrada, Versao: 1, Iter: cofre.Iteracoes,
		Sal: b64(sal), Nonce: b64(nonce), Cifra: b64(cifra),
	}, "", "  ")
}

// decifrarLista abre o envelope com a senha e devolve a lista de gravadores.
func decifrarLista(senha string, env listaCifrada) ([]gravadorImport, error) {
	d := base64.StdEncoding.DecodeString
	sal, err1 := d(env.Sal)
	nonce, err2 := d(env.Nonce)
	cifra, err3 := d(env.Cifra)
	if err1 != nil || err2 != nil || err3 != nil || env.Iter <= 0 {
		return nil, errSenhaLista
	}
	gcm, err := gcmDe(senha, sal, env.Iter)
	if err != nil || len(nonce) != gcm.NonceSize() {
		return nil, errSenhaLista
	}
	claro, err := gcm.Open(nil, nonce, cifra, []byte(formatoListaCifrada))
	if err != nil {
		return nil, errSenhaLista
	}
	var corpo struct {
		Gravadores []gravadorImport `json:"gravadores"`
	}
	if err := json.Unmarshal(claro, &corpo); err != nil {
		return nil, errSenhaLista
	}
	return corpo.Gravadores, nil
}
