package tela

// Gravadores cadastrados pelo ONVIF (ADR 0011): cadastro, foto, relógio e
// PTZ. O vídeo ao vivo usa os caminhos RTSP guardados no cadastro.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"visor/internal/aparelho"
	"visor/internal/cofre"
	"visor/internal/digest"
	"visor/internal/h26x"
	"visor/internal/onvif"
	"visor/internal/rtsp"
)

// ErrSoAPI: o recurso só existe nos gravadores cadastrados pela API HTTP.
var ErrSoAPI = errors.New("pelo ONVIF isso ainda não está pronto: busca e download de gravações e configuração só nos gravadores cadastrados pela API HTTP")

// relogiosONVIF guarda, por gravador, quanto o relógio dele difere do
// deste computador: o login do ONVIF leva a hora, e o aparelho recusa
// horas muito diferentes da dele. Vale por alguns minutos.
type relogiosONVIF struct {
	mu sync.Mutex
	m  map[string]relogioONVIF
}

type relogioONVIF struct {
	desloc time.Duration
	em     time.Time
}

const validadeRelogio = 10 * time.Minute

// cliente monta o cliente ONVIF do gravador, com o relógio acertado.
func (r *relogiosONVIF) cliente(ctx context.Context, g cofre.Gravador) *onvif.Cliente {
	c := onvif.Novo(g.Endereco, g.PortaHTTP, g.Usuario, g.Senha)
	if g.ONVIF != nil {
		c.Media, c.PTZ, c.Media2, c.UsarMedia2 = g.ONVIF.Media, g.ONVIF.PTZ, g.ONVIF.Media2, g.ONVIF.UsarMedia2
	}
	r.mu.Lock()
	v, ok := r.m[g.ID]
	r.mu.Unlock()
	if ok && time.Since(v.em) < validadeRelogio {
		c.Deslocamento = v.desloc
		return c
	}
	if c.Sincronizar(ctx) == nil {
		r.guardar(g.ID, c.Deslocamento)
	}
	return c
}

func (r *relogiosONVIF) guardar(id string, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil {
		r.m = map[string]relogioONVIF{}
	}
	r.m[id] = relogioONVIF{desloc: d, em: time.Now()}
}

// cadastrarONVIF confere o login e lê modelo, serviços e câmeras. O
// primeiro pedido com login prova a senha: se falhar, para na hora.
func (s *servidor) cadastrarONVIF(ctx context.Context, g *cofre.Gravador) (*aparelho.Info, error) {
	c := onvif.Novo(g.Endereco, g.PortaHTTP, g.Usuario, g.Senha)
	info := &aparelho.Info{}
	if err := c.Sincronizar(ctx); err != nil {
		info.Avisos = append(info.Avisos, "O gravador não informou a hora pelo ONVIF; se o login falhar, confira o relógio dele.")
	} else {
		info.Deslocamento = c.Deslocamento
		info.Relogio = c.Agora().Add(c.Deslocamento)
	}
	d, err := c.Informacoes(ctx)
	if err != nil {
		return nil, err
	}
	modelo := d.Modelo
	if m, err := url.PathUnescape(modelo); err == nil {
		modelo = m // há aparelho que manda "K4%2F16P"
	}
	info.Modelo = strings.TrimSpace(d.Fabricante + " " + modelo)
	info.Serie = d.Serie
	if err := c.Servicos(ctx); err != nil {
		// Sem GetCapabilities, tenta tudo no serviço do dispositivo.
		info.Avisos = append(info.Avisos, "O gravador não listou os serviços ONVIF; usando o caminho padrão.")
	}
	perfis, err := c.Perfis(ctx)
	if err != nil {
		return nil, err
	}
	g.ONVIF = &cofre.ServicosONVIF{Media: c.Media, PTZ: c.PTZ, Media2: c.Media2, UsarMedia2: c.UsarMedia2}
	cams := onvif.Cameras(perfis)
	if len(cams) == 0 {
		// O detalhe ajuda a separar "perguntou no lugar errado" de "o
		// aparelho não repassa as câmeras pelo ONVIF".
		s.log.Printf("cadastro ONVIF %s: %d perfis; mídia %q, Media2 %q", g.Endereco, len(perfis), c.Media, c.Media2)
		media2 := "não oferece o serviço de mídia novo (Media2)"
		if c.Media2 != "" {
			media2 = "o serviço de mídia novo (Media2, em " + c.Media2 + ") também veio vazio"
		}
		return nil, fmt.Errorf("o login pelo ONVIF funcionou, mas o gravador não informou nenhuma câmera: o serviço de mídia (em %s) respondeu %d perfis com vídeo, e %s. "+
			"Em alguns gravadores o ONVIF não repassa as câmeras ligadas a eles; rode \"visor diagnosticar --onvif\" para ver a resposta", orPadrao(c.Media), len(perfis), media2)
	}
	if len(cams) > 256 {
		cams = cams[:256]
	}
	if desempatar(ctx, g, c, cams) {
		info.Avisos = append(info.Avisos, "O gravador não informou a resolução dos streams: o principal e o extra foram escolhidos pelo vídeo da primeira câmera.")
	}
	for i, cam := range cams {
		k := cofre.Canal{Numero: i + 1, Nome: fmt.Sprintf("Câmera %d", i+1), Perfil: cam.Principal.Token,
			PerfilExtra: cam.Extra.Token, PTZ: cam.Principal.PTZ != nil && c.PTZ != ""}
		u, err := c.EnderecoRTSP(ctx, cam.Principal.Token)
		if err == nil {
			k.RTSP, err = onvif.CaminhoRTSP(u)
		}
		if err != nil {
			if errors.Is(err, onvif.ErrRecusado) {
				return nil, err
			}
			info.Avisos = append(info.Avisos, fmt.Sprintf("Câmera %d: o gravador não informou o endereço do vídeo (%v).", i+1, err))
		}
		if cam.Extra.Token != "" {
			if u, err := c.EnderecoRTSP(ctx, cam.Extra.Token); err == nil {
				k.RTSPExtra, _ = onvif.CaminhoRTSP(u)
			}
		}
		info.Canais = append(info.Canais, k)
	}
	info.Avisos = append(info.Avisos, "Pelo ONVIF funcionam o ao vivo, a foto e o PTZ. A busca e o download de gravações e a configuração ainda não.")
	s.grav.relogios.guardar(g.ID, c.Deslocamento)
	return info, nil
}

// desempatar resolve as câmeras cujos perfis não dizem a resolução: abre
// os dois streams da primeira delas (dois logins RTSP), vê qual é maior e
// aplica a mesma ordem às outras (os gravadores listam os perfis sempre na
// mesma ordem). Diz se houve empate a resolver.
func desempatar(ctx context.Context, g *cofre.Gravador, c *onvif.Cliente, cams []onvif.Camera) bool {
	i := slices.IndexFunc(cams, func(k onvif.Camera) bool { return k.Empate })
	if i < 0 {
		return false
	}
	area := func(perfil string) int {
		u, err := c.EnderecoRTSP(ctx, perfil)
		if err != nil {
			return 0
		}
		caminho, err := onvif.CaminhoRTSP(u)
		if err != nil {
			return 0
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		s, err := rtsp.Conectar(cctx, rtsp.Opcoes{Host: g.Endereco, Porta: g.PortaRTSP, Caminho: caminho,
			Usuario: g.Usuario, Senha: g.Senha, Limite: 8 * time.Second})
		if err != nil {
			return 0
		}
		defer s.Fechar()
		if p := s.Parametros(); p != nil && p.Largura > 0 {
			return p.Largura * p.Altura
		}
		// Sem os parâmetros no SDP: procura o SPS nos primeiros quadros.
		for range 60 {
			q, err := s.Proximo()
			if err != nil {
				return 0
			}
			if p, _ := h26x.Coletar(s.Codec(), q.NALs); p != nil && p.Largura > 0 {
				return p.Largura * p.Altura
			}
		}
		return 0
	}
	a, b := area(cams[i].Principal.Token), area(cams[i].Extra.Token)
	if b > a {
		for j := range cams {
			if cams[j].Empate {
				cams[j].Trocar()
			}
		}
	}
	return true
}

func orPadrao(caminho string) string {
	if caminho == "" {
		return "/onvif/device_service"
	}
	return caminho
}

func canalDe(g cofre.Gravador, numero int) (cofre.Canal, bool) {
	for _, k := range g.Canais {
		if k.Numero == numero {
			return k, true
		}
	}
	return cofre.Canal{}, false
}

// fotoCamera pede um JPEG da câmera, pela API HTTP ou pelo ONVIF.
func (s *servidor) fotoCamera(ctx context.Context, g cofre.Gravador, canal int) ([]byte, error) {
	if !g.EhONVIF() {
		return aparelho.Novo(g).Foto(ctx, canal)
	}
	k, _ := canalDe(g, canal)
	perfil := k.PerfilExtra
	if k.Perfil != "" {
		perfil = k.Perfil
	}
	u, err := s.grav.relogios.cliente(ctx, g).EnderecoFoto(ctx, perfil)
	if err != nil {
		return nil, err
	}
	// O endereço anunciado pode ser o da rede interna do aparelho: usa só
	// o caminho, no endereço e na porta do cadastro.
	pu, err := url.Parse(u)
	if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") {
		return nil, errors.New("o gravador indicou um endereço de foto inesperado")
	}
	res, err := digest.NovoCliente(g.Endereco, g.PortaHTTP, g.Usuario, g.Senha, 20*time.Second).Get(ctx, pu.RequestURI())
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return nil, errors.New("a foto não veio em JPEG")
	}
	return b, nil
}

// relogio lê a hora do gravador e quanto ela difere da deste computador.
func (s *servidor) relogio(ctx context.Context, g cofre.Gravador) (time.Time, time.Duration, error) {
	if !g.EhONVIF() {
		return aparelho.Novo(g).Relogio(ctx)
	}
	antes := time.Now()
	c := onvif.Novo(g.Endereco, g.PortaHTTP, g.Usuario, g.Senha)
	utc, local, err := c.Hora(ctx)
	if err != nil {
		return time.Time{}, 0, err
	}
	agora := antes.Add(time.Since(antes) / 2)
	s.grav.relogios.guardar(g.ID, utc.Sub(agora).Round(time.Second))
	// Hora de parede deste computador, sem fuso, como na API HTTP.
	ingenuo := time.Date(agora.Year(), agora.Month(), agora.Day(), agora.Hour(), agora.Minute(), agora.Second(), agora.Nanosecond(), time.UTC)
	return local, local.Sub(ingenuo).Round(time.Second), nil
}

// vetoresPTZ: direção de pan (x), tilt (y) e zoom (z) de cada movimento.
var vetoresPTZ = map[string][3]float64{
	"Up": {0, 1, 0}, "Down": {0, -1, 0}, "Left": {-1, 0, 0}, "Right": {1, 0, 0},
	"LeftUp": {-1, 1, 0}, "RightUp": {1, 1, 0}, "LeftDown": {-1, -1, 0}, "RightDown": {1, -1, 0},
	"ZoomTele": {0, 0, 1}, "ZoomWide": {0, 0, -1},
}

// ptz começa ou para um movimento, pela API HTTP ou pelo ONVIF.
func (s *servidor) ptz(ctx context.Context, g cofre.Gravador, canal int, codigo string, iniciar bool, velocidade int) error {
	if !g.EhONVIF() {
		return aparelho.Novo(g).PTZ(ctx, canal, codigo, iniciar, velocidade)
	}
	v, ok := vetoresPTZ[codigo]
	if !ok {
		if strings.HasPrefix(codigo, "Focus") {
			return errors.New("o foco não é controlado pelo ONVIF neste programa")
		}
		return fmt.Errorf("movimento PTZ desconhecido: %q", codigo)
	}
	k, _ := canalDe(g, canal)
	c := s.grav.relogios.cliente(ctx, g)
	if !iniciar {
		return c.Parar(ctx, k.Perfil)
	}
	f := float64(min(max(velocidade, 1), 8)) / 8
	return c.Mover(ctx, k.Perfil, v[0]*f, v[1]*f, v[2]*f)
}

// pegarGravadorAPI é pegarGravador para o que só existe na API HTTP.
func (s *servidor) pegarGravadorAPI(w http.ResponseWriter, r *http.Request) (cofre.Gravador, bool) {
	g, ok := s.pegarGravador(w, r)
	if ok && g.EhONVIF() {
		erroJSON(w, http.StatusNotImplemented, "Esse gravador foi cadastrado pelo ONVIF: "+ErrSoAPI.Error()+".")
		return cofre.Gravador{}, false
	}
	return g, ok
}
