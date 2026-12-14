import { useEffect, useState } from 'react'

// Tema claro/escuro: começa pelo do sistema; a escolha fica guardada.
export type Tema = 'claro' | 'escuro'
const CHAVE = 'visor.tema'

export function temaInicial(): Tema {
  try {
    const t = localStorage.getItem(CHAVE)
    if (t === 'claro' || t === 'escuro') return t
  } catch {
    // sem armazenamento
  }
  return typeof matchMedia === 'function' && matchMedia('(prefers-color-scheme: dark)').matches ? 'escuro' : 'claro'
}

export function aplicarTema(t: Tema) {
  document.documentElement.dataset.tema = t
}

export function useTema(): [Tema, (t: Tema) => void] {
  const [tema, setTema] = useState<Tema>(temaInicial)
  useEffect(() => aplicarTema(tema), [tema])
  const mudar = (t: Tema) => {
    setTema(t)
    try {
      localStorage.setItem(CHAVE, t)
    } catch {
      // só não lembra
    }
  }
  return [tema, mudar]
}
