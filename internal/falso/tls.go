package falso

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"time"
)

// ServirSeguro imita o aparelho em modo seguro: a API (HTTP) e o RTSP na
// mesma porta TLS, separados pela primeira linha do pedido, com um
// certificado autoassinado feito na hora. Volta quando o listener fecha.
func (g *Gravador) ServirSeguro(ln net.Listener) error {
	chave, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	modelo := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "gravador-falso"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, modelo, modelo, &chave.PublicKey, chave)
	if err != nil {
		return err
	}
	seguro := tls.NewListener(ln, &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: chave}},
	})
	web := &fila{Listener: seguro, conns: make(chan net.Conn), fim: make(chan struct{})}
	defer close(web.fim)
	go http.Serve(web, g.HTTP())
	for {
		c, err := seguro.Accept()
		if err != nil {
			return nil
		}
		go func() {
			r := bufio.NewReader(c)
			for n := 1; n <= r.Size(); n++ {
				b, err := r.Peek(n)
				if err != nil {
					c.Close()
					return
				}
				if b[n-1] != '\n' {
					continue
				}
				lida := &connLida{Conn: c, r: r}
				if bytes.Contains(b, []byte(" RTSP/1.0")) {
					g.conexaoRTSP(lida)
					return
				}
				select {
				case web.conns <- lida:
				case <-web.fim:
					c.Close()
				}
				return
			}
			c.Close()
		}()
	}
}

// connLida é uma conexão cujo começo já foi lido para o bufio.
type connLida struct {
	net.Conn
	r *bufio.Reader
}

func (c *connLida) Read(b []byte) (int, error) { return c.r.Read(b) }

// fila entrega ao servidor HTTP as conexões já separadas.
type fila struct {
	net.Listener
	conns chan net.Conn
	fim   chan struct{}
}

func (f *fila) Accept() (net.Conn, error) {
	select {
	case c := <-f.conns:
		return c, nil
	case <-f.fim:
		return nil, net.ErrClosed
	}
}
