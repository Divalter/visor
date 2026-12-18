// Package aparelho fala com a API HTTP (CGI) dos gravadores da família
// Intelbras/Dahua: identificação, nomes dos canais, relógio, foto, busca e
// download de gravações e PTZ. Só endpoints documentados publicamente
// (ADR 0005); nada de SDK.
package aparelho

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"visor/internal/cofre"
	"visor/internal/digest"
)

// FormatoHora é como a API escreve datas: hora do gravador, sem fuso.
const FormatoHora = "2006-01-02 15:04:05"

// ErrResposta indica resposta que não seguiu o formato esperado.
var ErrResposta = errors.New("resposta do gravador em formato inesperado")

// ErrSemAutoridade: o gravador respondeu "Invalid Authority" (HTTP 200).
// No MHDX 1016 isso é a resposta para SENHA ERRADA (ensaio de 2026-12-14);
// também pode ser usuário sem permissão. Não dá para separar os dois casos
// pela resposta, então nada de insistir: cada pedido a mais pode ser mais
// um login errado. Casa com digest.ErrSemPermissao.
var ErrSemAutoridade = fmt.Errorf("%w (Invalid Authority: senha errada ou usuário sem permissão)", digest.ErrSemPermissao)

// Aparelho é um gravador cadastrado.
type Aparelho struct {
	cli   *digest.Cliente // pedidos curtos
	longo *digest.Cliente // downloads (sem tempo limite; vale o ctx)
}

// Novo cria o acesso ao gravador.
func Novo(g cofre.Gravador) *Aparelho {
	longo := digest.NovoCliente(g.Endereco, g.PortaHTTP, g.Usuario, g.Senha, 0, g.Seguro)
	return &Aparelho{
		cli:   digest.NovoCliente(g.Endereco, g.PortaHTTP, g.Usuario, g.Senha, 15*time.Second, g.Seguro),
		longo: longo,
	}
}

// SoBasic diz se o gravador só aceitou login Basic (inseguro).
func (a *Aparelho) SoBasic() bool { return a.cli.SoBasic }

// Valores lê respostas "chave=valor" por linha. Tolera espaços em volta do
// "=" e linhas vazias. Uma resposta que começa com "Error" vira erro.
func Valores(texto string) (map[string]string, error) {
	t := strings.TrimSpace(texto)
	if strings.HasPrefix(t, "Error") {
		detalhe := strings.TrimSpace(strings.TrimPrefix(t, "Error"))
		if strings.Contains(strings.ToLower(detalhe), "invalid authority") {
			return nil, ErrSemAutoridade
		}
		return nil, fmt.Errorf("o gravador respondeu com erro: %s", strings.ReplaceAll(detalhe, "\r\n", " "))
	}
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(texto))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out, nil
}

func (a *Aparelho) valores(ctx context.Context, caminho string) (map[string]string, error) {
	t, err := a.cli.Texto(ctx, caminho)
	if err != nil {
		return nil, err
	}
	return Valores(t)
}

func (a *Aparelho) ok(ctx context.Context, caminho string) error {
	t, err := a.cli.Texto(ctx, caminho)
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(t), "OK") {
		if _, err := Valores(t); err != nil {
			return err
		}
		return fmt.Errorf("%w: %q", ErrResposta, resumo(t))
	}
	return nil
}

func resumo(t string) string {
	t = strings.TrimSpace(t)
	if len(t) > 120 {
		t = t[:120] + "…"
	}
	return t
}

// Info resume o gravador.
type Info struct {
	Modelo       string        `json:"modelo"`
	Serie        string        `json:"serie,omitempty"`
	Canais       []cofre.Canal `json:"canais"`
	Relogio      time.Time     `json:"relogio"`      // hora do gravador
	Deslocamento time.Duration `json:"deslocamento"` // relógio do gravador − deste computador
	SoBasic      bool          `json:"soBasic"`
	Avisos       []string      `json:"avisos,omitempty"`
}

// Identificar confere a senha e lê modelo, canais e relógio. O primeiro
// pedido prova o login: se ele falhar (senha, rede, "Invalid Authority"),
// para na hora, para não gastar mais logins. Depois dele, só os canais são
// obrigatórios.
func (a *Aparelho) Identificar(ctx context.Context) (*Info, error) {
	info := &Info{}
	v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getDeviceType")
	switch {
	case err == nil:
		info.Modelo = v["type"]
	case errors.Is(err, digest.ErrNaoEncontrado):
		// Aparelho sem esse pedido: o 404 veio depois do login, segue.
	default:
		return nil, fmt.Errorf("conferindo o login: %w", err)
	}
	if s, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getSystemInfo"); err == nil {
		info.Serie = s["serialNumber"]
		if info.Modelo == "" {
			info.Modelo = s["deviceType"]
		}
	}
	if info.Canais, err = a.Canais(ctx); err != nil {
		// Sem os nomes, conta os canais por outro caminho (HTTP API 3.26,
		// 4.5.7 e 4.5.9) e dá nomes genéricos.
		n, err2 := a.contarCanais(ctx)
		if err2 != nil || n == 0 {
			return nil, fmt.Errorf("lendo os canais: %w", err)
		}
		for i := 1; i <= n; i++ {
			info.Canais = append(info.Canais, cofre.Canal{Numero: i, Nome: fmt.Sprintf("Câmera %d", i)})
		}
		info.Avisos = append(info.Avisos, fmt.Sprintf("Não foi possível ler os nomes das câmeras (%v); foram usados nomes genéricos para %d câmeras.", err, n))
	}
	// O relógio é informativo: aparelho sem esse recurso não impede o cadastro.
	if r, d, err := a.Relogio(ctx); err == nil {
		info.Relogio, info.Deslocamento = r, d
	}
	info.SoBasic = a.cli.SoBasic
	return info, nil
}

// Detalhes lê a identificação do aparelho: fabricante, modelo, versão de
// hardware e de firmware (com a data de build), número de série, MAC e o
// estado de codificação de cada câmera. O primeiro pedido prova o login — se
// falhar (senha, "Invalid Authority"), para na hora para não gastar logins;
// os demais, se falharem, são só pulados. Fonte: [A] 4.6.8, 4.6.9, 4.6.10,
// 4.6.12, 4.6.14, 4.6.15, 4.8.3 e 4.5.4.
func (a *Aparelho) Detalhes(ctx context.Context) (*cofre.DetalhesAparelho, error) {
	d := &cofre.DetalhesAparelho{}
	v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getDeviceType")
	switch {
	case err == nil:
		d.Modelo = v["type"]
	case errors.Is(err, digest.ErrNaoEncontrado):
		// Aparelho sem esse pedido: o 404 veio depois do login, segue.
	default:
		return nil, fmt.Errorf("conferindo o login: %w", err)
	}
	if v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getVendor"); err == nil {
		d.Fabricante = v["vendor"]
	}
	if v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getSoftwareVersion"); err == nil {
		d.Firmware, d.FirmwareData = versaoFirmware(v["version"])
	}
	if v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getHardwareVersion"); err == nil {
		d.Hardware = v["version"]
	}
	if v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getSerialNo"); err == nil {
		d.Serie = v["sn"]
	}
	if d.Serie == "" {
		if v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getSystemInfo"); err == nil {
			d.Serie = v["serialNumber"]
		}
	}
	d.MAC = a.macPadrao(ctx)
	d.Canais = a.estadoCanais(ctx)
	d.Cameras = a.camerasRemotas(ctx)
	return d, nil
}

// camerasRemotas lê as câmeras IP ligadas a um NVR (getCameraAll, [A] 4.6.25).
// Best-effort: aparelho sem câmeras remotas (DVR analógico, câmera avulsa, ou
// firmware sem esse pedido) devolve nada. A senha que algumas versões trazem
// em texto puro é IGNORADA — só campos não sensíveis entram.
func (a *Aparelho) camerasRemotas(ctx context.Context) []cofre.CameraRemota {
	v, err := a.valores(ctx, "/cgi-bin/LogicDeviceManager.cgi?action=getCameraAll")
	if err != nil {
		return nil
	}
	por := map[int]*cofre.CameraRemota{}
	for k, val := range v {
		// camera[0].DeviceInfo.Address=10.0.0.50
		if !strings.HasPrefix(k, "camera[") {
			continue
		}
		resto := k[len("camera["):]
		fim := strings.IndexByte(resto, ']')
		if fim < 0 {
			continue
		}
		idx, err := strconv.Atoi(resto[:fim])
		if err != nil || idx < 0 || idx > 1023 {
			continue
		}
		c := por[idx]
		if c == nil {
			c = &cofre.CameraRemota{Canal: idx + 1}
			por[idx] = c
		}
		switch strings.TrimPrefix(resto[fim+1:], ".") {
		case "UniqueChannel":
			if n, err := strconv.Atoi(val); err == nil {
				c.Canal = n + 1
			}
		case "Enable":
			c.Habilitada = ehVerdade(val)
		case "DeviceInfo.Address":
			c.IP = val
		case "DeviceInfo.DeviceType":
			c.Modelo = val
		case "DeviceInfo.SerialNo":
			c.Serie = val
		case "DeviceInfo.Mac":
			c.MAC = val
		case "DeviceInfo.ProtocolType":
			c.Protocolo = val
		case "DeviceInfo.PoE":
			c.PoE = ehVerdade(val)
		case "DeviceInfo.VideoInputs[0].Name":
			c.Nome = val
		}
	}
	out := make([]cofre.CameraRemota, 0, len(por))
	for _, c := range por {
		if c.IP != "" || c.Modelo != "" || c.Nome != "" {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Canal < out[j].Canal })
	return out
}

// versaoFirmware separa "2.212.0000.0.R,build:2013-11-14" (getSoftwareVersion,
// [A] 4.6.15) em versão e data de build.
func versaoFirmware(s string) (versao, data string) {
	versao, resto, achou := strings.Cut(s, ",build:")
	versao = strings.TrimSpace(versao)
	if achou {
		data = strings.TrimSpace(resto)
	}
	return versao, data
}

// macPadrao lê o endereço físico (MAC) da interface de rede padrão do grupo
// Network ([A] 4.8.3). Só o MAC é extraído; o resto da configuração de rede é
// descartado.
func (a *Aparelho) macPadrao(ctx context.Context) string {
	v, err := a.valores(ctx, "/cgi-bin/configManager.cgi?action=getConfig&name=Network")
	if err != nil {
		return ""
	}
	if iface := v["table.Network.DefaultInterface"]; iface != "" {
		if m := v["table.Network."+iface+".PhysicalAddress"]; m != "" {
			return m
		}
	}
	for k, val := range v {
		if strings.HasSuffix(k, ".PhysicalAddress") && val != "" {
			return val
		}
	}
	return ""
}

// estadoCanais lê a resolução, o codec, os FPS e o áudio do stream principal
// de cada câmera (grupo Encode, [A] 4.5.4) e se a detecção de movimento está
// ligada (grupo MotionDetect, [A] 4.5.9). Best-effort: aparelho sem esses
// grupos devolve o que conseguir.
func (a *Aparelho) estadoCanais(ctx context.Context) []cofre.EstadoCanal {
	v, err := a.valores(ctx, "/cgi-bin/configManager.cgi?action=getConfig&name=Encode")
	if err != nil {
		return nil
	}
	por := map[int]*cofre.EstadoCanal{}
	canal := func(ch int) *cofre.EstadoCanal {
		e := por[ch]
		if e == nil {
			e = &cofre.EstadoCanal{Numero: ch + 1}
			por[ch] = e
		}
		return e
	}
	for k, val := range v {
		// table.Encode[0].MainFormat[0].Video.resolution=1920x1080
		ch, ok := indiceGrupo(k, "Encode[")
		if !ok || !strings.Contains(k, "].MainFormat[0].") {
			continue
		}
		e := canal(ch)
		switch {
		case strings.HasSuffix(k, ".Video.resolution"):
			e.Resolucao = val
		case strings.HasSuffix(k, ".Video.Compression"):
			e.Codec = val
		case strings.HasSuffix(k, ".Video.FPS"):
			if n, err := strconv.Atoi(val); err == nil {
				e.FPS = n
			}
		case strings.HasSuffix(k, ".AudioEnable"):
			e.Audio = e.Audio || ehVerdade(val)
		case strings.HasSuffix(k, ".Audio.Compression"):
			e.Audio = e.Audio || val != ""
		}
	}
	// Movimento: chamada à parte, best-effort (aparelho sem o grupo é ignorado).
	if mv, err := a.valores(ctx, "/cgi-bin/configManager.cgi?action=getConfig&name=MotionDetect"); err == nil {
		for k, val := range mv {
			// table.MotionDetect[0].Enable=true
			if ch, ok := indiceGrupo(k, "MotionDetect["); ok && strings.HasSuffix(k, "].Enable") {
				canal(ch).Movimento = ehVerdade(val)
			}
		}
	}
	out := make([]cofre.EstadoCanal, 0, len(por))
	for _, e := range por {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Numero < out[j].Numero })
	return out
}

// indiceGrupo tira o índice de uma chave "Grupo[N]..." (prefixo = "Grupo[").
func indiceGrupo(chave, prefixo string) (int, bool) {
	ini := strings.Index(chave, prefixo)
	if ini < 0 {
		return 0, false
	}
	resto := chave[ini+len(prefixo):]
	fim := strings.IndexByte(resto, ']')
	if fim < 0 {
		return 0, false
	}
	n, err := strconv.Atoi(resto[:fim])
	if err != nil || n < 0 || n > 1023 {
		return 0, false
	}
	return n, true
}

// ehVerdade aceita as duas formas que os aparelhos devolvem para "ligado".
func ehVerdade(v string) bool { return v == "true" || v == "1" }

// PortaHTTPS é a porta TLS padrão dos gravadores em modo seguro.
const PortaHTTPS = 443

// portaSeguraDe diz em que porta tentar o HTTPS quando a API HTTP respondeu
// 404: a 443 quando o cadastro está na 80 (ou sem porta), senão a mesma
// porta. É variável para os testes poderem apontar para um servidor TLS
// local (que não roda na 443).
var portaSeguraDe = func(porta int) int {
	if porta == 0 || porta == 80 {
		return PortaHTTPS
	}
	return porta
}

// IdentificarAuto confere o gravador e, se a API HTTP responder 404 (aparelho
// em modo seguro, que serve a API só por HTTPS), tenta de novo por HTTPS
// (porta 443 quando a atual é a 80 ou nenhuma) e devolve o gravador ajustado
// com Seguro = true. Devolve o gravador que de fato funcionou, para quem
// chama salvar esse. Não gasta login à toa: a segunda tentativa só acontece
// depois de um 404 claro, e um gravador já marcado Seguro não é testado por
// HTTP.
func IdentificarAuto(ctx context.Context, g cofre.Gravador) (*Info, cofre.Gravador, error) {
	info, err := Novo(g).Identificar(ctx)
	if err == nil || g.Seguro || !errors.Is(err, digest.ErrNaoEncontrado) {
		return info, g, err
	}
	seg := g
	seg.Seguro = true
	seg.PortaHTTP = portaSeguraDe(seg.PortaHTTP)
	info2, err2 := Novo(seg).Identificar(ctx)
	if err2 != nil {
		// A API por HTTPS também não respondeu: fica o erro original (HTTP),
		// que descreve o que o usuário vê primeiro.
		return nil, g, err
	}
	return info2, seg, nil
}

// Canais lê os nomes das câmeras (índice 0 no aparelho, 1 para o usuário).
func (a *Aparelho) Canais(ctx context.Context) ([]cofre.Canal, error) {
	v, err := a.valores(ctx, "/cgi-bin/configManager.cgi?action=getConfig&name=ChannelTitle")
	if err != nil {
		return nil, err
	}
	var canais []cofre.Canal
	for k, nome := range v {
		// table.ChannelTitle[11].Name
		ini := strings.Index(k, "ChannelTitle[")
		if ini < 0 || !strings.HasSuffix(strings.ToLower(k), "].name") {
			continue
		}
		num, err := strconv.Atoi(k[ini+len("ChannelTitle[") : len(k)-len("].Name")])
		if err != nil || num < 0 || num > 1023 {
			continue
		}
		// "|" é quebra de linha no título da câmera (HTTP API 3.26, 4.5.6).
		nome = strings.Join(strings.Fields(strings.ReplaceAll(nome, "|", " ")), " ")
		canais = append(canais, cofre.Canal{Numero: num + 1, Nome: nome})
	}
	if len(canais) == 0 {
		return nil, fmt.Errorf("%w: nenhum canal na resposta", ErrResposta)
	}
	sort.Slice(canais, func(i, j int) bool { return canais[i].Numero < canais[j].Numero })
	return canais, nil
}

// contarCanais lê quantas entradas de vídeo o aparelho tem: as locais
// (analógicas) mais as remotas (IP).
func (a *Aparelho) contarCanais(ctx context.Context) (int, error) {
	total, algum := 0, false
	var ultimo error
	if v, err := a.valores(ctx, "/cgi-bin/devVideoInput.cgi?action=getCollect"); err == nil {
		if n, err := strconv.Atoi(v["result"]); err == nil && n >= 0 && n <= 1024 {
			total, algum = total+n, true
		}
	} else {
		ultimo = err
	}
	if v, err := a.valores(ctx, "/cgi-bin/magicBox.cgi?action=getProductDefinition&name=MaxRemoteInputChannels"); err == nil {
		if n, err := strconv.Atoi(v["table.MaxRemoteInputChannels"]); err == nil && n >= 0 && n <= 1024 {
			total, algum = total+n, true
		}
	} else {
		ultimo = err
	}
	if !algum {
		if ultimo == nil {
			ultimo = fmt.Errorf("%w: sem número de canais", ErrResposta)
		}
		return 0, ultimo
	}
	return total, nil
}

// agoraIngenuo devolve a hora local deste computador como "hora de parede"
// sem fuso, comparável com a hora do gravador.
func agoraIngenuo() time.Time {
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// Relogio lê a hora do gravador e quanto ela difere da deste computador.
func (a *Aparelho) Relogio(ctx context.Context) (time.Time, time.Duration, error) {
	antes := agoraIngenuo()
	v, err := a.valores(ctx, "/cgi-bin/global.cgi?action=getCurrentTime")
	if err != nil {
		return time.Time{}, 0, err
	}
	depois := agoraIngenuo()
	r, err := time.Parse(FormatoHora, v["result"])
	if err != nil {
		return time.Time{}, 0, fmt.Errorf("%w: hora %q", ErrResposta, v["result"])
	}
	meio := antes.Add(depois.Sub(antes) / 2)
	return r, r.Sub(meio).Round(time.Second), nil
}

// Foto pede uma imagem JPEG do canal.
func (a *Aparelho) Foto(ctx context.Context, canal int) ([]byte, error) {
	res, err := a.cli.Get(ctx, fmt.Sprintf("/cgi-bin/snapshot.cgi?channel=%d", canal))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		if _, err := Valores(string(b)); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: a foto não veio em JPEG", ErrResposta)
	}
	return b, nil
}

// Trecho é um arquivo de gravação no disco do gravador.
type Trecho struct {
	Canal   int       `json:"canal"`
	Inicio  time.Time `json:"inicio"`
	Fim     time.Time `json:"fim"`
	Caminho string    `json:"caminho"`
	Tamanho int64     `json:"tamanho"`
	Tipo    string    `json:"tipo,omitempty"`
	Evento  string    `json:"evento,omitempty"` // código do alarme que gravou (só nos alertas)
}

// horaCGI escreve a hora para a consulta: só o espaço vira %20; o ":" fica
// literal, como o firmware espera (o mesmo cuidado de antes).
func horaCGI(t time.Time) string {
	return strings.ReplaceAll(t.Format(FormatoHora), " ", "%20")
}

// Buscar lista as gravações do canal entre de e ate (hora do gravador).
func (a *Aparelho) Buscar(ctx context.Context, canal int, de, ate time.Time) ([]Trecho, error) {
	return a.buscar(ctx, canal, de, ate, false)
}

// BuscarAlertas lista só as gravações que um evento disparou (movimento,
// obstrução, perda de vídeo etc.), cada uma com o código do evento em
// Trecho.Evento. É o mesmo mediaFileFind, com o filtro Flags=Event.
func (a *Aparelho) BuscarAlertas(ctx context.Context, canal int, de, ate time.Time) ([]Trecho, error) {
	return a.buscar(ctx, canal, de, ate, true)
}

func (a *Aparelho) buscar(ctx context.Context, canal int, de, ate time.Time, soEventos bool) ([]Trecho, error) {
	v, err := a.valores(ctx, "/cgi-bin/mediaFileFind.cgi?action=factory.create")
	if err != nil {
		return nil, err
	}
	obj := v["result"]
	if obj == "" {
		return nil, fmt.Errorf("%w: busca sem identificador", ErrResposta)
	}
	defer func() {
		// Libera a busca no aparelho mesmo se o pedido foi cancelado.
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		a.cli.Texto(c, "/cgi-bin/mediaFileFind.cgi?action=close&object="+obj)
		a.cli.Texto(c, "/cgi-bin/mediaFileFind.cgi?action=destroy&object="+obj)
	}()
	q := fmt.Sprintf("/cgi-bin/mediaFileFind.cgi?action=findFile&object=%s&condition.Channel=%d&condition.StartTime=%s&condition.EndTime=%s&condition.Types[0]=dav",
		obj, canal, horaCGI(de), horaCGI(ate))
	if soEventos {
		// Flags=Event: só o que um alarme gravou (não o contínuo nem o
		// agendado). O evento vem em items[i].Events[0].
		q += "&condition.Flags[0]=Event"
	}
	if err := a.ok(ctx, q); err != nil {
		return nil, err
	}
	var trechos []Trecho
	for pagina := 0; pagina < 100; pagina++ {
		v, err := a.valores(ctx, "/cgi-bin/mediaFileFind.cgi?action=findNextFile&object="+obj+"&count=100")
		if err != nil {
			return nil, err
		}
		n, _ := strconv.Atoi(v["found"])
		for i := range n {
			p := fmt.Sprintf("items[%d].", i)
			t := Trecho{Canal: canal, Caminho: v[p+"FilePath"], Tipo: v[p+"Type"], Evento: v[p+"Events[0]"]}
			t.Inicio, _ = time.Parse(FormatoHora, v[p+"StartTime"])
			t.Fim, _ = time.Parse(FormatoHora, v[p+"EndTime"])
			t.Tamanho, _ = strconv.ParseInt(v[p+"Length"], 10, 64)
			if t.Caminho == "" || t.Inicio.IsZero() || t.Fim.IsZero() {
				continue
			}
			trechos = append(trechos, t)
		}
		if n < 100 {
			break
		}
	}
	sort.Slice(trechos, func(i, j int) bool { return trechos[i].Inicio.Before(trechos[j].Inicio) })
	return trechos, nil
}

// Baixar grava em w o arquivo do caminho (de Buscar). progresso recebe os
// bytes já baixados.
func (a *Aparelho) Baixar(ctx context.Context, caminho string, w io.Writer, progresso func(int64)) (int64, error) {
	if !strings.HasPrefix(caminho, "/") || strings.Contains(caminho, "..") || strings.ContainsAny(caminho, "?#") {
		return 0, fmt.Errorf("caminho de gravação inválido: %q", caminho)
	}
	res, err := a.longo.Get(ctx, "/cgi-bin/RPC_Loadfile"+caminho)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	var total int64
	buf := make([]byte, 256<<10)
	primeiro := true
	for {
		k, err := res.Body.Read(buf)
		if k > 0 {
			if primeiro {
				primeiro = false
				// Um erro em texto no lugar do vídeo não pode virar ".dav".
				if !bytes.HasPrefix(buf[:k], []byte("DHAV")) && !bytes.HasPrefix(buf[:k], []byte("DAHUA")) {
					if _, e := Valores(string(buf[:min(k, 512)])); e != nil {
						return 0, e
					}
				}
			}
			if _, e := w.Write(buf[:k]); e != nil {
				return total, e
			}
			total += int64(k)
			if progresso != nil {
				progresso(total)
			}
		}
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

// Códigos de movimento PTZ aceitos.
var codigosPTZ = map[string]bool{
	"Up": true, "Down": true, "Left": true, "Right": true,
	"LeftUp": true, "RightUp": true, "LeftDown": true, "RightDown": true,
	"ZoomTele": true, "ZoomWide": true, "FocusNear": true, "FocusFar": true,
}

// PTZ começa (iniciar = true) ou para um movimento da câmera.
func (a *Aparelho) PTZ(ctx context.Context, canal int, codigo string, iniciar bool, velocidade int) error {
	if !codigosPTZ[codigo] {
		return fmt.Errorf("movimento PTZ desconhecido: %q", codigo)
	}
	velocidade = min(max(velocidade, 1), 8)
	acao := "stop"
	if iniciar {
		acao = "start"
	}
	arg1, arg2 := 0, velocidade
	if strings.HasPrefix(codigo, "Left") && len(codigo) > 4 || strings.HasPrefix(codigo, "Right") && len(codigo) > 5 {
		arg1 = velocidade // diagonais usam as duas velocidades
	}
	return a.ok(ctx, fmt.Sprintf("/cgi-bin/ptz.cgi?action=%s&channel=%d&code=%s&arg1=%d&arg2=%d&arg3=0", acao, canal, codigo, arg1, arg2))
}
