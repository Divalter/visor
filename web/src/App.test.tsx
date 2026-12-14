import { render, screen, waitFor, fireEvent } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'
import type { Arquivo } from './api'
import { duracao, horaGravador, tamanho, tipoMime } from './formato'

const convertido: Arquivo = {
  id: 'a1',
  nome: 'camera.dav',
  tamanho: 1536,
  estado: 'convertido',
  progresso: 0,
  info: {
    tamanho: 1536,
    registros: 10,
    descartados: 0,
    canais: [
      {
        canal: 1,
        video: 'H.265',
        largura: 1920,
        altura: 1080,
        qps: 25,
        quadros: 100,
        quadrosChave: 4,
        inicio: '2026-11-30T23:59:50Z',
        fim: '2026-12-01T00:00:03Z',
        duracaoMs: 13000,
        audio: 'G.711 μ-law',
        taxaAudio: 8000,
        buracos: [{ de: '2026-11-30T23:59:52Z', ate: '2026-12-01T00:00:01Z' }],
      },
    ],
  },
  resultado: {
    saidas: [
      { nome: 'camera-c1.mp4', tipo: 'video', canal: 1, parte: 1, codec: 'hvc1', largura: 1920, altura: 1080, duracaoMs: 13000, tamanho: 2048 },
    ],
    descartados: 0,
    avisos: ['canal 1: aviso de teste'],
  },
}

describe('formato', () => {
  it('formata tamanho, duração e hora do gravador', () => {
    expect(tamanho(1536)).toBe('1,5 KB')
    expect(duracao(3723000)).toBe('1h02min03s')
    expect(duracao(13000)).toBe('13s')
    expect(horaGravador('2026-11-30T23:59:50Z')).toBe('30/11/2026 23:59:50')
    expect(horaGravador('0001-01-01T00:00:00Z')).toBe('—')
    expect(tipoMime('hvc1')).toContain('hvc1.1.6.L93.B0')
  })
})

describe('App', () => {
  let chamadas: { url: string; init?: RequestInit }[]
  beforeEach(() => {
    chamadas = []
    vi.stubGlobal('EventSource', undefined)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        chamadas.push({ url, init })
        if (url === '/api/estado') return new Response(JSON.stringify({ arquivos: [convertido] }))
        return new Response(null, { status: 202 })
      }),
    )
  })
  afterEach(() => vi.unstubAllGlobals())

  it('mostra o arquivo, os dados e o aviso de H.265', async () => {
    render(<App />)
    expect(await screen.findByText('camera.dav')).toBeInTheDocument()
    expect(screen.getByText('H.265 1920×1080, 25 quadros/s')).toBeInTheDocument()
    expect(screen.getByText('30/11/2026 23:59:50')).toBeInTheDocument()
    expect(screen.getByText('1 trecho (9s)')).toBeInTheDocument()
    expect(screen.getByText('canal 1: aviso de teste')).toBeInTheDocument()
    // jsdom não toca vídeo nenhum: aparece a orientação de baixar.
    expect(screen.getByText(/não toca H.265/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Baixar' })).toHaveAttribute('href', '/api/arquivos/a1/saidas/0?baixar=1')
  })

  it('converte de novo com o áudio em .wav e o cabeçalho da tela', async () => {
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Converter de novo' }))
    await waitFor(() => expect(chamadas.some((c) => c.url === '/api/arquivos/a1/converter')).toBe(true))
    const init = chamadas.find((x) => x.url === '/api/arquivos/a1/converter')?.init ?? {}
    const cabecalhos = (init.headers ?? {}) as Record<string, string>
    expect(init.method).toBe('POST')
    expect(cabecalhos['X-Davlivre']).toBe('1')
    expect(init.body).toBe(JSON.stringify({ audio: true }))
  })

  it('fecha o davlivre', async () => {
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Fechar o davlivre' }))
    expect(await screen.findByText(/foi fechado/)).toBeInTheDocument()
  })
})
