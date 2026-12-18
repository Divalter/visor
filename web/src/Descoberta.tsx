// Tela de gravadores: cadastrados e achados na rede numa só grade, filtro e
// busca, painel lateral com o escolhido e cadastro num modal.
import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import * as api from './api'
import type { Cadastro, EstadoTela, Gravador } from './api'
import { FormGravador, TrocarSenha, useAcao } from './Gravadores'
import { duracao } from './formato'
import { IconeAjuste, IconeBusca, IconeCadeado, IconeExportar, IconeGravador, IconeHistorico, IconeImportar, IconeMais, IconeNovo, IconePlay, IconeRadar } from './icones'
import { useSituacao } from './situacao'

export type AbaPainel = 'aovivo' | 'gravacoes' | 'alertas' | 'config' | 'info'

type Filtro = 'todos' | 'no-ar' | 'novos' | 'fora'
type Escolhido = { tipo: 'gravador'; id: string } | { tipo: 'novo'; ip: string }

const REDES_GUARDADAS = 'visor.redes'

function lerRedesGuardadas(): string {
  try {
    return localStorage.getItem(REDES_GUARDADAS) ?? localStorage.getItem('davlivre.redes') ?? '' // nome antigo (ADR 0010)
  } catch {
    return ''
  }
}

// Modal acessível: fundo desfocado, Esc fecha, foco no primeiro campo.
export function Modal({ titulo, fechar, children }: { titulo: string; fechar: () => void; children: ReactNode }) {
  const caixa = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const antes = document.activeElement as HTMLElement | null
    caixa.current?.querySelector<HTMLElement>('input, select, textarea, button')?.focus()
    const tecla = (e: KeyboardEvent) => e.key === 'Escape' && fechar()
    document.addEventListener('keydown', tecla)
    return () => {
      document.removeEventListener('keydown', tecla)
      antes?.focus()
    }
  }, [fechar])
  return (
    <div className="modal-fundo" onMouseDown={(e) => e.target === e.currentTarget && fechar()}>
      <div ref={caixa} className="modal vidro" role="dialog" aria-modal="true" aria-label={titulo}>
        {children}
      </div>
    </div>
  )
}

function Selo({ situacao: st, novo }: { situacao?: api.Situacao; novo?: boolean }) {
  if (novo) return <span className="selo aviso-selo">Novo</span>
  if (!st) return <span className="selo">Conferindo…</span>
  return st.online ? (
    <span className="selo ok" title={`Respondeu em ${st.ms} ms`}>
      No ar
    </span>
  ) : (
    <span className="selo erro">Fora do ar</span>
  )
}

const nomeAchado = (a: api.AchadoVarredura) => a.nome || a.modelo || a.realm || `Aparelho em ${a.ip}`

export default function Descoberta({ estado, abrir }: { estado: EstadoTela; abrir: (id: string, aba: AbaPainel) => void }) {
  const gravadores = estado.gravadores
  const [filtro, setFiltro] = useState<Filtro>('todos')
  const [busca, setBusca] = useState('')
  const [escolhido, setEscolhido] = useState<Escolhido | null>(null)
  const [modal, setModal] = useState<{ gravador?: Gravador; inicial?: Partial<Cadastro> } | null>(null)
  const [varrendo, setVarrendo] = useState(false) // painel de busca aberto
  const [importando, setImportando] = useState(false)
  const [achados, setAchados] = useState<api.AchadoVarredura[]>([])
  const [erro, , rodar] = useAcao()
  const sit = useSituacao(gravadores.map((g) => g.id).join(','), !modal)

  const enderecos = new Set(gravadores.map((g) => g.endereco))
  const novos = achados.filter((a) => !enderecos.has(a.ip))
  const noAr = gravadores.filter((g) => sit?.[g.id]?.online).length
  const fora = sit ? gravadores.filter((g) => sit[g.id] && !sit[g.id].online).length : 0
  const termo = busca.trim().toLowerCase()
  const bate = (...xs: (string | undefined)[]) => !termo || xs.some((x) => x?.toLowerCase().includes(termo))
  const listaG = gravadores.filter((g) => {
    if (filtro === 'novos') return false
    if (filtro === 'no-ar' && !sit?.[g.id]?.online) return false
    if (filtro === 'fora' && !(sit?.[g.id] && !sit[g.id].online)) return false
    return bate(g.nome, g.endereco, g.modelo)
  })
  const listaN = filtro === 'todos' || filtro === 'novos' ? novos.filter((a) => bate(a.nome, a.ip, a.modelo, a.realm)) : []

  const gEsc = escolhido?.tipo === 'gravador' ? gravadores.find((g) => g.id === escolhido.id) : undefined
  const nEsc = escolhido?.tipo === 'novo' ? novos.find((a) => a.ip === escolhido.ip) : undefined
  const cadastrarNovo = (a: api.AchadoVarredura) =>
    setModal({ inicial: { endereco: a.ip, nome: a.nome || a.modelo || '' } })

  const chips: [Filtro, string][] = [
    ['todos', `Todos (${gravadores.length + novos.length})`],
    ['no-ar', `No ar (${noAr})`],
    ['novos', `Novos na rede (${novos.length})`],
    ['fora', `Fora do ar (${fora})`],
  ]

  return (
    <div className="descoberta">
      <section className="cartao vidro cabeca" aria-labelledby="titulo-descoberta">
        <div className="barra-cofre" role="group" aria-label="Cofre">
          <span className="barra-cofre-estado">
            <IconeCadeado tamanho={16} /> Cofre aberto <span className="fraco">· cadastros cifrados neste computador</span>
          </span>
          <span className="barra-cofre-acoes">
            <TrocarSenha />
            <button type="button" className="secundario pequeno" onClick={() => void rodar(api.fecharCofre)}>
              Trancar o cofre
            </button>
          </span>
        </div>
        {erro && <p className="erro">{erro}</p>}
        <div className="cabeca-topo">
          <div>
            <h2 id="titulo-descoberta" className="titulo-grande">
              Gravadores
            </h2>
            <p className="fraco">
              {gravadores.length} {gravadores.length === 1 ? 'cadastrado' : 'cadastrados'} · {noAr} no ar
              {novos.length > 0 && ` · ${novos.length} ${novos.length === 1 ? 'novo' : 'novos'} na rede`} · situação conferida a
              cada 30 s, sem login
            </p>
          </div>
          <div className="acoes">
            <button type="button" className="secundario com-icone" onClick={() => setModal({})}>
              <IconeMais /> Cadastrar por IP
            </button>
            <button type="button" className="secundario com-icone" onClick={() => setImportando(true)}>
              <IconeImportar /> Importar / exportar
            </button>
            <button type="button" className="com-icone" aria-expanded={varrendo} onClick={() => setVarrendo(!varrendo)}>
              <IconeRadar /> Buscar na rede
            </button>
          </div>
        </div>
        {varrendo && <PainelBusca aoAchar={setAchados} />}
        <div className="cabeca-filtros">
          <div className="chips" role="group" aria-label="Filtrar gravadores">
            {chips.map(([k, r]) => (
              <button key={k} type="button" className={`chip${filtro === k ? ' ativo' : ''}`} aria-pressed={filtro === k} onClick={() => setFiltro(k)}>
                {r}
              </button>
            ))}
          </div>
          <label className="busca-pilula">
            <IconeBusca />
            <input
              type="search"
              aria-label="Procurar gravador"
              placeholder="Filtrar por nome, IP ou modelo…"
              value={busca}
              onChange={(e) => setBusca(e.target.value)}
            />
          </label>
        </div>
      </section>

      <div className="descoberta-corpo">
        <section className="grade-gravadores" aria-label="Gravadores">
          {listaG.map((g) => (
            <article
              key={g.id}
              className={`cartao vidro dispositivo${gEsc?.id === g.id ? ' escolhido' : ''}`}
              aria-label={g.nome}
              aria-current={gEsc?.id === g.id}
              tabIndex={0}
              onClick={() => setEscolhido({ tipo: 'gravador', id: g.id })}
              onDoubleClick={() => abrir(g.id, 'aovivo')}
              onKeyDown={(e) => e.key === 'Enter' && e.target === e.currentTarget && setEscolhido({ tipo: 'gravador', id: g.id })}
            >
              <header className="dispositivo-topo">
                <span className="dispositivo-icone">
                  <IconeGravador tamanho={22} />
                </span>
                <div className="dispositivo-nome">
                  <strong>{g.nome}</strong>
                  <span className="fraco mono">
                    {g.endereco}:{g.semCgi ? g.portaRtsp : g.portaHttp}
                  </span>
                </div>
                <Selo situacao={sit?.[g.id]} />
              </header>
              <p className="fraco">
                {g.canais.length} {g.canais.length === 1 ? 'câmera' : 'câmeras'}
                {g.modelo && ` · ${g.modelo}`}
                {g.semCgi && ' · só vídeo'}
                {api.ehONVIF(g) && ' · ONVIF'}
              </p>
              <footer className="dispositivo-pe">
                <span className="fraco mono">usuário {g.usuario}</span>
                <button
                  type="button"
                  className="secundario pequeno"
                  onClick={(e) => {
                    e.stopPropagation()
                    abrir(g.id, 'aovivo')
                  }}
                >
                  Abrir
                </button>
              </footer>
            </article>
          ))}
          {listaN.map((a) => (
            <article
              key={a.ip}
              className={`cartao vidro dispositivo novo${nEsc?.ip === a.ip ? ' escolhido' : ''}`}
              aria-label={nomeAchado(a)}
              aria-current={nEsc?.ip === a.ip}
              tabIndex={0}
              onClick={() => setEscolhido({ tipo: 'novo', ip: a.ip })}
              onKeyDown={(e) => e.key === 'Enter' && e.target === e.currentTarget && setEscolhido({ tipo: 'novo', ip: a.ip })}
            >
              <header className="dispositivo-topo">
                <span className="dispositivo-icone">
                  <IconeNovo tamanho={22} />
                </span>
                <div className="dispositivo-nome">
                  <strong>{nomeAchado(a)}</strong>
                  <span className="fraco mono">{a.ip}</span>
                </div>
                <Selo novo />
              </header>
              <p className="fraco">
                {a.portas?.length ? `Portas ${a.portas.join(', ')}` : 'Respondeu ao ONVIF'}
                {a.enderecos?.length && a.portas?.length ? ' · ONVIF' : ''}
              </p>
              <footer className="dispositivo-pe">
                <span className="fraco mono">{a.realm ?? [a.fabricante, a.modelo].filter(Boolean).join(' ')}</span>
                <button
                  type="button"
                  className="pequeno"
                  onClick={(e) => {
                    e.stopPropagation()
                    cadastrarNovo(a)
                  }}
                >
                  Cadastrar
                </button>
              </footer>
            </article>
          ))}
          {listaG.length + listaN.length === 0 && (
            <div className="cartao vidro vazio-grande">
              <IconeBusca tamanho={28} />
              <strong>{gravadores.length + novos.length === 0 ? 'Nenhum gravador ainda' : 'Nenhum gravador com esse filtro'}</strong>
              <p className="fraco">
                {gravadores.length + novos.length === 0
                  ? 'Cadastre pelo IP, ou use “Buscar na rede” para achar os gravadores.'
                  : 'Limpe a busca ou escolha outro filtro.'}
              </p>
            </div>
          )}
        </section>

        <aside className="cartao vidro inspetor" aria-label="Detalhes do gravador">
          {gEsc ? (
            <Inspetor
              gravador={gEsc}
              situacao={sit?.[gEsc.id]}
              abrir={(aba) => abrir(gEsc.id, aba)}
              editar={() => setModal({ gravador: gEsc })}
              excluir={() => {
                if (window.confirm(`Tirar "${gEsc.nome}" do cofre?`)) void rodar(() => api.excluirGravador(gEsc.id)).then(() => setEscolhido(null))
              }}
            />
          ) : nEsc ? (
            <InspetorNovo achado={nEsc} cadastrar={() => cadastrarNovo(nEsc)} />
          ) : (
            <div className="inspetor-vazio">
              <IconeGravador tamanho={28} />
              <strong>Escolha um gravador</strong>
              <p className="fraco">Clique num cartão para ver os detalhes. Dois cliques abrem as câmeras.</p>
            </div>
          )}
        </aside>
      </div>

      {modal && (
        <Modal titulo={modal.gravador ? `Editar ${modal.gravador.nome}` : 'Cadastrar gravador'} fechar={() => setModal(null)}>
          <FormGravador gravador={modal.gravador} inicial={modal.inicial} fechar={() => setModal(null)} classe="modal-corpo" />
        </Modal>
      )}
      {importando && (
        <Modal titulo="Importar e exportar gravadores" fechar={() => setImportando(false)}>
          <PainelImportar fechar={() => setImportando(false)} gravadores={estado.gravadores} />
        </Modal>
      )}
    </div>
  )
}

type ItemSelecao = { chave: string; nome: string; endereco: string }

// ListaSelecao: caixas de marcar com "Selecionar todos", para escolher quais
// gravadores importar ou exportar.
function ListaSelecao({ itens, sel, mudar }: { itens: ItemSelecao[]; sel: Set<string>; mudar: (s: Set<string>) => void }) {
  const todos = itens.length > 0 && itens.every((i) => sel.has(i.chave))
  const alternar = (chave: string) => {
    const n = new Set(sel)
    if (n.has(chave)) n.delete(chave)
    else n.add(chave)
    mudar(n)
  }
  return (
    <div className="lista-selecao">
      <label className="item-selecao cabeca">
        <input type="checkbox" checked={todos} onChange={(e) => mudar(e.target.checked ? new Set(itens.map((i) => i.chave)) : new Set())} />
        <span>
          <strong>Selecionar todos</strong> <span className="fraco">({sel.size}/{itens.length})</span>
        </span>
      </label>
      <ul>
        {itens.map((i) => (
          <li key={i.chave}>
            <label className="item-selecao">
              <input type="checkbox" checked={sel.has(i.chave)} onChange={() => alternar(i.chave)} />
              <span>
                {i.nome || '(sem nome)'} <span className="fraco">· {i.endereco}</span>
              </span>
            </label>
          </li>
        ))}
      </ul>
    </div>
  )
}

// PainelImportar lê um arquivo JSON com a lista de gravadores e importa em
// lote (escolhendo quais), e exporta os selecionados num arquivo cifrado.
export function PainelImportar({ fechar, gravadores }: { fechar: () => void; gravadores: Gravador[] }) {
  const [erro, setErro] = useState('')
  const [prog, setProg] = useState<api.Importacao | null>(null)
  const [enviando, setEnviando] = useState(false)
  const [modo, setModo] = useState<'menu' | 'exportar' | 'cifrado' | 'selecionar'>('menu')
  const [cifrado, setCifrado] = useState<api.ListaCifrada | null>(null)
  const [plainList, setPlainList] = useState<api.GravadorImport[] | null>(null)
  const [itens, setItens] = useState<ItemSelecao[]>([])
  const [sel, setSel] = useState<Set<string>>(new Set())
  const [senha, setSenha] = useState('')
  const [repetir, setRepetir] = useState('')
  const rodando = prog?.rodando ?? false

  useEffect(() => {
    if (!rodando) return
    const t = setInterval(() => {
      void api.importacao().then(setProg).catch(() => {})
    }, 1000)
    return () => clearInterval(t)
  }, [rodando])

  const voltar = () => {
    setModo('menu')
    setCifrado(null)
    setPlainList(null)
    setItens([])
    setSel(new Set())
    setSenha('')
    setRepetir('')
    setErro('')
  }

  const escolher = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const arq = e.target.files?.[0]
    e.target.value = ''
    if (!arq) return
    setErro('')
    setEnviando(true)
    try {
      const texto = await arq.text()
      const dados = JSON.parse(texto) as { formato?: string; gravadores?: api.GravadorImport[] }
      if (dados.formato === 'visor-lista-cifrada') {
        setCifrado(dados as unknown as api.ListaCifrada)
        setModo('cifrado')
        return
      }
      const lista = dados.gravadores
      if (!Array.isArray(lista) || lista.length === 0) throw new Error('O arquivo não tem a lista "gravadores".')
      setPlainList(lista)
      const its = lista.map((grav, i) => ({ chave: String(i), nome: grav.nome, endereco: grav.endereco }))
      setItens(its)
      setSel(new Set(its.map((i) => i.chave)))
      setModo('selecionar')
    } catch (err) {
      setErro(err instanceof SyntaxError ? 'O arquivo não é um JSON válido.' : (err as Error).message)
    } finally {
      setEnviando(false)
    }
  }

  // Decifra e mostra a lista (sem senha) para escolher quais importar.
  const abrirCifrado = async () => {
    if (!cifrado) return
    setErro('')
    setEnviando(true)
    try {
      const r = await api.previaImportacao(cifrado, senha)
      if (r.gravadores.length === 0) throw new Error('O arquivo não tem gravadores.')
      const its = r.gravadores.map((grav, i) => ({ chave: String(i), nome: grav.nome, endereco: grav.endereco }))
      setItens(its)
      setSel(new Set(its.map((i) => i.chave)))
      setModo('selecionar')
    } catch (err) {
      setErro((err as Error).message)
    } finally {
      setEnviando(false)
    }
  }

  // Importa só os índices marcados (lista em claro ou arquivo cifrado).
  const confirmarImport = async () => {
    const indices = itens.map((_, n) => n).filter((n) => sel.has(String(n)))
    if (indices.length === 0) {
      setErro('Selecione ao menos um gravador.')
      return
    }
    setErro('')
    setEnviando(true)
    try {
      if (cifrado) setProg(await api.importarCifrado(cifrado, senha, indices))
      else if (plainList) setProg(await api.importar(indices.map((n) => plainList[n])))
    } catch (err) {
      setErro((err as Error).message)
    } finally {
      setEnviando(false)
    }
  }

  const abrirExportar = () => {
    setItens(gravadores.map((grav) => ({ chave: grav.id, nome: grav.nome, endereco: grav.endereco })))
    setSel(new Set(gravadores.map((grav) => grav.id)))
    setModo('exportar')
  }

  const exportar = async () => {
    setErro('')
    if (sel.size === 0) {
      setErro('Selecione ao menos um gravador para exportar.')
      return
    }
    if (senha.length < 10) {
      setErro('A senha precisa ter pelo menos 10 caracteres.')
      return
    }
    if (senha !== repetir) {
      setErro('As senhas não são iguais.')
      return
    }
    setEnviando(true)
    try {
      const env = await api.exportarGravadores(senha, [...sel])
      const blob = new Blob([JSON.stringify(env, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      const dia = new Date().toISOString().slice(0, 10)
      a.href = url
      a.download = `gravadores-visor-${dia}.json`
      a.click()
      URL.revokeObjectURL(url)
      voltar()
    } catch (err) {
      setErro((err as Error).message)
    } finally {
      setEnviando(false)
    }
  }

  const conta = (s: api.ResultadoImport['situacao']) => prog?.resultado.filter((r) => r.situacao === s).length ?? 0
  const rotulo: Record<api.ResultadoImport['situacao'], string> = {
    cadastrado: 'Cadastrados',
    atualizado: 'Atualizados',
    senha: 'Senha ou acesso recusado',
    fora: 'Fora do ar',
    semApi: 'Sem API',
    erro: 'Erro',
  }

  return (
    <div className="modal-corpo importar">
      {!prog && modo === 'menu' && (
        <>
          <p>
            Escolha um arquivo <strong>JSON</strong> com a lista de gravadores. Cada um é conferido no aparelho (uma tentativa só) e
            vai para o cofre. Um arquivo cifrado (exportado pelo Visor) pede a senha. O modelo do arquivo e um exemplo de consulta estão
            em <code>docs/importar.md</code>.
          </p>
          <p className="fraco">
            <strong>Exportar os atuais</strong> baixa os gravadores deste cofre num arquivo cifrado com uma senha, para levar a outro
            Visor e importar com a mesma senha.
          </p>
          <div className="acoes">
            <label className="botao com-icone">
              <IconeImportar /> Escolher arquivo…
              <input type="file" accept=".json,application/json" onChange={(e) => void escolher(e)} hidden disabled={enviando} />
            </label>
            <button type="button" className="secundario com-icone" onClick={abrirExportar} disabled={gravadores.length === 0}>
              <IconeExportar /> Exportar os atuais
            </button>
          </div>
          {enviando && <p className="fraco">Lendo o arquivo…</p>}
        </>
      )}
      {!prog && modo === 'exportar' && (
        <form
          onSubmit={(e) => {
            e.preventDefault()
            void exportar()
          }}
        >
          <p>Escolha quais gravadores exportar e uma senha para cifrar o arquivo. Guarde a senha: sem ela, o arquivo não abre em outro Visor.</p>
          <ListaSelecao itens={itens} sel={sel} mudar={setSel} />
          <label className="campo">
            Senha do arquivo
            <input type="password" value={senha} autoFocus onChange={(e) => setSenha(e.target.value)} />
          </label>
          <label className="campo">
            Repita a senha
            <input type="password" value={repetir} onChange={(e) => setRepetir(e.target.value)} />
          </label>
          <div className="acoes">
            <button type="submit" className="com-icone" disabled={enviando || sel.size === 0}>
              <IconeExportar /> {enviando ? 'Cifrando…' : `Baixar ${sel.size} cifrado${sel.size === 1 ? '' : 's'}`}
            </button>
            <button type="button" className="secundario" onClick={voltar}>
              Voltar
            </button>
          </div>
        </form>
      )}
      {!prog && modo === 'cifrado' && (
        <form
          onSubmit={(e) => {
            e.preventDefault()
            void abrirCifrado()
          }}
        >
          <p>Este arquivo é cifrado. Informe a senha usada na exportação para ver quais gravadores há.</p>
          <label className="campo">
            Senha do arquivo
            <input type="password" value={senha} autoFocus onChange={(e) => setSenha(e.target.value)} />
          </label>
          <div className="acoes">
            <button type="submit" className="com-icone" disabled={enviando || !senha}>
              <IconeImportar /> {enviando ? 'Abrindo…' : 'Continuar'}
            </button>
            <button type="button" className="secundario" onClick={voltar}>
              Voltar
            </button>
          </div>
        </form>
      )}
      {!prog && modo === 'selecionar' && (
        <>
          <p>Escolha quais gravadores importar. Cada um é conferido no aparelho (uma tentativa só) e vai para o cofre.</p>
          <ListaSelecao itens={itens} sel={sel} mudar={setSel} />
          <div className="acoes">
            <button type="button" className="com-icone" disabled={enviando || sel.size === 0} onClick={() => void confirmarImport()}>
              <IconeImportar /> {enviando ? 'Importando…' : `Importar ${sel.size}`}
            </button>
            <button type="button" className="secundario" onClick={voltar}>
              Voltar
            </button>
          </div>
        </>
      )}
      {prog && (
        <>
          <p>
            {prog.feitos} de {prog.total} conferidos{rodando ? '…' : ` · ${duracao(prog.duracaoMs)}`}
          </p>
          <progress value={prog.feitos} max={prog.total} className="progresso-importar" />
          <ul className="resumo-importar">
            {(Object.keys(rotulo) as api.ResultadoImport['situacao'][])
              .filter((s) => conta(s) > 0)
              .map((s) => (
                <li key={s} className={`situacao-${s}`}>
                  <strong>{conta(s)}</strong> {rotulo[s]}
                </li>
              ))}
          </ul>
          {!rodando && prog.resultado.some((r) => r.situacao !== 'cadastrado' && r.situacao !== 'atualizado') && (
            <details className="revisao-importar">
              <summary>Ver os que precisam de atenção</summary>
              <table className="info">
                <tbody>
                  {prog.resultado
                    .filter((r) => r.situacao !== 'cadastrado' && r.situacao !== 'atualizado')
                    .map((r) => (
                      <tr key={r.endereco + r.nome}>
                        <td>{r.nome || r.endereco}</td>
                        <td className="fraco">{r.endereco}</td>
                        <td>{r.detalhe || rotulo[r.situacao]}</td>
                      </tr>
                    ))}
                </tbody>
              </table>
            </details>
          )}
        </>
      )}
      {erro && <p className="erro">{erro}</p>}
      <div className="acoes">
        {rodando ? (
          <button type="button" className="secundario" onClick={() => void api.pararImportacao().then(setProg)}>
            Parar
          </button>
        ) : (
          <button type="button" onClick={fechar}>
            Fechar
          </button>
        )}
      </div>
    </div>
  )
}

function Inspetor({
  gravador: g,
  situacao: st,
  abrir,
  editar,
  excluir,
}: {
  gravador: Gravador
  situacao?: api.Situacao
  abrir: (aba: AbaPainel) => void
  editar: () => void
  excluir: () => void
}) {
  const [teste, setTeste] = useState<string>('')
  return (
    <>
      <div className="inspetor-topo">
        <div className="selos">
          {g.modelo && <span className="selo mono">{g.modelo}</span>}
          <Selo situacao={st} />
        </div>
        <h3>{g.nome}</h3>
        <p className="fraco mono">
          {g.endereco} · HTTP {g.portaHttp} · RTSP {g.portaRtsp}
        </p>
      </div>
      <div className="mini-dados">
        <div>
          <span className="fraco">Câmeras</span>
          <strong>{g.canais.length}</strong>
        </div>
        <div>
          <span className="fraco">Resposta</span>
          <strong>{st?.online ? `${st.ms} ms` : '—'}</strong>
        </div>
      </div>
      <div className="inspetor-acoes">
        <button type="button" className="com-icone" onClick={() => abrir('aovivo')}>
          <IconePlay /> Ao vivo
        </button>
        <button type="button" className="secundario com-icone" onClick={() => abrir('gravacoes')}>
          <IconeHistorico /> {g.semCgi ? 'Reproduzir' : 'Gravações'}
        </button>
        {!g.semCgi && !api.ehONVIF(g) && (
          <button type="button" className="secundario com-icone" onClick={() => abrir('config')}>
            <IconeAjuste /> Configurar
          </button>
        )}
      </div>
      <ul className="lista-canais">
        {g.canais.slice(0, 16).map((c) => (
          <li key={c.numero}>
            <span className="mono fraco">{String(c.numero).padStart(2, '0')}</span> {c.nome || `Câmera ${c.numero}`}
          </li>
        ))}
        {g.canais.length > 16 && <li className="fraco">e mais {g.canais.length - 16}…</li>}
      </ul>
      {teste && (
        <p className="fraco" role="status">
          {teste}
        </p>
      )}
      <div className="acoes">
        <button
          type="button"
          className="secundario"
          onClick={() => {
            setTeste('Testando…')
            api
              .testarEndereco(g.endereco, g.portaHttp, g.portaRtsp)
              .then((t) =>
                setTeste(
                  t.achado.portas?.length
                    ? `Portas ${t.achado.portas.join(', ')} abertas (${t.ms} ms)${t.achado.realm ? ` · ${t.achado.realm}` : ''}. Sem login.`
                    : 'Nada respondeu.',
                ),
              )
              .catch((e: Error) => setTeste(e.message))
          }}
        >
          Testar conexão
        </button>
        <button type="button" className="secundario" onClick={editar}>
          Editar
        </button>
        <button type="button" className="secundario perigo" onClick={excluir}>
          Excluir
        </button>
      </div>
    </>
  )
}

function InspetorNovo({ achado: a, cadastrar }: { achado: api.AchadoVarredura; cadastrar: () => void }) {
  return (
    <>
      <div className="inspetor-topo">
        <div className="selos">
          {a.modelo && <span className="selo mono">{a.modelo}</span>}
          <Selo novo />
        </div>
        <h3>{nomeAchado(a)}</h3>
        <p className="fraco mono">{a.ip}</p>
      </div>
      <table className="info">
        <tbody>
          {a.portas?.length ? (
            <tr>
              <th>Portas abertas</th>
              <td className="mono">{a.portas.join(', ')}</td>
            </tr>
          ) : null}
          {a.realm && (
            <tr>
              <th>Identificação</th>
              <td className="mono">{a.realm}</td>
            </tr>
          )}
          {(a.fabricante || a.modelo || a.nome) && (
            <tr>
              <th>ONVIF</th>
              <td>{[a.fabricante, a.modelo, a.nome].filter(Boolean).join(' · ')}</td>
            </tr>
          )}
        </tbody>
      </table>
      <p className="fraco">Achado sem login. Para ver as câmeras, cadastre com o usuário e a senha do gravador.</p>
      <button type="button" className="com-icone" onClick={cadastrar}>
        <IconeMais /> Cadastrar este gravador
      </button>
    </>
  )
}

// PainelBusca: redes para varrer, progresso e a busca ONVIF local. Os
// achados vão para a grade.
function PainelBusca({ aoAchar }: { aoAchar: (a: api.AchadoVarredura[]) => void }) {
  const [redes, setRedes] = useState(lerRedesGuardadas)
  const [v, setV] = useState<api.Varredura | null>(null)
  const [erro, ocupado, rodar] = useAcao()
  const [msg, setMsg] = useState('')

  useEffect(() => {
    if (!lerRedesGuardadas())
      api
        .redesLocais()
        .then((rs) => setRedes((atual) => atual || rs.join(', ')))
        .catch(() => {})
    api
      .varredura()
      .then((x) => {
        if (x.total > 0) {
          setV(x)
          aoAchar(x.achados)
        }
      })
      .catch(() => {})
  }, [aoAchar])

  const rodando = v?.rodando ?? false
  useEffect(() => {
    if (!rodando) return
    const t = setInterval(() => {
      api
        .varredura()
        .then((x) => {
          setV(x)
          aoAchar(x.achados)
        })
        .catch(() => {})
    }, 1000)
    return () => clearInterval(t)
  }, [rodando, aoAchar])

  const varrer = () =>
    void rodar(async () => {
      setMsg('')
      try {
        localStorage.setItem(REDES_GUARDADAS, redes)
      } catch {
        // sem armazenamento local: só não lembra
      }
      const x = await api.varrer(redes)
      setV(x)
      aoAchar(x.achados)
    })

  return (
    <div className="painel-busca">
      <label className="campo">
        <span>Redes para varrer</span>
        <textarea
          aria-label="Redes para varrer"
          rows={2}
          value={redes}
          disabled={rodando}
          placeholder="192.168.1.0/24, 192.168.0.0/16, 10.*.0.1-20"
          onChange={(e) => setRedes(e.target.value)}
        />
        <small className="fraco">
          Rede (192.168.1.0/24), faixa (192.168.1.1-50), curinga por octeto (10.*.0.2 = o .2 de toda sub-rede) e redes roteadas. Até
          65.536 endereços. Nenhuma senha é enviada; varra só redes que você administra.
        </small>
      </label>
      <div className="acoes">
        {rodando ? (
          <button type="button" className="secundario" onClick={() => void api.pararVarredura().then(setV)}>
            Parar
          </button>
        ) : (
          <button type="button" disabled={ocupado || !redes.trim()} onClick={varrer}>
            Varrer
          </button>
        )}
        <button
          type="button"
          className="secundario"
          disabled={ocupado || rodando}
          onClick={() =>
            void rodar(async () => {
              setV(null)
              const r = await api.buscarRede()
              aoAchar(r)
              setMsg(r.length === 0 ? 'Nenhum aparelho respondeu ao ONVIF na rede local.' : `${r.length} responderam ao ONVIF.`)
            })
          }
        >
          {ocupado && !v ? 'Procurando…' : 'Só a rede local (ONVIF)'}
        </button>
        {v && v.total > 0 && (
          <span className="progresso-varredura">
            <progress max={v.total} value={v.feitos} />
            <span className="fraco">
              {v.feitos.toLocaleString('pt-BR')} de {v.total.toLocaleString('pt-BR')} endereços
              {v.duracaoMs > 0 && ` · ${duracao(v.duracaoMs)}`}
              {!v.rodando && (v.parada ? ' · parada' : ' · terminada')}
              {!v.rodando && ` · ${v.achados.length} ${v.achados.length === 1 ? 'aparelho' : 'aparelhos'}`}
            </span>
          </span>
        )}
      </div>
      {msg && <p className="fraco">{msg}</p>}
      {erro && <p className="erro">{erro}</p>}
    </div>
  )
}
