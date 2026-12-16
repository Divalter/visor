import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { Arvore } from './Arvore'
import type { Gravador } from './api'

const gravadores = [
  { id: 'g1', nome: 'Loja Centro', endereco: '10.0.0.5', portaHttp: 80, portaRtsp: 554, usuario: 'admin', canais: [{ numero: 1, nome: 'Portão' }, { numero: 2, nome: 'Fundos' }] },
  { id: 'g2', nome: 'Depósito', endereco: '10.0.0.6', portaHttp: 80, portaRtsp: 554, usuario: 'admin', canais: [{ numero: 1, nome: 'Doca' }] },
] as unknown as Gravador[]

function montar() {
  render(<Arvore gravadores={gravadores} situacao={null} escolhas={[]} alternar={vi.fn()} limpar={vi.fn()} />)
  return screen.getByLabelText('Filtrar gravadores e câmeras')
}

describe('Arvore: filtro', () => {
  it('filtra gravadores pelo nome', () => {
    const busca = montar()
    expect(screen.getByText('Loja Centro')).toBeInTheDocument()
    expect(screen.getByText('Depósito')).toBeInTheDocument()
    fireEvent.change(busca, { target: { value: 'depos' } }) // sem acento
    expect(screen.queryByText('Loja Centro')).not.toBeInTheDocument()
    expect(screen.getByText('Depósito')).toBeInTheDocument()
  })

  it('acha a câmera por nome, abre o gravador e mostra só ela (sem acento)', () => {
    const busca = montar()
    fireEvent.change(busca, { target: { value: 'portao' } })
    // Só a Loja Centro (tem a câmera "Portão"); o Depósito some.
    expect(screen.queryByText('Depósito')).not.toBeInTheDocument()
    // Abriu sozinho e listou só o Portão, não o Fundos.
    expect(screen.getByText(/Portão/)).toBeInTheDocument()
    expect(screen.queryByText(/Fundos/)).not.toBeInTheDocument()
  })

  it('avisa quando nada bate', () => {
    const busca = montar()
    fireEvent.change(busca, { target: { value: 'xyz' } })
    expect(screen.getByText(/Nada encontrado/)).toBeInTheDocument()
  })
})
