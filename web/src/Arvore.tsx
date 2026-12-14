// Lista lateral de gravadores (recolhidos) e câmeras, usada no Ao vivo e
// em Gravações.
import { useState } from 'react'
import type * as api from './api'
import type { Gravador } from './api'

export interface Escolha {
  gravador: string
  canal: number
}

export const mesma = (a: Escolha, b: Escolha) => a.gravador === b.gravador && a.canal === b.canal

export function Arvore({
  gravadores,
  situacao: sit,
  escolhas,
  alternar,
  todas,
  limpar,
  rotuloEscolhidas = 'no mosaico',
}: {
  gravadores: Gravador[]
  situacao: Record<string, api.Situacao> | null
  escolhas: Escolha[]
  alternar: (e: Escolha) => void
  todas?: (g: Gravador) => void
  limpar: () => void
  rotuloEscolhidas?: string
}) {
  const [expandidos, setExpandidos] = useState<Set<string>>(() => new Set())
  const expandir = (id: string) =>
    setExpandidos((x) => {
      const n = new Set(x)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  return (
    <aside className="cartao lateral" aria-label="Gravadores e câmeras">
      <div className="lateral-topo">
        <h2>Gravadores</h2>
        {escolhas.length > 0 && (
          <button type="button" className="secundario pequeno" onClick={limpar}>
            Limpar
          </button>
        )}
      </div>
      {gravadores.map((gr) => {
        const st = sit?.[gr.id]
        const aberto = expandidos.has(gr.id)
        const n = escolhas.filter((e) => e.gravador === gr.id).length
        return (
          <div key={gr.id} className={`arvore-gravador${aberto ? ' aberto' : ''}`}>
            <div className="arvore-topo">
              <button type="button" className="arvore-expandir" aria-expanded={aberto} aria-controls={`canais-${gr.id}`} onClick={() => expandir(gr.id)}>
                <span className="seta" aria-hidden="true">
                  ›
                </span>
                <span className={`ponto ${st ? (st.online ? 'no-ar' : 'fora') : ''}`} title={st ? (st.online ? 'No ar' : 'Fora do ar') : 'Conferindo'} />
                <span className="arvore-nome">
                  <strong>{gr.nome}</strong>
                  <span className="fraco mono">
                    {gr.endereco} · {n > 0 ? `${n}/${gr.canais.length} ${rotuloEscolhidas}` : `${gr.canais.length} ${gr.canais.length === 1 ? 'câmera' : 'câmeras'}`}
                  </span>
                </span>
              </button>
              {todas && (
                <button type="button" className="secundario pequeno" onClick={() => todas(gr)} aria-label={`Todas as câmeras de ${gr.nome}`}>
                  Todas
                </button>
              )}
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
  )
}
