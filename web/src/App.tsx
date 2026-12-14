import { useCallback, useEffect, useRef, useState } from 'react'
import * as api from './api'
import type { Arquivo, EstadoTela, Info, Saida } from './api'
import AoVivo from './AoVivo'
import { IconeArquivo, IconeCamera, IconeGravador, IconeHistorico, IconeLua, IconeRede, IconeSol } from './icones'
import Reproducao from './Reproducao'
import { useTema } from './tema'
import Gravadores, { Cofre } from './Gravadores'
import { duracao, horaGravador, navegadorToca, tamanho } from './formato'

interface Envio {
  nome: string
  fracao: number
  erro?: string
}

const ROTULO_ESTADO: Record<api.Estado, string> = {
  baixando: 'Baixando do gravador',
  lendo: 'Lendo',
  pronto: 'Pronto',
  convertendo: 'Convertendo',
  convertido: 'Convertido',
  erro: 'Com problema',
}

// useEstado acompanha o estado da tela pelos eventos do servidor (ou, se o
// navegador não tiver EventSource, perguntando a cada segundo).
function useEstado(): [EstadoTela, boolean, () => void] {
  const [estado, setEstado] = useState<EstadoTela>(api.estadoVazio)
  const [conectado, setConectado] = useState(true)
  const atualizar = useCallback(() => {
    api
      .lerEstado()
      .then((e) => {
        setEstado(e)
        setConectado(true)
      })
      .catch(() => setConectado(false))
  }, [])
  useEffect(() => {
    if (typeof EventSource === 'undefined') {
      atualizar()
      const t = setInterval(atualizar, 1000)
      return () => clearInterval(t)
    }
    const es = new EventSource('/api/eventos')
    es.onmessage = (e) => {
      setEstado({ ...api.estadoVazio, ...(JSON.parse(e.data as string) as Partial<EstadoTela>) })
      setConectado(true)
    }
    es.onerror = () => setConectado(false)
    return () => es.close()
  }, [atualizar])
  return [estado, conectado, atualizar]
}

type Aba = 'gravadores' | 'aovivo' | 'gravacoes' | 'arquivos'
const ABAS: Aba[] = ['gravadores', 'aovivo', 'gravacoes', 'arquivos']

// A aba fica no endereço (#aovivo, #gravacoes…): recarregar mantém a aba.
const NOME_SISTEMA: Record<string, string> = { linux: 'Linux', windows: 'Windows', darwin: 'macOS' }

function abaDoEndereco(): Aba {
  const h = location.hash.slice(1) as Aba
  return ABAS.includes(h) ? h : 'gravadores'
}

export default function App() {
  const [estado, conectado, atualizar] = useEstado()
  const arquivos = estado.arquivos
  const [aba, setAbaEstado] = useState<Aba>(abaDoEndereco)
  const setAba = (a: Aba) => {
    setAbaEstado(a)
    history.replaceState(null, '', a === 'gravadores' ? location.pathname : `#${a}`)
  }
  const [envios, setEnvios] = useState<Envio[]>([])
  const [arrastando, setArrastando] = useState(false)
  const [fechado, setFechado] = useState(false)
  const entrada = useRef<HTMLInputElement>(null)
  const [redes, setRedes] = useState<string[]>([])
  const [tema, setTema] = useTema()
  useEffect(() => {
    api
      .redesLocais()
      .then((r) => setRedes(Array.isArray(r) ? r : []))
      .catch(() => {})
  }, [])

  const enviarTodos = async (lista: FileList | File[]) => {
    for (const f of Array.from(lista)) {
      setEnvios((e) => [...e, { nome: f.name, fracao: 0 }])
      try {
        await api.enviar(f, (fracao) =>
          setEnvios((e) => e.map((x) => (x.nome === f.name ? { ...x, fracao } : x))),
        )
        setEnvios((e) => e.filter((x) => x.nome !== f.name))
        atualizar()
      } catch (err) {
        setEnvios((e) => e.map((x) => (x.nome === f.name ? { ...x, erro: (err as Error).message } : x)))
      }
    }
  }

  const fechar = async () => {
    try {
      await api.encerrar()
    } finally {
      setFechado(true)
    }
  }

  if (fechado) {
    return (
      <main className="pagina">
        <h1>Visor</h1>
        <p>O Visor foi fechado e os arquivos temporários foram apagados. Pode fechar esta aba.</p>
      </main>
    )
  }

  return (
    <main className="pagina">
      <header className="topo vidro">
        <div className="topo-esq">
          <div className="marca">
            <span className="marca-icone">
              <IconeCamera tamanho={20} />
            </span>
            <span className="marca-nome">Visor</span>
            {estado.sistema && <span className="marca-selo">{NOME_SISTEMA[estado.sistema] ?? estado.sistema}</span>}
          </div>
          <nav className="abas principal" role="tablist" aria-label="Navegação principal">
            <button type="button" role="tab" aria-selected={aba === 'gravadores'} onClick={() => setAba('gravadores')}>
              <IconeGravador /> Gravadores
            </button>
            <button type="button" role="tab" aria-selected={aba === 'aovivo'} onClick={() => setAba('aovivo')}>
              <IconeCamera /> Ao vivo
            </button>
            <button type="button" role="tab" aria-selected={aba === 'gravacoes'} onClick={() => setAba('gravacoes')}>
              <IconeHistorico /> Gravações
            </button>
            <button type="button" role="tab" aria-selected={aba === 'arquivos'} onClick={() => setAba('arquivos')}>
              <IconeArquivo /> Arquivos .dav{arquivos.length > 0 && ` (${arquivos.length})`}
            </button>
          </nav>
        </div>
        <div className="topo-acoes">
          {redes.length > 0 && (
            <span className="chip-rede mono" title="Redes deste computador">
              <IconeRede tamanho={14} /> {redes.join(' · ')}
            </span>
          )}
          <button type="button" className="secundario" onClick={() => void fechar()}>
            Fechar o Visor
          </button>
        </div>
      </header>

      {!conectado && (
        <p className="alerta" role="alert">
          Sem contato com o Visor. Ele pode ter sido fechado no terminal.
        </p>
      )}


      {aba === 'gravadores' ? (
        <Gravadores estado={estado} />
      ) : aba === 'aovivo' || aba === 'gravacoes' ? (
        !estado.cofre.aberto ? (
          <Cofre existe={estado.cofre.existe} />
        ) : aba === 'aovivo' ? (
          <AoVivo estado={estado} />
        ) : (
          <Reproducao estado={estado} />
        )
      ) : (
        <>

      <section
        className={`soltar${arrastando ? ' ativo' : ''}`}
        onDragOver={(e) => {
          e.preventDefault()
          setArrastando(true)
        }}
        onDragLeave={() => setArrastando(false)}
        onDrop={(e) => {
          e.preventDefault()
          setArrastando(false)
          void enviarTodos(e.dataTransfer.files)
        }}
      >
        <p>Arraste arquivos .dav para cá</p>
        <button type="button" onClick={() => entrada.current?.click()}>
          Escolher arquivos
        </button>
        <input
          ref={entrada}
          type="file"
          accept=".dav,.DAV"
          multiple
          hidden
          aria-label="Arquivos .dav"
          onChange={(e) => {
            if (e.target.files) void enviarTodos(e.target.files)
            e.target.value = ''
          }}
        />
      </section>

      {envios.map((e) => (
        <div key={e.nome} className="cartao">
          <strong>{e.nome}</strong>
          {e.erro ? (
            <p className="erro">Não foi possível abrir: {e.erro}</p>
          ) : (
            <Barra rotulo="Abrindo" fracao={e.fracao} />
          )}
        </div>
      ))}

      {arquivos.length === 0 && envios.length === 0 && <p className="vazio">Nenhum arquivo aberto ainda.</p>}

      {arquivos.map((a) => (
        <CartaoArquivo key={a.id} arquivo={a} />
      ))}
        </>
      )}
      <button
        type="button"
        role="switch"
        className="tema"
        aria-checked={tema === 'escuro'}
        aria-label="Tema escuro"
        title={tema === 'escuro' ? 'Mudar para o tema claro' : 'Mudar para o tema escuro'}
        onClick={() => setTema(tema === 'escuro' ? 'claro' : 'escuro')}
      >
        <span className="tema-bolha" aria-hidden="true" />
        <span className="tema-op claro" aria-hidden="true">
          <IconeSol tamanho={18} />
        </span>
        <span className="tema-op escuro" aria-hidden="true">
          <IconeLua tamanho={18} />
        </span>
      </button>
    </main>
  )
}

function Barra({ rotulo, fracao }: { rotulo: string; fracao: number }) {
  const pct = Math.round(fracao * 100)
  return (
    <div className="barra">
      <progress max={100} value={pct} aria-label={rotulo} />
      <span>
        {rotulo}… {pct}%
      </span>
    </div>
  )
}

function temAudioSemMP4(info?: Info): boolean {
  return !!info?.canais.some((c) => c.audio && c.audio !== 'AAC' && c.audio !== 'desconhecido')
}

function CartaoArquivo({ arquivo: a }: { arquivo: Arquivo }) {
  const [audio, setAudio] = useState(true)
  const [erro, setErro] = useState('')
  const agir = (f: () => Promise<void>) => {
    setErro('')
    f().catch((e: Error) => setErro(e.message))
  }
  const comWav = temAudioSemMP4(a.info)

  return (
    <article className="cartao" aria-label={a.nome}>
      <header className="cartao-topo">
        <div>
          <strong>{a.nome}</strong> <span className="fraco">{tamanho(a.tamanho)}</span>
        </div>
        <span className={`selo ${a.estado}`}>{ROTULO_ESTADO[a.estado]}</span>
      </header>

      {a.estado === 'baixando' && <Barra rotulo="Baixando do gravador" fracao={a.progresso} />}
      {a.estado === 'lendo' && <Barra rotulo="Lendo o arquivo" fracao={a.progresso} />}
      {a.erro && <p className="erro">{a.erro}</p>}
      {a.info && <TabelaInfo info={a.info} />}

      <div className="acoes">
        {(a.estado === 'pronto' || a.estado === 'convertido' || (a.estado === 'erro' && a.info)) && (
          <>
            {comWav && (
              <label className="interruptor">
                <input type="checkbox" checked={audio} onChange={(e) => setAudio(e.target.checked)} />
                <span>Gerar o áudio em .wav</span>
              </label>
            )}
            <button type="button" onClick={() => agir(() => api.converter(a.id, comWav && audio))}>
              {a.estado === 'convertido' ? 'Converter de novo' : 'Converter para MP4'}
            </button>
          </>
        )}
        {a.estado === 'baixando' && (
          <button type="button" className="secundario" onClick={() => agir(() => api.cancelar(a.id))}>
            Cancelar
          </button>
        )}
        {a.estado === 'convertendo' && (
          <>
            <Barra rotulo="Convertendo" fracao={a.progresso} />
            <button type="button" className="secundario" onClick={() => agir(() => api.cancelar(a.id))}>
              Cancelar
            </button>
          </>
        )}
        {a.estado !== 'convertendo' && a.estado !== 'lendo' && a.estado !== 'baixando' && (
          <a className="botao secundario" href={api.enderecoOriginal(a.id)} download={a.nome}>
            Baixar o .dav
          </a>
        )}
        {a.estado !== 'convertendo' && a.estado !== 'lendo' && a.estado !== 'baixando' && (
          <button type="button" className="secundario" onClick={() => agir(() => api.remover(a.id))}>
            Tirar da lista
          </button>
        )}
      </div>
      {erro && <p className="erro">{erro}</p>}

      {a.resultado && <Resultados id={a.id} saidas={a.resultado.saidas} avisos={a.resultado.avisos} />}
    </article>
  )
}

function TabelaInfo({ info }: { info: Info }) {
  return (
    <>
      <table className="info">
        <thead>
          <tr>
            <th>Canal</th>
            <th>Vídeo</th>
            <th>Início (hora do gravador)</th>
            <th>Fim</th>
            <th>Duração</th>
            <th>Áudio</th>
            <th>Sem gravação</th>
          </tr>
        </thead>
        <tbody>
          {info.canais.map((c) => (
            <tr key={c.canal}>
              <td>{c.canal}</td>
              <td>
                {c.video}
                {c.largura > 0 && ` ${c.largura}×${c.altura}`}
                {c.qps > 0 && `, ${c.qps} quadros/s`}
              </td>
              <td>{horaGravador(c.inicio)}</td>
              <td>{horaGravador(c.fim)}</td>
              <td>{duracao(c.duracaoMs)}</td>
              <td>{c.audio ? `${c.audio}${c.taxaAudio ? `, ${c.taxaAudio} Hz` : ''}` : 'sem áudio'}</td>
              <td>
                {c.buracos.length === 0
                  ? 'nenhum trecho'
                  : c.buracos.length === 1
                    ? `1 trecho (${duracao(Date.parse(c.buracos[0].ate) - Date.parse(c.buracos[0].de))})`
                    : `${c.buracos.length} trechos`}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {info.descartados > 0 && (
        <p className="fraco">
          {tamanho(info.descartados)} do arquivo foram ignorados por não formarem vídeo (arquivo cortado ou com trechos
          estragados).
        </p>
      )}
    </>
  )
}

function Resultados({ id, saidas, avisos }: { id: string; saidas: Saida[]; avisos: string[] }) {
  return (
    <section className="resultados">
      {avisos.map((a) => (
        <p key={a} className="aviso">
          {a}
        </p>
      ))}
      {saidas.map((s, n) => (
        <div key={s.nome} className="saida">
          <div className="saida-topo">
            <div>
              <strong>{s.nome}</strong>{' '}
              <span className="fraco">
                Canal {s.canal}
                {s.parte > 1 && `, parte ${s.parte}`}
                {s.tipo === 'video' ? `, ${s.largura}×${s.altura}` : `, áudio ${s.codec}`}, {duracao(s.duracaoMs)},{' '}
                {tamanho(s.tamanho)}
              </span>
            </div>
            <a className="botao" href={api.enderecoSaida(id, n, true)} download={s.nome}>
              Baixar
            </a>
          </div>
          {s.tipo === 'audio' ? (
            <audio controls preload="metadata" src={api.enderecoSaida(id, n)} />
          ) : navegadorToca(s.codec) ? (
            <video controls preload="metadata" src={api.enderecoSaida(id, n)} />
          ) : (
            <p className="aviso">
              Este navegador não toca {s.codec === 'hvc1' ? 'H.265' : 'este vídeo'}. Baixe o MP4 e abra no VLC ou no
              mpv.
            </p>
          )}
        </div>
      ))}
    </section>
  )
}
