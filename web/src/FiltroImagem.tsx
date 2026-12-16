// Ajuste de imagem do vídeo, aplicado a todo <video> por uma variável CSS no
// raiz (--filtro-video). Vale no ao vivo e na reprodução, e é lembrado entre
// sessões. A nitidez usa um filtro SVG de convolução (feConvolveMatrix), que
// só entra na cadeia quando está acima de zero.
import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'

interface Ajuste {
  brilho: number
  contraste: number
  saturacao: number
  matiz: number
  nitidez: number
  desfoque: number
  sepia: number
  pb: boolean
  inverter: boolean
}

const PADRAO: Ajuste = {
  brilho: 100,
  contraste: 100,
  saturacao: 100,
  matiz: 0,
  nitidez: 0,
  desfoque: 0,
  sepia: 0,
  pb: false,
  inverter: false,
}
const CHAVE = 'visor.filtro-imagem'
const SVG_NITIDEZ = 'visor-nitidez'

const ehPadrao = (a: Ajuste) =>
  a.brilho === 100 &&
  a.contraste === 100 &&
  a.saturacao === 100 &&
  a.matiz === 0 &&
  a.nitidez === 0 &&
  a.desfoque === 0 &&
  a.sepia === 0 &&
  !a.pb &&
  !a.inverter

function ler(): Ajuste {
  try {
    return { ...PADRAO, ...(JSON.parse(localStorage.getItem(CHAVE) ?? '') as Partial<Ajuste>) }
  } catch {
    return PADRAO
  }
}

// forcaNitidez converte 0–100 na intensidade k do núcleo de convolução.
const forcaNitidez = (n: number) => (n / 100) * 1.2

// filtroCSS monta a string de filtro CSS, ou undefined quando é o padrão.
export function filtroCSS(a: Ajuste): string | undefined {
  if (ehPadrao(a)) return undefined
  const partes: string[] = []
  if (a.brilho !== 100) partes.push(`brightness(${a.brilho}%)`)
  if (a.contraste !== 100) partes.push(`contrast(${a.contraste}%)`)
  if (a.pb) partes.push('grayscale(1)')
  else if (a.saturacao !== 100) partes.push(`saturate(${a.saturacao}%)`)
  if (a.matiz !== 0) partes.push(`hue-rotate(${a.matiz}deg)`)
  if (a.sepia !== 0) partes.push(`sepia(${a.sepia}%)`)
  if (a.desfoque !== 0) partes.push(`blur(${(a.desfoque / 25).toFixed(2)}px)`)
  if (a.inverter) partes.push('invert(1)')
  if (a.nitidez !== 0) partes.push(`url(#${SVG_NITIDEZ})`)
  return partes.length > 0 ? partes.join(' ') : undefined
}

// useFiltroImagem devolve o botão "Imagem" (com o painel de ajuste) para pôr
// na barra de ações. O efeito escreve --filtro-video no raiz, então todo
// vídeo da tela acompanha.
export function useFiltroImagem(): ReactNode {
  const [a, setA] = useState<Ajuste>(ler)
  const [aberto, setAberto] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const css = filtroCSS(a)
    const raiz = document.documentElement
    if (css) raiz.style.setProperty('--filtro-video', css)
    else raiz.style.removeProperty('--filtro-video')
    localStorage.setItem(CHAVE, JSON.stringify(a))
  }, [a])

  useEffect(() => {
    if (!aberto) return
    const fora = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setAberto(false)
    }
    document.addEventListener('mousedown', fora)
    return () => document.removeEventListener('mousedown', fora)
  }, [aberto])

  const ativo = !ehPadrao(a)
  const campo = (
    k: 'brilho' | 'contraste' | 'saturacao' | 'matiz' | 'nitidez' | 'desfoque' | 'sepia',
    rotulo: string,
    min: number,
    max: number,
    sufixo = '%',
  ) => (
    <label className="filtro-linha">
      <span>{rotulo}</span>
      <input
        type="range"
        min={min}
        max={max}
        value={a[k]}
        disabled={k === 'saturacao' && a.pb}
        onChange={(e) => setA({ ...a, [k]: Number(e.target.value) })}
      />
      <span className="mono">
        {a[k]}
        {sufixo}
      </span>
    </label>
  )

  const k = forcaNitidez(a.nitidez)

  return (
    <div className="filtro-imagem" ref={ref}>
      {a.nitidez !== 0 && (
        <svg className="filtro-svg" width="0" height="0" aria-hidden="true">
          <filter id={SVG_NITIDEZ} x="0" y="0" width="100%" height="100%">
            <feConvolveMatrix order="3" preserveAlpha="true" divisor="1" kernelMatrix={`0 ${-k} 0 ${-k} ${1 + 4 * k} ${-k} 0 ${-k} 0`} />
          </filter>
        </svg>
      )}
      <button type="button" className={`secundario${ativo ? ' tem-filtro' : ''}`} aria-expanded={aberto} onClick={() => setAberto((x) => !x)}>
        Imagem{ativo ? ' •' : ''}
      </button>
      {aberto && (
        <div className="filtro-popover" role="group" aria-label="Ajuste de imagem">
          {campo('brilho', 'Brilho', 50, 150)}
          {campo('contraste', 'Contraste', 50, 150)}
          {campo('saturacao', 'Saturação', 0, 200)}
          {campo('matiz', 'Matiz', 0, 360, '°')}
          {campo('nitidez', 'Nitidez', 0, 100)}
          {campo('desfoque', 'Desfoque', 0, 100)}
          {campo('sepia', 'Sépia', 0, 100)}
          <label className="interruptor">
            <input type="checkbox" checked={a.pb} onChange={(e) => setA({ ...a, pb: e.target.checked })} />
            <span>Preto e branco</span>
          </label>
          <label className="interruptor">
            <input type="checkbox" checked={a.inverter} onChange={(e) => setA({ ...a, inverter: e.target.checked })} />
            <span>Inverter cores</span>
          </label>
          <button type="button" className="secundario pequeno" disabled={!ativo} onClick={() => setA(PADRAO)}>
            Restaurar
          </button>
        </div>
      )}
    </div>
  )
}
