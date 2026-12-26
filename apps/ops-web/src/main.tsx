import '@fontsource-variable/inter'
import '@fontsource-variable/jetbrains-mono'
import './index.css'

import { createRoot } from 'react-dom/client'

import App from './App'
import { LanguageProvider } from '@/lib/i18n'

createRoot(document.getElementById('root')!).render(
  <LanguageProvider>
    <App />
  </LanguageProvider>,
)
