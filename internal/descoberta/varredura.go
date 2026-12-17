package descoberta

// Varredura de redes escolhidas pela pessoa (inclusive roteadas, onde o
// multicast não chega). Para cada endereço:
//   - abre e fecha uma conexão TCP nas portas de gravador (só ver se está
//     aberta: nada é enviado, nem na 37777);
//   - se alguma abriu: manda o Probe do WS-Discovery direto ao endereço
//     (unicast, porta 3702) e faz um GET sem credenciais na API HTTP, só para
//     ler o "realm" do desafio. Sem login nenhum: não conta tentativa errada.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// LimiteVarredura é o máximo de endereços numa varredura (um /16).
const LimiteVarredura = 1 << 16

// Achado é um aparelho encontrado na varredura.
type Achado struct {
	Aparelho
	Portas []int  `json:"portas,omitempty"` // portas TCP abertas
	Realm  string `json:"realm,omitempty"`  // realm do desafio HTTP (costuma ter o modelo ou a série)
	HTTP   int    `json:"http,omitempty"`   // status da API HTTP sem credenciais
}

// Sonda diz como examinar cada endereço.
type Sonda struct {
	PortaHTTP int           // padrão 80
	PortaRTSP int           // padrão 554
	Outras    []int         // padrão 37777
	PortaWSD  int           // padrão 3702
	Espera    time.Duration // por conexão; padrão 800 ms
}

func (s Sonda) comPadroes() Sonda {
	if s.PortaHTTP == 0 {
		s.PortaHTTP = 80
	}
	if s.PortaRTSP == 0 {
		s.PortaRTSP = 554
	}
	if s.Outras == nil {
		s.Outras = []int{37777}
	}
	if s.PortaWSD == 0 {
		s.PortaWSD = 3702
	}
	if s.Espera == 0 {
		s.Espera = 800 * time.Millisecond
	}
	return s
}

// ---------- Alvos ----------

// Alvos lê a lista de redes digitada: separadas por vírgula, espaço,
// ponto e vírgula ou linha. Cada uma pode ser:
//   - um IP: 192.168.1.2
//   - uma rede: 192.168.1.0/24 (bits de host são ignorados: 192.168.0.1/16 = 192.168.0.0/16)
//   - uma faixa completa: 192.168.1.1-192.168.2.20
//   - octetos com faixa ou curinga: 192.168.1.1-50, 10.*.0.2, 10.*.0.0/24
//
// Redes até /30 não incluem o endereço da rede nem o de broadcast.
// Devolve os endereços sem repetição, na ordem dada.
func Alvos(texto string, limite int) ([]netip.Addr, error) {
	partes := strings.FieldsFunc(texto, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})
	if len(partes) == 0 {
		return nil, errors.New("informe ao menos uma rede, por exemplo 192.168.0.0/24")
	}
	type item struct {
		gerar func(func(netip.Addr))
		n     int
	}
	var itens []item
	total := 0
	for _, p := range partes {
		g, n, err := expandir(p)
		if err != nil {
			return nil, err
		}
		if n > limite {
			return nil, fmt.Errorf("%s tem %s endereços; o limite por varredura é %s. Use um pedaço (ex.: um /16) ou um padrão como 10.*.0.0/24",
				p, milhar(n), milhar(limite))
		}
		total += n
		if total > limite {
			return nil, fmt.Errorf("as redes somam mais de %s endereços, o limite por varredura: divida em mais de uma varredura", milhar(limite))
		}
		itens = append(itens, item{g, n})
	}
	vistos := make(map[netip.Addr]bool, total)
	out := make([]netip.Addr, 0, total)
	for _, it := range itens {
		it.gerar(func(a netip.Addr) {
			if !vistos[a] {
				vistos[a] = true
				out = append(out, a)
			}
		})
	}
	return out, nil
}

func milhar(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// expandir devolve um gerador e a quantidade de endereços de uma entrada.
func expandir(p string) (func(func(netip.Addr)), int, error) {
	invalido := fmt.Errorf("%q não é uma rede válida (exemplos: 192.168.0.0/24, 192.168.1.1-50, 10.*.0.0/24)", p)
	// Faixa completa a.b.c.d-e.f.g.h.
	if de, ate, ok := strings.Cut(p, "-"); ok && strings.Count(ate, ".") == 3 {
		a, err1 := netip.ParseAddr(de)
		b, err2 := netip.ParseAddr(ate)
		if err1 != nil || err2 != nil || !a.Is4() || !b.Is4() || b.Less(a) {
			return nil, 0, invalido
		}
		n := int(u32(b)-u32(a)) + 1
		return func(f func(netip.Addr)) {
			for x := u32(a); ; x++ {
				f(deU32(x))
				if x == u32(b) {
					return
				}
			}
		}, n, nil
	}
	endereco, mascara, temMascara := strings.Cut(p, "/")
	bits := 32
	if temMascara {
		m, err := strconv.Atoi(mascara)
		if err != nil || m < 0 || m > 32 {
			return nil, 0, invalido
		}
		if m < 8 {
			return nil, 0, fmt.Errorf("%s é grande demais: a máscara mínima é /8 (e o limite por varredura, %s endereços)", p, milhar(LimiteVarredura))
		}
		bits = m
	}
	octs := strings.Split(endereco, ".")
	if len(octs) != 4 {
		return nil, 0, invalido
	}
	var faixas [4][2]int
	bases := 1
	for i, o := range octs {
		switch {
		case o == "*":
			faixas[i] = [2]int{0, 255}
		case strings.Contains(o, "-"):
			x, y, _ := strings.Cut(o, "-")
			a, e1 := octeto(x)
			b, e2 := octeto(y)
			if e1 != nil || e2 != nil || b < a {
				return nil, 0, invalido
			}
			faixas[i] = [2]int{a, b}
		default:
			a, err := octeto(o)
			if err != nil {
				return nil, 0, invalido
			}
			faixas[i] = [2]int{a, a}
		}
		bases *= faixas[i][1] - faixas[i][0] + 1
	}
	hosts := 1 << (32 - bits)
	pula := 0
	if bits <= 30 {
		pula = 1 // sem o endereço da rede e o de broadcast
	}
	n := bases * (hosts - 2*pula)
	if !temMascara {
		n = bases
	}
	return func(f func(netip.Addr)) {
		for a := faixas[0][0]; a <= faixas[0][1]; a++ {
			for b := faixas[1][0]; b <= faixas[1][1]; b++ {
				for c := faixas[2][0]; c <= faixas[2][1]; c++ {
					for d := faixas[3][0]; d <= faixas[3][1]; d++ {
						base := netip.AddrFrom4([4]byte{byte(a), byte(b), byte(c), byte(d)})
						if !temMascara {
							f(base)
							continue
						}
						rede := netip.PrefixFrom(base, bits).Masked()
						ini := u32(rede.Addr())
						for h := pula; h < hosts-pula; h++ {
							f(deU32(ini + uint32(h)))
						}
					}
				}
			}
		}
	}, n, nil
}

func octeto(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 255 || s == "" {
		return 0, errors.New("octeto inválido")
	}
	return n, nil
}

func u32(a netip.Addr) uint32 {
	b := a.As4()
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func deU32(x uint32) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(x >> 24), byte(x >> 16), byte(x >> 8), byte(x)})
}

// ---------- Sondagem ----------

var reRealm = regexp.MustCompile(`(?i)realm="([^"]{0,200})"`)

// Sondar examina um endereço. ok é falso se nada nele parece gravador ou câmera.
func Sondar(ctx context.Context, ip netip.Addr, s Sonda) (Achado, bool) {
	s = s.comPadroes()
	portas := append([]int{s.PortaHTTP, s.PortaRTSP}, s.Outras...)
	abertas := make([]bool, len(portas))
	var wg sync.WaitGroup
	d := net.Dialer{Timeout: s.Espera}
	for i, p := range portas {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := d.DialContext(ctx, "tcp4", netip.AddrPortFrom(ip, uint16(p)).String())
			if err == nil {
				c.Close()
				abertas[i] = true
			}
		}()
	}
	wg.Wait()
	a := Achado{Aparelho: Aparelho{IP: ip.String()}}
	for i, p := range portas {
		if abertas[i] {
			a.Portas = append(a.Portas, p)
		}
	}
	if len(a.Portas) == 0 || ctx.Err() != nil {
		return a, false
	}

	wg.Add(1)
	go func() { // ONVIF direto ao endereço
		defer wg.Done()
		as, err := Buscar(ctx, netip.AddrPortFrom(ip, uint16(s.PortaWSD)).String(), 2*s.Espera)
		if err == nil && len(as) > 0 {
			x := as[0]
			a.Nome, a.Modelo, a.Fabricante, a.Enderecos, a.Tipos = x.Nome, x.Modelo, x.Fabricante, x.Enderecos, x.Tipos
		}
	}()
	if abertas[0] {
		a.HTTP, a.Realm = olharHTTP(ctx, ip, s)
	}
	wg.Wait()

	pareceAPI := a.HTTP == http.StatusUnauthorized || a.HTTP == http.StatusOK
	ok := abertas[1] || len(a.Enderecos) > 0 || pareceAPI
	for i := 2; i < len(portas); i++ {
		ok = ok || abertas[i]
	}
	return a, ok
}

// olharHTTP pede o tipo do aparelho sem credenciais e devolve o status e o
// realm do desafio, se houver.
func olharHTTP(ctx context.Context, ip netip.Addr, s Sonda) (int, string) {
	cli := http.Client{
		Timeout:       3 * s.Espera,
		Transport:     &http.Transport{DisableKeepAlives: true, Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	u := "http://" + netip.AddrPortFrom(ip, uint16(s.PortaHTTP)).String() + "/cgi-bin/magicBox.cgi?action=getDeviceType"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, ""
	}
	res, err := cli.Do(req)
	if err != nil {
		return 0, ""
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	realm := ""
	for _, h := range res.Header.Values("WWW-Authenticate") {
		if m := reRealm.FindStringSubmatch(h); m != nil {
			realm = strings.TrimSpace(m[1])
			break
		}
	}
	return res.StatusCode, realm
}

// Varrer sonda os alvos com até paralelo endereços ao mesmo tempo. achou é
// chamado a cada aparelho e feito a cada endereço examinado (de qualquer
// goroutine, nunca ao mesmo tempo).
func Varrer(ctx context.Context, alvos []netip.Addr, s Sonda, paralelo int, achou func(Achado), feito func(int)) {
	if paralelo <= 0 {
		paralelo = 256
	}
	var (
		mu     sync.Mutex
		feitos atomic.Int64
		prox   atomic.Int64
		wg     sync.WaitGroup
	)
	for range min(paralelo, len(alvos)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(prox.Add(1)) - 1
				if i >= len(alvos) {
					return
				}
				a, ok := Sondar(ctx, alvos[i], s)
				mu.Lock()
				if ok && ctx.Err() == nil {
					achou(a)
				}
				feito(int(feitos.Add(1)))
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
}
