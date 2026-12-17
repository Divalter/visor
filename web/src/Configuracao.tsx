// Configuração de um gravador (ADR 0008): hora, rede, câmeras, protocolos,
// sistema e todos os campos. Cada seção lê do aparelho, edita localmente,
// mostra o que vai mudar e só grava com confirmação; o servidor guarda uma
// cópia antes e confere depois.
import { useCallback, useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import * as api from './api'
import type { Gravador, Mudanca, ResultadoConfig, CameraRemota } from './api'
import { duracao, horaGravador } from './formato'
import { IconeDica } from './icones'
import ConfigCamera, { DadosCamera } from './ConfigCamera'

type Valores = Record<string, string>

// useSecao carrega grupos de configuração e guarda as edições locais.
function useSecao(id: string, grupos: string[]) {
  const [valores, setValores] = useState<Valores | null>(null)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [segredos, setSegredos] = useState<string[]>([])
  const [edicoes, setEdicoes] = useState<Valores>({})
  const [erro, setErro] = useState('')
  const chave = grupos.join(',')
  const carregar = useCallback(() => {
    setErro('')
    api
      .lerConfig(id, chave.split(','))
      .then((r) => {
        const v: Valores = {}
        for (const g of Object.values(r.configs)) Object.assign(v, g)
        setValores(v)
        setErros(r.erros)
        setSegredos(r.segredos ?? [])
        setEdicoes({})
      })
      .catch((e: Error) => setErro(e.message))
  }, [id, chave])
  useEffect(carregar, [carregar])
  const valor = (k: string) => (k in edicoes ? edicoes[k] : (valores?.[k] ?? ''))
  const mudar = (k: string, v: string) =>
    setEdicoes((e) => {
      const n = { ...e }
      if (valores && valores[k] === v) delete n[k]
      else n[k] = v
      return n
    })
  return { valores, erros, segredos, edicoes, setEdicoes, erro, carregar, valor, mudar }
}

type Secao = ReturnType<typeof useSecao>

const ehVerdade = (v: string) => v === 'true' || v === '1'

// Campo edita uma chave, se o aparelho a tiver.
function Campo({
  s,
  k,
  rotulo,
  tipo = 'texto',
  opcoes,
  dica,
  soLeitura,
}: {
  s: Secao
  k: string
  rotulo: string
  tipo?: 'texto' | 'numero' | 'sim'
  opcoes?: string[]
  dica?: string
  soLeitura?: boolean
}) {
  if (!s.valores || !(k in s.valores)) return null
  const v = s.valor(k)
  const mudou = k in s.edicoes
  if (tipo === 'sim') {
    const original = s.valores[k]
    const numerico = original === '0' || original === '1'
    return (
      <label className={`linha-interruptor${mudou ? ' mudou' : ''}`}>
        <span className="linha-interruptor-texto">
          <strong>{rotulo}</strong>
          {dica && <small className="fraco">{dica}</small>}
        </span>
        <input
          type="checkbox"
          role="switch"
          className="chave"
          aria-label={rotulo}
          checked={ehVerdade(v)}
          disabled={soLeitura}
          onChange={(e) => s.mudar(k, numerico ? (e.target.checked ? '1' : '0') : String(e.target.checked))}
        />
      </label>
    )
  }
  const lista = opcoes && opcoes.length > 0 ? Array.from(new Set([...opcoes, v])) : null
  return (
    <label className={`campo${mudou ? ' mudou' : ''}`}>
      <span>{rotulo}</span>
      {lista ? (
        <select value={v} disabled={soLeitura} onChange={(e) => s.mudar(k, e.target.value)}>
          {lista.map((o) => (
            <option key={o} value={o}>
              {o}
            </option>
          ))}
        </select>
      ) : (
        <input
          type={tipo === 'numero' ? 'number' : 'text'}
          value={v}
          readOnly={soLeitura}
          onChange={(e) => s.mudar(k, e.target.value)}
        />
      )}
      {dica && <small className="fraco">{dica}</small>}
    </label>
  )
}

// Aplicar mostra o que vai mudar, grava com confirmação e oferece desfazer.
function Aplicar({ id, s, aviso, revisar = 0 }: { id: string; s: Secao; aviso?: ReactNode; revisar?: number }) {
  const [revisando, setRevisando] = useState(false)
  // revisar muda quando alguém de fora (ex.: "Aplicar o recomendado") pede
  // para abrir a revisão.
  useEffect(() => {
    if (revisar > 0) setRevisando(true)
  }, [revisar])
  const [risco, setRisco] = useState(false)
  const [ocupado, setOcupado] = useState(false)
  const [erro, setErro] = useState('')
  const [resultado, setResultado] = useState<ResultadoConfig | null>(null)
  const n = Object.keys(s.edicoes).length

  const gravar = async (mudancas: Record<string, string>, confirmarRisco: boolean) => {
    setErro('')
    setOcupado(true)
    try {
      const r = await api.gravarConfig(id, mudancas, confirmarRisco)
      setResultado(r)
      setRevisando(false)
      setRisco(false)
      s.carregar()
    } catch (e) {
      if (e instanceof api.ErroAPI && e.dados.risco) setRisco(true)
      else setErro((e as Error).message)
    } finally {
      setOcupado(false)
    }
  }

  const desfazer = (ms: Mudanca[]) => {
    const volta: Record<string, string> = {}
    for (const m of ms) volta[m.chave] = m.antes
    void gravar(volta, true)
  }

  return (
    <div className="aplicar">
      {resultado && (
        <div className={resultado.conferido ? 'resultado-ok' : 'aviso'}>
          {resultado.mudancas.length === 0 ? (
            <p>Nada mudou.</p>
          ) : (
            <p>
              {resultado.conferido ? '✓ Gravado e conferido no gravador' : 'Gravado'}: {resultado.mudancas.length}{' '}
              {resultado.mudancas.length === 1 ? 'alteração' : 'alterações'}.
            </p>
          )}
          {resultado.divergencias?.map((d) => (
            <p key={d.chave}>
              {d.chave}: pedido “{d.antes}”, ficou “{d.depois}”.
            </p>
          ))}
          {resultado.avisos?.map((a) => <p key={a}>{a}</p>)}
          {resultado.copia && <p className="fraco">Cópia da configuração anterior: {resultado.copia}</p>}
          <div className="acoes">
            {resultado.mudancas.length > 0 && (
              <button type="button" className="secundario" disabled={ocupado} onClick={() => desfazer(resultado.mudancas)}>
                Desfazer
              </button>
            )}
            <button type="button" className="secundario" onClick={() => setResultado(null)}>
              Fechar
            </button>
          </div>
        </div>
      )}
      {n > 0 && !revisando && (
        <div className="acoes">
          <button type="button" onClick={() => setRevisando(true)}>
            Revisar {n} {n === 1 ? 'alteração' : 'alterações'}
          </button>
          <button type="button" className="secundario" onClick={() => s.setEdicoes({})}>
            Descartar
          </button>
        </div>
      )}
      {revisando && n > 0 && (
        <div className="cartao revisao" role="dialog" aria-label="Revisar alterações">
          <h3>O que vai mudar no gravador</h3>
          <table className="info">
            <thead>
              <tr>
                <th>Configuração</th>
                <th>Agora</th>
                <th>Vai ficar</th>
              </tr>
            </thead>
            <tbody>
              {Object.entries(s.edicoes).map(([k, v]) => (
                <tr key={k}>
                  <td>
                    <code>{k}</code>
                  </td>
                  <td>{s.valores?.[k]}</td>
                  <td>
                    <strong>{v}</strong>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {aviso}
          {risco && (
            <p className="erro" role="alert">
              Atenção: essas mudanças (rede ou protocolos) podem tirar o gravador do ar ou expô-lo na rede. Se o acesso cair,
              só dá para voltar no local, pelo monitor do gravador.
            </p>
          )}
          {erro && <p className="erro">{erro}</p>}
          <div className="acoes">
            <button type="button" disabled={ocupado} onClick={() => void gravar(s.edicoes, risco)}>
              {ocupado ? 'Gravando…' : risco ? 'Entendo o risco: gravar' : 'Gravar no gravador'}
            </button>
            <button type="button" className="secundario" onClick={() => setRevisando(false)}>
              Voltar
            </button>
          </div>
        </div>
      )}
    </div>
  )
}

function Estado({ s }: { s: Secao }) {
  if (s.erro) return <p className="erro">{s.erro}</p>
  if (!s.valores) return <p className="fraco">Lendo a configuração do gravador…</p>
  const erros = Object.entries(s.erros)
  return (
    <>
      {erros.map(([g, m]) => (
        <p key={g} className="aviso">
          {g}: {m}
        </p>
      ))}
    </>
  )
}

// ---------- Hora ----------

function Hora({ g }: { g: Gravador }) {
  const s = useSecao(g.id, ['NTP', 'Locales'])
  const [rel, setRel] = useState<{ relogio: string; deslocamentoMs: number } | null>(null)
  const [msg, setMsg] = useState('')
  const lerRelogio = useCallback(() => {
    api
      .relogio(g.id)
      .then(setRel)
      .catch((e: Error) => setMsg(e.message))
  }, [g.id])
  useEffect(lerRelogio, [lerRelogio])
  const [revisar, setRevisar] = useState(0)
  const desl = rel ? Math.round(rel.deslocamentoMs / 1000) : 0
  return (
    <section className="cartao">
      <h3>Relógio</h3>
      {rel ? (
        <p>
          Hora do gravador: <strong>{horaGravador(rel.relogio)}</strong> ·{' '}
          {Math.abs(desl) < 2 ? 'igual à deste computador' : `${duracao(Math.abs(desl) * 1000)} ${desl > 0 ? 'adiantado' : 'atrasado'} em relação a este computador`}
        </p>
      ) : (
        <p className="fraco">Lendo o relógio…</p>
      )}
      <div className="acoes">
        <button
          type="button"
          className="secundario"
          onClick={() =>
            void api
              .acertarHora(g.id)
              .then((r) => {
                setMsg(r.aviso ?? 'Hora acertada com a deste computador.')
                lerRelogio()
              })
              .catch((e: Error) => setMsg(e.message))
          }
        >
          Acertar agora com a hora deste computador
        </button>
        <button type="button" className="secundario" onClick={lerRelogio}>
          Ler de novo
        </button>
      </div>
      {msg && <p className="fraco">{msg}</p>}

      <h3>Sincronizar pela rede (NTP)</h3>
      <Estado s={s} />
      <Recomendado
        s={s}
        aplicar={() => setRevisar((n) => n + 1)}
      />
      <div className="campos">
        <Campo s={s} k="NTP.Enable" rotulo="Sincronizar pelo NTP" tipo="sim" dica="O gravador acerta a hora sozinho, pelo servidor abaixo." />
        <Campo s={s} k="NTP.Address" rotulo="Servidor de hora" />
        <Campo s={s} k="NTP.Port" rotulo="Porta" tipo="numero" />
        <Campo s={s} k="NTP.UpdatePeriod" rotulo="Intervalo (min)" tipo="numero" />
        <Campo s={s} k="NTP.TimeZone" rotulo="Fuso (índice do aparelho)" tipo="numero" dica="22 = Brasília (GMT−3), conferido em campo" />
        <Campo s={s} k="NTP.TimeZoneDesc" rotulo="Fuso (descrição)" soLeitura />
        <Campo s={s} k="Locales.DSTEnable" rotulo="Horário de verão" tipo="sim" dica="O Brasil não tem mais: deixe desligado (uma regra antiga adianta 1 hora)." />
        <Campo s={s} k="Locales.TimeFormat" rotulo="Formato da hora na imagem" />
      </div>
      <Aplicar id={g.id} s={s} revisar={revisar} />
    </section>
  )
}

// O que recomendamos na hora do gravador, item a item, com o porquê.
const RECOMENDADO: { k: string; titulo: string; porque: string; certo: (v: string) => boolean; valor: (original: string) => string }[] = [
  {
    k: 'NTP.Enable',
    titulo: 'Sincronizar pelo NTP',
    porque: 'o gravador acerta a hora sozinho pela rede e não atrasa com o tempo',
    certo: ehVerdade,
    valor: (o) => (o === '0' || o === '1' ? '1' : 'true'),
  },
  { k: 'NTP.Port', titulo: 'Porta 123', porque: 'a porta padrão do NTP', certo: (v) => v === '123', valor: () => '123' },
  { k: 'NTP.TimeZone', titulo: 'Fuso 22', porque: 'Brasília (GMT−3), conferido em campo', certo: (v) => v === '22', valor: () => '22' },
  {
    k: 'Locales.DSTEnable',
    titulo: 'Sem horário de verão',
    porque: 'o Brasil não tem mais; uma regra antiga adiantaria a hora em 1 hora',
    certo: (v) => !ehVerdade(v),
    valor: (o) => (o === '0' || o === '1' ? '0' : 'false'),
  },
]

function Recomendado({ s, aplicar }: { s: Secao; aplicar: () => void }) {
  if (!s.valores) return null
  const itens = RECOMENDADO.filter((r) => s.valores && r.k in s.valores)
  if (itens.length === 0) return null
  const faltam = itens.filter((r) => !r.certo(s.valor(r.k)))
  return (
    <aside className="recomendado" aria-label="Configuração recomendada">
      <div className="recomendado-topo">
        <IconeDica tamanho={18} />
        <strong>Configuração recomendada</strong>
      </div>
      <p className="fraco">
        Com a hora certa, as gravações ficam com o horário real e a busca acha o que você procura. O servidor de hora fica como
        está.
      </p>
      <ul className="recomendado-lista">
        {itens.map((r) => {
          const ok = r.certo(s.valor(r.k))
          return (
            <li key={r.k} className={ok ? 'ok' : ''}>
              <span className="recomendado-marca" aria-hidden="true">
                {ok ? '✓' : '○'}
              </span>
              <span>
                <strong>{r.titulo}</strong> — {r.porque}
                {ok && <span className="sr-only"> (já está assim)</span>}
              </span>
            </li>
          )
        })}
      </ul>
      {faltam.length > 0 ? (
        <div className="acoes">
          <button
            type="button"
            onClick={() => {
              for (const r of faltam) s.mudar(r.k, r.valor(s.valores?.[r.k] ?? ''))
              aplicar()
            }}
          >
            Aplicar o recomendado
          </button>
          <span className="fraco">
            {faltam.length} {faltam.length === 1 ? 'item muda' : 'itens mudam'}; você revisa antes de gravar.
          </span>
        </div>
      ) : (
        <p className="recomendado-ok">✓ O gravador já está com a configuração recomendada.</p>
      )}
    </aside>
  )
}

// ---------- Rede ----------

function Rede({ g }: { g: Gravador }) {
  const s = useSecao(g.id, ['Network'])
  const ifaces = s.valores
    ? Object.keys(s.valores)
        .map((k) => /^Network\.([A-Za-z0-9_]+)\.IPAddress$/.exec(k)?.[1])
        .filter((x): x is string => !!x)
        .sort()
    : []
  return (
    <section className="cartao">
      <p className="aviso">
        Mudar IP, máscara, gateway ou DHCP pode tirar o gravador da rede. Se o IP do cadastro mudar, o Visor procura o
        gravador no IP novo e atualiza o cadastro; se ele não responder, só dá para voltar no local.
      </p>
      <Estado s={s} />
      <div className="campos">
        <Campo s={s} k="Network.Hostname" rotulo="Nome na rede" />
        <Campo s={s} k="Network.Domain" rotulo="Domínio" />
        <Campo s={s} k="Network.DefaultInterface" rotulo="Interface padrão" opcoes={ifaces} />
      </div>
      {ifaces.map((i) => (
        <fieldset key={i} className="grupo-campos">
          <legend>
            Interface {i}
            {s.valores?.[`Network.${i}.IPAddress`] === g.endereco && ' (a do cadastro)'}
          </legend>
          <div className="campos">
            <Campo s={s} k={`Network.${i}.DhcpEnable`} rotulo="DHCP" tipo="sim" />
            <Campo s={s} k={`Network.${i}.IPAddress`} rotulo="IP" />
            <Campo s={s} k={`Network.${i}.SubnetMask`} rotulo="Máscara" />
            <Campo s={s} k={`Network.${i}.DefaultGateway`} rotulo="Gateway" />
            <Campo s={s} k={`Network.${i}.DnsServers[0]`} rotulo="DNS 1" />
            <Campo s={s} k={`Network.${i}.DnsServers[1]`} rotulo="DNS 2" />
            <Campo s={s} k={`Network.${i}.MTU`} rotulo="MTU" tipo="numero" />
            <Campo s={s} k={`Network.${i}.PhysicalAddress`} rotulo="Endereço físico (MAC)" soLeitura />
          </div>
        </fieldset>
      ))}
      <Aplicar id={g.id} s={s} />
    </section>
  )
}

// ---------- Câmeras ----------

const RESOLUCOES_COMUNS = ['3840x2160', '2592x1944', '2688x1520', '2560x1440', '1920x1080', '1280x720', '960x576', '704x576', '704x480', '640x480', '352x288', '352x240']

// capsDe tira da resposta de capacidades a lista de um campo do stream.
function capsDe(caps: Record<string, string> | undefined, stream: string, campo: string): string[] {
  if (!caps) return []
  for (const [k, v] of Object.entries(caps)) {
    if (k.includes(`${stream}[0].Video.${campo}`)) return v.split(',').map((x) => x.trim()).filter(Boolean)
  }
  return []
}

function Stream({ s, n, stream, rotulo, caps }: { s: Secao; n: number; stream: 'MainFormat' | 'ExtraFormat'; rotulo: string; caps?: Record<string, string> }) {
  const p = `Encode[${n}].${stream}[0]`
  if (!s.valores || !Object.keys(s.valores).some((k) => k.startsWith(p + '.'))) return null
  const temRes = `${p}.Video.resolution` in s.valores
  const largura = `${p}.Video.Width`
  const altura = `${p}.Video.Height`
  const resolucoes = capsDe(caps, stream, 'ResolutionTypes').filter((r) => /^\d+x\d+$/.test(r))
  const faixa = capsDe(caps, stream, 'BitRateOptions')
  const fpsMax = capsDe(caps, stream, 'FPSMax')[0]
  const atualWH = `${s.valor(largura)}x${s.valor(altura)}`
  return (
    <fieldset className="grupo-campos">
      <legend>{rotulo}</legend>
      <div className="campos">
        {stream === 'ExtraFormat' && <Campo s={s} k={`${p}.VideoEnable`} rotulo="Ligado" tipo="sim" />}
        <Campo s={s} k={`${p}.Video.Compression`} rotulo="Codec" opcoes={capsDe(caps, stream, 'CompressionTypes').length ? capsDe(caps, stream, 'CompressionTypes') : ['H.264', 'H.265']} dica={stream === 'MainFormat' ? 'H.264 toca em qualquer navegador; H.265 nem sempre.' : undefined} />
        {temRes ? (
          <Campo s={s} k={`${p}.Video.resolution`} rotulo="Resolução" opcoes={resolucoes.length ? resolucoes : RESOLUCOES_COMUNS} />
        ) : (
          largura in s.valores && (
            <label className={`campo${largura in s.edicoes || altura in s.edicoes ? ' mudou' : ''}`}>
              <span>Resolução</span>
              <select
                value={atualWH}
                onChange={(e) => {
                  const [w, h] = e.target.value.split('x')
                  s.mudar(largura, w)
                  s.mudar(altura, h)
                }}
              >
                {Array.from(new Set([...(resolucoes.length ? resolucoes : RESOLUCOES_COMUNS), atualWH])).map((r) => (
                  <option key={r} value={r}>
                    {r}
                  </option>
                ))}
              </select>
            </label>
          )
        )}
        <Campo s={s} k={`${p}.Video.FPS`} rotulo="Quadros por segundo" tipo="numero" dica={fpsMax ? `máximo ${fpsMax}` : undefined} />
        <Campo s={s} k={`${p}.Video.BitRateControl`} rotulo="Controle de taxa" opcoes={['CBR', 'VBR']} />
        <Campo s={s} k={`${p}.Video.BitRate`} rotulo="Taxa (kbps)" tipo="numero" dica={faixa.length === 2 ? `de ${faixa[0]} a ${faixa[1]}` : undefined} />
        <Campo s={s} k={`${p}.Video.Quality`} rotulo="Qualidade (VBR, 1–6)" tipo="numero" />
        <Campo s={s} k={`${p}.Video.GOP`} rotulo="Intervalo entre quadros-chave (GOP)" tipo="numero" />
        <Campo s={s} k={`${p}.Video.Profile`} rotulo="Perfil" opcoes={['Baseline', 'Main', 'High']} />
        <Campo s={s} k={`${p}.AudioEnable`} rotulo="Áudio" tipo="sim" />
      </div>
    </fieldset>
  )
}

function CameraConfig({ g, s, numero, cam, onConfigurar }: { g: Gravador; s: Secao; numero: number; cam?: CameraRemota; onConfigurar: () => void }) {
  const n = numero - 1
  const [caps, setCaps] = useState<Record<string, string> | undefined>()
  const [aberta, setAberta] = useState(false)
  useEffect(() => {
    if (aberta && !caps) api.capsCodificacao(g.id, numero).then(setCaps).catch(() => setCaps({}))
  }, [aberta, caps, g.id, numero])
  const nome = s.valor(`ChannelTitle[${n}].Name`)
  return (
    <details className="cartao camera-config" onToggle={(e) => setAberta((e.target as HTMLDetailsElement).open)}>
      <summary>
        <strong>
          {numero}. {nome || `Câmera ${numero}`}
        </strong>
        {s.valores?.[`Encode[${n}].MainFormat[0].Video.Compression`] && (
          <span className="fraco">
            {' '}
            · {s.valores[`Encode[${n}].MainFormat[0].Video.Compression`]}{' '}
            {s.valores[`Encode[${n}].MainFormat[0].Video.resolution`] ??
              (s.valores[`Encode[${n}].MainFormat[0].Video.Width`] &&
                `${s.valores[`Encode[${n}].MainFormat[0].Video.Width`]}x${s.valores[`Encode[${n}].MainFormat[0].Video.Height`]}`)}
          </span>
        )}
      </summary>
      <div className="campos">
        <Campo s={s} k={`ChannelTitle[${n}].Name`} rotulo="Nome da câmera" dica='"|" quebra a linha na imagem.' />
      </div>
      {cam && <DadosCamera cam={cam} />}
      <button type="button" className="secundario" onClick={onConfigurar}>
        Detecção, imagem e alertas…
      </button>
      {aberta && (
        <>
          <Stream s={s} n={n} stream="MainFormat" rotulo="Stream principal (gravação e tela cheia)" caps={caps} />
          <Stream s={s} n={n} stream="ExtraFormat" rotulo="Stream extra (mosaico)" caps={caps} />
        </>
      )}
    </details>
  )
}

function Cameras({ g }: { g: Gravador }) {
  const s = useSecao(g.id, ['ChannelTitle', 'Encode'])
  const [configCanal, setConfigCanal] = useState<number | null>(null)
  // Dados das câmeras IP (getCameraAll), mostrados junto da codificação.
  const [cameras, setCameras] = useState<CameraRemota[] | undefined>(g.detalhes?.cameras)
  useEffect(() => {
    if (cameras) return
    let vivo = true
    api.detalhesGravador(g.id).then((r) => vivo && setCameras(r.detalhes.cameras ?? [])).catch(() => vivo && setCameras([]))
    return () => {
      vivo = false
    }
  }, [g.id, cameras])
  return (
    <section>
      <Estado s={s} />
      <p className="fraco">
        Abra uma câmera para ver os dados e mudar a codificação (gravadas juntas), ou use “Detecção, imagem e alertas” para
        configurar cada câmera, vê-la ao vivo e acessá-la.
      </p>
      {s.valores &&
        g.canais.map((c) => (
          <CameraConfig key={c.numero} g={g} s={s} numero={c.numero} cam={cameras?.find((x) => x.canal === c.numero)} onConfigurar={() => setConfigCanal(c.numero)} />
        ))}
      <Aplicar id={g.id} s={s} />
      {configCanal !== null && <ConfigCamera gravador={g} canal={configCanal} onFechar={() => setConfigCanal(null)} />}
    </section>
  )
}

// ---------- Protocolos ----------

function Protocolos({ g }: { g: Gravador }) {
  const s = useSecao(g.id, ['RTSP', 'UserGlobal', 'SSHD', 'UPnP', 'DDNS'])
  const ddns = s.valores
    ? Array.from(new Set(Object.keys(s.valores).map((k) => /^DDNS\[(\d+)\]/.exec(k)?.[1]).filter((x): x is string => !!x)))
    : []
  return (
    <section className="cartao">
      <p className="aviso">
        Desligar o RTSP ou trocar a porta corta o vídeo (aqui e em outros sistemas). Ligar UPnP ou DDNS pode expor o gravador na
        internet.
      </p>
      <Estado s={s} />
      <fieldset className="grupo-campos">
        <legend>Vídeo (RTSP)</legend>
        <div className="campos">
          <Campo s={s} k="RTSP.Enable" rotulo="RTSP ligado" tipo="sim" />
          <Campo s={s} k="RTSP.Port" rotulo="Porta RTSP" tipo="numero" dica="O cadastro acompanha a porta nova." />
          <Campo s={s} k="RTSP.RTP.StartPort" rotulo="RTP: primeira porta" tipo="numero" />
          <Campo s={s} k="RTSP.RTP.EndPort" rotulo="RTP: última porta" tipo="numero" />
        </div>
      </fieldset>
      <fieldset className="grupo-campos">
        <legend>ONVIF e SSH</legend>
        <div className="campos">
          <Campo s={s} k="UserGlobal.OnvifLoginCheck" rotulo="ONVIF exige usuário e senha" tipo="sim" dica="Desligado, qualquer um na rede acessa o ONVIF." />
          <Campo s={s} k="SSHD.Enable" rotulo="SSH ligado" tipo="sim" dica="Só para manutenção; o normal é desligado." />
          <Campo s={s} k="SSHD.Port" rotulo="Porta SSH" tipo="numero" />
        </div>
      </fieldset>
      <fieldset className="grupo-campos">
        <legend>Internet (UPnP e DDNS)</legend>
        <div className="campos">
          <Campo s={s} k="UPnP.Enable" rotulo="UPnP (abre portas no roteador)" tipo="sim" />
          {ddns.map((i) => (
            <Campo key={i} s={s} k={`DDNS[${i}].Enable`} rotulo={`DDNS ${s.valores?.[`DDNS[${i}].Protocol`] ?? i}`} tipo="sim" dica={s.valores?.[`DDNS[${i}].HostName`]} />
          ))}
        </div>
      </fieldset>
      <Aplicar id={g.id} s={s} />
    </section>
  )
}

// ---------- Sistema e avançado ----------

function Sistema({ g }: { g: Gravador }) {
  const s = useSecao(g.id, ['General'])
  const [msg, setMsg] = useState('')
  return (
    <section className="cartao">
      <Estado s={s} />
      <div className="campos">
        <Campo s={s} k="General.MachineName" rotulo="Nome do aparelho" />
        <Campo s={s} k="General.MachineID" rotulo="Número do aparelho" />
        <Campo s={s} k="General.LocalNo" rotulo="Número local (controle remoto)" tipo="numero" />
        <Campo s={s} k="General.MaxOnlineUsers" rotulo="Máximo de usuários conectados" tipo="numero" />
      </div>
      <Aplicar id={g.id} s={s} />
      <h3>Reiniciar</h3>
      <p className="fraco">As câmeras e a gravação param por alguns minutos. Gravações em curso neste computador são salvas antes.</p>
      <button
        type="button"
        className="secundario"
        onClick={() => {
          if (window.confirm(`Reiniciar "${g.nome}" agora?`))
            void api
              .reiniciar(g.id)
              .then(() => setMsg('Reinício pedido. O gravador volta em alguns minutos.'))
              .catch((e: Error) => setMsg(e.message))
        }}
      >
        Reiniciar o gravador
      </button>
      {msg && <p className="fraco">{msg}</p>}
    </section>
  )
}

const GRUPOS = ['NTP', 'Locales', 'Network', 'RTSP', 'Encode', 'ChannelTitle', 'UPnP', 'DDNS', 'SSHD', 'UserGlobal', 'General']

function GrupoAvancado({ g, grupo, filtro }: { g: Gravador; grupo: string; filtro: string }) {
  const s = useSecao(g.id, [grupo])
  const chaves = s.valores ? Object.keys(s.valores).sort().filter((k) => k.toLowerCase().includes(filtro.toLowerCase())) : []
  return (
    <>
      <Estado s={s} />
      <table className="info avancado">
        <tbody>
          {chaves.map((k) => (
            <tr key={k} className={k in s.edicoes ? 'mudou' : ''}>
              <td>
                <code>{k}</code>
              </td>
              <td>
                {s.segredos.includes(k) ? (
                  <span className="fraco">(senha: não aparece nem é gravada por aqui)</span>
                ) : (
                  <input aria-label={k} value={s.valor(k)} onChange={(e) => s.mudar(k, e.target.value)} />
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <Aplicar id={g.id} s={s} />
    </>
  )
}

function Avancado({ g }: { g: Gravador }) {
  const [grupo, setGrupo] = useState('NTP')
  const [filtro, setFiltro] = useState('')
  return (
    <section className="cartao">
      <p className="fraco">Todos os campos de cada grupo, como o gravador mostra. Só para quem sabe o que cada um faz.</p>
      <div className="barra-acoes">
        <select aria-label="Grupo" value={grupo} onChange={(e) => setGrupo(e.target.value)}>
          {GRUPOS.map((x) => (
            <option key={x}>{x}</option>
          ))}
        </select>
        <input aria-label="Filtrar" placeholder="Filtrar campos" value={filtro} onChange={(e) => setFiltro(e.target.value)} />
      </div>
      <GrupoAvancado key={grupo} g={g} grupo={grupo} filtro={filtro} />
    </section>
  )
}

const ABAS = [
  ['hora', 'Hora'],
  ['rede', 'Rede'],
  ['cameras', 'Câmeras'],
  ['protocolos', 'Protocolos'],
  ['sistema', 'Sistema'],
  ['avancado', 'Avançado'],
] as const

export default function Configuracao({ gravador: g }: { gravador: Gravador }) {
  const [aba, setAba] = useState<(typeof ABAS)[number][0]>('hora')
  if (g.semCgi) return <p className="aviso">Este gravador só libera o vídeo (sem API): não dá para configurá-lo por aqui.</p>
  return (
    <section>
      <div className="abas sub" role="tablist">
        {ABAS.map(([k, r]) => (
          <button key={k} type="button" role="tab" aria-selected={aba === k} onClick={() => setAba(k)}>
            {r}
          </button>
        ))}
      </div>
      {aba === 'hora' && <Hora g={g} />}
      {aba === 'rede' && <Rede g={g} />}
      {aba === 'cameras' && <Cameras g={g} />}
      {aba === 'protocolos' && <Protocolos g={g} />}
      {aba === 'sistema' && <Sistema g={g} />}
      {aba === 'avancado' && <Avancado g={g} />}
    </section>
  )
}
