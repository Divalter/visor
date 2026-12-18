// Lista lateral de gravadores (recolhidos) e câmeras, usada no Ao vivo e
// em Gravações.
import { useState } from 'react'
import type * as api from './api'
import { capacidadesCanal, type Gravador } from './api'
import { Tecnologias } from './Tecnologias'

export interface Escolha {
  gravador: string
  canal: number
}

export const mesma = (a: Escolha, b: Escolha) => a.gravador === b.gravador && a.canal === b.canal

// sem tira acentos e caixa, para a busca não depender deles ("portao" acha
// "Portão").
const sem = (s: string) =>
  s
    .toLowerCase()
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')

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
  const [busca, setBusca] = useState('')
  const q = sem(busca.trim())
  const nomeCanal = (c: api.Canal) => c.nome || `Câmera ${c.numero}`
  // Para cada gravador: se ele bate pelo nome/IP, ou quais câmeras batem.
  const visao = gravadores
    .map((gr) => {
      const nomeBate = q === '' || sem(gr.nome).includes(q) || sem(gr.endereco).includes(q)
      const canais = nomeBate ? gr.canais : gr.canais.filter((c) => sem(nomeCanal(c)).includes(q) || String(c.numero).padStart(2, '0').includes(q))
      return { gr, nomeBate, canais }
    })
    .filter((v) => q === '' || v.nomeBate || v.canais.length > 0)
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
      <input
        type="search"
        className="lateral-busca"
        placeholder="Filtrar por gravador ou câmera"
        aria-label="Filtrar gravadores e câmeras"
        value={busca}
        onChange={(e) => setBusca(e.target.value)}
      />
      {q !== '' && visao.length === 0 && <p className="vazio pequeno">Nada encontrado para “{busca.trim()}”.</p>}
      {visao.map(({ gr, nomeBate, canais }) => {
        const st = sit?.[gr.id]
        // Ao buscar, abre sozinho quem casou por câmera, para mostrar o porquê.
        const aberto = expandidos.has(gr.id) || (q !== '' && !nomeBate && canais.length > 0)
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
                {canais.map((c) => {
                  const e = { gravador: gr.id, canal: c.numero }
                  const no = escolhas.some((x) => mesma(x, e))
                  return (
                    <li key={c.numero}>
                      <button type="button" className={`canal${no ? ' escolhido' : ''}`} aria-pressed={no} onClick={() => alternar(e)}>
                        <span className="canal-nome">
                          {String(c.numero).padStart(2, '0')} · {nomeCanal(c)}
                        </span>
                        <Tecnologias cap={capacidadesCanal(gr, c.numero)} />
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
