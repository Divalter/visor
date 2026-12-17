// Package digest faz a autenticação HTTP Digest (RFC 7616/2617) usada pelos
// gravadores, no HTTP e no RTSP. Regras (as mesmas aprendidas no Argos):
//   - uma tentativa assinada só por pedido: um 401 depois de assinar é senha
//     recusada, sem repetir (há aparelho que bloqueia o usuário);
//   - Basic só quando é o único método oferecido (firmware antigo);
//   - redirecionamento nunca é seguido (a senha não vai para outro lugar).
package digest

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var (
	ErrSenhaRecusada = errors.New("o gravador recusou o usuário ou a senha")
	ErrSemPermissao  = errors.New("o usuário não tem permissão para isso no gravador")
	ErrNaoEncontrado = errors.New("o gravador não tem esse recurso (404)")
	ErrSemDesafio    = errors.New("o gravador pediu autenticação de um tipo desconhecido")
)

// Desafio é o que veio no WWW-Authenticate.
type Desafio struct {
	Esquema   string // "Digest" ou "Basic"
	Realm     string
	Nonce     string
	Opaque    string
	Algoritmo string
	Qop       string
	// Stale: o nonce venceu, mas a senha estava certa (RFC 7616, 3.3);
	// assinar de novo com o nonce novo não é uma tentativa errada.
	Stale bool
}

// LerDesafios escolhe, entre os cabeçalhos WWW-Authenticate, o Digest; Basic
// só se for o único.
func LerDesafios(cabecalhos []string) (Desafio, error) {
	var basic *Desafio
	for _, h := range cabecalhos {
		esquema, resto, _ := strings.Cut(strings.TrimSpace(h), " ")
		switch strings.ToLower(esquema) {
		case "digest":
			d := Desafio{Esquema: "Digest"}
			for k, v := range parametros(resto) {
				switch strings.ToLower(k) {
				case "realm":
					d.Realm = v
				case "nonce":
					d.Nonce = v
				case "opaque":
					d.Opaque = v
				case "algorithm":
					d.Algoritmo = v
				case "qop":
					d.Qop = v
				case "stale":
					d.Stale = strings.EqualFold(v, "true")
				}
			}
			return d, nil
		case "basic":
			basic = &Desafio{Esquema: "Basic", Realm: parametros(resto)["realm"]}
		}
	}
	if basic != nil {
		return *basic, nil
	}
	return Desafio{}, ErrSemDesafio
}

// parametros lê k="v", k=v separados por vírgula (vírgula dentro de aspas vale).
func parametros(s string) map[string]string {
	out := map[string]string{}
	for len(s) > 0 {
		s = strings.TrimLeft(s, " ,\t")
		k, resto, ok := strings.Cut(s, "=")
		if !ok {
			break
		}
		k = strings.TrimSpace(k)
		resto = strings.TrimLeft(resto, " ")
		var v string
		if strings.HasPrefix(resto, `"`) {
			fim := strings.IndexByte(resto[1:], '"')
			if fim < 0 {
				v, s = resto[1:], ""
			} else {
				v, s = resto[1:1+fim], resto[2+fim:]
			}
		} else {
			v, s, _ = strings.Cut(resto, ",")
			v = strings.TrimSpace(v)
		}
		out[k] = v
	}
	return out
}

// Autorizacao monta o valor do cabeçalho Authorization para o pedido.
// nc é o contador de uso do nonce (1 no primeiro uso).
func (d Desafio) Autorizacao(metodo, uri, usuario, senha string, nc int) string {
	if d.Esquema == "Basic" {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(usuario+":"+senha))
	}
	var novo func() hash.Hash = md5.New
	if strings.EqualFold(strings.TrimSuffix(d.Algoritmo, "-sess"), "SHA-256") {
		novo = sha256.New
	}
	h := func(s string) string {
		x := novo()
		io.WriteString(x, s)
		return hex.EncodeToString(x.Sum(nil))
	}
	ha1 := h(usuario + ":" + d.Realm + ":" + senha)
	cnonce := cnonce()
	if strings.HasSuffix(strings.ToLower(d.Algoritmo), "-sess") {
		ha1 = h(ha1 + ":" + d.Nonce + ":" + cnonce)
	}
	ha2 := h(metodo + ":" + uri)
	qop := ""
	for _, q := range strings.Split(d.Qop, ",") {
		if strings.TrimSpace(q) == "auth" {
			qop = "auth"
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `Digest username="%s", realm="%s", nonce="%s", uri="%s"`, usuario, d.Realm, d.Nonce, uri)
	if qop != "" {
		ncs := fmt.Sprintf("%08x", nc)
		resp := h(ha1 + ":" + d.Nonce + ":" + ncs + ":" + cnonce + ":auth:" + ha2)
		fmt.Fprintf(&b, `, qop=auth, nc=%s, cnonce="%s", response="%s"`, ncs, cnonce, resp)
	} else {
		fmt.Fprintf(&b, `, response="%s"`, h(ha1+":"+d.Nonce+":"+ha2))
	}
	if d.Algoritmo != "" {
		fmt.Fprintf(&b, `, algorithm=%s`, d.Algoritmo)
	}
	if d.Opaque != "" {
		fmt.Fprintf(&b, `, opaque="%s"`, d.Opaque)
	}
	return b.String()
}

// cnonce é variável para os testes fixarem o valor.
var cnonce = cnonceAleatorio

func cnonceAleatorio() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Cliente faz pedidos HTTP autenticados a um gravador.
type Cliente struct {
	Base    string // http://host:porta
	Usuario string
	Senha   string
	HTTP    *http.Client
	// SoBasic fica verdadeiro quando o aparelho só ofereceu Basic.
	SoBasic bool
}

// NovoCliente cria um cliente para host:porta, com tempo limite por pedido.
// Com seguro, fala HTTPS (TLS) em vez de HTTP puro, aceitando o certificado
// próprio do aparelho sem conferir (o gravador é um aparelho da rede local,
// de cert autoassinado; não há cadeia a validar).
func NovoCliente(host string, porta int, usuario, senha string, limite time.Duration, seguro bool) *Cliente {
	esquema := "http://"
	cli := &http.Client{
		Timeout: limite,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if seguro {
		esquema = "https://"
		cli.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}
	}
	return &Cliente{
		Base:    esquema + net.JoinHostPort(host, strconv.Itoa(porta)),
		Usuario: usuario,
		Senha:   senha,
		HTTP:    cli,
	}
}

// Get pede o caminho (com a consulta) e devolve a resposta já autenticada.
// Só devolve resposta com status 2xx; quem chama fecha o corpo.
func (c *Cliente) Get(ctx context.Context, caminho string) (*http.Response, error) {
	return c.Enviar(ctx, http.MethodGet, caminho, "", nil)
}

// Enviar faz um pedido (método e corpo opcional, ex.: POST com JSON),
// autenticado por Digest, e devolve a resposta 2xx; quem chama fecha o corpo.
// O corpo é remontado na segunda tentativa (depois do desafio 401). Vale a
// mesma regra do Get: uma tentativa assinada só.
func (c *Cliente) Enviar(ctx context.Context, metodo, caminho, tipo string, corpo []byte) (*http.Response, error) {
	res, detalhe, err := c.enviarCru(ctx, metodo, caminho, tipo, corpo)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 == 2 {
		return res, nil
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	res.Body.Close()
	switch res.StatusCode {
	case http.StatusUnauthorized:
		return nil, fmt.Errorf("%w (%s)", ErrSenhaRecusada, detalhe)
	case http.StatusForbidden:
		return nil, ErrSemPermissao
	case http.StatusNotFound:
		return nil, ErrNaoEncontrado
	}
	return nil, fmt.Errorf("o gravador respondeu %s", res.Status)
}

// EnviarBruto é como Enviar, mas devolve o status e o corpo (até 1 MB) mesmo
// quando não é 2xx. Serve para diagnóstico: aparelhos Dahua mandam o motivo do
// erro no corpo. Lê e fecha o corpo.
func (c *Cliente) EnviarBruto(ctx context.Context, metodo, caminho, tipo string, corpo []byte) (int, []byte, error) {
	res, _, err := c.enviarCru(ctx, metodo, caminho, tipo, corpo)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, b, nil
}

// enviarCru faz o pedido autenticado por Digest e devolve a resposta final,
// seja qual for o status (quem chama lê e fecha o corpo). detalhe traz o
// esquema do desafio, para a mensagem de erro de quem chama.
func (c *Cliente) enviarCru(ctx context.Context, metodo, caminho, tipo string, corpo []byte) (*http.Response, string, error) {
	monta := func() (*http.Request, error) {
		var r io.Reader
		if corpo != nil {
			r = bytes.NewReader(corpo)
		}
		req, err := http.NewRequestWithContext(ctx, metodo, c.Base+caminho, r)
		if err != nil {
			return nil, err
		}
		if tipo != "" {
			req.Header.Set("Content-Type", tipo)
		}
		return req, nil
	}
	req, err := monta()
	if err != nil {
		return nil, "", err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	detalhe := ""
	if res.StatusCode == http.StatusUnauthorized {
		io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		d, err := LerDesafios(res.Header.Values("WWW-Authenticate"))
		if err != nil {
			return nil, "", err
		}
		c.SoBasic = d.Esquema == "Basic"
		detalhe = fmt.Sprintf("%s, algoritmo %q, qop %q", d.Esquema, d.Algoritmo, d.Qop)
		req, err = monta()
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("Authorization", d.Autorizacao(metodo, req.URL.RequestURI(), c.Usuario, c.Senha, 1))
		res, err = c.HTTP.Do(req)
		if err != nil {
			return nil, "", err
		}
	}
	return res, detalhe, nil
}

// Texto faz Get e lê o corpo (até 4 MB) como texto.
func (c *Cliente) Texto(ctx context.Context, caminho string) (string, error) {
	res, err := c.Get(ctx, caminho)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return string(b), err
}
