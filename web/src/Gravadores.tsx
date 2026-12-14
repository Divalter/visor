import { useEffect, useRef, useState } from 'react'
import type { FormEvent, InputHTMLAttributes, ReactNode } from 'react'
import * as api from './api'
import type { Cadastro, EstadoTela, Gravacao, Gravador, Trecho } from './api'
import { assistir, mseDisponivel, Reprodutor, tipos } from './aovivo'
import type { EstadoCamera, PedidoCamera } from './aovivo'
import { duracao, horaGravador, tamanho } from './formato'
import { useSituacao } from './situacao'
import Configuracao from './Configuracao'

// useAcao roda uma chamada guardando a mensagem de erro e o "ocupado".
export function useAcao(): [string, boolean, (f: () => Promise<unknown>) => Promise<boolean>, (m: string) => void] {
  const [erro, setErro] = useState('')
  const [ocupado, setOcupado] = useState(false)
  const rodar = async (f: () => Promise<unknown>) => {
    setErro('')
    setOcupado(true)
    try {
      await f()
      return true
    } catch (e) {
      setErro((e as Error).message)
      return false
    } finally {
      setOcupado(false)
    }
  }
  return [erro, ocupado, rodar, setErro]
}

export default function Gravadores({ estado }: { estado: EstadoTela }) {
  const [aberto, setAberto] = useState<string | null>(null)
  const [editando, setEditando] = useState<{ gravador?: Gravador; inicial?: Partial<Cadastro> } | null>(null)
  const [erro, , rodar] = useAcao()

  const [filtro, setFiltro] = useState<'todos' | 'no-ar' | 'fora'>('todos')
  const [busca, setBusca] = useState('')
  const sit = useSituacao(estado.gravadores.map((g) => g.id).join(','), estado.cofre.aberto && !aberto && !editando)

  if (!estado.cofre.aberto) return <Cofre existe={estado.cofre.existe} />

  const atual = estado.gravadores.find((g) => g.id === aberto)
  const noAr = estado.gravadores.filter((g) => sit?.[g.id]?.online).length
  const fora = sit ? estado.gravadores.filter((g) => sit[g.id] && !sit[g.id].online).length : 0
  const termo = busca.trim().toLowerCase()
  const lista = estado.gravadores.filter((g) => {
    if (filtro === 'no-ar' && !sit?.[g.id]?.online) return false
    if (filtro === 'fora' && !(sit?.[g.id] && !sit[g.id].online)) return false
    return !termo || [g.nome, g.endereco, g.modelo ?? ''].some((x) => x.toLowerCase().includes(termo))
  })
  return (
    <>
      <Gravacoes gravacoes={estado.gravacoes} gravadores={estado.gravadores} pasta={estado.pastaGravacoes} />
      {atual ? (
        <Painel gravador={atual} gravacoes={estado.gravacoes} voltar={() => setAberto(null)} />
      ) : editando ? (
        <FormGravador gravador={editando.gravador} inicial={editando.inicial} fechar={() => setEditando(null)} />
      ) : (
        <>
          <div className="barra-acoes">
            <button type="button" onClick={() => setEditando({})}>
              Cadastrar gravador
            </button>
            <TrocarSenha />
            <button type="button" className="secundario" onClick={() => void rodar(api.fecharCofre)}>
              Trancar o cofre
            </button>
          </div>
          {erro && <p className="erro">{erro}</p>}
          {estado.gravadores.length === 0 ? (
            <p className="vazio">Nenhum gravador cadastrado. Cadastre o primeiro com o endereço, o usuário e a senha dele.</p>
          ) : (
            <div className="barra-acoes filtros">
              <div className="chips" role="group" aria-label="Filtrar gravadores">
                {(
                  [
                    ['todos', `Todos (${estado.gravadores.length})`],
                    ['no-ar', `No ar (${noAr})`],
                    ['fora', `Fora do ar (${fora})`],
                  ] as const
                ).map(([k, r]) => (
                  <button key={k} type="button" className={`chip${filtro === k ? ' ativo' : ''}`} aria-pressed={filtro === k} onClick={() => setFiltro(k)}>
                    {r}
                  </button>
                ))}
              </div>
              <input
                type="search"
                className="busca-texto"
                aria-label="Procurar gravador"
                placeholder="Procurar por nome, IP ou modelo"
                value={busca}
                onChange={(e) => setBusca(e.target.value)}
              />
            </div>
          )}
          {estado.gravadores.length > 0 && lista.length === 0 && <p className="vazio">Nenhum gravador com esse filtro.</p>}
          <div className="grade-gravadores">
            {lista.map((g) => (
              <CartaoGravador
                key={g.id}
                gravador={g}
                situacao={sit?.[g.id]}
                abrir={() => setAberto(g.id)}
                editar={() => setEditando({ gravador: g })}
              />
            ))}
          </div>
          <BuscaRede
            nomeDe={(id) => estado.gravadores.find((g) => g.id === id)?.nome ?? ''}
            cadastrar={(a) => setEditando({ inicial: { endereco: a.ip, nome: a.nome || a.modelo || '' } })}
          />
        </>
      )}
    </>
  )
}

const REDES_GUARDADAS = 'visor.redes'

function lerRedesGuardadas(): string {
  try {
    return localStorage.getItem(REDES_GUARDADAS) ?? localStorage.getItem('davlivre.redes') ?? '' // nome antigo (ADR 0010)
  } catch {
    return ''
  }
}

// BuscaRede procura gravadores e câmeras: na rede local (ONVIF em multicast)
// ou varrendo as redes que a pessoa informar, inclusive as roteadas.
function BuscaRede({ nomeDe, cadastrar }: { nomeDe: (id: string) => string; cadastrar: (a: api.AparelhoRede) => void }) {
  const [achados, setAchados] = useState<api.AchadoVarredura[] | null>(null)
  const [redes, setRedes] = useState(lerRedesGuardadas)
  const [v, setV] = useState<api.Varredura | null>(null)
  const [erro, ocupado, rodar] = useAcao()

  // Sugere as redes deste computador se nada foi guardado; retoma uma
  // varredura em andamento (a tela pode ter sido recarregada).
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
          setAchados(x.achados)
        }
      })
      .catch(() => {})
  }, [])

  const rodando = v?.rodando ?? false
  useEffect(() => {
    if (!rodando) return
    const t = setInterval(() => {
      api
        .varredura()
        .then((x) => {
          setV(x)
          setAchados(x.achados)
        })
        .catch(() => {})
    }, 1000)
    return () => clearInterval(t)
  }, [rodando])

  const varrer = () =>
    void rodar(async () => {
      try {
        localStorage.setItem(REDES_GUARDADAS, redes)
      } catch {
        // sem armazenamento local: só não lembra
      }
      const x = await api.varrer(redes)
      setV(x)
      setAchados(x.achados)
    })

  return (
    <section className="cartao">
      <h2>Buscar na rede</h2>
      <label className="campo">
        <span>Redes para varrer</span>
        <textarea
          aria-label="Redes para varrer"
          rows={2}
          value={redes}
          disabled={rodando}
          placeholder="10.37.50.0/24, 192.168.0.0/16, 10.*.50.1-20"
          onChange={(e) => setRedes(e.target.value)}
        />
        <small className="fraco">
          Separe por vírgula ou linha. Aceita rede (10.37.50.0/24), faixa (10.37.50.1-50 ou 10.37.50.1-10.37.51.20), curinga
          por octeto (10.*.50.2 = o .2 de toda loja) e redes roteadas. Até 65.536 endereços por vez.
        </small>
      </label>
      <p className="fraco">
        Em cada endereço, o Visor só testa se as portas 80, 554 e 37777 estão abertas, pergunta pelo ONVIF e lê o nome que a API
        HTTP mostra antes do login. <strong>Nenhuma senha é enviada.</strong> Varra só redes que você administra: uma varredura
        grande pode disparar alarmes de segurança.
      </p>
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
              setAchados(await api.buscarRede())
            })
          }
        >
          {ocupado && !v ? 'Procurando…' : 'Só a rede local (ONVIF)'}
        </button>
      </div>
      {v && v.total > 0 && (
        <div className="progresso-varredura">
          <progress max={v.total} value={v.feitos} />
          <span className="fraco">
            {v.feitos.toLocaleString('pt-BR')} de {v.total.toLocaleString('pt-BR')} endereços
            {v.duracaoMs > 0 && ` · ${duracao(v.duracaoMs)}`}
            {!v.rodando && (v.parada ? ' · parada' : ' · terminada')}
          </span>
        </div>
      )}
      {erro && <p className="erro">{erro}</p>}
      {achados && achados.length === 0 && !rodando && <p className="vazio">Nenhum aparelho encontrado.</p>}
      {achados && achados.length > 0 && (
        <table className="info">
          <thead>
            <tr>
              <th>Endereço</th>
              <th>Nome</th>
              <th>Modelo</th>
              <th>Portas</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {achados.map((a) => (
              <tr key={a.ip + (a.enderecos?.[0] ?? '')}>
                <td>{a.ip}</td>
                <td>
                  {a.nome || '—'}
                  {a.realm && <div className="fraco">{a.realm}</div>}
                </td>
                <td>{[a.fabricante, a.modelo].filter(Boolean).join(' ') || '—'}</td>
                <td>
                  {a.portas?.join(', ') ?? ''}
                  {a.enderecos?.length ? `${a.portas?.length ? ' · ' : ''}ONVIF` : ''}
                </td>
                <td>
                  {a.cadastrado ? (
                    <span className="fraco">Já cadastrado: {nomeDe(a.cadastrado)}</span>
                  ) : (
                    <button type="button" className="secundario" onClick={() => cadastrar(a)}>
                      Cadastrar
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

export function Cofre({ existe }: { existe: boolean }) {
  const [senha, setSenha] = useState('')
  const [repetir, setRepetir] = useState('')
  const [erro, ocupado, rodar, setErro] = useAcao()

  const enviar = (e: FormEvent) => {
    e.preventDefault()
    if (!existe && senha !== repetir) {
      setErro('As duas senhas não são iguais.')
      return
    }
    void rodar(() => (existe ? api.abrirCofre(senha) : api.criarCofre(senha))).then((ok) => {
      if (ok) {
        setSenha('')
        setRepetir('')
      }
    })
  }

  return (
    <form className="cartao cofre" onSubmit={enviar}>
      <h2>{existe ? 'Abrir o cofre' : 'Criar o cofre'}</h2>
      <p className="fraco">
        {existe
          ? 'Os gravadores cadastrados (com usuário e senha) ficam num arquivo cifrado neste computador. Digite a senha mestra para abrir.'
          : 'Os gravadores que você cadastrar (com usuário e senha) vão ficar num arquivo cifrado neste computador, protegido por uma senha mestra. Ela não é guardada em lugar nenhum: se esquecer, os gravadores precisam ser cadastrados de novo.'}
      </p>
      <label className="campo">
        <span>Senha mestra</span>
        <input type="password" autoComplete={existe ? 'current-password' : 'new-password'} value={senha} onChange={(e) => setSenha(e.target.value)} required minLength={existe ? 1 : 10} />
      </label>
      {!existe && (
        <label className="campo">
          <span>Repita a senha</span>
          <input type="password" autoComplete="new-password" value={repetir} onChange={(e) => setRepetir(e.target.value)} required />
        </label>
      )}
      {!existe && <p className="fraco">No mínimo 10 caracteres.</p>}
      {erro && <p className="erro">{erro}</p>}
      <button type="submit" disabled={ocupado}>
        {ocupado ? 'Aguarde…' : existe ? 'Abrir' : 'Criar o cofre'}
      </button>
    </form>
  )
}

function TrocarSenha() {
  const [aberto, setAberto] = useState(false)
  const [atual, setAtual] = useState('')
  const [nova, setNova] = useState('')
  const [erro, ocupado, rodar] = useAcao()
  const [ok, setOk] = useState(false)
  if (!aberto)
    return (
      <button type="button" className="secundario" onClick={() => setAberto(true)}>
        Trocar a senha mestra
      </button>
    )
  return (
    <form
      className="trocar-senha"
      onSubmit={(e) => {
        e.preventDefault()
        void rodar(() => api.trocarSenhaCofre(atual, nova)).then((feito) => {
          if (feito) {
            setOk(true)
            setAtual('')
            setNova('')
          }
        })
      }}
    >
      <input type="password" aria-label="Senha mestra atual" placeholder="Senha atual" value={atual} onChange={(e) => setAtual(e.target.value)} required />
      <input type="password" aria-label="Senha mestra nova" placeholder="Senha nova (10+)" value={nova} onChange={(e) => setNova(e.target.value)} required minLength={10} />
      <button type="submit" disabled={ocupado}>
        Trocar
      </button>
      <button type="button" className="secundario" onClick={() => setAberto(false)}>
        Fechar
      </button>
      {erro && <span className="erro">{erro}</span>}
      {ok && !erro && <span>Senha trocada.</span>}
    </form>
  )
}

function Selo({ situacao: st }: { situacao?: api.Situacao }) {
  if (!st) return <span className="selo">Conferindo…</span>
  return st.online ? (
    <span className="selo ok" title={`Respondeu em ${st.ms} ms`}>
      No ar
    </span>
  ) : (
    <span className="selo erro">Fora do ar</span>
  )
}

function CartaoGravador({
  gravador: g,
  situacao: st,
  abrir,
  editar,
}: {
  gravador: Gravador
  situacao?: api.Situacao
  abrir: () => void
  editar: () => void
}) {
  const [erro, , rodar] = useAcao()
  return (
    <article className="cartao gravador" aria-label={g.nome}>
      <header className="cartao-topo">
        <div>
          <strong>{g.nome}</strong>
          <div className="fraco">{g.modelo}</div>
        </div>
        <Selo situacao={st} />
      </header>
      <p className="fraco">
        {g.endereco} · {g.canais.length} {g.canais.length === 1 ? 'câmera' : 'câmeras'} · usuário {g.usuario}
        {g.semCgi && ' · só vídeo'}
      </p>
      <div className="acoes">
        <button type="button" onClick={abrir}>
          Abrir
        </button>
        <button type="button" className="secundario" onClick={editar}>
          Editar
        </button>
        <button
          type="button"
          className="secundario"
          onClick={() => {
            if (window.confirm(`Tirar "${g.nome}" do cofre?`)) void rodar(() => api.excluirGravador(g.id))
          }}
        >
          Excluir
        </button>
      </div>
      {erro && <p className="erro">{erro}</p>}
    </article>
  )
}

function FormGravador({ gravador, inicial, fechar }: { gravador?: Gravador; inicial?: Partial<Cadastro>; fechar: () => void }) {
  const [c, setC] = useState<Cadastro>({
    nome: gravador?.nome ?? inicial?.nome ?? '',
    endereco: gravador?.endereco ?? inicial?.endereco ?? '',
    portaHttp: gravador?.portaHttp ?? 80,
    portaRtsp: gravador?.portaRtsp ?? 554,
    usuario: gravador?.usuario ?? 'admin',
    senha: '',
    qtdCanais: gravador?.semCgi ? gravador.canais.length : undefined,
  })
  const [erro, ocupado, rodar] = useAcao()
  const [avisos, setAvisos] = useState<string[] | null>(null)
  const [semCgi, setSemCgi] = useState(!!gravador?.semCgi)
  const [teste, setTeste] = useState<api.Teste | null>(null)
  const [testando, setTestando] = useState(false)
  const [erroTeste, setErroTeste] = useState('')
  const testar = () => {
    setTestando(true)
    setErroTeste('')
    setTeste(null)
    api
      .testarEndereco(c.endereco.trim(), c.portaHttp, c.portaRtsp)
      .then(setTeste)
      .catch((e: Error) => setErroTeste(e.message))
      .finally(() => setTestando(false))
  }
  const campo = (k: keyof Cadastro, rotulo: string, tipo = 'text', extra: Partial<InputHTMLAttributes<HTMLInputElement>> = {}) => (
    <label className="campo">
      <span>{rotulo}</span>
      <input
        type={tipo}
        value={c[k] ?? ''}
        onChange={(e) => setC({ ...c, [k]: tipo === 'number' ? Number(e.target.value) : e.target.value })}
        {...extra}
      />
    </label>
  )

  if (avisos)
    return (
      <section className="cartao">
        <h2>Gravador salvo</h2>
        {avisos.length === 0 ? <p>O gravador respondeu e as câmeras foram lidas.</p> : avisos.map((a) => <p key={a} className="aviso">{a}</p>)}
        <button type="button" onClick={fechar}>
          Voltar
        </button>
      </section>
    )

  return (
    <form
      className="cartao"
      onSubmit={(e) => {
        e.preventDefault()
        void rodar(async () => {
          let r
          try {
            r = await api.salvarGravador(semCgi ? c : { ...c, qtdCanais: undefined }, gravador?.id)
          } catch (e) {
            if (e instanceof api.ErroAPI && e.dados.semCgi) setSemCgi(true)
            throw e
          }
          const av: string[] = [...(r.info.avisos ?? [])]
          const seg = Math.round(r.info.deslocamento / 1e9)
          if (Math.abs(seg) >= 60)
            av.push(
              `O relógio do gravador está ${duracao(Math.abs(seg) * 1000)} ${seg > 0 ? 'adiantado' : 'atrasado'} em relação a este computador. A busca de gravações usa a hora do gravador.`,
            )
          if (r.info.soBasic)
            av.push('Este gravador só aceitou login sem proteção (Basic): a senha passa pela rede sem cifra. Atualize o firmware se puder.')
          setAvisos(av)
        })
      }}
    >
      <h2>{gravador ? `Editar ${gravador.nome}` : 'Cadastrar gravador'}</h2>
      <div className="campos">
        {campo('nome', 'Nome', 'text', { required: true, placeholder: 'Loja Centro' })}
        {campo('endereco', 'Endereço (IP ou nome)', 'text', { required: true, placeholder: '192.168.1.108' })}
        {campo('portaHttp', 'Porta HTTP', 'number', { min: 1, max: 65535 })}
        {campo('portaRtsp', 'Porta RTSP', 'number', { min: 1, max: 65535 })}
        {campo('usuario', 'Usuário', 'text', { required: true, autoComplete: 'off' })}
        {campo('senha', 'Senha', 'password', {
          required: !gravador,
          autoComplete: 'new-password',
          placeholder: gravador ? 'em branco = manter a atual' : '',
        })}
        {semCgi && campo('qtdCanais', 'Quantas câmeras o gravador tem', 'number', { min: 1, max: 256, required: true })}
      </div>
      {semCgi && (
        <p className="aviso">
          Confira primeiro a senha: nesses gravadores, senha errada também aparece como "Invalid Authority". Se ela estiver certa,
          informe quantas câmeras o gravador tem: o Visor confere a senha pelo vídeo (RTSP) e libera o ao vivo e a reprodução
          por período. Busca, download, PTZ e foto ficam de fora.
        </p>
      )}
      <p className="fraco">
        O Visor confere o usuário e a senha no gravador (uma tentativa só, para não bloquear o usuário) e lê o modelo e as
        câmeras.
      </p>
      {erroTeste && <p className="erro">{erroTeste}</p>}
      {teste && <ResultadoTeste teste={teste} portaHttp={c.portaHttp} portaRtsp={c.portaRtsp} />}
      {erro && <p className="erro">{erro}</p>}
      <div className="acoes">
        <button type="submit" disabled={ocupado}>
          {ocupado ? 'Conferindo no gravador…' : 'Salvar'}
        </button>
        <button type="button" className="secundario" disabled={testando || !c.endereco.trim()} onClick={testar}>
          {testando ? 'Testando…' : 'Testar conexão'}
        </button>
        <button type="button" className="secundario" onClick={fechar}>
          Cancelar
        </button>
      </div>
    </form>
  )
}

// ResultadoTeste mostra o que o endereço respondeu, sem login.
function ResultadoTeste({ teste: t, portaHttp, portaRtsp }: { teste: api.Teste; portaHttp: number; portaRtsp: number }) {
  const a = t.achado
  const portas = a.portas ?? []
  if (portas.length === 0)
    return (
      <p className="aviso" role="status">
        Nada respondeu nas portas {portaHttp} e {portaRtsp}. Confira o endereço, as portas e se este computador alcança essa rede.
      </p>
    )
  const partes = [
    `Respondeu nas portas ${portas.join(', ')}`,
    !portas.includes(portaHttp) && `porta HTTP ${portaHttp} fechada`,
    !portas.includes(portaRtsp) && `porta RTSP ${portaRtsp} fechada (sem vídeo)`,
    a.realm && `identifica-se como “${a.realm}”`,
    (a.modelo || a.nome) && `ONVIF: ${[a.fabricante, a.modelo, a.nome].filter(Boolean).join(' ')}`,
  ].filter(Boolean)
  return (
    <p className={t.parece ? 'resultado-ok' : 'aviso'} role="status">
      {partes.join(' · ')}.{!t.parece && ' Não parece um gravador.'} Nenhuma senha foi enviada.
    </p>
  )
}

function Gravacoes({ gravacoes, gravadores, pasta }: { gravacoes: Gravacao[]; gravadores: Gravador[]; pasta: string }) {
  const [erro, , rodar] = useAcao()
  if (gravacoes.length === 0) return null
  const nome = (g: Gravacao) => {
    const gv = gravadores.find((x) => x.id === g.gravador)
    const cam = gv?.canais.find((c) => c.numero === g.canal)
    return `${gv?.nome ?? 'Gravador'} · ${cam?.nome || `Câmera ${g.canal}`}`
  }
  return (
    <section className="cartao gravacoes" aria-label="Gravações no computador">
      <h2>Gravando neste computador</h2>
      <p className="fraco">Pasta: {pasta}</p>
      {gravacoes.map((g) => (
        <div key={g.id} className="gravacao">
          <span className={g.terminada ? '' : 'ponto-gravando'} aria-hidden />
          <span>
            <strong>{nome(g)}</strong>{' '}
            {g.terminada ? (
              g.erro ? (
                <span className="erro">{g.erro}</span>
              ) : (
                <span className="fraco">
                  salvo ({duracao(g.duracaoMs ?? 0)}) em {g.destino}
                </span>
              )
            ) : (
              <span className="fraco">{g.quadros} quadros</span>
            )}
            {g.motivo && <span className="aviso-texto"> {g.motivo}</span>}
          </span>
          {g.terminada ? (
            <button type="button" className="secundario" onClick={() => void rodar(() => api.esquecerGravacao(g.id))}>
              Tirar da lista
            </button>
          ) : (
            <button type="button" onClick={() => void rodar(() => api.pararGravacao(g.id))}>
              {g.parada ? 'Salvar' : 'Parar e salvar'}
            </button>
          )}
        </div>
      ))}
      {erro && <p className="erro">{erro}</p>}
    </section>
  )
}

const LAYOUTS = [1, 4, 9, 16]

function Painel({ gravador: g, gravacoes, voltar }: { gravador: Gravador; gravacoes: Gravacao[]; voltar: () => void }) {
  const [aba, setAba] = useState<'aovivo' | 'gravacoes' | 'config'>('aovivo')
  const [foco, setFoco] = useState<number | null>(null)
  const [layout, setLayout] = useState(() => (g.canais.length <= 1 ? 1 : g.canais.length <= 4 ? 4 : g.canais.length <= 9 ? 9 : 16))
  const [pagina, setPagina] = useState(0)
  const paginas = Math.max(1, Math.ceil(g.canais.length / layout))
  const visiveis = g.canais.slice(pagina * layout, pagina * layout + layout)

  return (
    <section>
      <div className="barra-acoes">
        <button type="button" className="secundario" onClick={voltar}>
          ← Gravadores
        </button>
        <h2 className="titulo-painel">{g.nome}</h2>
        <div className="abas" role="tablist">
          <button type="button" role="tab" aria-selected={aba === 'aovivo'} onClick={() => setAba('aovivo')}>
            Ao vivo
          </button>
          <button type="button" role="tab" aria-selected={aba === 'gravacoes'} onClick={() => setAba('gravacoes')}>
            {g.semCgi ? 'Reproduzir período' : 'Gravações no aparelho'}
          </button>
          {!g.semCgi && (
            <button type="button" role="tab" aria-selected={aba === 'config'} onClick={() => setAba('config')}>
              Configurar
            </button>
          )}
        </div>
      </div>

      {aba === 'config' ? (
        <Configuracao gravador={g} />
      ) : aba === 'gravacoes' ? (
        g.semCgi ? <ReproduzirPeriodo gravador={g} /> : <BuscaGravacoes gravador={g} />
      ) : foco !== null ? (
        <CameraFoco gravador={g} canal={foco} gravando={gravacoes.find((x) => !x.terminada && x.gravador === g.id && x.canal === foco)} voltar={() => setFoco(null)} />
      ) : (
        <>
          <div className="barra-acoes">
            <span className="fraco">Mosaico:</span>
            {LAYOUTS.map((n) => (
              <button
                key={n}
                type="button"
                className={n === layout ? '' : 'secundario'}
                onClick={() => {
                  setLayout(n)
                  setPagina(0)
                }}
              >
                {n}
              </button>
            ))}
            {paginas > 1 && (
              <>
                <button type="button" className="secundario" disabled={pagina === 0} onClick={() => setPagina(pagina - 1)}>
                  ‹
                </button>
                <span>
                  {pagina + 1}/{paginas}
                </span>
                <button type="button" className="secundario" disabled={pagina >= paginas - 1} onClick={() => setPagina(pagina + 1)}>
                  ›
                </button>
              </>
            )}
          </div>
          <div className={`mosaico m${Math.sqrt(layout)}`}>
            {visiveis.map((c) => (
              <button key={c.numero} type="button" className="quadro" onClick={() => setFoco(c.numero)} aria-label={`Abrir ${c.nome || `câmera ${c.numero}`}`}>
                <Camera pedido={{ gravador: g.id, canal: c.numero, extra: layout > 1 }} />
                <span className="rotulo">
                  {c.numero}. {c.nome}
                </span>
              </button>
            ))}
          </div>
        </>
      )}
    </section>
  )
}

// Camera toca uma câmera (ao vivo ou trecho gravado).
export function Camera({ pedido, children }: { pedido: PedidoCamera; children?: ReactNode }) {
  const video = useRef<HTMLVideoElement>(null)
  const [estado, setEstado] = useState<EstadoCamera>({ estado: 'conectando' })
  const [falha, setFalha] = useState('')
  const { gravador, canal, extra, de, ate } = pedido

  useEffect(() => {
    const v = video.current
    if (!v || !mseDisponivel()) return
    setFalha('')
    const rep = new Reprodutor(v, !de, setFalha)
    const desligar = assistir({ gravador, canal, extra, de, ate }, (tipo, dados) => {
      if (tipo === tipos.TIPO_ESTADO) setEstado(JSON.parse(new TextDecoder().decode(dados)) as EstadoCamera)
      else if (tipo === tipos.TIPO_INICIO) rep.inicio(dados)
      else if (tipo === tipos.TIPO_FRAGMENTO) rep.fragmento(dados)
    })
    return () => {
      desligar()
      rep.fechar()
    }
  }, [gravador, canal, extra, de, ate])

  const msg = !mseDisponivel()
    ? 'Este navegador não consegue tocar o vídeo ao vivo.'
    : falha ||
      (estado.estado === 'conectando' ? (estado.mensagem ?? 'Conectando…') : estado.estado !== 'tocando' ? (estado.mensagem ?? '') : '')
  return (
    <div className="camera">
      <video ref={video} muted autoPlay playsInline controls={!!de} />
      {msg && <div className={`camera-msg ${estado.estado === 'erro' || falha ? 'ruim' : ''}`}>{msg}</div>}
      {children}
    </div>
  )
}

const PTZ: [string, string][] = [
  ['LeftUp', '↖'],
  ['Up', '↑'],
  ['RightUp', '↗'],
  ['Left', '←'],
  ['', ''],
  ['Right', '→'],
  ['LeftDown', '↙'],
  ['Down', '↓'],
  ['RightDown', '↘'],
]

const NOMES_PTZ: Record<string, string> = {
  LeftUp: 'Para cima e esquerda',
  Up: 'Para cima',
  RightUp: 'Para cima e direita',
  Left: 'Para a esquerda',
  Right: 'Para a direita',
  LeftDown: 'Para baixo e esquerda',
  Down: 'Para baixo',
  RightDown: 'Para baixo e direita',
  ZoomTele: 'Aproximar',
  ZoomWide: 'Afastar',
  FocusNear: 'Foco perto',
  FocusFar: 'Foco longe',
}

export function CameraFoco({ gravador: g, canal, gravando, voltar }: { gravador: Gravador; canal: number; gravando?: Gravacao; voltar: () => void }) {
  const [velocidade, setVelocidade] = useState(4)
  const [erro, ocupado, rodar] = useAcao()
  const nome = g.canais.find((c) => c.numero === canal)?.nome || `Câmera ${canal}`

  const botaoPTZ = (codigo: string, rotulo: string) => {
    if (!codigo) return <span key="meio" />
    const mover = (iniciar: boolean) => void rodar(() => api.ptz(g.id, canal, codigo, iniciar, velocidade))
    return (
      <button
        key={codigo}
        type="button"
        className="secundario"
        aria-label={NOMES_PTZ[codigo]}
        title={NOMES_PTZ[codigo]}
        onPointerDown={() => mover(true)}
        onPointerUp={() => mover(false)}
        onPointerLeave={(e) => {
          if (e.buttons) mover(false)
        }}
        onKeyDown={(e) => {
          if ((e.key === ' ' || e.key === 'Enter') && !e.repeat) mover(true)
        }}
        onKeyUp={(e) => {
          if (e.key === ' ' || e.key === 'Enter') mover(false)
        }}
      >
        {rotulo}
      </button>
    )
  }

  return (
    <div className="foco">
      <div className="barra-acoes">
        <button type="button" className="secundario" onClick={voltar}>
          ← Mosaico
        </button>
        <strong>
          {canal}. {nome}
        </strong>
        {gravando ? (
          <button type="button" disabled={ocupado} onClick={() => void rodar(() => api.pararGravacao(gravando.id))}>
            ■ Parar a gravação
          </button>
        ) : (
          <button type="button" disabled={ocupado} onClick={() => void rodar(() => api.gravar(g.id, canal))}>
            ● Gravar neste computador
          </button>
        )}
        {!g.semCgi && (
          <a className="botao secundario" href={api.enderecoFoto(g.id, canal, true)} download>
            Foto
          </a>
        )}
      </div>
      {erro && <p className="erro">{erro}</p>}
      <div className="foco-corpo">
        <Camera pedido={{ gravador: g.id, canal }} />
        {!g.semCgi && <aside className="ptz" aria-label="Mover a câmera (PTZ)">
          <p className="fraco">Mover a câmera (só câmeras PTZ)</p>
          <div className="ptz-direcoes">{PTZ.map(([c, r]) => botaoPTZ(c, r))}</div>
          <div className="ptz-linha">
            {botaoPTZ('ZoomWide', '−')} <span>Zoom</span> {botaoPTZ('ZoomTele', '+')}
          </div>
          <div className="ptz-linha">
            {botaoPTZ('FocusNear', '−')} <span>Foco</span> {botaoPTZ('FocusFar', '+')}
          </div>
          <label className="campo">
            <span>Velocidade: {velocidade}</span>
            <input type="range" min={1} max={8} value={velocidade} onChange={(e) => setVelocidade(Number(e.target.value))} />
          </label>
        </aside>}
      </div>
    </div>
  )
}

// paraCampo escreve a data no formato do <input type="datetime-local">.
function paraCampo(d: Date): string {
  const dois = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${dois(d.getMonth() + 1)}-${dois(d.getDate())}T${dois(d.getHours())}:${dois(d.getMinutes())}`
}

// semFuso tira o "Z" das horas do gravador (que vêm como UTC só por formato).
function semFuso(iso: string): string {
  return iso.replace(/Z$/, '').slice(0, 19)
}

function BuscaGravacoes({ gravador: g }: { gravador: Gravador }) {
  const hoje = new Date()
  const meiaNoite = new Date(hoje.getFullYear(), hoje.getMonth(), hoje.getDate())
  const [canal, setCanal] = useState(g.canais[0]?.numero ?? 1)
  const [de, setDe] = useState(paraCampo(meiaNoite))
  const [ate, setAte] = useState(paraCampo(hoje))
  const [trechos, setTrechos] = useState<Trecho[] | null>(null)
  const [tocando, setTocando] = useState<Trecho | null>(null)
  const [baixados, setBaixados] = useState<string[]>([])
  const [erro, ocupado, rodar] = useAcao()

  return (
    <section>
      <form
        className="cartao busca"
        onSubmit={(e) => {
          e.preventDefault()
          setTocando(null)
          void rodar(async () => setTrechos(await api.buscar(g.id, canal, de, ate)))
        }}
      >
        <label className="campo">
          <span>Câmera</span>
          <select value={canal} onChange={(e) => setCanal(Number(e.target.value))}>
            {g.canais.map((c) => (
              <option key={c.numero} value={c.numero}>
                {c.numero}. {c.nome}
              </option>
            ))}
          </select>
        </label>
        <label className="campo">
          <span>De (hora do gravador)</span>
          <input type="datetime-local" value={de} onChange={(e) => setDe(e.target.value)} required />
        </label>
        <label className="campo">
          <span>Até</span>
          <input type="datetime-local" value={ate} onChange={(e) => setAte(e.target.value)} required />
        </label>
        <button type="submit" disabled={ocupado}>
          {ocupado ? 'Buscando…' : 'Buscar'}
        </button>
      </form>
      {erro && <p className="erro">{erro}</p>}

      {tocando && (
        <div className="cartao">
          <div className="barra-acoes">
            <strong>
              {horaGravador(tocando.inicio)} – {horaGravador(tocando.fim)}
            </strong>
            <button type="button" className="secundario" onClick={() => setTocando(null)}>
              Fechar
            </button>
          </div>
          <Camera pedido={{ gravador: g.id, canal: tocando.canal, de: semFuso(tocando.inicio), ate: semFuso(tocando.fim) }} />
        </div>
      )}

      {trechos && trechos.length === 0 && <p className="vazio">Nenhuma gravação nesse período.</p>}
      {trechos && trechos.length > 0 && (
        <table className="info">
          <thead>
            <tr>
              <th>Início (hora do gravador)</th>
              <th>Fim</th>
              <th>Duração</th>
              <th>Tamanho</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {trechos.map((t) => (
              <tr key={t.caminho}>
                <td>{horaGravador(t.inicio)}</td>
                <td>{horaGravador(t.fim)}</td>
                <td>{duracao(Date.parse(t.fim) - Date.parse(t.inicio))}</td>
                <td>{tamanho(t.tamanho)}</td>
                <td className="acoes-linha">
                  <button type="button" className="secundario" onClick={() => setTocando(t)}>
                    Assistir
                  </button>
                  <button
                    type="button"
                    className="secundario"
                    disabled={baixados.includes(t.caminho)}
                    onClick={() =>
                      void rodar(async () => {
                        await api.baixarTrecho(g.id, t)
                        setBaixados((b) => [...b, t.caminho])
                      })
                    }
                  >
                    {baixados.includes(t.caminho) ? 'Na aba Arquivos' : 'Baixar'}
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

// ReproduzirPeriodo toca a gravação de um período direto por RTSP, para
// aparelhos que não liberam a busca (API HTTP).
function ReproduzirPeriodo({ gravador: g }: { gravador: Gravador }) {
  const agora = new Date()
  const umaHora = new Date(agora.getTime() - 3600_000)
  const [canal, setCanal] = useState(g.canais[0]?.numero ?? 1)
  const [de, setDe] = useState(paraCampo(umaHora))
  const [ate, setAte] = useState(paraCampo(agora))
  const [tocando, setTocando] = useState<{ canal: number; de: string; ate: string } | null>(null)
  const [erro, setErro] = useState('')
  return (
    <section>
      <form
        className="cartao busca"
        onSubmit={(e) => {
          e.preventDefault()
          if (Date.parse(ate) <= Date.parse(de)) {
            setErro('O fim precisa ser depois do início.')
            return
          }
          setErro('')
          setTocando({ canal, de: `${de}:00`, ate: `${ate}:00` })
        }}
      >
        <label className="campo">
          <span>Câmera</span>
          <select value={canal} onChange={(e) => setCanal(Number(e.target.value))}>
            {g.canais.map((c) => (
              <option key={c.numero} value={c.numero}>
                {c.numero}. {c.nome}
              </option>
            ))}
          </select>
        </label>
        <label className="campo">
          <span>De (hora do gravador)</span>
          <input type="datetime-local" value={de} onChange={(e) => setDe(e.target.value)} required />
        </label>
        <label className="campo">
          <span>Até</span>
          <input type="datetime-local" value={ate} onChange={(e) => setAte(e.target.value)} required />
        </label>
        <button type="submit">Assistir</button>
      </form>
      <p className="fraco">
        Este gravador não libera a busca: o Visor pede o período direto. Se não houver gravação nele, a câmera avisa.
      </p>
      {erro && <p className="erro">{erro}</p>}
      {tocando && (
        <div className="cartao">
          <Camera key={`${tocando.canal}-${tocando.de}-${tocando.ate}`} pedido={{ gravador: g.id, ...tocando }} />
        </div>
      )}
    </section>
  )
}
