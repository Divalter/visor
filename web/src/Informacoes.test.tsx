import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import Informacoes from './Informacoes'
import type { Gravador } from './api'

const detalhesGravador = vi.fn()
vi.mock('./api', () => ({
  detalhesGravador: (...a: unknown[]) => detalhesGravador(...a),
  ehONVIF: (g?: { protocolo?: string }) => g?.protocolo === 'onvif',
}))

const g = {
  id: 'g1',
  nome: 'Recepção',
  endereco: '10.0.0.9',
  portaHttp: 80,
  portaRtsp: 554,
  usuario: 'admin',
  canais: [
    { numero: 1, nome: 'Portão' },
    { numero: 2, nome: 'Doca' },
  ],
} as unknown as Gravador

const detalhes = {
  fabricante: 'FabFicticia',
  modelo: 'NVD 3116',
  firmware: '2.800.0',
  firmwareData: '2022-01-10',
  serie: 'ABC123',
  mac: '00:11:22:33:44:55',
  canais: [{ numero: 1, resolucao: '1920x1080', codec: 'H.265', fps: 20 }],
  cameras: [{ canal: 1, nome: 'LIQ 01 FUNDO', ip: '10.1.1.139', modelo: 'VIP-3220-D', serie: 'IM2H200160606', mac: '18:0d:2c:b7:dc:1a', poe: true, habilitada: true }],
  atualizadoEm: '2026-12-17T09:00:00Z',
}

beforeEach(() => detalhesGravador.mockReset())

describe('Informacoes', () => {
  it('lê e mostra a identificação e as câmeras', async () => {
    detalhesGravador.mockResolvedValue({ detalhes, atualizado: true })
    render(<Informacoes gravador={g} />)

    expect(await screen.findByText('NVD 3116')).toBeInTheDocument()
    expect(detalhesGravador).toHaveBeenCalledWith('g1')
    expect(screen.getByText('00:11:22:33:44:55')).toBeInTheDocument()
    expect(screen.getByText('10.0.0.9:80')).toBeInTheDocument()
    expect(screen.getByText('2.800.0 (2022-01-10)')).toBeInTheDocument()
    // Câmera com resolução; o nome vem do cadastro.
    expect(screen.getByText('1920x1080')).toBeInTheDocument()
    expect(screen.getByText('Portão')).toBeInTheDocument()
    // Câmera IP do NVR (getCameraAll).
    expect(screen.getByText('10.1.1.139')).toBeInTheDocument()
    expect(screen.getByText('LIQ 01 FUNDO')).toBeInTheDocument()
    expect(screen.getByText('VIP-3220-D')).toBeInTheDocument()
  })

  it('o botão Atualizar relê do aparelho', async () => {
    detalhesGravador.mockResolvedValue({ detalhes, atualizado: true })
    render(<Informacoes gravador={g} />)
    await screen.findByText('NVD 3116')
    expect(detalhesGravador).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: 'Atualizar' }))
    await waitFor(() => expect(detalhesGravador).toHaveBeenCalledTimes(2))
  })

  it('mostra o aviso quando o aparelho não responde (dados guardados)', async () => {
    detalhesGravador.mockResolvedValue({ detalhes, atualizado: false, aviso: 'Mostrando os dados guardados: sem resposta' })
    render(<Informacoes gravador={g} />)
    expect(await screen.findByText(/Mostrando os dados guardados/)).toBeInTheDocument()
  })
})
