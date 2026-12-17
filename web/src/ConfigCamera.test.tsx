import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import ConfigCamera from './ConfigCamera'
import type { Gravador } from './api'

const lerConfig = vi.fn()
const gravarConfig = vi.fn()
vi.mock('./api', () => ({
  lerConfig: (...a: unknown[]) => lerConfig(...a),
  gravarConfig: (...a: unknown[]) => gravarConfig(...a),
}))

const g = { id: 'g1', nome: 'Gravador', canais: [{ numero: 1, nome: 'Entrada' }] } as unknown as Gravador

const cfg = () => ({
  configs: {
    MotionDetect: {
      'MotionDetect[0].Enable': 'false',
      'MotionDetect[0].MotionDetectWindow[0].Sensitive': '60',
      'MotionDetect[0].MotionDetectWindow[0].Region[0]': '0',
      'MotionDetect[0].MotionDetectWindow[0].Region[1]': '0',
      'MotionDetect[0].EventHandler.RecordEnable': 'true',
      'MotionDetect[0].EventHandler.TimeSection[0][0]': '1 00:00:00-24:00:00',
    },
    VideoColor: {
      'VideoColor[0][0].Brightness': '50',
      'VideoColor[0][0].Contrast': '50',
    },
    LossDetect: {
      'LossDetect[0].Enable': 'false',
      'LossDetect[0].EventHandler.RecordEnable': 'false',
    },
    BlindDetect: {
      'BlindDetect[0].Enable': 'false',
    },
  },
  erros: {},
  segredos: null,
})

beforeEach(() => {
  lerConfig.mockReset()
  gravarConfig.mockReset()
})

describe('ConfigCamera', () => {
  it('lê os quatro grupos e grava movimento com sensibilidade', async () => {
    lerConfig.mockResolvedValue(cfg())
    gravarConfig.mockResolvedValue({ mudancas: [], conferido: true })
    render(<ConfigCamera gravador={g} canal={1} onFechar={() => {}} />)

    const liga = await screen.findByLabelText('Detecção de movimento')
    expect(lerConfig).toHaveBeenCalledWith('g1', ['MotionDetect', 'VideoColor', 'LossDetect', 'BlindDetect'])
    const gravar = screen.getByRole('button', { name: /Gravar no gravador/ })
    expect(gravar).toBeDisabled()

    fireEvent.click(liga) // liga o movimento
    fireEvent.change(screen.getByLabelText('Sensibilidade'), { target: { value: '80' } })
    fireEvent.click(gravar)

    await waitFor(() =>
      expect(gravarConfig).toHaveBeenCalledWith('g1', {
        'MotionDetect[0].Enable': 'true',
        'MotionDetect[0].MotionDetectWindow[0].Sensitive': '80',
      }),
    )
  })

  it('pinta a área de detecção e grava o bitmask da linha', async () => {
    lerConfig.mockResolvedValue(cfg())
    gravarConfig.mockResolvedValue({ mudancas: [], conferido: true })
    render(<ConfigCamera gravador={g} canal={1} onFechar={() => {}} />)

    fireEvent.click(await screen.findByLabelText('Detecção de movimento'))
    fireEvent.click(screen.getByLabelText('linha 1 coluna 1')) // bit 0 → 1
    fireEvent.click(screen.getByLabelText('linha 1 coluna 3')) // bit 2 → 4
    fireEvent.click(screen.getByRole('button', { name: /Gravar no gravador/ }))

    await waitFor(() => {
      const [, enviado] = gravarConfig.mock.calls[0] as [string, Record<string, string>]
      expect(enviado['MotionDetect[0].MotionDetectWindow[0].Region[0]']).toBe('5') // 1 + 4
    })
  })

  it('mostra o fim de dia 24:00 como 23:59 e grava a agenda mudada', async () => {
    lerConfig.mockResolvedValue(cfg())
    gravarConfig.mockResolvedValue({ mudancas: [], conferido: true })
    render(<ConfigCamera gravador={g} canal={1} onFechar={() => {}} />)

    fireEvent.click(await screen.findByLabelText('Detecção de movimento'))
    expect((screen.getByLabelText('Dom fim') as HTMLInputElement).value).toBe('23:59') // 24:00 → 23:59
    fireEvent.change(screen.getByLabelText('Dom início'), { target: { value: '08:00' } })
    fireEvent.click(screen.getByRole('button', { name: /Gravar no gravador/ }))

    await waitFor(() => {
      const [, enviado] = gravarConfig.mock.calls[0] as [string, Record<string, string>]
      expect(enviado['MotionDetect[0].EventHandler.TimeSection[0][0]']).toBe('1 08:00:00-23:59:00')
    })
  })

  it('grava o brilho na aba Imagem', async () => {
    lerConfig.mockResolvedValue(cfg())
    gravarConfig.mockResolvedValue({ mudancas: [], conferido: true })
    render(<ConfigCamera gravador={g} canal={1} onFechar={() => {}} />)

    await screen.findByLabelText('Detecção de movimento')
    fireEvent.click(screen.getByRole('tab', { name: 'Imagem' }))
    fireEvent.change(screen.getByLabelText('Brilho'), { target: { value: '70' } })
    fireEvent.click(screen.getByRole('button', { name: /Gravar no gravador/ }))

    await waitFor(() => expect(gravarConfig).toHaveBeenCalledWith('g1', { 'VideoColor[0][0].Brightness': '70' }))
  })

  it('avisa quando o gravador não oferece essas configurações', async () => {
    lerConfig.mockResolvedValue({ configs: {}, erros: {}, segredos: null })
    render(<ConfigCamera gravador={g} canal={1} onFechar={() => {}} />)
    expect(await screen.findByText(/não oferece essas configurações/)).toBeInTheDocument()
  })
})
