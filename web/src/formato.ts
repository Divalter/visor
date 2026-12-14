// Formatação para a tela (pt-BR).

export function tamanho(n: number): string {
  const unidades = ['bytes', 'KB', 'MB', 'GB', 'TB']
  let v = n
  let i = 0
  while (v >= 1024 && i < unidades.length - 1) {
    v /= 1024
    i++
  }
  if (i === 0) return `${n} bytes`
  return `${v.toFixed(1).replace('.', ',')} ${unidades[i]}`
}

export function duracao(ms: number): string {
  if (ms > 0 && ms < 1000) return `${ms} ms`
  const s = Math.round(ms / 1000)
  const h = Math.floor(s / 3600)
  const m = Math.floor(s / 60) % 60
  const seg = s % 60
  const dois = (n: number) => String(n).padStart(2, '0')
  if (h > 0) return `${h}h${dois(m)}min${dois(seg)}s`
  if (m > 0) return `${m}min${dois(seg)}s`
  return `${seg}s`
}

// As datas do arquivo são a hora do gravador, sem fuso: chegam como UTC e
// são mostradas como estão, sem converter para o fuso deste computador.
export function horaGravador(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime()) || d.getUTCFullYear() < 2000) return '—'
  const dois = (n: number) => String(n).padStart(2, '0')
  return `${dois(d.getUTCDate())}/${dois(d.getUTCMonth() + 1)}/${d.getUTCFullYear()} ${dois(d.getUTCHours())}:${dois(d.getUTCMinutes())}:${dois(d.getUTCSeconds())}`
}

// tipoMime monta o tipo que o navegador usa para dizer se toca o vídeo.
export function tipoMime(codec: string): string {
  // "hvc1" sozinho não basta para o navegador: usa um perfil Main comum.
  const c = codec === 'hvc1' ? 'hvc1.1.6.L93.B0' : codec
  return `video/mp4; codecs="${c}"`
}

export function navegadorToca(codec: string): boolean {
  if (typeof document === 'undefined') return false
  return document.createElement('video').canPlayType(tipoMime(codec)) !== ''
}
