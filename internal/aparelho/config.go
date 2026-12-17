package aparelho

// Configuração do gravador pela API HTTP pública (HTTP API 3.26):
// configManager.cgi getConfig/setConfig (4.5.x, 4.6.x, 4.8.x), hora (4.6.3),
// reinício (4.6.20), capacidades de codificação (4.5.3) e interfaces de
// rede (4.8.1). Ver ADR 0008.

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Grupos de configuração que o Visor lê e grava. Fora desta lista, nada.
var Grupos = []string{"NTP", "Locales", "Network", "RTSP", "Encode", "ChannelTitle", "VideoWidget",
	"MotionDetect", "LossDetect", "BlindDetect", "VideoColor", "UPnP", "DDNS", "SSHD", "UserGlobal", "General"}

// GrupoPermitido diz se o grupo está na lista.
func GrupoPermitido(g string) bool {
	for _, x := range Grupos {
		if x == g {
			return true
		}
	}
	return false
}

// GrupoDe devolve o grupo de uma chave ("Encode[0].MainFormat…" → "Encode").
func GrupoDe(chave string) string {
	if i := strings.IndexAny(chave, ".["); i >= 0 {
		return chave[:i]
	}
	return chave
}

// chaveValida: só letras, números, "_", ".", "[" e "]" (vão literais na URL,
// como o firmware espera). Cada segmento aceita um ou mais índices seguidos
// (ex.: VideoColor[0][0], TimeSection[0][0]).
var chaveValida = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\[[0-9]{1,4}\])*(\.[A-Za-z0-9_]+(\[[0-9]{1,4}\])*)*$`)

// EhSegredo diz se a chave guarda senha (não vai ao navegador nem à cópia).
func EhSegredo(chave string) bool {
	k := strings.ToLower(chave)
	return strings.Contains(k, "password") || strings.Contains(k, "passwd") || strings.Contains(k, "secret")
}

// LerConfig lê um grupo e devolve as chaves sem o "table." da frente.
func (a *Aparelho) LerConfig(ctx context.Context, grupo string) (map[string]string, error) {
	if !GrupoPermitido(grupo) {
		return nil, fmt.Errorf("grupo de configuração não permitido: %q", grupo)
	}
	v, err := a.valores(ctx, "/cgi-bin/configManager.cgi?action=getConfig&name="+grupo)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(v))
	for k, x := range v {
		out[strings.TrimPrefix(k, "table.")] = x
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: o grupo %s veio vazio", ErrResposta, grupo)
	}
	return out, nil
}

// valorCGI escreve o valor para a URL: tudo escapado, espaço como %20.
func valorCGI(v string) string {
	return strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
}

// GravarConfig grava as chaves (sem "table."), todas de grupos permitidos,
// num pedido só.
func (a *Aparelho) GravarConfig(ctx context.Context, campos map[string]string) error {
	if len(campos) == 0 {
		return nil
	}
	chaves := make([]string, 0, len(campos))
	for k := range campos {
		if !chaveValida.MatchString(k) || !GrupoPermitido(GrupoDe(k)) {
			return fmt.Errorf("chave de configuração não permitida: %q", k)
		}
		chaves = append(chaves, k)
	}
	sort.Strings(chaves)
	var b strings.Builder
	b.WriteString("/cgi-bin/configManager.cgi?action=setConfig")
	for _, k := range chaves {
		b.WriteString("&" + k + "=" + valorCGI(campos[k]))
	}
	return a.ok(ctx, b.String())
}

// AcertarHora grava a hora do gravador (hora de parede, sem fuso).
func (a *Aparelho) AcertarHora(ctx context.Context, t time.Time) error {
	return a.ok(ctx, "/cgi-bin/global.cgi?action=setCurrentTime&time="+horaCGI(t))
}

// Reiniciar pede ao gravador para reiniciar.
func (a *Aparelho) Reiniciar(ctx context.Context) error {
	return a.ok(ctx, "/cgi-bin/magicBox.cgi?action=reboot")
}

// CapsCodificacao lê o que a câmera aceita (codecs, resoluções, faixa de
// bitrate, quadros/s máximos). canal começa em 1.
func (a *Aparelho) CapsCodificacao(ctx context.Context, canal int) (map[string]string, error) {
	return a.valores(ctx, fmt.Sprintf("/cgi-bin/encode.cgi?action=getConfigCaps&channel=%d", canal))
}

// Interfaces lista as interfaces de rede (nome, MAC, se está ligada).
func (a *Aparelho) Interfaces(ctx context.Context) (map[string]string, error) {
	return a.valores(ctx, "/cgi-bin/netApp.cgi?action=getInterfaces")
}
