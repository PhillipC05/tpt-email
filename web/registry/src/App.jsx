import { useState } from 'react'
import SearchPage from './pages/SearchPage.jsx'
import RegisterPage from './pages/RegisterPage.jsx'
import ResolvePage from './pages/ResolvePage.jsx'
import TransferPage from './pages/TransferPage.jsx'

const TABS = [
  { id: 'search', label: 'Search Names' },
  { id: 'register', label: 'Register' },
  { id: 'transfer', label: 'Transfer' },
  { id: 'resolve', label: 'Inspect' },
]

export default function App() {
  const [tab, setTab] = useState('search')

  return (
    <div className="min-h-screen flex flex-col">
      {/* Header */}
      <header className="border-b border-gray-800 bg-gray-900">
        <div className="max-w-4xl mx-auto px-4 py-4 flex items-center gap-3">
          <div className="w-8 h-8 rounded-full bg-brand-500 flex items-center justify-center font-bold text-gray-950 text-sm">
            T
          </div>
          <div>
            <h1 className="font-semibold text-gray-100 leading-tight">TPT Registry</h1>
            <p className="text-xs text-gray-500">Lifetime domain ownership · No renewals · Cryptographic identity</p>
          </div>
        </div>
        <nav className="max-w-4xl mx-auto px-4 flex gap-1 pb-0">
          {TABS.map(t => (
            <button
              key={t.id}
              onClick={() => setTab(t.id)}
              className={`px-4 py-2 text-sm font-medium border-b-2 transition-colors ${
                tab === t.id
                  ? 'border-brand-500 text-brand-400'
                  : 'border-transparent text-gray-400 hover:text-gray-200'
              }`}
            >
              {t.label}
            </button>
          ))}
        </nav>
      </header>

      {/* Content */}
      <main className="flex-1 max-w-4xl mx-auto w-full px-4 py-8">
        {tab === 'search' && <SearchPage />}
        {tab === 'register' && <RegisterPage />}
        {tab === 'transfer' && <TransferPage />}
        {tab === 'resolve' && <ResolvePage />}
      </main>

      <footer className="border-t border-gray-800 py-4 text-center text-xs text-gray-600">
        TPT Registry · Names last forever · Built on{' '}
        <a href="https://www.w3.org/TR/did-core/" className="text-brand-600 hover:text-brand-400" target="_blank" rel="noreferrer">
          W3C DIDs
        </a>
      </footer>
    </div>
  )
}
