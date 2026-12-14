package onvif

// Gravações pelo ONVIF (Profile G): serviço de busca (Search Service) e de
// reprodução (Replay Control Service), especificações públicas do ONVIF.
// As horas do ONVIF são UTC (xs:dateTime).

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrSemGravacoes: o aparelho não oferece busca ou reprodução pelo ONVIF.
var ErrSemGravacoes = errors.New("esse gravador não oferece busca e reprodução de gravações pelo ONVIF")

// Trilha de uma gravação (vídeo, áudio ou metadados).
type Trilha struct {
	Token string    `xml:"TrackToken"`
	Tipo  string    `xml:"TrackType"` // Video, Audio, Metadata
	De    time.Time `xml:"-"`
	Ate   time.Time `xml:"-"`
}

// Gravacao é uma gravação do aparelho: em geral, uma por câmera.
type Gravacao struct {
	Token    string
	Fonte    string // Source>SourceId
	Nome     string // Source>Name
	De, Ate  time.Time
	Trilhas  []Trilha
	Situacao string // RecordingStatus
}

// Faixa é um trecho com gravação, em UTC.
type Faixa struct{ De, Ate time.Time }

func horaONVIF(s string) time.Time {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC()
	}
	if t, err := time.Parse("2006-01-02T15:04:05", strings.TrimSuffix(s, "Z")); err == nil {
		return t
	}
	return time.Time{}
}

func horaXML(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func (c *Cliente) busca() (string, error) {
	if c.Busca == "" {
		return "", ErrSemGravacoes
	}
	return c.Busca, nil
}

// resultados repete o pedido de resultados de uma busca até ela acabar.
func (c *Cliente) resultados(ctx context.Context, pedido, token string, ler func([]byte) (string, error)) error {
	caminho, err := c.busca()
	if err != nil {
		return err
	}
	defer c.chamar(context.WithoutCancel(ctx), caminho, `<EndSearch xmlns="`+nsBusca+`"><SearchToken>`+escapar(token)+`</SearchToken></EndSearch>`)
	for range 200 {
		b, err := c.chamar(ctx, caminho, `<`+pedido+` xmlns="`+nsBusca+`"><SearchToken>`+escapar(token)+
			`</SearchToken><MinResults>1</MinResults><MaxResults>500</MaxResults><WaitTime>PT5S</WaitTime></`+pedido+`>`)
		if err != nil {
			return err
		}
		estado, err := ler(b)
		if err != nil {
			return err
		}
		if estado == "Completed" || estado == "" {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return errors.New("a busca no gravador não terminou")
}

func (c *Cliente) iniciar(ctx context.Context, corpo string) (string, error) {
	caminho, err := c.busca()
	if err != nil {
		return "", err
	}
	b, err := c.chamar(ctx, caminho, corpo)
	if err != nil {
		return "", err
	}
	var r struct {
		Token string `xml:"Body>FindRecordingsResponse>SearchToken"`
		Tok2  string `xml:"Body>FindEventsResponse>SearchToken"`
	}
	if err := xml.Unmarshal(b, &r); err != nil || r.Token+r.Tok2 == "" {
		return "", fmt.Errorf("resposta ONVIF sem o token da busca: %s", falha(b))
	}
	return r.Token + r.Tok2, nil
}

// EsperaBusca é o tempo limite de cada pedido de busca: num gravador com
// muitas câmeras a busca pode levar bem mais que um pedido comum.
var EsperaBusca = 90 * time.Second

// longo devolve uma cópia do cliente com o tempo limite da busca.
func (c *Cliente) longo() *Cliente {
	l := *c
	h := *c.HTTP
	h.Timeout = EsperaBusca
	l.HTTP = &h
	return &l
}

// Gravacoes lista as gravações: primeiro pelo serviço de gravações
// (GetRecordings, uma consulta só); se ele faltar, falhar ou vier vazio,
// pela busca (FindRecordings).
func (c *Cliente) Gravacoes(ctx context.Context) ([]Gravacao, error) {
	if c.Gravacao != "" {
		if gs, err := c.GravacoesPorLista(ctx); err == nil && len(gs) > 0 || errors.Is(err, ErrRecusado) {
			return gs, err
		}
	}
	return c.GravacoesPorBusca(ctx)
}

// GravacoesPorLista pede GetRecordings ao serviço de gravações. Não traz o
// período de cada gravação.
func (c *Cliente) GravacoesPorLista(ctx context.Context) ([]Gravacao, error) {
	if c.Gravacao == "" {
		return nil, ErrSemGravacoes
	}
	b, err := c.longo().chamar(ctx, c.Gravacao, `<GetRecordings xmlns="`+nsRec+`"/>`)
	if err != nil {
		return nil, err
	}
	var r struct {
		Itens []struct {
			Token   string `xml:"RecordingToken"`
			Fonte   string `xml:"Configuration>Source>SourceId"`
			Nome    string `xml:"Configuration>Source>Name"`
			Trilhas []struct {
				Token string `xml:"TrackToken"`
				Tipo  string `xml:"Configuration>TrackType"`
			} `xml:"Tracks>Track"`
		} `xml:"Body>GetRecordingsResponse>RecordingItem"`
	}
	if err := xml.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("resposta ONVIF ilegível: %w", err)
	}
	var out []Gravacao
	for _, i := range r.Itens {
		g := Gravacao{Token: strings.TrimSpace(i.Token), Fonte: strings.TrimSpace(i.Fonte), Nome: strings.TrimSpace(i.Nome)}
		for _, t := range i.Trilhas {
			g.Trilhas = append(g.Trilhas, Trilha{Token: strings.TrimSpace(t.Token), Tipo: strings.TrimSpace(t.Tipo)})
		}
		if g.Token != "" {
			out = append(out, g)
		}
	}
	return out, nil
}

// GravacoesPorBusca lista as gravações pela busca (FindRecordings e
// GetRecordingSearchResults).
func (c *Cliente) GravacoesPorBusca(ctx context.Context) ([]Gravacao, error) {
	c = c.longo()
	tok, err := c.iniciar(ctx, `<FindRecordings xmlns="`+nsBusca+`"><Scope/><KeepAliveTime>PT20S</KeepAliveTime></FindRecordings>`)
	if err != nil {
		return nil, err
	}
	var out []Gravacao
	err = c.resultados(ctx, "GetRecordingSearchResults", tok, func(b []byte) (string, error) {
		var r struct {
			Estado string `xml:"Body>GetRecordingSearchResultsResponse>ResultList>SearchState"`
			Info   []struct {
				Token    string `xml:"RecordingToken"`
				Fonte    string `xml:"Source>SourceId"`
				Nome     string `xml:"Source>Name"`
				De       string `xml:"EarliestRecording"`
				Ate      string `xml:"LatestRecording"`
				Situacao string `xml:"RecordingStatus"`
				Trilhas  []struct {
					Token string `xml:"TrackToken"`
					Tipo  string `xml:"TrackType"`
					De    string `xml:"DataFrom"`
					Ate   string `xml:"DataTo"`
				} `xml:"Track"`
			} `xml:"Body>GetRecordingSearchResultsResponse>ResultList>RecordingInformation"`
		}
		if err := xml.Unmarshal(b, &r); err != nil {
			return "", fmt.Errorf("resposta ONVIF ilegível: %w", err)
		}
		for _, i := range r.Info {
			g := Gravacao{Token: strings.TrimSpace(i.Token), Fonte: strings.TrimSpace(i.Fonte), Nome: strings.TrimSpace(i.Nome),
				De: horaONVIF(i.De), Ate: horaONVIF(i.Ate), Situacao: i.Situacao}
			for _, t := range i.Trilhas {
				g.Trilhas = append(g.Trilhas, Trilha{Token: strings.TrimSpace(t.Token), Tipo: strings.TrimSpace(t.Tipo), De: horaONVIF(t.De), Ate: horaONVIF(t.Ate)})
			}
			if g.Token != "" && !slices.ContainsFunc(out, func(x Gravacao) bool { return x.Token == g.Token }) {
				out = append(out, g)
			}
		}
		return r.Estado, nil
	})
	return out, err
}

// Evento de "há dados na trilha" (tns1:RecordingHistory/Track/State).
type evento struct {
	t        time.Time
	trilha   string
	presente bool
}

const topicoTrilha = "RecordingHistory/Track/State"

func (c *Cliente) eventos(ctx context.Context, gravacao string, de, ate time.Time, filtro bool) ([]evento, error) {
	f := ""
	if filtro {
		f = `<SearchFilter><wsnt:TopicExpression xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2" xmlns:tns1="http://www.onvif.org/ver10/topics" ` +
			`Dialect="http://www.onvif.org/ver10/tev/topicExpression/ConcreteSet">tns1:` + topicoTrilha + `</wsnt:TopicExpression></SearchFilter>`
	}
	tok, err := c.iniciar(ctx, `<FindEvents xmlns="`+nsBusca+`"><StartPoint>`+horaXML(de)+`</StartPoint><EndPoint>`+horaXML(ate)+
		`</EndPoint><Scope><IncludedRecordings xmlns="`+nsTT+`">`+escapar(gravacao)+`</IncludedRecordings></Scope>`+f+
		`<IncludeStartState>true</IncludeStartState><KeepAliveTime>PT20S</KeepAliveTime></FindEvents>`)
	if err != nil {
		return nil, err
	}
	var evs []evento
	err = c.resultados(ctx, "GetEventSearchResults", tok, func(b []byte) (string, error) {
		var r struct {
			Estado    string `xml:"Body>GetEventSearchResultsResponse>ResultList>SearchState"`
			Resultado []struct {
				Gravacao string `xml:"RecordingToken"`
				Trilha   string `xml:"TrackToken"`
				Hora     string `xml:"Time"`
				Topico   string `xml:"Event>Topic"`
				Itens    []struct {
					Nome  string `xml:"Name,attr"`
					Valor string `xml:"Value,attr"`
				} `xml:"Event>Message>Message>Data>SimpleItem"`
			} `xml:"Body>GetEventSearchResultsResponse>ResultList>Result"`
		}
		if err := xml.Unmarshal(b, &r); err != nil {
			return "", fmt.Errorf("resposta ONVIF ilegível: %w", err)
		}
		for _, x := range r.Resultado {
			if !strings.Contains(x.Topico, topicoTrilha) || (x.Gravacao != "" && strings.TrimSpace(x.Gravacao) != gravacao) {
				continue
			}
			for _, it := range x.Itens {
				if it.Nome == "IsDataPresent" {
					evs = append(evs, evento{t: horaONVIF(x.Hora), trilha: strings.TrimSpace(x.Trilha), presente: it.Valor == "true"})
				}
			}
		}
		return r.Estado, nil
	})
	return evs, err
}

// Trechos devolve onde há vídeo gravado entre de e ate (UTC), pelos
// eventos de dados na trilha (FindEvents). Se o aparelho não der eventos,
// usa o começo e o fim da trilha de vídeo; aproximado diz isso.
func (c *Cliente) Trechos(ctx context.Context, g Gravacao, de, ate time.Time) (fs []Faixa, aproximado bool, err error) {
	c = c.longo()
	evs, err := c.eventos(ctx, g.Token, de, ate, true)
	if err != nil && !errors.Is(err, ErrRecusado) && ctx.Err() == nil {
		// Há aparelho que não aceita o filtro: tenta sem ele.
		evs, err = c.eventos(ctx, g.Token, de, ate, false)
	}
	if err != nil {
		return nil, false, err
	}
	video := map[string]bool{}
	for _, t := range g.Trilhas {
		if strings.EqualFold(t.Tipo, "Video") {
			video[t.Token] = true
		}
	}
	if len(evs) > 0 {
		return juntar(evs, video, de, ate), false, nil
	}
	// Sem eventos: a trilha de vídeo (ou a gravação) inteira, no período.
	ini, fim := g.De, g.Ate
	for _, t := range g.Trilhas {
		if video[t.Token] && !t.De.IsZero() {
			ini, fim = t.De, t.Ate
			break
		}
	}
	if fim.IsZero() || ini.IsZero() {
		return nil, true, nil
	}
	ini, fim = maxT(ini, de), minT(fim, ate)
	if !fim.After(ini) {
		return nil, true, nil
	}
	return []Faixa{{ini, fim}}, true, nil
}

func maxT(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minT(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// juntar transforma os eventos em faixas dentro de [de, ate]: uma faixa
// começa quando alguma trilha de vídeo passa a ter dados e termina quando
// nenhuma tem mais.
func juntar(evs []evento, video map[string]bool, de, ate time.Time) []Faixa {
	slices.SortStableFunc(evs, func(a, b evento) int { return a.t.Compare(b.t) })
	ativo := map[string]bool{}
	var fs []Faixa
	var ini time.Time
	for _, e := range evs {
		if len(video) > 0 && e.trilha != "" && !video[e.trilha] {
			continue
		}
		antes := len(ativo) > 0
		if e.presente {
			ativo[e.trilha] = true
		} else {
			delete(ativo, e.trilha)
		}
		depois := len(ativo) > 0
		switch {
		case !antes && depois:
			ini = maxT(e.t, de)
		case antes && !depois:
			if f := minT(e.t, ate); f.After(ini) {
				fs = somar(fs, Faixa{ini, f})
			}
		}
	}
	if len(ativo) > 0 && ate.After(ini) {
		fs = somar(fs, Faixa{ini, ate})
	}
	return fs
}

// colado: trechos separados por até isso viram um só (o gravador fecha e
// abre a trilha no mesmo segundo).
const colado = 2 * time.Second

func somar(fs []Faixa, f Faixa) []Faixa {
	if n := len(fs); n > 0 && !f.De.After(fs[n-1].Ate.Add(colado)) {
		fs[n-1].Ate = maxT(fs[n-1].Ate, f.Ate)
		return fs
	}
	return append(fs, f)
}

// EnderecoReproducao pede GetReplayUri (RTSP) para a gravação.
func (c *Cliente) EnderecoReproducao(ctx context.Context, gravacao string) (string, error) {
	if c.Reproducao == "" {
		return "", ErrSemGravacoes
	}
	return c.uriEm(ctx, c.Reproducao, `<GetReplayUri xmlns="`+nsReplay+`"><StreamSetup>`+
		`<Stream xmlns="`+nsTT+`">RTP-Unicast</Stream><Transport xmlns="`+nsTT+`"><Protocol>RTSP</Protocol></Transport></StreamSetup>`+
		`<RecordingToken>`+escapar(gravacao)+`</RecordingToken></GetReplayUri>`, "GetReplayUriResponse")
}

// FaixaReplay monta o Range do PLAY na reprodução ONVIF (Streaming
// Specification, "clock" em UTC).
func FaixaReplay(de, ate time.Time) string {
	f := "20060102T150405Z"
	return "clock=" + de.UTC().Format(f) + "-" + ate.UTC().Format(f)
}

// CabecalhosReplay vão em todos os pedidos RTSP da reprodução ONVIF.
var CabecalhosReplay = map[string]string{"Require": "onvif-replay"}
