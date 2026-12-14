// Vídeo dos gravadores no navegador. O davlivre manda, numa só conexão por
// aba, as mensagens de todas as câmeras abertas:
//   [quadro u32][tipo u8][tamanho u32][dados]
// tipo 'I' = início ([tamanho do codec][codec][segmento de início do MP4]),
// 'F' = fragmento (moof+mdat), 'E' = estado (JSON).
// O vídeo toca por Media Source Extensions, sem recodificar.

export interface EstadoCamera {
  estado: 'conectando' | 'tocando' | 'erro' | 'fim'
  mensagem?: string
}

export interface PedidoCamera {
  gravador: string
  canal: number
  extra?: boolean // stream extra (menor), para o mosaico
  de?: string // reprodução de gravação (hora do gravador); vazio = ao vivo
  ate?: string
}

type Ouvinte = (tipo: number, dados: Uint8Array) => void

const TIPO_INICIO = 0x49 // 'I'
const TIPO_FRAGMENTO = 0x46 // 'F'
const TIPO_ESTADO = 0x45 // 'E'

function idAleatorio(): string {
  const b = new Uint8Array(16)
  crypto.getRandomValues(b)
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
}

// Leitor junta os pedaços que chegam e separa as mensagens.
export class Leitor {
  private buf = new Uint8Array(0)

  constructor(private entregar: (quadro: number, tipo: number, dados: Uint8Array) => void) {}

  receber(pedaco: Uint8Array) {
    const junto = new Uint8Array(this.buf.length + pedaco.length)
    junto.set(this.buf)
    junto.set(pedaco, this.buf.length)
    let pos = 0
    const v = new DataView(junto.buffer)
    while (junto.length - pos >= 9) {
      const n = v.getUint32(pos + 5)
      if (junto.length - pos - 9 < n) break
      this.entregar(v.getUint32(pos), junto[pos + 4], junto.slice(pos + 9, pos + 9 + n))
      pos += 9 + n
    }
    this.buf = junto.slice(pos)
  }
}

// Fluxo é a conexão de vídeo da aba. Se cair, reconecta e pede de novo as
// câmeras abertas.
class Fluxo {
  private id = idAleatorio()
  private ouvintes = new Map<number, { pedido: PedidoCamera; ouvinte: Ouvinte }>()
  private proximo = 1
  private aberto: Promise<void> | null = null

  private abrir(): Promise<void> {
    if (this.aberto) return this.aberto
    this.aberto = new Promise<void>((pronto, falha) => {
      fetch(`/api/aovivo/${this.id}`)
        .then(async (r) => {
          if (!r.ok || !r.body) throw new Error(`erro ${r.status}`)
          pronto()
          const leitor = new Leitor((q, t, d) => this.ouvintes.get(q)?.ouvinte(t, d))
          const rd = r.body.getReader()
          for (;;) {
            const { done, value } = await rd.read()
            if (done) break
            leitor.receber(value)
          }
          throw new Error('o fluxo de vídeo fechou')
        })
        .catch((e: Error) => {
          falha(e)
          this.aberto = null
          if (this.ouvintes.size === 0) return
          for (const { ouvinte } of this.ouvintes.values()) {
            ouvinte(TIPO_ESTADO, new TextEncoder().encode(JSON.stringify({ estado: 'conectando', mensagem: 'Reconectando com o davlivre…' })))
          }
          setTimeout(() => void this.reabrir(), 2000)
        })
    })
    return this.aberto
  }

  private async reabrir() {
    try {
      await this.abrir()
      for (const [quadro, { pedido }] of this.ouvintes) await this.pedir(quadro, pedido)
    } catch {
      // abrir() já agenda outra tentativa
    }
  }

  private async pedir(quadro: number, pedido: PedidoCamera) {
    const r = await fetch(`/api/aovivo/${this.id}/assistir`, {
      method: 'POST',
      headers: { 'X-Davlivre': '1', 'Content-Type': 'application/json' },
      body: JSON.stringify({ quadro, ...pedido }),
    })
    if (!r.ok) {
      let msg = `erro ${r.status}`
      try {
        msg = ((await r.json()) as { error?: string }).error ?? msg
      } catch {
        // sem JSON
      }
      throw new Error(msg)
    }
  }

  // assistir liga uma câmera; devolve a função que desliga.
  assistir(pedido: PedidoCamera, ouvinte: Ouvinte): () => void {
    const quadro = this.proximo++
    this.ouvintes.set(quadro, { pedido, ouvinte })
    const erro = (e: Error) =>
      ouvinte(TIPO_ESTADO, new TextEncoder().encode(JSON.stringify({ estado: 'erro', mensagem: e.message })))
    this.abrir()
      .then(() => (this.ouvintes.has(quadro) ? this.pedir(quadro, pedido) : undefined))
      .catch(erro)
    return () => {
      if (!this.ouvintes.delete(quadro)) return
      void fetch(`/api/aovivo/${this.id}/parar`, {
        method: 'POST',
        headers: { 'X-Davlivre': '1', 'Content-Type': 'application/json' },
        body: JSON.stringify({ quadro }),
      }).catch(() => undefined)
    }
  }
}

let fluxo: Fluxo | null = null

export function assistir(pedido: PedidoCamera, ouvinte: Ouvinte): () => void {
  fluxo ??= new Fluxo()
  return fluxo.assistir(pedido, ouvinte)
}

export function mseDisponivel(): boolean {
  return typeof MediaSource !== 'undefined'
}

export function tipoMSE(codec: string): string {
  return `video/mp4; codecs="${codec}"`
}

// Reprodutor toca os fragmentos num <video> por MSE.
export class Reprodutor {
  private ms: MediaSource | null = null
  private sb: SourceBuffer | null = null
  private codec = ''
  private fila: Uint8Array[] = []
  private url = ''

  constructor(
    private video: HTMLVideoElement,
    private aoVivo: boolean,
    private falha: (msg: string) => void,
  ) {}

  inicio(dados: Uint8Array) {
    const n = dados[0]
    const codec = new TextDecoder().decode(dados.subarray(1, 1 + n))
    const init = dados.slice(1 + n)
    if (codec !== this.codec || !this.ms) {
      if (!MediaSource.isTypeSupported(tipoMSE(codec))) {
        this.falha(
          codec.startsWith('hvc1') || codec.startsWith('hev1')
            ? 'Este navegador não toca H.265. Use o Chromium/Chrome com aceleração de vídeo, ou mude a câmera para H.264 no gravador.'
            : `Este navegador não toca este vídeo (${codec}).`,
        )
        return
      }
      this.recomecar(codec)
    }
    this.fila.push(init)
    this.andar()
  }

  fragmento(dados: Uint8Array) {
    if (!this.ms) return
    // Fila longa demais: o navegador não está dando conta; espera o próximo início.
    if (this.fila.length > 300) this.fila = []
    this.fila.push(dados)
    this.andar()
  }

  private recomecar(codec: string) {
    this.fechar()
    this.codec = codec
    const ms = new MediaSource()
    this.ms = ms
    this.url = URL.createObjectURL(ms)
    this.video.src = this.url
    ms.addEventListener('sourceopen', () => {
      if (this.ms !== ms) return
      try {
        this.sb = ms.addSourceBuffer(tipoMSE(codec))
        this.sb.mode = 'segments'
        this.sb.addEventListener('updateend', () => this.andar())
        this.andar()
      } catch (e) {
        this.falha(`O navegador recusou o vídeo: ${(e as Error).message}`)
      }
    })
  }

  private andar() {
    const sb = this.sb
    if (!sb || sb.updating || !this.ms || this.ms.readyState !== 'open') return
    const v = this.video
    // Ao vivo: não deixa acumular atraso nem buffer.
    if (sb.buffered.length > 0) {
      const ini = sb.buffered.start(0)
      const fim = sb.buffered.end(sb.buffered.length - 1)
      if (this.aoVivo && fim - v.currentTime > 3) v.currentTime = fim - 0.3
      if (v.currentTime < ini) v.currentTime = ini
      if (v.currentTime - ini > 40) {
        sb.remove(ini, v.currentTime - 20)
        return
      }
    }
    const prox = this.fila.shift()
    if (!prox) return
    try {
      sb.appendBuffer(prox as BufferSource)
    } catch (e) {
      if ((e as DOMException).name === 'QuotaExceededError') {
        this.fila = []
        return
      }
      this.falha(`Falha ao tocar: ${(e as Error).message}`)
    }
    if (v.paused) void v.play().catch(() => undefined)
  }

  fechar() {
    this.fila = []
    this.sb = null
    if (this.ms && this.ms.readyState === 'open') {
      try {
        this.ms.endOfStream()
      } catch {
        // já encerrado
      }
    }
    this.ms = null
    if (this.url) {
      URL.revokeObjectURL(this.url)
      this.url = ''
    }
  }
}

export const tipos = { TIPO_INICIO, TIPO_FRAGMENTO, TIPO_ESTADO }
