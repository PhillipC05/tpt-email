import { useState, useCallback, useEffect } from 'react'
import { api } from '../api.js'
import DomainCard from '../components/DomainCard.jsx'

export default function SearchPage() {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(null)

  const search = useCallback(async (q) => {
    if (!q.trim()) { setResults(null); return }
    setLoading(true); setError(null)
    try {
      const data = await api.search(q.trim())
      setResults(data)
    } catch (e) {
      setError(e.message)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    const t = setTimeout(() => search(query), 300)
    return () => clearTimeout(t)
  }, [query, search])

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold mb-1">Search Names</h2>
        <p className="text-gray-400 text-sm">Find available .tpt names or browse registered ones.</p>
      </div>

      <input
        type="text"
        value={query}
        onChange={e => setQuery(e.target.value)}
        placeholder="Search for a name…"
        className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-3 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500 transition-colors"
      />

      {loading && <p className="text-gray-500 text-sm">Searching…</p>}
      {error && <p className="text-red-400 text-sm">{error}</p>}

      {results !== null && (
        results.length === 0
          ? <p className="text-gray-500 text-sm">No names found matching "{query}".</p>
          : <div className="space-y-3">
              {results.map(rec => <DomainCard key={rec.name} record={rec} />)}
            </div>
      )}

      {!query && (
        <div className="rounded-xl border border-gray-800 bg-gray-900 p-6 space-y-4">
          <h3 className="font-medium text-gray-200">How it works</h3>
          <div className="grid sm:grid-cols-3 gap-4 text-sm">
            {[
              { icon: '🔑', title: 'One-time fee', body: 'Pay once, own forever. No annual renewals, no surprise expirations.' },
              { icon: '🔐', title: 'Cryptographic ownership', body: 'Your name is tied to your Ed25519 key. Transfer requires your signature.' },
              { icon: '🌐', title: 'Works today', body: 'The DNS bridge resolves .tpt names using standard DNS queries — no browser plugin needed.' },
            ].map(item => (
              <div key={item.title} className="space-y-1">
                <div className="text-2xl">{item.icon}</div>
                <div className="font-medium text-gray-100">{item.title}</div>
                <div className="text-gray-400">{item.body}</div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}
