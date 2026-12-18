// Mostra as tecnologias de uma câmera como ícones (SVG) e chips de texto,
// cada um com tooltip. Usado em todo lugar onde a câmera aparece.
import type { Capacidades } from './api'
import { IconePTZ, IconeAudio, IconeMovimento, IconePoE } from './icones'

// rotuloResolucao encurta "1920x1080" para "1080p" (e 2160+ para "4K").
export function rotuloResolucao(r: string): string {
  const m = /(\d+)\s*[x×]\s*(\d+)/.exec(r)
  if (!m) return r
  const alt = Number(m[2])
  if (alt >= 2160) return '4K'
  if (alt > 0) return `${alt}p`
  return r
}

export function Tecnologias({ cap, tamanho = 15 }: { cap: Capacidades; tamanho?: number }) {
  if (!cap.ptz && !cap.audio && !cap.movimento && !cap.poe && !cap.codec && !cap.resolucao) {
    return null
  }
  const icone = (titulo: string, svg: React.ReactNode) => (
    <span className="tec-icone" title={titulo} aria-label={titulo} role="img">
      {svg}
    </span>
  )
  return (
    <span className="tecnologias" role="group" aria-label="Tecnologias da câmera">
      {cap.codec && (
        <span className="tec-chip" title={`Codec de vídeo ${cap.codec}`}>
          {cap.codec}
        </span>
      )}
      {cap.resolucao && (
        <span className="tec-chip" title={`Resolução ${cap.resolucao.replace('x', '×')}`}>
          {rotuloResolucao(cap.resolucao)}
        </span>
      )}
      {cap.ptz && icone('PTZ — movimento da câmera', <IconePTZ tamanho={tamanho} />)}
      {cap.audio && icone('Áudio', <IconeAudio tamanho={tamanho} />)}
      {cap.movimento && icone('Detecção de movimento', <IconeMovimento tamanho={tamanho} />)}
      {cap.poe && icone('Alimentação PoE', <IconePoE tamanho={tamanho} />)}
    </span>
  )
}
