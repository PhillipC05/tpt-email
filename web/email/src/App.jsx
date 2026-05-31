import { useState, useEffect } from 'react'
import { api } from './api.js'
import Login from './pages/Login.jsx'
import Inbox from './pages/Inbox.jsx'
import Permits from './pages/Permits.jsx'
import Contacts from './pages/Contacts.jsx'
import Compose from './pages/Compose.jsx'

const TIER_COLOR = {
  verified:   'bg-green-900/40 text-green-400 border-green-800',
  identified: 'bg-blue-900/40 text-blue-400 border-blue-800',
  unknown:    'bg-gray-800/60 text-gray-400 border-gray-700',
  blocked:    'bg-red-900/40 text-red-400 border-red-800',
}

export { TIER_COLOR }

const TABS = [
  { id: 'inbox',    label: 'Inbox' },
  { id: 'compose',  label: 'Compose' },
  { id: 'permits',  label: 'Permits' },
  { id: 'contacts', label: 'Contacts' },
]

export default function App() {
  const [tab, setTab] = useState('inbox')
  const [stats, setStats] = useState(null)
  const hasKey = !!localStorage.getItem('tfep_api_key')

  if (!hasKey) return <Login />

  useEffect(() => {
    api.stats().then(setStats).catch(() => {})
    const t = setInterval(() => api.stats().then(setStats).catch(() => {}), 30000)
    return () => clearInterval(t)
  }, [])

  const total = stats?.total ?? 0

  return (
    <div className="h-screen flex flex-col overflow-hidden">
      {/* Topbar */}
      <header className="flex-shrink-0 border-b border-gray-800 bg-gray-900 px-4 py-3 flex items-center gap-4">
        <div className="flex items-center gap-2">
          <div className="w-7 h-7 rounded-full bg-green-500 flex items-center justify-center text-gray-950 font-bold text-xs">T</div>
          <span className="font-semibold text-sm">TFEP Webmail</span>
        </div>
        <nav className="flex gap-1 ml-2">
          {TABS.map(t => (
            <button
              key={t.id}
              onClick={() => setTab(t.id)}
              className={`px-3 py-1.5 rounded text-sm font-medium transition-colors ${
                tab === t.id ? 'bg-gray-700 text-gray-100' : 'text-gray-400 hover:text-gray-200'
              }`}
            >
              {t.label}
              {t.id === 'inbox' && total > 0 && (
                <span className="ml-1.5 text-xs bg-green-700 text-white rounded-full px-1.5 py-0.5">{total}</span>
              )}
            </button>
          ))}
        </nav>
        <div className="ml-auto flex items-center gap-2">
          {stats && Object.entries(stats.by_tier || {}).map(([tier, count]) => (
            <span key={tier} className={`text-xs px-2 py-0.5 rounded-full border ${TIER_COLOR[tier] || 'bg-gray-800 text-gray-400 border-gray-700'}`}>
              {tier} {count}
            </span>
          ))}
          <button
            onClick={() => { localStorage.removeItem('tfep_api_key'); location.reload() }}
            className="text-xs text-gray-500 hover:text-gray-300 ml-2 transition-colors"
            title="Sign out"
          >
            Sign out
          </button>
        </div>
      </header>

      {/* Page */}
      <div className="flex-1 overflow-hidden">
        {tab === 'inbox'    && <Inbox />}
        {tab === 'compose'  && <Compose onSent={() => setTab('inbox')} />}
        {tab === 'permits'  && <Permits />}
        {tab === 'contacts' && <Contacts />}
      </div>
    </div>
  )
}
