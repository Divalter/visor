import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { Alertas } from './Gravadores'
import type { Gravador, Trecho } from './api'

const buscarAlertas = vi.fn()
const baixarTrecho = vi.fn()
// Mantém o api real e só troca o que o Alertas chama.
vi.mock('./api', async (orig) => ({
  ...(await orig<typeof import('./api')>()),
  buscarAlertas: (...a: unknown[]) => buscarAlertas(...a),
  baixarTrecho: (...a: unknown[]) => baixarTrecho(...a),
}))

const g = {
  id: 'g1',
  nome: 'Gravador',
  canais: [
    { numero: 1, nome: 'Entrada' },
    { numero: 2, nome: 'Fundos' },
  ],
} as unknown as Gravador

const trechos: Trecho[] = [
  { canal: 1, inicio: '2026-12-17T20:00:00', fim: '2026-12-17T20:01:00', caminho: '/dav/mov.dav', tamanho: 1024, evento: 'VideoMotion' },
  { canal: 1, inicio: '2026-12-17T21:00:00', fim: '2026-12-17T21:01:00', caminho: '/dav/obstr.dav', tamanho: 2048, evento: 'VideoBlind' },
  { canal: 1, inicio: '2026-12-17T22:00:00', fim: '2026-12-17T22:01:00', caminho: '/dav/x.dav', tamanho: 512, evento: 'ImprovavelXYZ' },
]

beforeEach(() => {
  buscarAlertas.mockReset()
  baixarTrecho.mockReset()
})

describe('Alertas', () => {
  it('busca e lista os alertas, traduzindo o evento (e mostrando o código cru quando não conhece)', async () => {
    buscarAlertas.mockResolvedValue(trechos)
    render(<Alertas gravador={g} />)
    fireEvent.click(screen.getByRole('button', { name: 'Buscar alertas' }))

    const tabela = await screen.findByRole('table')
    expect(within(tabela).getByText('Movimento')).toBeInTheDocument()
    expect(within(tabela).getByText('Obstrução (câmera cega)')).toBeInTheDocument()
    // Código não mapeado aparece como veio do gravador.
    expect(within(tabela).getByText('ImprovavelXYZ')).toBeInTheDocument()
    expect(buscarAlertas).toHaveBeenCalledWith('g1', 1, expect.any(String), expect.any(String))
  })

  it('filtra a lista por tipo de alerta', async () => {
    buscarAlertas.mockResolvedValue(trechos)
    render(<Alertas gravador={g} />)
    fireEvent.click(screen.getByRole('button', { name: 'Buscar alertas' }))
    await screen.findByRole('table')

    fireEvent.click(screen.getByRole('button', { name: 'Obstrução (câmera cega)' }))
    const tabela = screen.getByRole('table')
    await waitFor(() => expect(within(tabela).queryByText('Movimento')).toBeNull())
    expect(within(tabela).getByText('Obstrução (câmera cega)')).toBeInTheDocument()
  })

  it('avisa quando não há alerta no período', async () => {
    buscarAlertas.mockResolvedValue([])
    render(<Alertas gravador={g} />)
    fireEvent.click(screen.getByRole('button', { name: 'Buscar alertas' }))
    expect(await screen.findByText(/Nenhum alerta gravado/)).toBeInTheDocument()
  })
})
