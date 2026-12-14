package digest

import (
	"errors"
	"strings"
	"testing"
)

// Exemplo da RFC 7616, seção 3.9.1.
func TestRFC7616(t *testing.T) {
	cnonce = func() string { return "f2/wE4q74E6zIJEtWaHKaf5wv/H5QzzpXusqGemxURZJ" }
	defer func() { cnonce = cnonceAleatorio }()
	cab := []string{
		`Digest realm="http-auth@example.org", qop="auth, auth-int", algorithm=SHA-256, nonce="7ypf/xlj9XXwfDPEoM4URrv/xwf94BcCAzFZH4GiTo0v", opaque="FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS"`,
	}
	for _, c := range []struct{ alg, resp string }{
		{"SHA-256", "753927fa0e85d155564e2e272a28d1802ca10daf4496794697cf8db5856cb6c1"},
		{"MD5", "8ca523f5e9506fed4657c9700eebdbec"},
	} {
		d, err := LerDesafios([]string{strings.Replace(cab[0], "SHA-256", c.alg, 1)})
		if err != nil {
			t.Fatal(err)
		}
		a := d.Autorizacao("GET", "/dir/index.html", "Mufasa", "Circle of Life", 1)
		for _, parte := range []string{`response="` + c.resp + `"`, `nc=00000001`, `qop=auth,`, `opaque="FQhe/qaU925kfnzjCev0ciny7QMkPqMAFRtzCUYo5tdS"`, `algorithm=` + c.alg} {
			if !strings.Contains(a, parte) {
				t.Errorf("%s: falta %s em %s", c.alg, parte, a)
			}
		}
	}
}

func TestEscolhaDoEsquema(t *testing.T) {
	d, err := LerDesafios([]string{`Basic realm="x"`, `Digest realm="y", nonce="n"`})
	if err != nil || d.Esquema != "Digest" || d.Realm != "y" {
		t.Fatalf("Digest deveria ganhar do Basic: %+v %v", d, err)
	}
	d, err = LerDesafios([]string{`Basic realm="x"`})
	if err != nil || d.Esquema != "Basic" {
		t.Fatalf("Basic sozinho: %+v %v", d, err)
	}
	if a := d.Autorizacao("GET", "/", "admin", "s:@#", 1); a != "Basic YWRtaW46czpAIw==" {
		t.Fatal(a)
	}
	if _, err := LerDesafios([]string{`Bearer x`}); !errors.Is(err, ErrSemDesafio) {
		t.Fatal(err)
	}
	// Sem qop (RFC 2069) e com vírgula dentro de aspas.
	d, _ = LerDesafios([]string{`Digest realm="a, b", nonce="n1"`})
	if d.Realm != "a, b" {
		t.Fatalf("realm %q", d.Realm)
	}
	if a := d.Autorizacao("DESCRIBE", "rtsp://h/x", "u", "p", 1); strings.Contains(a, "qop") || strings.Contains(a, "cnonce") {
		t.Fatal(a)
	}
}

func TestStale(t *testing.T) {
	d, err := LerDesafios([]string{`Digest realm="Login to X", nonce="2", stale=TRUE`})
	if err != nil || !d.Stale || d.Nonce != "2" {
		t.Fatalf("%+v %v", d, err)
	}
	d, _ = LerDesafios([]string{`Digest realm="Login to X", nonce="2"`})
	if d.Stale {
		t.Fatal("stale sem estar no desafio")
	}
}
