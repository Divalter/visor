import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Configuracao from './Configuracao'
import type { Gravador } from './api'

const g: Gravador = {
  id: 'g1',
  nome: 'Loja',
  endereco: '10.0.0.5',
  portaHttp: 80,
  portaRtsp: 554,
  usuario: 'admin',
  canais: [{ numero: 1, nome: 'Entrada' }],
}

interface Chamada {
  url: string
  init?: RequestInit
}

function simular(config: Record<string, Record<string, string>>, risco = false) {
  const chamadas: Chamada[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      chamadas.push({ url, init })
      if (url.startsWith('/api/gravadores/g1/config?')) {
        const grupos = new URL(url, 'http://x').searchParams.get('grupos')!.split(',')
        const configs: Record<string, Record<string, string>> = {}
        for (const k of grupos) if (config[k]) configs[k] = config[k]
        return new Response(JSON.stringify({ configs, erros: {}, segredos: [] }))
      }
      if (url === '/api/gravadores/g1/config') {
        const corpo = JSON.parse(String(init?.body))
        if (risco && !corpo.confirmarRisco)
          return new Response(JSON.stringify({ risco: true, error: 'arriscado' }), { status: 409 })
        const mudancas = Object.entries(corpo.mudancas as Record<string, string>).map(([chave, depois]) => ({ chave, antes: '?', depois }))
        return new Response(JSON.stringify({ mudancas, conferido: true, copia: '/tmp/copia.txt' }))
      }
      if (url === '/api/gravadores/g1/relogio')
        return new Response(JSON.stringify({ relogio: '2026-12-14T10:00:00Z', deslocamentoMs: 0 }))
      return new Response('{}')
    }),
  )
  return chamadas
}

const gravacoes = (cs: Chamada[]) => cs.filter((c) => c.url === '/api/gravadores/g1/config' && c.init?.method === 'POST')

describe('Configuração do gravador', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('mostra o NTP, revisa e grava só o que mudou', async () => {
    const cs = simular({
      NTP: { 'NTP.Enable': 'false', 'NTP.Address': 'pool.ntp.org', 'NTP.Port': '123', 'NTP.TimeZone': '0' },
      Locales: { 'Locales.DSTEnable': 'true' },
    })
    render(<Configuracao gravador={g} />)
    expect(await screen.findByText(/igual à deste computador/)).toBeInTheDocument()
    const servidor = await screen.findByLabelText('Servidor de hora')
    expect(servidor).toHaveValue('pool.ntp.org')
    fireEvent.change(servidor, { target: { value: 'a.ntp.br' } })
    // A caixa explica cada item; a porta já está certa, os outros 3 mudam.
    const caixa = screen.getByRole('complementary', { name: 'Configuração recomendada' })
    expect(caixa).toHaveTextContent('3 itens mudam')
    expect(caixa).toHaveTextContent('Porta 123')
    expect(screen.getByRole('switch', { name: 'Sincronizar pelo NTP' })).not.toBeChecked()
    // "Aplicar o recomendado" preenche e já abre a revisão.
    fireEvent.click(screen.getByRole('button', { name: 'Aplicar o recomendado' }))
    expect(screen.getByRole('dialog', { name: 'Revisar alterações' })).toBeInTheDocument()
    expect(screen.getByRole('switch', { name: 'Sincronizar pelo NTP' })).toBeChecked()
    expect(caixa).toHaveTextContent('já está com a configuração recomendada')
    fireEvent.click(screen.getByRole('button', { name: 'Gravar no gravador' }))
    expect(await screen.findByText(/Gravado e conferido/)).toBeInTheDocument()
    const corpo = JSON.parse(String(gravacoes(cs)[0].init?.body))
    expect(corpo.mudancas).toEqual({
      'NTP.Address': 'a.ntp.br',
      'NTP.Enable': 'true',
      'NTP.TimeZone': '22',
      'Locales.DSTEnable': 'false',
    })
    expect(corpo.confirmarRisco).toBe(false)
    expect(screen.getByText(/\/tmp\/copia.txt/)).toBeInTheDocument()
  })

  it('pede confirmação de risco antes de mudar a rede', async () => {
    const cs = simular(
      { Network: { 'Network.Hostname': 'nvr', 'Network.eth0.IPAddress': '10.0.0.5', 'Network.eth0.DhcpEnable': '0' } },
      true,
    )
    render(<Configuracao gravador={g} />)
    fireEvent.click(screen.getByRole('tab', { name: 'Rede' }))
    expect(await screen.findByText(/Interface eth0 \(a do cadastro\)/)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('IP'), { target: { value: '10.0.0.6' } })
    fireEvent.click(screen.getByLabelText('DHCP'))
    fireEvent.click(screen.getByRole('button', { name: 'Revisar 2 alterações' }))
    fireEvent.click(screen.getByRole('button', { name: 'Gravar no gravador' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(/tirar o gravador do ar/)
    fireEvent.click(screen.getByRole('button', { name: 'Entendo o risco: gravar' }))
    await waitFor(() => expect(gravacoes(cs)).toHaveLength(2))
    const corpo = JSON.parse(String(gravacoes(cs)[1].init?.body))
    expect(corpo.confirmarRisco).toBe(true)
    // O booleano mantém o jeito do aparelho ("0"/"1").
    expect(corpo.mudancas).toEqual({ 'Network.eth0.IPAddress': '10.0.0.6', 'Network.eth0.DhcpEnable': '1' })
  })

  it('renomeia a câmera', async () => {
    const cs = simular({ ChannelTitle: { 'ChannelTitle[0].Name': 'Entrada' }, Encode: {} })
    render(<Configuracao gravador={g} />)
    fireEvent.click(screen.getByRole('tab', { name: 'Câmeras' }))
    fireEvent.change(await screen.findByLabelText(/Nome da câmera/), { target: { value: 'Portão' } })
    fireEvent.click(screen.getByRole('button', { name: 'Revisar 1 alteração' }))
    fireEvent.click(screen.getByRole('button', { name: 'Gravar no gravador' }))
    await waitFor(() => expect(gravacoes(cs)).toHaveLength(1))
    expect(JSON.parse(String(gravacoes(cs)[0].init?.body)).mudancas).toEqual({ 'ChannelTitle[0].Name': 'Portão' })
  })

  it('não configura gravador só de vídeo', () => {
    render(<Configuracao gravador={{ ...g, semCgi: true }} />)
    expect(screen.getByText(/só libera o vídeo/)).toBeInTheDocument()
  })
})
