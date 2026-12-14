// Aba Gravações: escolher até 4 câmeras (de um ou vários gravadores), um
// período, ver onde há gravação numa linha do tempo e assistir juntas a
// partir de qualquer ponto. Horas sempre na hora do gravador.
import { useState } from 'react'
import * as api from './api'
import type { EstadoTela, Gravador, Trecho } from './api'
import { Arvore, mesma } from './Arvore'
import type { Escolha } from './Arvore'
import { Camera, paraCampo, semFuso, useAcao } from './Gravadores'
import { duracao, horaGravador, tamanho } from './formato'
import { useSituacao } from './situacao'

const MAX = 4

// Os campos datetime-local são a hora do gravador; tratados como UTC só
// para fazer conta (como as horas que o gravador devolve).
const ms = (campo: string) => Date.parse(`${campo.length === 16 ? `${campo}:00` : campo}Z`)
const doMs = (t: number) => semFuso(new Date(t).toISOString())
const hhmm = (t: number) => new Date(t).toISOString().slice(11, 16)

interface Resultado {
  escolha: Escolha
  trechos: Trecho[] | null // null = gravador sem busca (só vídeo)
  erro?: string
}

interface Tocando {
  de: number
  ate: number
  cameras: Escolha[]
}

function periodoRapido(tipo: 'hora' | 'hoje' | 'ontem'): [string, string] {
  const agora = new Date()
  const meiaNoite = new Date(agora.getFullYear(), agora.getMonth(), agora.getDate())
  if (tipo === 'hora') return [paraCampo(new Date(agora.getTime() - 3600_000)), paraCampo(agora)]
  if (tipo === 'hoje') return [paraCampo(meiaNoite), paraCampo(agora)]
  const ontem = new Date(meiaNoite.getTime() - 86400_000)
  return [paraCampo(ontem), paraCampo(new Date(meiaNoite.getTime() - 60_000))]
}

export default function Reproducao({ estado }: { estado: EstadoTela }) {
  const gravadores = estado.gravadores
  const sit = useSituacao(gravadores.map((g) => g.id).join(','))
  const [escolhas, setEscolhas] = useState<Escolha[]>([])
  const [[de, ate], setPeriodo] = useState<[string, string]>(() => periodoRapido('hoje'))
  const [resultados, setResultados] = useState<Resultado[] | null>(null)
  const [buscado, setBuscado] = useState<[number, number] | null>(null)
  const [tocando, setTocando] = useState<Tocando | null>(null)
  const [baixados, setBaixados] = useState<string[]>([])
  const [aviso, setAviso] = useState('')
  const [erro, ocupado, rodar] = useAcao()

  const g = (id: string) => gravadores.find((x) => x.id === id)
  const nome = (e: Escolha) => g(e.gravador)?.canais.find((c) => c.numero === e.canal)?.nome || `Câmera ${e.canal}`

  const alternar = (e: Escolha) => {
    setAviso('')
    if (escolhas.some((x) => mesma(x, e))) setEscolhas(escolhas.filter((x) => !mesma(x, e)))
    else if (escolhas.length >= MAX) setAviso(`No máximo ${MAX} câmeras por vez.`)
    else setEscolhas([...escolhas, e])
  }

  const buscar = () =>
    void rodar(async () => {
      const a = ms(de)
      const b = ms(ate)
      if (!(b > a)) throw new Error('O fim precisa ser depois do início.')
      setTocando(null)
      const rs: Resultado[] = []
      // Uma busca por vez: os gravadores não gostam de muitas ao mesmo tempo.
      for (const e of escolhas) {
        if (api.ehONVIF(g(e.gravador))) {
          rs.push({ escolha: e, trechos: [], erro: 'Gravador cadastrado pelo ONVIF: buscar e assistir gravações por ele ainda não está pronto.' })
          continue
        }
        if (g(e.gravador)?.semCgi) {
          rs.push({ escolha: e, trechos: null })
          continue
        }
        try {
          rs.push({ escolha: e, trechos: await api.buscar(e.gravador, e.canal, de, ate) })
        } catch (x) {
          rs.push({ escolha: e, trechos: [], erro: (x as Error).message })
        }
      }
      setResultados(rs)
      setBuscado([a, b])
    })

  const tocarDe = (inicio: number, cameras: Escolha[]) => {
    if (!buscado) return
    setTocando({ de: Math.max(inicio, buscado[0]), ate: buscado[1], cameras })
  }

  if (gravadores.length === 0) return <p className="vazio">Cadastre um gravador na aba Gravadores para buscar gravações.</p>

  return (
    <div className="aovivo">
      <Arvore
        gravadores={gravadores}
        situacao={sit}
        escolhas={escolhas}
        alternar={alternar}
        limpar={() => setEscolhas([])}
        rotuloEscolhidas="escolhidas"
      />

      <section className="aovivo-centro">
        <form
          className="cartao periodo"
          onSubmit={(e) => {
            e.preventDefault()
            buscar()
          }}
        >
          <div className="periodo-topo">
            <div>
              <h2 className="titulo-grande">Gravações</h2>
              <p className="fraco">
                {escolhas.length === 0
                  ? `Escolha até ${MAX} câmeras na lista ao lado.`
                  : escolhas.map((e) => `${nome(e)} (${g(e.gravador)?.nome})`).join(' · ')}
              </p>
            </div>
            <div className="chips" role="group" aria-label="Período rápido">
              {(
                [
                  ['hora', 'Última hora'],
                  ['hoje', 'Hoje'],
                  ['ontem', 'Ontem'],
                ] as const
              ).map(([k, r]) => (
                <button key={k} type="button" className="chip" onClick={() => setPeriodo(periodoRapido(k))}>
                  {r}
                </button>
              ))}
            </div>
          </div>
          <div className="periodo-campos">
            <label className="campo">
              <span>De (hora do gravador)</span>
              <input type="datetime-local" value={de} onChange={(e) => setPeriodo([e.target.value, ate])} required />
            </label>
            <label className="campo">
              <span>Até</span>
              <input type="datetime-local" value={ate} onChange={(e) => setPeriodo([de, e.target.value])} required />
            </label>
            <button type="submit" disabled={ocupado || escolhas.length === 0}>
              {ocupado ? 'Buscando…' : 'Buscar'}
            </button>
          </div>
          {aviso && <p className="aviso">{aviso}</p>}
          {erro && <p className="erro">{erro}</p>}
        </form>

        {tocando && (
          <div className="cartao">
            <div className="barra-acoes">
              <strong>
                Assistindo de {horaGravador(new Date(tocando.de).toISOString())} até {hhmm(tocando.ate)}
              </strong>
              <button type="button" className="secundario pequeno" onClick={() => setTocando(null)}>
                Fechar
              </button>
            </div>
            <div className={`mosaico m${tocando.cameras.length === 1 ? 1 : 2}`}>
              {tocando.cameras.map((e) => (
                <div key={`${e.gravador}-${e.canal}`} className="quadro">
                  <Camera pedido={{ gravador: e.gravador, canal: e.canal, de: doMs(tocando.de), ate: doMs(tocando.ate) }} />
                  <span className="rotulo">
                    {nome(e)} · <span className="fraco-escuro">{g(e.gravador)?.nome}</span>
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}

        {resultados && buscado && (
          <section className="cartao" aria-label="Resultado da busca">
            <div className="barra-acoes linha-tempo-topo">
              <strong>Linha do tempo</strong>
              <span className="fraco">Clique numa faixa para assistir a partir daquele ponto.</span>
              <button type="button" className="pequeno" disabled={resultados.length === 0} onClick={() => tocarDe(buscado[0], resultados.map((r) => r.escolha))}>
                Assistir {resultados.length > 1 ? 'todas juntas' : ''} do início
              </button>
            </div>
            <Regua de={buscado[0]} ate={buscado[1]} />
            {resultados.map((r) => (
              <LinhaCamera
                key={`${r.escolha.gravador}-${r.escolha.canal}`}
                rotulo={`${nome(r.escolha)} · ${g(r.escolha.gravador)?.nome ?? ''}`}
                resultado={r}
                de={buscado[0]}
                ate={buscado[1]}
                tocar={(t) => tocarDe(t, [r.escolha])}
              />
            ))}
            <ListaTrechos
              resultados={resultados}
              nome={(e) => `${nome(e)} · ${g(e.gravador)?.nome ?? ''}`}
              gravador={g}
              baixados={baixados}
              assistir={(e, t) => setTocando({ de: Date.parse(t.inicio), ate: Date.parse(t.fim), cameras: [e] })}
              baixar={(e, t) =>
                void rodar(async () => {
                  await api.baixarTrecho(e.gravador, t)
                  setBaixados((b) => [...b, t.caminho])
                })
              }
            />
          </section>
        )}
      </section>
    </div>
  )
}

// Régua com as horas do período.
function Regua({ de, ate }: { de: number; ate: number }) {
  const marcas = 6
  return (
    <div className="regua" aria-hidden="true">
      <span className="regua-rotulo" />
      <div className="regua-faixa">
        {Array.from({ length: marcas + 1 }, (_, i) => (
          <span key={i} style={{ left: `${(i / marcas) * 100}%` }}>
            {hhmm(de + ((ate - de) * i) / marcas)}
          </span>
        ))}
      </div>
    </div>
  )
}

function LinhaCamera({
  rotulo,
  resultado: r,
  de,
  ate,
  tocar,
}: {
  rotulo: string
  resultado: Resultado
  de: number
  ate: number
  tocar: (t: number) => void
}) {
  const total = ate - de
  const pos = (t: number) => `${Math.min(100, Math.max(0, ((t - de) / total) * 100))}%`
  const gravado = r.trechos?.reduce((s, t) => s + Math.min(ate, Date.parse(t.fim)) - Math.max(de, Date.parse(t.inicio)), 0) ?? 0
  return (
    <div className="linha-tempo">
      <span className="regua-rotulo" title={rotulo}>
        <strong>{rotulo}</strong>
        <span className="fraco">
          {r.erro ? 'erro na busca' : r.trechos === null ? 'sem busca (só vídeo)' : r.trechos.length === 0 ? 'nada gravado' : `${duracao(gravado)} gravados`}
        </span>
      </span>
      <button
        type="button"
        className="faixa"
        aria-label={`Assistir ${rotulo}`}
        onClick={(e) => {
          const caixa = e.currentTarget.getBoundingClientRect()
          const fr = caixa.width > 0 ? (e.clientX - caixa.left) / caixa.width : 0
          tocar(de + Math.max(0, Math.min(1, fr)) * total)
        }}
      >
        {r.trechos === null ? (
          <span className="bloco desconhecido" style={{ left: 0, width: '100%' }} />
        ) : (
          r.trechos.map((t) => (
            <span
              key={t.caminho}
              className="bloco"
              style={{ left: pos(Date.parse(t.inicio)), width: `calc(${pos(Date.parse(t.fim))} - ${pos(Date.parse(t.inicio))})` }}
            />
          ))
        )}
      </button>
      {r.erro && <p className="erro">{r.erro}</p>}
    </div>
  )
}

function ListaTrechos({
  resultados,
  nome,
  gravador,
  baixados,
  assistir,
  baixar,
}: {
  resultados: Resultado[]
  nome: (e: Escolha) => string
  gravador: (id: string) => Gravador | undefined
  baixados: string[]
  assistir: (e: Escolha, t: Trecho) => void
  baixar: (e: Escolha, t: Trecho) => void
}) {
  const linhas = resultados.flatMap((r) => (r.trechos ?? []).map((t) => ({ e: r.escolha, t })))
  if (linhas.length === 0) return resultados.every((r) => r.trechos !== null) ? <p className="vazio">Nenhuma gravação nesse período.</p> : null
  linhas.sort((a, b) => Date.parse(a.t.inicio) - Date.parse(b.t.inicio))
  return (
    <details className="trechos" open={linhas.length <= 12}>
      <summary>
        {linhas.length} {linhas.length === 1 ? 'trecho' : 'trechos'}
      </summary>
      <table className="info">
        <thead>
          <tr>
            <th>Câmera</th>
            <th>Início</th>
            <th>Fim</th>
            <th>Duração</th>
            <th>Tamanho</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {linhas.map(({ e, t }) => (
            <tr key={`${e.gravador}-${t.caminho}`}>
              <td>{nome(e)}</td>
              <td>{horaGravador(t.inicio)}</td>
              <td>{horaGravador(t.fim)}</td>
              <td>{duracao(Date.parse(t.fim) - Date.parse(t.inicio))}</td>
              <td>{tamanho(t.tamanho)}</td>
              <td className="acoes-linha">
                <button type="button" className="secundario pequeno" onClick={() => assistir(e, t)}>
                  Assistir
                </button>
                {!gravador(e.gravador)?.semCgi && (
                  <button type="button" className="secundario pequeno" disabled={baixados.includes(t.caminho)} onClick={() => baixar(e, t)}>
                    {baixados.includes(t.caminho) ? 'Na aba Arquivos' : 'Baixar'}
                  </button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  )
}
