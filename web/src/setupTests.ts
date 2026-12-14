import '@testing-library/jest-dom/vitest'
import { afterEach } from 'vitest'

// A aba fica no endereço (#aovivo…): cada teste começa do zero.
afterEach(() => history.replaceState(null, '', '/'))
