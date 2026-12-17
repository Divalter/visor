// Configuração de uma câmera, gravada no gravador (NVR repassa à câmera):
// detecção de movimento (liga, sensibilidade, ações, agenda semanal e área),
// imagem (brilho/contraste/saturação/matiz/gama) e alertas (perda de vídeo e
// câmera obstruída). Grupos MotionDetect, VideoColor, LossDetect, BlindDetect
// — ver docs/api-aparelho.md. Lê tudo, edita e grava só o que mudou.
import { useEffect, useRef, useState } from 'react'
import * as api from './api'
import type { Gravador, CameraRemota, DetalhesAparelho } from './api'
import { Camera } from './Gravadores'

type Aba = 'camera' | 'movimento' | 'imagem' | 'alertas'
type Cfg = Record<string, string>
const bool = (v?: string) => v === 'true' || v === '1'
const sb = (b: boolean) => (b ? 'true' : 'false')
const COLUNAS = 22 // a grade de movimento tem 22 colunas (bitmask de 22 bits)
const DIAS = ['Dom', 'Seg', 'Ter', 'Qua', 'Qui', 'Sex', 'Sáb']
const ACOES = [
  { k: 'RecordEnable', r: 'Gravar' },
  { k: 'SnapshotEnable', r: 'Tirar foto' },
  { k: 'MailEnable', r: 'Enviar e-mail' },
  { k: 'BeepEnable', r: 'Bipe no gravador' },
] as const

interface DiaAgenda {
  ativo: boolean
  ini: string // "HH:MM"
  fim: string
}
interface Movimento {
  tem: boolean
  enable: boolean
  sensibilidade: number
  acoes: Record<string, boolean>
  temAcao: Record<string, boolean>
  agenda: DiaAgenda[]
  temAgenda: boolean
  grade: boolean[][] // linhas × COLUNAS
  temGrade: boolean
}
interface Alerta {
  tem: boolean
  enable: boolean
  acoes: Record<string, boolean>
  temAcao: Record<string, boolean>
}
interface Imagem {
  tem: boolean
  valores: Record<string, number>
}
interface Estado {
  mov: Movimento
  img: Imagem
  perda: Alerta
  obstr: Alerta
}

const IMG_CAMPOS = [
  { k: 'Brightness', r: 'Brilho' },
  { k: 'Contrast', r: 'Contraste' },
  { k: 'Saturation', r: 'Saturação' },
  { k: 'Hue', r: 'Matiz' },
  { k: 'Gamma', r: 'Gama' },
] as const

// --- leitura ---

function horaCurta(hms: string): string {
  const s = hms.slice(0, 5) // "08:00:00" → "08:00"
  // O aparelho guarda o fim do dia como "24:00:00"; o <input type=time> só vai
  // até 23:59. Mostra 23:59 (um dia inteiro continua um dia inteiro).
  return s === '24:00' ? '23:59' : s
}

function lerDia(v: string): DiaAgenda {
  // "1 00:00:00-23:59:59"
  const [flag, faixa = ''] = v.split(' ')
  const [ini = '00:00:00', fim = '23:59:59'] = faixa.split('-')
  return { ativo: flag === '1', ini: horaCurta(ini), fim: horaCurta(fim) }
}

function lerAlerta(cfg: Cfg, grupo: string, ch: number): Alerta {
  const p = `${grupo}[${ch}]`
  const acoes: Record<string, boolean> = {}
  const temAcao: Record<string, boolean> = {}
  for (const a of ACOES) {
    const k = `${p}.EventHandler.${a.k}`
    temAcao[a.k] = k in cfg
    acoes[a.k] = bool(cfg[k])
  }
  return { tem: `${p}.Enable` in cfg, enable: bool(cfg[`${p}.Enable`]), acoes, temAcao }
}

function lerMovimento(cfg: Cfg, ch: number): Movimento {
  const base = lerAlerta(cfg, 'MotionDetect', ch)
  const jp = `MotionDetect[${ch}].MotionDetectWindow[0]`
  const sens = cfg[`${jp}.Sensitive`]
  // Agenda: TimeSection[dia][0].
  const agenda: DiaAgenda[] = []
  let temAgenda = false
  for (let d = 0; d < 7; d++) {
    const v = cfg[`MotionDetect[${ch}].EventHandler.TimeSection[${d}][0]`]
    if (v !== undefined) temAgenda = true
    agenda.push(v !== undefined ? lerDia(v) : { ativo: true, ini: '00:00', fim: '23:59' })
  }
  // Grade: Region[0..n], cada linha um bitmask de COLUNAS colunas.
  const grade: boolean[][] = []
  for (let r = 0; ; r++) {
    const v = cfg[`${jp}.Region[${r}]`]
    if (v === undefined) break
    const n = Number(v)
    const linha: boolean[] = []
    for (let c = 0; c < COLUNAS; c++) linha.push((Math.floor(n / 2 ** c) & 1) === 1)
    grade.push(linha)
  }
  return {
    tem: base.tem,
    enable: base.enable,
    sensibilidade: sens !== undefined ? Number(sens) : 60,
    acoes: base.acoes,
    temAcao: base.temAcao,
    agenda,
    temAgenda,
    grade,
    temGrade: grade.length > 0,
  }
}

function lerImagem(cfg: Cfg, ch: number): Imagem {
  const p = `VideoColor[${ch}][0]` // perfil 0 = dia
  const valores: Record<string, number> = {}
  let tem = false
  for (const c of IMG_CAMPOS) {
    const v = cfg[`${p}.${c.k}`]
    if (v !== undefined) {
      tem = true
      valores[c.k] = Number(v)
    } else {
      valores[c.k] = 50
    }
  }
  return { tem, valores }
}

function lerEstado(configs: Record<string, Cfg>, ch: number): Estado {
  return {
    mov: lerMovimento(configs['MotionDetect'] ?? {}, ch),
    img: lerImagem(configs['VideoColor'] ?? {}, ch),
    perda: lerAlerta(configs['LossDetect'] ?? {}, 'LossDetect', ch),
    obstr: lerAlerta(configs['BlindDetect'] ?? {}, 'BlindDetect', ch),
  }
}

// --- diff ---

function difAlerta(m: Cfg, grupo: string, ch: number, a: Alerta, b: Alerta) {
  if (!a.tem) return
  const p = `${grupo}[${ch}]`
  if (a.enable !== b.enable) m[`${p}.Enable`] = sb(b.enable)
  for (const ac of ACOES) {
    if (a.temAcao[ac.k] && a.acoes[ac.k] !== b.acoes[ac.k]) {
      m[`${p}.EventHandler.${ac.k}`] = sb(b.acoes[ac.k])
    }
  }
}

function mudancas(ch: number, o: Estado, e: Estado): Cfg {
  const m: Cfg = {}
  // Movimento
  difAlerta(m, 'MotionDetect', ch, o.mov, e.mov)
  const jp = `MotionDetect[${ch}].MotionDetectWindow[0]`
  if (o.mov.tem && o.mov.sensibilidade !== e.mov.sensibilidade) m[`${jp}.Sensitive`] = String(e.mov.sensibilidade)
  if (o.mov.temAgenda) {
    for (let d = 0; d < 7; d++) {
      const a = o.mov.agenda[d]
      const b = e.mov.agenda[d]
      if (a.ativo !== b.ativo || a.ini !== b.ini || a.fim !== b.fim) {
        m[`MotionDetect[${ch}].EventHandler.TimeSection[${d}][0]`] = `${b.ativo ? 1 : 0} ${b.ini}:00-${b.fim}:00`
      }
    }
  }
  if (o.mov.temGrade) {
    for (let r = 0; r < e.mov.grade.length; r++) {
      if (o.mov.grade[r].some((v, c) => v !== e.mov.grade[r][c])) {
        let n = 0
        for (let c = 0; c < COLUNAS; c++) if (e.mov.grade[r][c]) n += 2 ** c
        m[`${jp}.Region[${r}]`] = String(n)
      }
    }
  }
  // Imagem
  if (o.img.tem) {
    for (const c of IMG_CAMPOS) {
      if (o.img.valores[c.k] !== e.img.valores[c.k]) m[`VideoColor[${ch}][0].${c.k}`] = String(e.img.valores[c.k])
    }
  }
  // Alertas
  difAlerta(m, 'LossDetect', ch, o.perda, e.perda)
  difAlerta(m, 'BlindDetect', ch, o.obstr, e.obstr)
  return m
}

// --- componente ---

export default function ConfigCamera({ gravador: g, canal, onFechar }: { gravador: Gravador; canal: number; onFechar: () => void }) {
  const ch = canal - 1
  const [orig, setOrig] = useState<Estado | null>(null)
  const [est, setEst] = useState<Estado | null>(null)
  const [aba, setAba] = useState<Aba>('camera')
  const [carregando, setCarregando] = useState(true)
  const [salvando, setSalvando] = useState(false)
  const [erro, setErro] = useState('')
  const [ok, setOk] = useState('')
  // Dados da câmera IP (de getCameraAll): usa o que está guardado no cofre; se
  // não houver, lê do gravador. undefined = ainda buscando; null = sem câmera IP.
  const [cam, setCam] = useState<CameraRemota | null | undefined>(undefined)

  useEffect(() => {
    let vivo = true
    const achar = (d?: DetalhesAparelho) => d?.cameras?.find((c) => c.canal === canal) ?? null
    if (g.detalhes) {
      setCam(achar(g.detalhes))
      return
    }
    api
      .detalhesGravador(g.id)
      .then((r) => vivo && setCam(achar(r.detalhes)))
      .catch(() => vivo && setCam(null))
    return () => {
      vivo = false
    }
  }, [g.id, g.detalhes, canal])

  useEffect(() => {
    let vivo = true
    setCarregando(true)
    setErro('')
    api
      .lerConfig(g.id, ['MotionDetect', 'VideoColor', 'LossDetect', 'BlindDetect'])
      .then((r) => {
        if (!vivo) return
        const e = lerEstado(r.configs, ch)
        if (!e.mov.tem && !e.img.tem && !e.perda.tem && !e.obstr.tem) {
          setErro('Este gravador não oferece essas configurações de câmera.')
          return
        }
        setOrig(e)
        setEst(e)
      })
      .catch((x: unknown) => vivo && setErro(x instanceof Error ? x.message : 'falha ao ler'))
      .finally(() => vivo && setCarregando(false))
    return () => {
      vivo = false
    }
  }, [g.id, ch])

  // Arrastar o painel pelo cabeçalho (como a Sobreposição).
  const painel = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState<{ x: number; y: number } | null>(null)
  const arrasto = useRef<{ dx: number; dy: number } | null>(null)
  const aoDescer = (e: React.PointerEvent<HTMLDivElement>) => {
    // Não arrasta se o clique foi num botão (abas, Fechar): deixa o clique passar.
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

  const nome = g.canais.find((c) => c.numero === canal)?.nome || `Câmera ${canal}`

  const estilo = pos ? { left: pos.x, top: pos.y, right: 'auto' as const, bottom: 'auto' as const, margin: 0 } : undefined

  return (
    <div className="config-camera" ref={painel} style={estilo} role="dialog" aria-label={`Configurar ${nome}`}>
      <div className="barra-acoes config-cabeca" onPointerDown={aoDescer} onPointerMove={aoMover} onPointerUp={aoSoltar}>
        <h2>⠿ Configurar {nome}</h2>
        <div className="abas" role="tablist">
          <button type="button" role="tab" aria-selected={aba === 'camera'} onClick={() => setAba('camera')}>
            Câmera
          </button>
          <button type="button" role="tab" aria-selected={aba === 'movimento'} onClick={() => setAba('movimento')}>
            Movimento
          </button>
          <button type="button" role="tab" aria-selected={aba === 'imagem'} onClick={() => setAba('imagem')}>
            Imagem
          </button>
          <button type="button" role="tab" aria-selected={aba === 'alertas'} onClick={() => setAba('alertas')}>
            Alertas
          </button>
        </div>
        <button type="button" className="secundario" onClick={onFechar}>
          Fechar
        </button>
      </div>

      <div className="config-corpo">
        {aba === 'camera' && <AbaCamera cam={cam} nome={nome} g={g} canal={canal} />}
        {aba !== 'camera' && carregando && <p className="fraco">Lendo do gravador…</p>}
        {aba !== 'camera' && erro && <p className="erro">{erro}</p>}
        {est && aba === 'movimento' && <AbaMovimento m={est.mov} mudar={mudar} g={g} canal={canal} />}
        {est && aba === 'imagem' && <AbaImagem img={est.img} mudar={mudar} g={g} canal={canal} />}
        {est && aba === 'alertas' && <AbaAlertas perda={est.perda} obstr={est.obstr} mudar={mudar} />}
      </div>

      {est && aba !== 'camera' && (
        <div className="config-rodape">
          {ok && <span className="sobrepor-ok">{ok}</span>}
          <button type="button" disabled={!temMudanca || salvando} onClick={() => void salvar()}>
            {salvando ? 'Gravando…' : 'Gravar no gravador'}
          </button>
        </div>
      )}
    </div>
  )
}

function LinhaInfo({ rotulo, valor }: { rotulo: string; valor?: string }) {
  if (!valor) return null
  return (
    <div className="info-linha">
      <dt>{rotulo}</dt>
      <dd>{valor}</dd>
    </div>
  )
}

function AbaCamera({ cam, nome, g, canal }: { cam: CameraRemota | null | undefined; nome: string; g: Gravador; canal: number }) {
  return (
    <div className="config-cam">
      <Camera pedido={{ gravador: g.id, canal }} />
      {cam === undefined && <p className="fraco">Lendo os dados da câmera…</p>}
      {cam === null && <p className="fraco">Sem dados de câmera IP para {nome} (pode ser uma câmera local do gravador).</p>}
      {cam && <DadosCamera cam={cam} />}
    </div>
  )
}

// DadosCamera: ficha da câmera IP (de getCameraAll) + atalho para acessá-la.
// Usada no painel (aba Câmera) e na lista de câmeras do Configurar do DVR.
export function DadosCamera({ cam }: { cam: CameraRemota }) {
  return (
    <>
      <dl className="info-grade">
        <LinhaInfo rotulo="Nome" valor={cam.nome} />
        <LinhaInfo rotulo="Endereço (IP)" valor={cam.ip} />
        <LinhaInfo rotulo="Modelo" valor={cam.modelo} />
        <LinhaInfo rotulo="Nº de série" valor={cam.serie} />
        <LinhaInfo rotulo="MAC" valor={cam.mac} />
        <LinhaInfo rotulo="Protocolo" valor={cam.protocolo} />
        <LinhaInfo rotulo="Ligação" valor={cam.poe ? 'PoE (rede interna do gravador)' : 'Rede'} />
        <LinhaInfo rotulo="Situação" valor={cam.habilitada === false ? 'Desabilitada' : 'Habilitada'} />
      </dl>
      {cam.ip ? (
        <div className="config-cam-acesso">
          <a className="botao secundario" href={`http://${cam.ip}`} target="_blank" rel="noreferrer">
            Abrir a câmera no navegador
          </a>
          <p className="fraco">
            {cam.poe
              ? 'Câmera PoE, na rede interna do gravador: o acesso direto pode não abrir deste computador.'
              : `Abre a interface da própria câmera em http://${cam.ip}.`}
          </p>
        </div>
      ) : (
        <p className="fraco">Sem IP para acessar a câmera diretamente.</p>
      )}
    </>
  )
}

function Acoes({ a, onAcao }: { a: Alerta | Movimento; onAcao: (k: string, v: boolean) => void }) {
  return (
    <div className="config-acoes">
      <span className="fraco">Ao detectar:</span>
      {ACOES.filter((ac) => a.temAcao[ac.k]).map((ac) => (
        <label key={ac.k} className="interruptor">
          <input type="checkbox" checked={a.acoes[ac.k]} disabled={!a.enable} onChange={(e) => onAcao(ac.k, e.target.checked)} />
          <span>{ac.r}</span>
        </label>
      ))}
    </div>
  )
}

function AbaMovimento({ m, mudar, g, canal }: { m: Movimento; mudar: (f: (e: Estado) => Estado) => void; g: Gravador; canal: number }) {
  // Pintura da grade por arrasto: pintar.current guarda o valor que se está
  // pintando (marcar/desmarcar) enquanto o botão do mouse está apertado.
  const pintar = useRef<boolean | null>(null)
  useEffect(() => {
    const fim = () => {
      pintar.current = null
    }
    window.addEventListener('pointerup', fim)
    window.addEventListener('pointercancel', fim)
    return () => {
      window.removeEventListener('pointerup', fim)
      window.removeEventListener('pointercancel', fim)
    }
  }, [])
  if (!m.tem) return <p className="fraco">Este gravador não oferece detecção de movimento nesta câmera.</p>
  const setMov = (f: (mm: Movimento) => Movimento) => mudar((e) => ({ ...e, mov: f(e.mov) }))
  const pinta = (r: number, c: number, valor: boolean) =>
    setMov((mm) => ({ ...mm, grade: mm.grade.map((l, rr) => (rr === r ? l.map((v, cc) => (cc === c ? valor : v)) : l)) }))
  const descerCel = (r: number, c: number, e: React.PointerEvent<HTMLButtonElement>) => {
    if (!m.enable) return
    // Solta a captura do ponteiro para o arrasto cruzar as células (toque).
    const alvo = e.currentTarget
    if (typeof alvo.releasePointerCapture === 'function') {
      try {
        alvo.releasePointerCapture(e.pointerId)
      } catch {
        /* não havia captura: tudo bem */
      }
    }
    const valor = !m.grade[r][c]
    pintar.current = valor
    pinta(r, c, valor)
  }
  const entrarCel = (r: number, c: number) => {
    if (pintar.current !== null) pinta(r, c, pintar.current)
  }
  const teclarCel = (r: number, c: number, e: React.KeyboardEvent<HTMLButtonElement>) => {
    if (e.key === ' ' || e.key === 'Enter') {
      e.preventDefault()
      pinta(r, c, !m.grade[r][c])
    }
  }
  return (
    <>
      <label className="interruptor grande">
        <input type="checkbox" checked={m.enable} onChange={(e) => setMov((mm) => ({ ...mm, enable: e.target.checked }))} />
        <span>Detecção de movimento</span>
      </label>

      <label className="config-linha">
        <span>Sensibilidade</span>
        <input type="range" min={0} max={100} value={m.sensibilidade} disabled={!m.enable} aria-label="Sensibilidade"
          onChange={(e) => setMov((mm) => ({ ...mm, sensibilidade: Number(e.target.value) }))} />
        <span className="mono">{m.sensibilidade}</span>
      </label>

      <Acoes a={m} onAcao={(k, v) => setMov((mm) => ({ ...mm, acoes: { ...mm.acoes, [k]: v } }))} />

      {m.temAgenda && (
        <fieldset className="config-agenda" disabled={!m.enable}>
          <legend>Agenda (quando detectar)</legend>
          {m.agenda.map((d, i) => (
            <div key={i} className="config-dia">
              <label className="interruptor">
                <input type="checkbox" checked={d.ativo}
                  onChange={(e) => setMov((mm) => ({ ...mm, agenda: mm.agenda.map((x, j) => (j === i ? { ...x, ativo: e.target.checked } : x)) }))} />
                <span>{DIAS[i]}</span>
              </label>
              <input type="time" value={d.ini} disabled={!d.ativo} aria-label={`${DIAS[i]} início`}
                onChange={(e) => setMov((mm) => ({ ...mm, agenda: mm.agenda.map((x, j) => (j === i ? { ...x, ini: e.target.value } : x)) }))} />
              <span>às</span>
              <input type="time" value={d.fim} disabled={!d.ativo} aria-label={`${DIAS[i]} fim`}
                onChange={(e) => setMov((mm) => ({ ...mm, agenda: mm.agenda.map((x, j) => (j === i ? { ...x, fim: e.target.value } : x)) }))} />
            </div>
          ))}
        </fieldset>
      )}

      {m.temGrade && (
        <div className="config-grade-bloco">
          <div className="config-linha">
            <span>Área de detecção</span>
            <button type="button" className="secundario" disabled={!m.enable}
              onClick={() => setMov((mm) => ({ ...mm, grade: mm.grade.map((l) => l.map(() => true)) }))}>Tudo</button>
            <button type="button" className="secundario" disabled={!m.enable}
              onClick={() => setMov((mm) => ({ ...mm, grade: mm.grade.map((l) => l.map(() => false)) }))}>Nada</button>
          </div>
          <Camera pedido={{ gravador: g.id, canal }}>
            <div className={`config-grade sobre-video${m.enable ? '' : ' desligada'}`} role="group" aria-label="Área de detecção de movimento">
              {m.grade.map((linha, r) => (
                <div key={r} className="config-grade-linha">
                  {linha.map((cel, c) => (
                    <button key={c} type="button" className={cel ? 'cel on' : 'cel'} disabled={!m.enable}
                      aria-label={`linha ${r + 1} coluna ${c + 1}`} aria-pressed={cel}
                      onPointerDown={(e) => descerCel(r, c, e)}
                      onPointerEnter={() => entrarCel(r, c)}
                      onKeyDown={(e) => teclarCel(r, c, e)} />
                  ))}
                </div>
              ))}
            </div>
          </Camera>
          <p className="fraco">Clique ou arraste sobre a imagem para marcar onde o movimento é vigiado (marcado = vigiado).</p>
        </div>
      )}
    </>
  )
}

// filtroPreview aproxima, no navegador, o efeito dos ajustes de imagem (que só
// vão ao gravador ao gravar), para a prévia mudar enquanto se arrastam os
// controles. 50 = neutro. Gama não tem equivalente em CSS; fica de fora.
function filtroPreview(v: Record<string, number>): string {
  return [
    `brightness(${(0.5 + v.Brightness / 100).toFixed(2)})`,
    `contrast(${(0.5 + v.Contrast / 100).toFixed(2)})`,
    `saturate(${(v.Saturation / 50).toFixed(2)})`,
    `hue-rotate(${Math.round((v.Hue - 50) * 1.8)}deg)`,
  ].join(' ')
}

function AbaImagem({ img, mudar, g, canal }: { img: Imagem; mudar: (f: (e: Estado) => Estado) => void; g: Gravador; canal: number }) {
  if (!img.tem) return <p className="fraco">Este gravador não oferece ajuste de imagem nesta câmera.</p>
  const estiloPreview = { ['--filtro-video']: filtroPreview(img.valores) } as React.CSSProperties
  return (
    <>
      <div className="config-cam-preview" style={estiloPreview}>
        <Camera pedido={{ gravador: g.id, canal }} />
      </div>
      {IMG_CAMPOS.map((c) => (
        <label key={c.k} className="config-linha">
          <span>{c.r}</span>
          <input type="range" min={0} max={100} value={img.valores[c.k]} aria-label={c.r}
            onChange={(e) => mudar((st) => ({ ...st, img: { ...st.img, valores: { ...st.img.valores, [c.k]: Number(e.target.value) } } }))} />
          <span className="mono">{img.valores[c.k]}</span>
        </label>
      ))}
      <p className="fraco">Ajusta o perfil de dia da câmera. A prévia é uma aproximação; o valor real é aplicado ao gravar.</p>
    </>
  )
}

function AbaAlertas({ perda, obstr, mudar }: { perda: Alerta; obstr: Alerta; mudar: (f: (e: Estado) => Estado) => void }) {
  const bloco = (titulo: string, a: Alerta, campo: 'perda' | 'obstr') =>
    a.tem && (
      <fieldset className="config-alerta">
        <legend>{titulo}</legend>
        <label className="interruptor">
          <input type="checkbox" checked={a.enable} onChange={(e) => mudar((st) => ({ ...st, [campo]: { ...st[campo], enable: e.target.checked } }))} />
          <span>Ativar</span>
        </label>
        <Acoes a={a} onAcao={(k, v) => mudar((st) => ({ ...st, [campo]: { ...st[campo], acoes: { ...st[campo].acoes, [k]: v } } }))} />
      </fieldset>
    )
  if (!perda.tem && !obstr.tem) return <p className="fraco">Este gravador não oferece alertas de vídeo nesta câmera.</p>
  return (
    <>
      {bloco('Perda de vídeo', perda, 'perda')}
      {bloco('Câmera obstruída', obstr, 'obstr')}
    </>
  )
}
