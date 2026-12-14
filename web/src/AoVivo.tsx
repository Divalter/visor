// Ao vivo com câmeras de vários gravadores: lista de gravadores e câmeras
// ao lado, mosaico (1, 4, 9, 16 ou destaque 1+5) e foto do mosaico.
import { useEffect, useMemo, useState } from 'react'
import * as api from './api'
import type { EstadoTela, Gravador } from './api'
import { Camera, CameraFoco, useAcao } from './Gravadores'
import { useSituacao } from './situacao'

interface Escolha {
  gravador: string
  canal: number
}

type Layout = '1' | '4' | '9' | '16' | 'destaque'
const LAYOUTS: [Layout, string, number][] = [
  ['1', '1', 1],
  ['4', '2×2', 4],
  ['9', '3×3', 9],
  ['16', '4×4', 16],
  ['destaque', 'Destaque 1+5', 6],
]

const GUARDADO = 'visor.mosaico'

function lerGuardado(): { escolhas: Escolha[]; layout: Layout } {
  try {
    const x = JSON.parse(localStorage.getItem(GUARDADO) ?? localStorage.getItem('davlivre.mosaico') ?? '') // nome antigo (ADR 0010) as { escolhas: Escolha[]; layout: Layout }
    if (Array.isArray(x.escolhas)) return x
  } catch {
    // nada guardado
  }
  return { escolhas: [], layout: '4' }
}

const mesma = (a: Escolha, b: Escolha) => a.gravador === b.gravador && a.canal === b.canal

export default function AoVivo({ estado }: { estado: EstadoTela }) {
  const gravadores = estado.gravadores
  const [{ escolhas: guardadas, layout }, setGuardado] = useState(lerGuardado)
  const [pagina, setPagina] = useState(0)
  const [foco, setFoco] = useState<Escolha | null>(null)
  const [aviso, setAviso] = useState('')
  const [expandidos, setExpandidos] = useState<Set<string>>(() => new Set())
  const expandir = (id: string) =>
    setExpandidos((x) => {
      const n = new Set(x)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  const [erro, ocupado, rodar] = useAcao()
  const sit = useSituacao(gravadores.map((g) => g.id).join(','))

  // Só o que ainda existe no cofre.
  const escolhas = useMemo(
    () => guardadas.filter((e) => gravadores.some((g) => g.id === e.gravador && g.canais.some((c) => c.numero === e.canal))),
    [guardadas, gravadores],
  )
  const mudar = (es: Escolha[], l: Layout = layout) => {
    setGuardado({ escolhas: es, layout: l })
    try {
      localStorage.setItem(GUARDADO, JSON.stringify({ escolhas: es, layout: l }))
    } catch {
      // sem armazenamento: só não lembra
    }
  }
  const porTela = LAYOUTS.find((x) => x[0] === layout)?.[2] ?? 4
  const paginas = Math.max(1, Math.ceil(escolhas.length / porTela))
  const pag = Math.min(pagina, paginas - 1)
  const visiveis = escolhas.slice(pag * porTela, pag * porTela + porTela)
  useEffect(() => setPagina((p) => Math.min(p, paginas - 1)), [paginas])

  const g = (id: string) => gravadores.find((x) => x.id === id)
  const nomeCamera = (e: Escolha) => {
    const gr = g(e.gravador)
    return `${gr?.canais.find((c) => c.numero === e.canal)?.nome || `Câmera ${e.canal}`}`
  }
  const alternar = (e: Escolha) => mudar(escolhas.some((x) => mesma(x, e)) ? escolhas.filter((x) => !mesma(x, e)) : [...escolhas, e])
  const todasDe = (gr: Gravador) => {
    const novas = gr.canais.map((c) => ({ gravador: gr.id, canal: c.numero })).filter((e) => !escolhas.some((x) => mesma(x, e)))
    mudar([...escolhas, ...novas])
  }

  if (gravadores.length === 0) return <p className="vazio">Cadastre um gravador na aba Gravadores para ver as câmeras aqui.</p>

  const focado = foco && g(foco.gravador)
  if (foco && focado)
    return (
      <CameraFoco
        gravador={focado}
        canal={foco.canal}
        gravando={estado.gravacoes.find((x) => !x.terminada && x.gravador === foco.gravador && x.canal === foco.canal)}
        voltar={() => setFoco(null)}
      />
    )

  const capturar = () =>
    void rodar(async () => {
      setAviso('')
      const comFoto = visiveis.filter((e) => !g(e.gravador)?.semCgi)
      if (comFoto.length === 0) throw new Error('Nenhuma câmera do mosaico tira foto (gravadores só de vídeo).')
      const r = await api.salvarFotos(comFoto)
      const n = r.salvas?.length ?? 0
      setAviso(
        (n > 0 ? `${n} ${n === 1 ? 'foto salva' : 'fotos salvas'} em ${r.pasta}.` : 'Nenhuma foto salva.') +
          (r.erros?.length ? ` Problemas: ${r.erros.join('; ')}` : ''),
      )
    })

  return (
    <div className="aovivo">
      <aside className="cartao lateral" aria-label="Gravadores e câmeras">
        <div className="lateral-topo">
          <h2>Gravadores</h2>
          {escolhas.length > 0 && (
            <button type="button" className="secundario pequeno" onClick={() => mudar([])}>
              Limpar
            </button>
          )}
        </div>
        {gravadores.map((gr) => {
          const st = sit?.[gr.id]
          const aberto = expandidos.has(gr.id)
          const noMosaico = escolhas.filter((e) => e.gravador === gr.id).length
          return (
            <div key={gr.id} className={`arvore-gravador${aberto ? ' aberto' : ''}`}>
              <div className="arvore-topo">
                <button
                  type="button"
                  className="arvore-expandir"
                  aria-expanded={aberto}
                  aria-controls={`canais-${gr.id}`}
                  onClick={() => expandir(gr.id)}
                >
                  <span className="seta" aria-hidden="true">
                    ›
                  </span>
                  <span className={`ponto ${st ? (st.online ? 'no-ar' : 'fora') : ''}`} title={st ? (st.online ? 'No ar' : 'Fora do ar') : 'Conferindo'} />
                  <span className="arvore-nome">
                    <strong>{gr.nome}</strong>
                    <span className="fraco mono">
                      {gr.endereco} · {noMosaico > 0 ? `${noMosaico}/${gr.canais.length} no mosaico` : `${gr.canais.length} câmeras`}
                    </span>
                  </span>
                </button>
                <button type="button" className="secundario pequeno" onClick={() => todasDe(gr)} aria-label={`Todas as câmeras de ${gr.nome}`}>
                  Todas
                </button>
              </div>
              {aberto && (
              <ul className="arvore-canais" id={`canais-${gr.id}`}>
                {gr.canais.map((c) => {
                  const e = { gravador: gr.id, canal: c.numero }
                  const no = escolhas.some((x) => mesma(x, e))
                  return (
                    <li key={c.numero}>
                      <button type="button" className={`canal${no ? ' escolhido' : ''}`} aria-pressed={no} onClick={() => alternar(e)}>
                        {String(c.numero).padStart(2, '0')} · {c.nome || `Câmera ${c.numero}`}
                      </button>
                    </li>
                  )
                })}
              </ul>
              )}
            </div>
          )
        })}
      </aside>

      <section className="aovivo-centro">
        <div className="barra-acoes">
          <div className="chips" role="group" aria-label="Layout do mosaico">
            {LAYOUTS.map(([k, rotulo]) => (
              <button key={k} type="button" className={`chip${layout === k ? ' ativo' : ''}`} aria-pressed={layout === k} onClick={() => mudar(escolhas, k)}>
                {rotulo}
              </button>
            ))}
          </div>
          {paginas > 1 && (
            <span className="paginas">
              <button type="button" className="secundario pequeno" disabled={pag === 0} onClick={() => setPagina(pag - 1)} aria-label="Página anterior">
                ‹
              </button>
              {pag + 1}/{paginas}
              <button type="button" className="secundario pequeno" disabled={pag >= paginas - 1} onClick={() => setPagina(pag + 1)} aria-label="Próxima página">
                ›
              </button>
            </span>
          )}
          <button type="button" className="secundario" disabled={ocupado || visiveis.length === 0} onClick={capturar}>
            {ocupado ? 'Salvando fotos…' : 'Foto do mosaico'}
          </button>
        </div>
        {erro && <p className="erro">{erro}</p>}
        {aviso && <p className="aviso">{aviso}</p>}
        {visiveis.length === 0 ? (
          <p className="vazio">Escolha câmeras na lista ao lado (ou “Todas” de um gravador) para montar o mosaico.</p>
        ) : (
          <div className={`mosaico ${layout === 'destaque' ? 'destaque' : `m${Math.sqrt(Number(layout))}`}`}>
            {visiveis.map((e, i) => (
              <button
                key={`${e.gravador}-${e.canal}`}
                type="button"
                className="quadro"
                onClick={() => setFoco(e)}
                aria-label={`Abrir ${nomeCamera(e)} (${g(e.gravador)?.nome})`}
              >
                <Camera pedido={{ gravador: e.gravador, canal: e.canal, extra: !(layout === '1' || (layout === 'destaque' && i === 0)) }} />
                <span className="rotulo">
                  {nomeCamera(e)} · <span className="fraco-escuro">{g(e.gravador)?.nome}</span>
                </span>
              </button>
            ))}
          </div>
        )}
      </section>
    </div>
  )
}
