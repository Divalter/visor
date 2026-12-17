// Sobreposição (OSD) de uma câmera, gravada no próprio gravador pelo grupo
// VideoWidget (ver docs/api-aparelho.md, [A] 4.5.11). Painel flutuante e
// arrastável, por cima da câmera ao vivo que já está em tela cheia: o
// operador arrasta para o lado e vê o efeito no vídeo (o gravador aplica a
// mudança quase na hora). Posições por canto (o Rect do aparelho vai de 0 a
// 8191; os títulos ancoram no canto superior-esquerdo do texto).
import { useEffect, useRef, useState } from 'react'
import * as api from './api'
import type { Gravador } from './api'

type Canto = 'se' | 'sd' | 'ie' | 'id'
const CANTOS: readonly { v: Canto; r: string }[] = [
  { v: 'se', r: 'Superior esquerdo' },
  { v: 'sd', r: 'Superior direito' },
  { v: 'ie', r: 'Inferior esquerdo' },
  { v: 'id', r: 'Inferior direito' },
]

// Rect = [left, top, right, bottom] em 0–8191; o texto ancora no (left, top).
const MARGEM = 200
const BAIXO = 7600
const DIREITA = 5200
const ancora = (c: Canto): [number, number] => [c === 'sd' || c === 'id' ? DIREITA : MARGEM, c === 'ie' || c === 'id' ? BAIXO : MARGEM]
const cantoDe = (x: number, y: number): Canto => (y >= 4096 ? (x >= 4096 ? 'id' : 'ie') : x >= 4096 ? 'sd' : 'se')
const ehLigado = (v?: string) => v === 'true' || v === '1'
const comoBool = (b: boolean) => (b ? 'true' : 'false')

interface Elemento {
  tem: boolean // o gravador tem esta chave (firmware antigo pode não ter)
  liga: boolean
  canto: Canto
}
interface Tempo extends Elemento {
  semana: boolean
  temSemana: boolean
}
interface Marca extends Elemento {
  texto: string
}
interface Estado {
  nome: Elemento
  tempo: Tempo
  marca: Marca
}

function lerElemento(cfg: Record<string, string>, pref: string): Elemento {
  return {
    tem: `${pref}.EncodeBlend` in cfg,
    liga: ehLigado(cfg[`${pref}.EncodeBlend`]),
    canto: cantoDe(Number(cfg[`${pref}.Rect[0]`] ?? '0'), Number(cfg[`${pref}.Rect[1]`] ?? '0')),
  }
}

function lerEstado(cfg: Record<string, string>, ch: number): Estado {
  const p = `VideoWidget[${ch}]`
  const tempo = lerElemento(cfg, `${p}.TimeTitle`)
  const marca = lerElemento(cfg, `${p}.UserDefinedTitle[0]`)
  return {
    nome: lerElemento(cfg, `${p}.ChannelTitle`),
    tempo: { ...tempo, semana: ehLigado(cfg[`${p}.TimeTitle.ShowWeek`]), temSemana: `${p}.TimeTitle.ShowWeek` in cfg },
    marca: { ...marca, texto: cfg[`${p}.UserDefinedTitle[0].Text`] ?? '' },
  }
}

function difElemento(m: Record<string, string>, pref: string, a: Elemento, b: Elemento) {
  if (!a.tem) return
  if (a.liga !== b.liga) m[`${pref}.EncodeBlend`] = comoBool(b.liga)
  if (a.canto !== b.canto) {
    const [x, y] = ancora(b.canto)
    // ChannelTitle exige Rect[2]=Rect[0] e Rect[3]=Rect[1]; os outros aceitam igual.
    m[`${pref}.Rect[0]`] = String(x)
    m[`${pref}.Rect[1]`] = String(y)
    m[`${pref}.Rect[2]`] = String(x)
    m[`${pref}.Rect[3]`] = String(y)
  }
}

function mudancas(ch: number, o: Estado, e: Estado): Record<string, string> {
  const p = `VideoWidget[${ch}]`
  const m: Record<string, string> = {}
  difElemento(m, `${p}.ChannelTitle`, o.nome, e.nome)
  difElemento(m, `${p}.TimeTitle`, o.tempo, e.tempo)
  if (o.tempo.temSemana && o.tempo.semana !== e.tempo.semana) m[`${p}.TimeTitle.ShowWeek`] = comoBool(e.tempo.semana)
  difElemento(m, `${p}.UserDefinedTitle[0]`, o.marca, e.marca)
  if (o.marca.tem && o.marca.texto !== e.marca.texto) m[`${p}.UserDefinedTitle[0].Text`] = e.marca.texto
  return m
}

export function Sobreposicao({ gravador: g, canal, onFechar }: { gravador: Gravador; canal: number; onFechar: () => void }) {
  const ch = canal - 1 // VideoWidget começa em 0
  const [orig, setOrig] = useState<Estado | null>(null)
  const [est, setEst] = useState<Estado | null>(null)
  const [carregando, setCarregando] = useState(true)
  const [salvando, setSalvando] = useState(false)
  const [erro, setErro] = useState('')
  const [ok, setOk] = useState('')

  useEffect(() => {
    let vivo = true
    setCarregando(true)
    setErro('')
    api
      .lerConfig(g.id, ['VideoWidget'])
      .then((r) => {
        if (!vivo) return
        if (r.erros['VideoWidget'] || !r.configs['VideoWidget']) {
          setErro('Este gravador não oferece a sobreposição (VideoWidget).')
          return
        }
        const e = lerEstado(r.configs['VideoWidget'], ch)
        if (!e.nome.tem && !e.tempo.tem && !e.marca.tem) {
          setErro('Este gravador não oferece a sobreposição nesta câmera.')
          return
        }
        setOrig(e)
        setEst(e)
      })
      .catch((x: Error) => vivo && setErro(x.message))
      .finally(() => vivo && setCarregando(false))
    return () => {
      vivo = false
    }
  }, [g.id, ch])

  // Arrastar pelo cabeçalho.
  const painel = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState<{ x: number; y: number } | null>(null)
  const arrasto = useRef<{ dx: number; dy: number } | null>(null)
  const aoDescer = (e: React.PointerEvent<HTMLDivElement>) => {
    // Não começa a arrastar se o clique foi num botão (ex.: o ✕): senão o
    // setPointerCapture rouba o clique e o botão não funciona.
    if ((e.target as HTMLElement).closest('button')) return
    const r = painel.current?.getBoundingClientRect()
    if (!r) return
    arrasto.current = { dx: e.clientX - r.left, dy: e.clientY - r.top }
    e.currentTarget.setPointerCapture(e.pointerId)
  }
  const aoMover = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!arrasto.current) return
    setPos({ x: Math.max(0, e.clientX - arrasto.current.dx), y: Math.max(0, e.clientY - arrasto.current.dy) })
  }
  const aoSoltar = () => {
    arrasto.current = null
  }

  const mudar = (f: (e: Estado) => Estado) => {
    setOk('')
    setEst((e) => (e ? f(e) : e))
  }
  const dif = orig && est ? mudancas(ch, orig, est) : {}
  const temMudanca = Object.keys(dif).length > 0

  const salvar = async () => {
    if (!temMudanca) return
    setSalvando(true)
    setErro('')
    setOk('')
    try {
      await api.gravarConfig(g.id, dif)
      setOrig(est)
      setOk('Gravado no gravador.')
    } catch (x) {
      setErro(x instanceof Error ? x.message : 'falhou ao gravar')
    } finally {
      setSalvando(false)
    }
  }

  const estilo = pos ? { left: pos.x, top: pos.y, right: 'auto' as const } : undefined

  return (
    <div className="sobrepor" ref={painel} style={estilo} role="dialog" aria-label={`Sobreposição da câmera ${canal}`}>
      <div className="sobrepor-cabeca" onPointerDown={aoDescer} onPointerMove={aoMover} onPointerUp={aoSoltar}>
        <span>⠿ Sobreposição · {g.canais.find((c) => c.numero === canal)?.nome || `Câmera ${canal}`}</span>
        <button type="button" className="sobrepor-x" onClick={onFechar} aria-label="Fechar">
          ✕
        </button>
      </div>
      <div className="sobrepor-corpo">
        {carregando && <p className="fraco">Lendo do gravador…</p>}
        {erro && <p className="erro">{erro}</p>}
        {est && orig && (
          <>
            <CampoElemento
              rotulo="Nome da câmera"
              el={est.nome}
              onLiga={(v) => mudar((e) => ({ ...e, nome: { ...e.nome, liga: v } }))}
              onCanto={(c) => mudar((e) => ({ ...e, nome: { ...e.nome, canto: c } }))}
            />
            <CampoElemento
              rotulo="Data e hora"
              el={est.tempo}
              onLiga={(v) => mudar((e) => ({ ...e, tempo: { ...e.tempo, liga: v } }))}
              onCanto={(c) => mudar((e) => ({ ...e, tempo: { ...e.tempo, canto: c } }))}
            >
              {est.tempo.tem && est.tempo.temSemana && (
                <label className="sobrepor-extra">
                  <input type="checkbox" checked={est.tempo.semana} disabled={!est.tempo.liga} onChange={(ev) => mudar((e) => ({ ...e, tempo: { ...e.tempo, semana: ev.target.checked } }))} />
                  <span>Mostrar o dia da semana</span>
                </label>
              )}
            </CampoElemento>
            <CampoElemento
              rotulo="Marca d'água (texto)"
              el={est.marca}
              onLiga={(v) => mudar((e) => ({ ...e, marca: { ...e.marca, liga: v } }))}
              onCanto={(c) => mudar((e) => ({ ...e, marca: { ...e.marca, canto: c } }))}
            >
              {est.marca.tem && (
                <input
                  type="text"
                  className="sobrepor-texto"
                  value={est.marca.texto}
                  disabled={!est.marca.liga}
                  maxLength={64}
                  placeholder="Texto da marca d'água (| quebra em 2 linhas)"
                  onChange={(ev) => mudar((e) => ({ ...e, marca: { ...e.marca, texto: ev.target.value } }))}
                />
              )}
            </CampoElemento>
          </>
        )}
      </div>
      {est && (
        <div className="sobrepor-rodape">
          {ok && <span className="sobrepor-ok">{ok}</span>}
          <button type="button" disabled={!temMudanca || salvando} onClick={() => void salvar()}>
            {salvando ? 'Gravando…' : 'Gravar no gravador'}
          </button>
        </div>
      )}
    </div>
  )
}

function CampoElemento({
  rotulo,
  el,
  onLiga,
  onCanto,
  children,
}: {
  rotulo: string
  el: Elemento
  onLiga: (v: boolean) => void
  onCanto: (c: Canto) => void
  children?: React.ReactNode
}) {
  if (!el.tem) return null
  return (
    <div className="sobrepor-item">
      <label className="interruptor">
        <input type="checkbox" checked={el.liga} onChange={(e) => onLiga(e.target.checked)} />
        <span>{rotulo}</span>
      </label>
      <label className="sobrepor-canto">
        <span className="fraco">Canto</span>
        <select value={el.canto} disabled={!el.liga} onChange={(e) => onCanto(e.target.value as Canto)}>
          {CANTOS.map((c) => (
            <option key={c.v} value={c.v}>
              {c.r}
            </option>
          ))}
        </select>
      </label>
      {children}
    </div>
  )
}
