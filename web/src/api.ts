// Tipos e chamadas da tela local. Tudo vai para o próprio davlivre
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

export type Estado = 'lendo' | 'pronto' | 'convertendo' | 'convertido' | 'erro'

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

const CABECALHO = { 'X-Davlivre': '1' }

async function pedir(metodo: string, caminho: string, corpo?: unknown): Promise<void> {
  const r = await fetch(caminho, {
    method: metodo,
    headers: corpo === undefined ? CABECALHO : { ...CABECALHO, 'Content-Type': 'application/json' },
    body: corpo === undefined ? undefined : JSON.stringify(corpo),
  })
  if (!r.ok) {
    let msg = `erro ${r.status}`
    try {
      const j = (await r.json()) as { error?: string }
      if (j.error) msg = j.error
    } catch {
      // resposta sem JSON
    }
    throw new Error(msg)
  }
}

export async function lerEstado(): Promise<Arquivo[]> {
  const r = await fetch('/api/estado')
  if (!r.ok) throw new Error(`erro ${r.status}`)
  const j = (await r.json()) as { arquivos: Arquivo[] }
  return j.arquivos
}

export const converter = (id: string, audio: boolean) => pedir('POST', `/api/arquivos/${id}/converter`, { audio })
export const cancelar = (id: string) => pedir('POST', `/api/arquivos/${id}/cancelar`)
export const remover = (id: string) => pedir('DELETE', `/api/arquivos/${id}`)
export const encerrar = () => pedir('POST', '/api/encerrar')

export const enderecoSaida = (id: string, n: number, baixar = false) =>
  `/api/arquivos/${id}/saidas/${n}${baixar ? '?baixar=1' : ''}`

// enviar manda o arquivo direto no corpo (sem multipart), com progresso.
export function enviar(arquivo: File, progresso: (fracao: number) => void): Promise<void> {
  return new Promise((ok, falha) => {
    const x = new XMLHttpRequest()
    x.open('POST', `/api/arquivos?nome=${encodeURIComponent(arquivo.name)}`)
    x.setRequestHeader('X-Davlivre', '1')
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
    x.onerror = () => falha(new Error('o davlivre não respondeu (a tela foi fechada?)'))
    x.send(arquivo)
  })
}
