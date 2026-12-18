import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { PainelImportar } from './Descoberta'
import type { Gravador } from './api'

const importar = vi.fn()
const previaImportacao = vi.fn()
const exportarGravadores = vi.fn()
const importacao = vi.fn()
vi.mock('./api', async (orig) => ({
  ...(await orig<typeof import('./api')>()),
  importar: (...a: unknown[]) => importar(...a),
  previaImportacao: (...a: unknown[]) => previaImportacao(...a),
  exportarGravadores: (...a: unknown[]) => exportarGravadores(...a),
  importacao: (...a: unknown[]) => importacao(...a),
}))

const gravs = [
  { id: 'g1', nome: 'Loja 1', endereco: '10.0.0.1', canais: [] },
  { id: 'g2', nome: 'Loja 2', endereco: '10.0.0.2', canais: [] },
] as unknown as Gravador[]

const progFeito = { rodando: false, total: 1, feitos: 1, resultado: [], duracaoMs: 10 }

beforeEach(() => {
  importar.mockReset()
  previaImportacao.mockReset()
  exportarGravadores.mockReset()
  importacao.mockReset()
})

describe('Importar/exportar com seleção', () => {
  it('importa só os gravadores marcados de um JSON', async () => {
    importar.mockResolvedValue(progFeito)
    const { container } = render(<PainelImportar fechar={() => {}} gravadores={gravs} />)

    const arquivo = {
      name: 'lista.json',
      text: async () =>
        JSON.stringify({
          gravadores: [
            { nome: 'A', endereco: '1.1.1.1', usuario: 'u', senha: 'x' },
            { nome: 'B', endereco: '2.2.2.2', usuario: 'u', senha: 'y' },
          ],
        }),
    } as unknown as File
    const input = container.querySelector('input[type=file]') as HTMLInputElement
    fireEvent.change(input, { target: { files: [arquivo] } })

    // Tela de seleção: os dois aparecem, todos marcados por padrão.
    expect(await screen.findByText('A')).toBeInTheDocument()
    expect(screen.getByText('B')).toBeInTheDocument()
    // Desmarca "B" e importa só "A".
    fireEvent.click(screen.getByRole('checkbox', { name: /B/ }))
    fireEvent.click(screen.getByRole('button', { name: /Importar 1/ }))

    await waitFor(() => expect(importar).toHaveBeenCalledTimes(1))
    const enviados = importar.mock.calls[0][0] as { nome: string }[]
    expect(enviados.map((g) => g.nome)).toEqual(['A'])
  })

  it('exporta só os gravadores marcados', async () => {
    exportarGravadores.mockResolvedValue({ formato: 'visor-lista-cifrada', versao: 1, iter: 1, sal: '', nonce: '', cifra: '' })
    URL.createObjectURL = vi.fn(() => 'blob:x')
    URL.revokeObjectURL = vi.fn()
    render(<PainelImportar fechar={() => {}} gravadores={gravs} />)

    fireEvent.click(screen.getByRole('button', { name: /Exportar os atuais/ }))
    // Desmarca "Loja 2": fica só a 1.
    fireEvent.click(screen.getByRole('checkbox', { name: /Loja 2/ }))
    fireEvent.change(screen.getByLabelText('Senha do arquivo'), { target: { value: 'senha-longa-1' } })
    fireEvent.change(screen.getByLabelText('Repita a senha'), { target: { value: 'senha-longa-1' } })
    fireEvent.click(screen.getByRole('button', { name: /Baixar 1 cifrado/ }))

    await waitFor(() => expect(exportarGravadores).toHaveBeenCalledWith('senha-longa-1', ['g1']))
  })

  it('o "Selecionar todos" marca e desmarca a lista inteira', async () => {
    render(<PainelImportar fechar={() => {}} gravadores={gravs} />)
    fireEvent.click(screen.getByRole('button', { name: /Exportar os atuais/ }))

    const todos = screen.getByRole('checkbox', { name: /Selecionar todos/ })
    expect(todos).toBeChecked()
    fireEvent.click(todos) // desmarca tudo
    expect(screen.getByRole('checkbox', { name: /Loja 1/ })).not.toBeChecked()
    expect(screen.getByRole('checkbox', { name: /Loja 2/ })).not.toBeChecked()
    // Com nada marcado, não dá para baixar.
    expect(screen.getByRole('button', { name: /Baixar 0 cifrado/ })).toBeDisabled()
  })
})
