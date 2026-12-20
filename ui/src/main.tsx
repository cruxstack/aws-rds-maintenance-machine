import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { TokenDialog } from '@/components/auth/token-dialog'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <TokenDialog />
    <App />
  </StrictMode>,
)
