import { useEffect, useState } from 'react'
import * as api from './api'

// useSituacao pergunta a cada 30 s quais gravadores respondem (só uma
// conexão TCP, sem login). chave muda quando a lista de gravadores muda.
export function useSituacao(chave: string, ativo = true): Record<string, api.Situacao> | null {
  const [s, setS] = useState<Record<string, api.Situacao> | null>(null)
  useEffect(() => {
    if (!ativo || !chave) return
    let vivo = true
    const ler = () =>
      api
        .situacao()
        .then((x) => vivo && setS(x))
        .catch(() => {})
    ler()
    const t = setInterval(ler, 30_000)
    return () => {
      vivo = false
      clearInterval(t)
    }
  }, [chave, ativo])
  return s
}
