import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { Cofre } from './Gravadores'

const resetarCofre = vi.fn()
vi.mock('./api', async (orig) => ({
  ...(await orig<typeof import('./api')>()),
  resetarCofre: (...a: unknown[]) => resetarCofre(...a),
}))

beforeEach(() => resetarCofre.mockReset())

describe('Cofre — esqueci a senha', () => {
  it('só apaga depois de digitar APAGAR', async () => {
    resetarCofre.mockResolvedValue(undefined)
    render(<Cofre existe={true} />)

    fireEvent.click(screen.getByRole('button', { name: /Esqueci a senha/ }))
    const apagar = screen.getByRole('button', { name: /Apagar o cofre/ })
    expect(apagar).toBeDisabled()

    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'APAGAR' } })
    expect(apagar).toBeEnabled()

    fireEvent.click(apagar)
    await waitFor(() => expect(resetarCofre).toHaveBeenCalledTimes(1))
  })

  it('texto errado mantém o botão desativado', () => {
    render(<Cofre existe={true} />)
    fireEvent.click(screen.getByRole('button', { name: /Esqueci a senha/ }))
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'apagar' } })
    expect(screen.getByRole('button', { name: /Apagar o cofre/ })).toBeDisabled()
  })

  it('o cofre novo (não existe) não mostra o reset', () => {
    render(<Cofre existe={false} />)
    expect(screen.queryByRole('button', { name: /Esqueci a senha/ })).not.toBeInTheDocument()
  })
})
