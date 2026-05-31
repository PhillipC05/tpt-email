import { useState, useEffect } from 'react'
import { api } from '../api.js'

export default function Permits() {
  const [permits, setPermits] = useState([])
  const [form, setForm] = useState({ grantee_did: '', expiry_hours: 8760 })
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(true)

  const load = async () => {
    setLoading(true)
    try { setPermits(await api.permits() || []) } finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  const issue = async (e) => {
    e.preventDefault(); setError(null)
    try {
      await api.issuePermit(form)
      setForm(f => ({ ...f, grantee_did: '' }))
      load()
    } catch (err) { setError(err.message) }
  }

  const revoke = async (id) => {
    await api.revokePermit(id)
    load()
  }

  return (
    <div className="p-6 max-w-2xl space-y-6">
      <div>
        <h2 className="text-lg font-semibold">Send Permits</h2>
        <p className="text-gray-400 text-sm">Permits grant senders inbox access, bypassing proof-of-work.</p>
      </div>

      {/* Issue form */}
      <form onSubmit={issue} className="rounded-xl border border-gray-800 bg-gray-900 p-4 space-y-3">
        <h3 className="text-sm font-medium text-gray-300">Issue a permit</h3>
        {error && <p className="text-red-400 text-xs">{error}</p>}
        <div className="flex gap-2">
          <input
            required
            value={form.grantee_did}
            onChange={e => setForm(f => ({ ...f, grantee_did: e.target.value }))}
            placeholder="did:web:sender.tpt"
            className="flex-1 bg-gray-950 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-600"
          />
          <select
            value={form.expiry_hours}
            onChange={e => setForm(f => ({ ...f, expiry_hours: Number(e.target.value) }))}
            className="bg-gray-950 border border-gray-700 rounded px-3 py-2 text-sm text-gray-300 focus:outline-none"
          >
            <option value={720}>30 days</option>
            <option value={2160}>90 days</option>
            <option value={8760}>1 year</option>
            <option value={87600}>10 years</option>
          </select>
          <button
            type="submit"
            className="px-4 py-2 rounded bg-green-700 hover:bg-green-600 text-sm font-medium transition-colors"
          >
            Issue
          </button>
        </div>
      </form>

      {/* List */}
      {loading && <p className="text-gray-500 text-sm">Loading…</p>}
      {!loading && permits.length === 0 && <p className="text-gray-500 text-sm">No active permits.</p>}
      <div className="space-y-2">
        {permits.map(p => (
          <div key={p.id} className="rounded-lg border border-gray-800 bg-gray-900 p-3 flex items-start justify-between gap-3">
            <div className="space-y-0.5 min-w-0">
              <p className="text-sm text-gray-200 font-mono truncate">{p.grantee_did}</p>
              <p className="text-xs text-gray-500">
                Expires {new Date(p.expires_at).toLocaleDateString()}
                {new Date(p.expires_at) < new Date() && (
                  <span className="ml-2 text-red-400">expired</span>
                )}
              </p>
            </div>
            <button
              onClick={() => revoke(p.id)}
              className="flex-shrink-0 text-xs px-2.5 py-1 rounded border border-red-800 text-red-400 hover:bg-red-900/30 transition-colors"
            >
              Revoke
            </button>
          </div>
        ))}
      </div>
    </div>
  )
}
