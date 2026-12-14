// Ícones próprios em SVG (nada de fonte de ícones de fora). Traço simples,
// 24×24, herdam a cor do texto.
import type { ReactNode } from 'react'

function Icone({ children, tamanho = 18 }: { children: ReactNode; tamanho?: number }) {
  return (
    <svg
      className="icone"
      width={tamanho}
      height={tamanho}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.8}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {children}
    </svg>
  )
}

type P = { tamanho?: number }

export const IconeCamera = (p: P) => (
  <Icone {...p}>
    <rect x="3" y="6" width="13" height="12" rx="2.5" />
    <path d="M16 10.5 21 7.5v9l-5-3" />
  </Icone>
)

export const IconeGravador = (p: P) => (
  <Icone {...p}>
    <rect x="3" y="4" width="18" height="7" rx="2" />
    <rect x="3" y="13" width="18" height="7" rx="2" />
    <path d="M7 7.5h.01M7 16.5h.01M11 7.5h6M11 16.5h6" />
  </Icone>
)

export const IconeNovo = (p: P) => (
  <Icone {...p}>
    <circle cx="12" cy="12" r="2.5" />
    <circle cx="12" cy="4" r="1.5" />
    <circle cx="19" cy="17" r="1.5" />
    <circle cx="5" cy="17" r="1.5" />
    <path d="M12 5.5v4M17.7 16.2l-3.6-2.6M6.3 16.2l3.6-2.6" />
  </Icone>
)

export const IconeRadar = (p: P) => (
  <Icone {...p}>
    <circle cx="12" cy="12" r="9" />
    <circle cx="12" cy="12" r="5" />
    <path d="M12 12 18.5 5.5" />
    <circle cx="12" cy="12" r="1" fill="currentColor" />
  </Icone>
)

export const IconeMais = (p: P) => (
  <Icone {...p}>
    <path d="M12 5v14M5 12h14" />
  </Icone>
)

export const IconeImportar = (p: P) => (
  <Icone {...p}>
    <path d="M12 3v12m0 0 4-4m-4 4-4-4" />
    <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
  </Icone>
)

export const IconeExportar = (p: P) => (
  <Icone {...p}>
    <path d="M12 15V3m0 0 4 4m-4-4-4 4" />
    <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
  </Icone>
)

export const IconeBusca = (p: P) => (
  <Icone {...p}>
    <circle cx="11" cy="11" r="6.5" />
    <path d="m20 20-4.2-4.2" />
  </Icone>
)

export const IconeRede = (p: P) => (
  <Icone {...p}>
    <rect x="9" y="3" width="6" height="5" rx="1" />
    <rect x="3" y="16" width="6" height="5" rx="1" />
    <rect x="15" y="16" width="6" height="5" rx="1" />
    <path d="M12 8v4M6 16v-2h12v2" />
  </Icone>
)

export const IconeSol = (p: P) => (
  <Icone {...p}>
    <circle cx="12" cy="12" r="4" />
    <path d="M12 2.5v2M12 19.5v2M4.6 4.6 6 6M18 18l1.4 1.4M2.5 12h2M19.5 12h2M4.6 19.4 6 18M18 6l1.4-1.4" />
  </Icone>
)

export const IconeLua = (p: P) => (
  <Icone {...p}>
    <path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5Z" />
  </Icone>
)

export const IconePlay = (p: P) => (
  <Icone {...p}>
    <path d="M8 5.5v13l10.5-6.5L8 5.5Z" />
  </Icone>
)

export const IconeAjuste = (p: P) => (
  <Icone {...p}>
    <path d="M4 7h10M18 7h2M4 17h4M12 17h8" />
    <circle cx="16" cy="7" r="2" />
    <circle cx="10" cy="17" r="2" />
  </Icone>
)

export const IconeHistorico = (p: P) => (
  <Icone {...p}>
    <path d="M3.5 12a8.5 8.5 0 1 0 2.5-6" />
    <path d="M3.5 4v4h4M12 8v4.5l3 2" />
  </Icone>
)

export const IconeArquivo = (p: P) => (
  <Icone {...p}>
    <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8l-5-5Z" />
    <path d="M14 3v5h5" />
  </Icone>
)

export const IconeCadeado = (p: P) => (
  <Icone {...p}>
    <rect x="5" y="10.5" width="14" height="10" rx="2.5" />
    <path d="M8 10.5V7.5a4 4 0 0 1 8 0v3" />
    <path d="M12 14.5v2.5" />
  </Icone>
)

export const IconeDica = (p: P) => (
  <Icone {...p}>
    <path d="M9 18h6" />
    <path d="M10 21h4" />
    <path d="M12 3a6 6 0 0 0-3.6 10.8c.7.6 1.1 1.3 1.1 2.2h5c0-.9.4-1.6 1.1-2.2A6 6 0 0 0 12 3Z" />
  </Icone>
)
