import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { Sobreposicao } from './Sobreposicao'
import type { Gravador } from './api'

const lerConfig = vi.fn()
const gravarConfig = vi.fn()
vi.mock('./api', () => ({
  lerConfig: (...a: unknown[]) => lerConfig(...a),
  gravarConfig: (...a: unknown[]) => gravarConfig(...a),
}))

const g = { id: 'g1', nome: 'Gravador', canais: [{ numero: 1, nome: 'Entrada' }] } as unknown as Gravador

const cfg = (extra: Record<string, string> = {}) => ({
  configs: {
    VideoWidget: {
      'VideoWidget[0].ChannelTitle.EncodeBlend': 'false',
      'VideoWidget[0].ChannelTitle.Rect[0]': '0',
      'VideoWidget[0].ChannelTitle.Rect[1]': '8191',
      'VideoWidget[0].TimeTitle.EncodeBlend': 'true',
      'VideoWidget[0].TimeTitle.Rect[0]': '0',
      'VideoWidget[0].TimeTitle.Rect[1]': '0',
      'VideoWidget[0].TimeTitle.ShowWeek': 'false',
      'VideoWidget[0].UserDefinedTitle[0].EncodeBlend': 'false',
      'VideoWidget[0].UserDefinedTitle[0].Text': '',
      'VideoWidget[0].UserDefinedTitle[0].Rect[0]': '0',
      'VideoWidget[0].UserDefinedTitle[0].Rect[1]': '0',
      ...extra,
    },
  },
  erros: {},
  segredos: null,
})

beforeEach(() => {
  lerConfig.mockReset()
  gravarConfig.mockReset()
})

describe('Sobreposicao', () => {
  it('liga o nome da câmera e grava só o EncodeBlend mudado', async () => {
    lerConfig.mockResolvedValue(cfg())
    gravarConfig.mockResolvedValue({ mudancas: [], conferido: true })
    render(<Sobreposicao gravador={g} canal={1} onFechar={() => {}} />)

    const nome = await screen.findByLabelText('Nome da câmera')
    expect(lerConfig).toHaveBeenCalledWith('g1', ['VideoWidget'])
    const gravar = screen.getByRole('button', { name: /Gravar no gravador/ })
    expect(gravar).toBeDisabled() // nada mudou ainda

    fireEvent.click(nome) // liga
    expect(gravar).toBeEnabled()
    fireEvent.click(gravar)

    await waitFor(() => expect(gravarConfig).toHaveBeenCalledWith('g1', { 'VideoWidget[0].ChannelTitle.EncodeBlend': 'true' }))
  })

  it('grava o texto da marca d’água quando ligada', async () => {
    lerConfig.mockResolvedValue(cfg())
    gravarConfig.mockResolvedValue({ mudancas: [], conferido: true })
    render(<Sobreposicao gravador={g} canal={1} onFechar={() => {}} />)

    const marca = await screen.findByLabelText("Marca d'água (texto)")
    fireEvent.click(marca) // liga a marca d'água
    const texto = screen.getByPlaceholderText(/Texto da marca/)
    fireEvent.change(texto, { target: { value: 'Pátio 1' } })
    fireEvent.click(screen.getByRole('button', { name: /Gravar no gravador/ }))

    await waitFor(() =>
      expect(gravarConfig).toHaveBeenCalledWith('g1', {
        'VideoWidget[0].UserDefinedTitle[0].EncodeBlend': 'true',
        'VideoWidget[0].UserDefinedTitle[0].Text': 'Pátio 1',
      }),
    )
  })

  it('avisa quando o gravador não tem VideoWidget', async () => {
    lerConfig.mockResolvedValue({ configs: {}, erros: { VideoWidget: 'não suportado' }, segredos: null })
    render(<Sobreposicao gravador={g} canal={1} onFechar={() => {}} />)
    expect(await screen.findByText(/não oferece a sobreposição/)).toBeInTheDocument()
  })
})
