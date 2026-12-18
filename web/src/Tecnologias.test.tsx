import { render, screen } from '@testing-library/react'
import { describe, it, expect } from 'vitest'
import { Tecnologias, rotuloResolucao } from './Tecnologias'
import { capacidadesCanal, type Gravador } from './api'

const gravador = {
  canais: [
    { numero: 1, nome: 'Entrada', ptz: true },
    { numero: 2, nome: 'Pátio' },
  ],
  detalhes: {
    canais: [
      { numero: 1, codec: 'H.265', resolucao: '1920x1080', audio: true, movimento: true },
      { numero: 2, codec: 'H.264', resolucao: '1280x720' },
    ],
    cameras: [{ canal: 1, poe: true }],
  },
} as unknown as Gravador

describe('capacidadesCanal', () => {
  it('junta PTZ, codec, resolução, áudio, movimento e PoE do canal', () => {
    expect(capacidadesCanal(gravador, 1)).toEqual({
      ptz: true,
      audio: true,
      movimento: true,
      poe: true,
      codec: 'H.265',
      resolucao: '1920x1080',
    })
  })

  it('só o que o canal tem (sem PTZ/áudio/movimento/PoE)', () => {
    expect(capacidadesCanal(gravador, 2)).toEqual({
      ptz: undefined,
      audio: undefined,
      movimento: undefined,
      poe: undefined,
      codec: 'H.264',
      resolucao: '1280x720',
    })
  })
})

describe('rotuloResolucao', () => {
  it('encurta e marca 4K', () => {
    expect(rotuloResolucao('1920x1080')).toBe('1080p')
    expect(rotuloResolucao('1280x720')).toBe('720p')
    expect(rotuloResolucao('3840x2160')).toBe('4K')
    expect(rotuloResolucao('desconhecida')).toBe('desconhecida')
  })
})

describe('Tecnologias', () => {
  it('mostra chips e ícones com tooltip', () => {
    render(<Tecnologias cap={capacidadesCanal(gravador, 1)} />)
    expect(screen.getByText('H.265')).toBeInTheDocument()
    expect(screen.getByText('1080p')).toBeInTheDocument()
    expect(screen.getByLabelText('PTZ — movimento da câmera')).toBeInTheDocument()
    expect(screen.getByLabelText('Áudio')).toBeInTheDocument()
    expect(screen.getByLabelText('Detecção de movimento')).toBeInTheDocument()
    expect(screen.getByLabelText('Alimentação PoE')).toBeInTheDocument()
  })

  it('não mostra os ícones que a câmera não tem', () => {
    render(<Tecnologias cap={capacidadesCanal(gravador, 2)} />)
    expect(screen.getByText('H.264')).toBeInTheDocument()
    expect(screen.queryByLabelText('PTZ — movimento da câmera')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Áudio')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Alimentação PoE')).not.toBeInTheDocument()
  })

  it('não renderiza nada quando não há capacidade', () => {
    const { container } = render(<Tecnologias cap={{}} />)
    expect(container).toBeEmptyDOMElement()
  })
})
