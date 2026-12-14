import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Reproducao from './Reproducao'
import type { EstadoTela } from './api'

const estado = {
  arquivos: [],
  cofre: { existe: true, aberto: true },
  gravacoes: [],
  pastaGravacoes: '/tmp',
  gravadores: [
    { id: 'g1', nome: 'Loja 1', endereco: '10.0.0.5', portaHttp: 80, portaRtsp: 554, usuario: 'admin', canais: [{ numero: 1, nome: 'Portão' }, { numero: 2, nome: 'Fundos' }] },
    { id: 'g2', nome: 'Antigo', endereco: '10.0.0.6', portaHttp: 80, portaRtsp: 554, usuario: 'admin', semCgi: true, canais: [{ numero: 1, nome: 'Rua' }] },
  ],
} as unknown as EstadoTela

describe('Aba Gravações', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('busca em várias câmeras, mostra a linha do tempo e assiste juntas', async () => {
    const urls: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        urls.push(url)
        if (url.startsWith('/api/gravadores/g1/busca?'))
          return new Response(
            JSON.stringify({
              trechos: [
                { canal: 1, inicio: '2026-12-14T08:00:00Z', fim: '2026-12-14T09:30:00Z', caminho: '/a.dav', tamanho: 1048576 },
                { canal: 1, inicio: '2026-12-14T10:00:00Z', fim: '2026-12-14T10:15:00Z', caminho: '/b.dav', tamanho: 2048 },
              ],
            }),
          )
        if (url === '/api/gravadores/g1/baixar') {
          expect(JSON.parse(String(init?.body)).caminho).toBe('/b.dav')
          return new Response(JSON.stringify({ id: 'x' }))
        }
        return new Response(JSON.stringify({ situacao: {} }))
      }),
    )
    render(<Reproducao estado={estado} />)
    expect(screen.getByRole('button', { name: 'Buscar' })).toBeDisabled()
    // Gravadores recolhidos: expande e escolhe.
    fireEvent.click(screen.getByRole('button', { name: /^Loja 1/ }))
    fireEvent.click(screen.getByRole('button', { name: '01 · Portão' }))
    fireEvent.click(screen.getByRole('button', { name: /^Antigo/ }))
    fireEvent.click(screen.getByRole('button', { name: '01 · Rua' }))
    fireEvent.change(screen.getByLabelText('De (hora do gravador)'), { target: { value: '2026-12-14T06:00' } })
    fireEvent.change(screen.getByLabelText('Até'), { target: { value: '2026-12-14T12:00' } })
    fireEvent.click(screen.getByRole('button', { name: 'Buscar' }))

    expect(await screen.findByText('1h45min00s gravados')).toBeInTheDocument()
    expect(screen.getByText('sem busca (só vídeo)')).toBeInTheDocument()
    // Só o gravador com API é consultado, com o período digitado.
    const busca = urls.filter((u) => u.includes('/busca?'))
    expect(busca).toHaveLength(1)
    expect(busca[0]).toContain('de=2026-12-14T06%3A00')
    expect(screen.getByText('2 trechos')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Assistir todas juntas do início' }))
    expect(screen.getByText(/Assistindo de 14\/12\/2026 06:00:00 até 12:00/)).toBeInTheDocument()
    // jsdom não tem MSE: as duas câmeras avisam em vez de quebrar.
    expect(screen.getAllByText(/não consegue tocar o vídeo/)).toHaveLength(2)

    fireEvent.click(screen.getAllByRole('button', { name: 'Baixar' })[1])
    expect(await screen.findByRole('button', { name: 'Na aba Arquivos' })).toBeInTheDocument()
  })

  it('aceita no máximo 4 câmeras', () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ situacao: {} }))))
    const muitas = {
      ...estado,
      gravadores: [{ ...estado.gravadores[0], canais: [1, 2, 3, 4, 5].map((n) => ({ numero: n, nome: `C${n}` })) }],
    } as EstadoTela
    render(<Reproducao estado={muitas} />)
    fireEvent.click(screen.getByRole('button', { name: /^Loja 1/ }))
    for (const n of [1, 2, 3, 4, 5]) fireEvent.click(screen.getByRole('button', { name: `0${n} · C${n}` }))
    expect(screen.getByText('No máximo 4 câmeras por vez.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '05 · C5' })).toHaveAttribute('aria-pressed', 'false')
  })
})
