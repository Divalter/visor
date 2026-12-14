import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import './estilo.css'
import { aplicarTema, temaInicial } from './tema'

aplicarTema(temaInicial()) // antes de desenhar, sem piscar

createRoot(document.getElementById('raiz')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
