import { useState } from 'react'
import { api } from '../api.js'
import DomainCard from '../components/DomainCard.jsx'

export default function ResolvePage() {
  const [input, setInput] = useState('')
  const [result, setResult] = useState(null)
  const [history, setHistory] = useState(null)
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(false)
  const [mode, setMode] = useState('name') // 'name' | 'did'

  const lookup = async (e) => {
    e.preventDefault()
    setLoading(true); setError(null); setResult(null); setHistory(null)
    try {
      if (mode === 'did') {
        const records = await api.lookup(input.trim())
        setResult({ type: 'did', records })
      } else {
        const name = input.trim().replace(/\.tpt$/, '')
        const [rec, hist] = await Promise.all([
          api.resolve(name),
          api.history(name).catch(() => []),
        ])
        setResult({ type: 'name', record: rec })
        setHistory(hist)
      }
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="space-y-6 max-w-2xl">
      <div>
        <h2 className="text-xl font-semibold mb-1">Inspect</h2>
        <p className="text-gray-400 text-sm">Look up a .tpt name or reverse-lookup a DID to see all its names.</p>
      </div>

      <form onSubmit={lookup} className="space-y-3">
        <div className="flex gap-2">
          <button
            type="button"
            onClick={() => { setMode('name'); setResult(null); setError(null) }}
            className={`px-3 py-1.5 rounded text-sm font-medium transition-colors ${mode === 'name' ? 'bg-brand-600 text-white' : 'bg-gray-800 text-gray-400 hover:text-gray-200'}`}
          >Name</button>
          <button
            type="button"
            onClick={() => { setMode('did'); setResult(null); setError(null) }}
            className={`px-3 py-1.5 rounded text-sm font-medium transition-colors ${mode === 'did' ? 'bg-brand-600 text-white' : 'bg-gray-800 text-gray-400 hover:text-gray-200'}`}
          >DID</button>
        </div>

        <div className="flex gap-2">
          <input
            required
            value={input}
            onChange={e => setInput(e.target.value)}
            placeholder={mode === 'name' ? 'alice or alice.tpt' : 'did:web:alice.tpt'}
            className="flex-1 bg-gray-900 border border-gray-700 rounded-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500"
          />
          <button
            type="submit"
            disabled={loading}
            className="px-5 py-2.5 rounded-lg bg-brand-600 hover:bg-brand-500 disabled:opacity-50 font-medium text-sm transition-colors"
          >
            {loading ? '…' : 'Look up'}
          </button>
        </div>
      </form>

      {error && (
        <div className="rounded-lg border border-red-800 bg-red-900/20 p-4 text-sm text-red-300">{error}</div>
      )}

      {result?.type === 'name' && (
        <div className="space-y-4">
          <DomainCard record={result.record} expanded />
          {history?.length > 0 && (
            <div className="space-y-2">
              <h3 className="text-sm font-medium text-gray-400">Transfer history</h3>
              {history.map(t => (
                <div key={t.id} className="rounded-lg border border-gray-800 bg-gray-900 p-3 text-xs space-y-1 font-mono">
                  <p className="text-gray-400">{new Date(t.transferred_at * 1000).toISOString()}</p>
                  <p><span className="text-gray-500">From </span><span className="text-gray-300">{t.from_did}</span></p>
                  <p><span className="text-gray-500">To </span><span className="text-gray-300">{t.to_did}</span></p>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {result?.type === 'did' && (
        <div className="space-y-3">
          <h3 className="text-sm font-medium text-gray-400">{result.records.length} name{result.records.length !== 1 ? 's' : ''} owned</h3>
          {result.records.map(rec => <DomainCard key={rec.name} record={rec} />)}
          {result.records.length === 0 && <p className="text-gray-500 text-sm">No names found for this DID.</p>}
        </div>
      )}
    </div>
  )
}
