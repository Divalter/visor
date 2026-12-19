// Tipos e chamadas da tela local. Tudo vai para o próprio Visor
// (mesma origem); nada sai do computador.

export interface Buraco {
  de: string
  ate: string
}

export interface InfoCanal {
  canal: number
  video: string
  largura: number
  altura: number
  qps: number
  quadros: number
  quadrosChave: number
  inicio: string
  fim: string
  duracaoMs: number
  audio?: string
  canaisAudio?: number
  taxaAudio?: number
  quadrosAudio?: number
  buracos: Buraco[]
}

export interface Info {
  tamanho: number
  registros: number
  descartados: number
  canais: InfoCanal[]
}

export interface Saida {
  nome: string
  tipo: 'video' | 'audio'
  canal: number
  parte: number
  codec: string
  largura?: number
  altura?: number
  quadros?: number
  duracaoMs: number
  comAudio?: boolean
  tamanho: number
}

export interface Resultado {
  saidas: Saida[]
  descartados: number
  avisos: string[]
}

export type Estado = 'baixando' | 'lendo' | 'pronto' | 'convertendo' | 'convertido' | 'erro'

export interface Arquivo {
  id: string
  nome: string
  tamanho: number
  estado: Estado
  progresso: number
  info?: Info
  resultado?: Resultado
  erro?: string
}

const CABECALHO = { 'X-Visor': '1' }

async function pedir(metodo: string, caminho: string, corpo?: unknown): Promise<void> {
  await pedirJSON(metodo, caminho, corpo)
}

// ErroAPI leva junto o JSON da resposta de erro (com sinais como semCgi).
export class ErroAPI extends Error {
  constructor(
    msg: string,
    public dados: Record<string, unknown> = {},
  ) {
    super(msg)
  }
}

async function pedirJSON<T>(metodo: string, caminho: string, corpo?: unknown): Promise<T> {
  const r = await fetch(caminho, {
    method: metodo,
    headers: corpo === undefined ? CABECALHO : { ...CABECALHO, 'Content-Type': 'application/json' },
    body: corpo === undefined ? undefined : JSON.stringify(corpo),
  })
  if (!r.ok) {
    let msg = `erro ${r.status}`
    let dados: Record<string, unknown> = {}
    try {
      dados = (await r.json()) as Record<string, unknown>
      if (typeof dados.error === 'string') msg = dados.error
    } catch {
      // resposta sem JSON
    }
    throw new ErroAPI(msg, dados)
  }
  if (r.status === 204) return undefined as T
  const texto = await r.text()
  return (texto ? JSON.parse(texto) : undefined) as T
}

export interface Canal {
  numero: number
  nome: string
  ptz?: boolean // só nos gravadores pelo ONVIF: a câmera tem PTZ
}

// Como o Visor fala com o gravador: API HTTP (Intelbras) ou ONVIF.
export type Protocolo = '' | 'onvif'
export const ehONVIF = (g?: { protocolo?: Protocolo }) => g?.protocolo === 'onvif'

export interface Gravador {
  id: string
  nome: string
  endereco: string
  portaHttp: number
  portaRtsp: number
  usuario: string
  canais: Canal[]
  modelo?: string
  semCgi?: boolean // o aparelho só libera o vídeo (RTSP)
  seguro?: boolean // o aparelho fala a API/ONVIF só por HTTPS (porta 443) e o vídeo por RTSP sobre TLS na mesma porta
  protocolo?: Protocolo
  detalhes?: DetalhesAparelho // última identificação lida do aparelho (guardada no cofre)
}

// EstadoCanal é o estado de codificação do stream principal de uma câmera.
export interface EstadoCanal {
  numero: number
  resolucao?: string
  codec?: string
  fps?: number
  audio?: boolean // a câmera transmite áudio
  movimento?: boolean // detecção de movimento ligada
}

// Capacidades reúne, de todas as fontes, o que uma câmera suporta, para
// mostrar como ícones onde ela aparecer.
export interface Capacidades {
  ptz?: boolean
  audio?: boolean
  movimento?: boolean
  poe?: boolean
  codec?: string
  resolucao?: string
}

// capacidadesCanal junta o que se sabe de um canal: PTZ (do ONVIF), codec,
// resolução, áudio e movimento (da identificação) e PoE (câmera de NVR).
export function capacidadesCanal(g: Gravador, numero: number): Capacidades {
  const canal = g.canais.find((c) => c.numero === numero)
  const est = g.detalhes?.canais?.find((e) => e.numero === numero)
  const cam = g.detalhes?.cameras?.find((c) => c.canal === numero)
  return {
    ptz: canal?.ptz || undefined,
    audio: est?.audio || undefined,
    movimento: est?.movimento || undefined,
    poe: cam?.poe || undefined,
    codec: est?.codec,
    resolucao: est?.resolucao,
  }
}

// CameraRemota é uma câmera IP ligada a um NVR (sem senha).
export interface CameraRemota {
  canal: number
  nome?: string
  ip?: string
  modelo?: string
  serie?: string
  mac?: string
  protocolo?: string
  poe?: boolean
  habilitada?: boolean
}

// DetalhesAparelho: identificação lida do próprio gravador.
export interface DetalhesAparelho {
  fabricante?: string
  modelo?: string
  hardware?: string
  firmware?: string
  firmwareData?: string
  serie?: string
  mac?: string
  canais?: EstadoCanal[]
  cameras?: CameraRemota[]
  atualizadoEm?: string
}

export interface Gravacao {
  id: string
  gravador: string
  canal: number
  destino: string
  inicio: string
  quadros: number
  parada: boolean
  motivo?: string
  terminada: boolean
  duracaoMs?: number
  erro?: string
}

export interface EstadoTela {
  arquivos: Arquivo[]
  cofre: { existe: boolean; aberto: boolean }
  gravadores: Gravador[]
  gravacoes: Gravacao[]
  pastaGravacoes: string
  sistema?: string // linux, windows…
}

export const estadoVazio: EstadoTela = {
  arquivos: [],
  cofre: { existe: false, aberto: false },
  gravadores: [],
  gravacoes: [],
  pastaGravacoes: '',
}

export async function lerEstado(): Promise<EstadoTela> {
  const r = await fetch('/api/estado')
  if (!r.ok) throw new Error(`erro ${r.status}`)
  return { ...estadoVazio, ...((await r.json()) as Partial<EstadoTela>) }
}

export const converter = (id: string, audio: boolean) => pedir('POST', `/api/arquivos/${id}/converter`, { audio })
export const cancelar = (id: string) => pedir('POST', `/api/arquivos/${id}/cancelar`)
export const remover = (id: string) => pedir('DELETE', `/api/arquivos/${id}`)
export const encerrar = () => pedir('POST', '/api/encerrar')

export const enderecoOriginal = (id: string) => `/api/arquivos/${id}/original`

// Cofre e gravadores.
export const criarCofre = (senha: string) => pedir('POST', '/api/cofre/criar', { senha })
export const abrirCofre = (senha: string) => pedir('POST', '/api/cofre/abrir', { senha })
export const fecharCofre = () => pedir('POST', '/api/cofre/fechar')
export const resetarCofre = () => pedir('POST', '/api/cofre/resetar', { confirmacao: 'APAGAR' })
export const trocarSenhaCofre = (atual: string, nova: string) => pedir('POST', '/api/cofre/trocar-senha', { atual, nova })

export interface Cadastro {
  nome: string
  endereco: string
  portaHttp: number
  portaRtsp: number
  usuario: string
  senha: string
  qtdCanais?: number // só quando o aparelho não libera a API (CGI)
  seguro?: boolean // forçar HTTPS (porta 443); o cadastro também detecta sozinho
  protocolo?: Protocolo
}

export interface InfoAparelho {
  modelo: string
  serie?: string
  canais: Canal[]
  relogio: string
  deslocamento: number // nanossegundos (relógio do gravador − deste computador)
  soBasic: boolean
  avisos?: string[]
}

export const salvarGravador = (c: Cadastro, id?: string) =>
  pedirJSON<{ gravador: Gravador; info: InfoAparelho }>(id ? 'PUT' : 'POST', id ? `/api/gravadores/${id}` : '/api/gravadores', c)
export const excluirGravador = (id: string) => pedir('DELETE', `/api/gravadores/${id}`)

export interface AparelhoRede {
  ip: string
  nome?: string
  modelo?: string
  fabricante?: string
  enderecos?: string[]
  cadastrado?: string // id do gravador, se o IP já está no cofre
}

export async function buscarRede(): Promise<AparelhoRede[]> {
  const r = await pedirJSON<{ aparelhos: AparelhoRede[] }>('POST', '/api/rede/buscar')
  return r.aparelhos
}
export interface AchadoVarredura extends AparelhoRede {
  portas?: number[]
  realm?: string
  http?: number
}

export interface Varredura {
  rodando: boolean
  redes: string
  total: number
  feitos: number
  achados: AchadoVarredura[]
  parada: boolean
  duracaoMs: number
}

export interface GravadorImport {
  nome: string
  endereco: string
  portaHttp?: number
  portaRtsp?: number
  usuario: string
  senha: string
  modelo?: string
  protocolo?: Protocolo
}

export interface ResultadoImport {
  nome: string
  endereco: string
  situacao: 'cadastrado' | 'atualizado' | 'senha' | 'fora' | 'semApi' | 'erro'
  detalhe?: string
}

export interface Importacao {
  rodando: boolean
  total: number
  feitos: number
  resultado: ResultadoImport[]
  duracaoMs: number
}

export interface ListaCifrada {
  formato: string
  versao: number
  iter: number
  sal: string
  nonce: string
  cifra: string
}

// Só o que identifica cada gravador de um arquivo cifrado (sem a senha),
// para escolher quais importar.
export interface GravadorPrevia {
  nome: string
  endereco: string
  usuario: string
}

// exportarGravadores: `ids` vazio/omitido exporta todos; senão, só esses.
export const exportarGravadores = (senha: string, ids?: string[]) =>
  pedirJSON<ListaCifrada>('POST', '/api/gravadores/exportar', { senha, ids })

export const importar = (gravadores: GravadorImport[]) =>
  pedirJSON<Importacao>('POST', '/api/gravadores/importar', { versao: 1, gravadores })

// previaImportacao decifra o arquivo e lista quem há (sem senha), para escolher.
export const previaImportacao = (env: ListaCifrada, senha: string) =>
  pedirJSON<{ gravadores: GravadorPrevia[] }>('POST', '/api/gravadores/importar/previa', { ...env, senha })

// importarCifrado: `indices` vazio/omitido importa todos; senão, só essas posições.
export const importarCifrado = (env: ListaCifrada, senha: string, indices?: number[]) =>
  pedirJSON<Importacao>('POST', '/api/gravadores/importar', { ...env, senha, indices })
export const importacao = () => pedirJSON<Importacao>('GET', '/api/gravadores/importar')
export const pararImportacao = () => pedirJSON<Importacao>('POST', '/api/gravadores/importar/parar')

export const redesLocais = async () => (await pedirJSON<{ redes: string[] }>('GET', '/api/rede/locais')).redes
export const varrer = (redes: string) => pedirJSON<Varredura>('POST', '/api/rede/varrer', { redes })
export const varredura = () => pedirJSON<Varredura>('GET', '/api/rede/varredura')
export const pararVarredura = () => pedirJSON<Varredura>('POST', '/api/rede/varredura/parar')
export const enderecoFoto = (id: string, canal: number, baixar = false) =>
  `/api/gravadores/${id}/foto/${canal}${baixar ? '?baixar=1' : ''}`
export const ptz = (id: string, canal: number, codigo: string, iniciar: boolean, velocidade: number) =>
  pedir('POST', `/api/gravadores/${id}/ptz`, { canal, codigo, iniciar, velocidade })

export interface Trecho {
  canal: number
  inicio: string
  fim: string
  caminho: string
  tamanho: number
  tipo?: string
  evento?: string // código do alarme que gravou o trecho (só nos alertas)
}

export async function buscar(id: string, canal: number, de: string, ate: string): Promise<Trecho[]> {
  const q = new URLSearchParams({ canal: String(canal), de, ate })
  const r = await pedirJSON<{ trechos: Trecho[] }>('GET', `/api/gravadores/${id}/busca?${q.toString()}`)
  return r.trechos
}

// buscarAlertas: só as gravações que um alarme disparou, cada uma com o
// código do evento em t.evento. Só nos gravadores Intelbras (API HTTP).
export async function buscarAlertas(id: string, canal: number, de: string, ate: string): Promise<Trecho[]> {
  const q = new URLSearchParams({ canal: String(canal), de, ate })
  const r = await pedirJSON<{ trechos: Trecho[] }>('GET', `/api/gravadores/${id}/alertas?${q.toString()}`)
  return r.trechos
}
export const baixarTrecho = (id: string, t: Trecho) => pedirJSON<{ id: string }>('POST', `/api/gravadores/${id}/baixar`, t)

export const gravar = (gravador: string, canal: number) =>
  pedirJSON<{ id: string; destino: string }>('POST', '/api/gravacoes', { gravador, canal })
export const pararGravacao = (id: string) => pedir('POST', `/api/gravacoes/${id}/parar`)
export const esquecerGravacao = (id: string) => pedir('DELETE', `/api/gravacoes/${id}`)

export const enderecoSaida = (id: string, n: number, baixar = false) =>
  `/api/arquivos/${id}/saidas/${n}${baixar ? '?baixar=1' : ''}`

// enviar manda o arquivo direto no corpo (sem multipart), com progresso.
export function enviar(arquivo: File, progresso: (fracao: number) => void): Promise<void> {
  return new Promise((ok, falha) => {
    const x = new XMLHttpRequest()
    x.open('POST', `/api/arquivos?nome=${encodeURIComponent(arquivo.name)}`)
    x.setRequestHeader('X-Visor', '1')
    x.upload.onprogress = (e) => {
      if (e.lengthComputable) progresso(e.loaded / e.total)
    }
    x.onload = () => {
      if (x.status >= 200 && x.status < 300) ok()
      else {
        let msg = `erro ${x.status}`
        try {
          msg = (JSON.parse(x.responseText) as { error?: string }).error ?? msg
        } catch {
          // resposta sem JSON
        }
        falha(new Error(msg))
      }
    }
    x.onerror = () => falha(new Error('o Visor não respondeu (a tela foi fechada?)'))
    x.send(arquivo)
  })
}

// Configuração do gravador (ADR 0008).
export interface LeituraConfig {
  configs: Record<string, Record<string, string>>
  erros: Record<string, string>
  segredos: string[] | null
}

export interface Mudanca {
  chave: string
  antes: string
  depois: string
}

export interface ResultadoConfig {
  mudancas: Mudanca[]
  conferido: boolean
  divergencias?: Mudanca[]
  avisos?: string[]
  copia?: string
}

export const lerConfig = (id: string, grupos: string[]) =>
  pedirJSON<LeituraConfig>('GET', `/api/gravadores/${id}/config?grupos=${grupos.join(',')}`)
export const gravarConfig = (id: string, mudancas: Record<string, string>, confirmarRisco = false) =>
  pedirJSON<ResultadoConfig>('POST', `/api/gravadores/${id}/config`, { mudancas, confirmado: true, confirmarRisco })
export const capsCodificacao = (id: string, canal: number) =>
  pedirJSON<Record<string, string>>('GET', `/api/gravadores/${id}/caps/${canal}`)
export const relogio = (id: string) =>
  pedirJSON<{ relogio: string; deslocamentoMs: number }>('GET', `/api/gravadores/${id}/relogio`)
export const detalhesGravador = (id: string) =>
  pedirJSON<{ detalhes: DetalhesAparelho; atualizado: boolean; aviso?: string }>('GET', `/api/gravadores/${id}/detalhes`)
export const acertarHora = (id: string) =>
  pedirJSON<{ relogio?: string; deslocamentoMs?: number; aviso?: string }>('POST', `/api/gravadores/${id}/hora`, {})
export const reiniciar = (id: string) => pedir('POST', `/api/gravadores/${id}/reiniciar`, { confirmado: true })

// Situação, teste de conexão e foto do mosaico.
export interface Situacao {
  online: boolean
  ms?: number
}
export const situacao = async () =>
  (await pedirJSON<{ situacao: Record<string, Situacao> }>('GET', '/api/gravadores/situacao')).situacao

export interface Teste {
  achado: AchadoVarredura
  parece: boolean
  ms: number
}
export const testarEndereco = (endereco: string, portaHttp: number, portaRtsp: number) =>
  pedirJSON<Teste>('POST', '/api/rede/testar', { endereco, portaHttp, portaRtsp })

export const salvarFotos = (cameras: { gravador: string; canal: number }[]) =>
  pedirJSON<{ pasta: string; salvas: string[] | null; erros: string[] | null }>('POST', '/api/fotos', { cameras })
