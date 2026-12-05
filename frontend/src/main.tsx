import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import { initBoneyardRegistry } from './bones/registry'
import './index.css'

initBoneyardRegistry()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>
)
