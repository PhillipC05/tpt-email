import { useState, useEffect } from 'react'
import { api } from '../api.js'

export default function Contacts() {
  const [contacts, setContacts] = useState([])
  const [form, setForm] = useState({ did: '', display_name: '', notes: '' })
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(true)

  const load = async () => {
    setLoading(true)
    try { setContacts(await api.contacts() || []) } finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  const add = async (e) => {
    e.preventDefault(); setError(null)
    try {
      await api.addContact(form)
      setForm({ did: '', display_name: '', notes: '' })
      load()
    } catch (err) { setError(err.message) }
  }

  const del = async (id) => {
    await api.deleteContact(id)
    load()
  }

  return (
    <div className="p-6 max-w-2xl space-y-6">
      <div>
        <h2 className="text-lg font-semibold">Contacts</h2>
        <p className="text-gray-400 text-sm">Your address book. DIDs are resolved to verify TFEP capability.</p>
      </div>

      <form onSubmit={add} className="rounded-xl border border-gray-800 bg-gray-900 p-4 space-y-3">
        <h3 className="text-sm font-medium text-gray-300">Add contact</h3>
        {error && <p className="text-red-400 text-xs">{error}</p>}
        <div className="grid grid-cols-2 gap-2">
          <input
            required
            value={form.did}
            onChange={e => setForm(f => ({ ...f, did: e.target.value }))}
            placeholder="did:web:alice.tpt"
            className="col-span-2 bg-gray-950 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-600"
          />
          <input
            value={form.display_name}
            onChange={e => setForm(f => ({ ...f, display_name: e.target.value }))}
            placeholder="Display name"
            className="bg-gray-950 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-600"
          />
          <input
            value={form.notes}
            onChange={e => setForm(f => ({ ...f, notes: e.target.value }))}
            placeholder="Notes (optional)"
            className="bg-gray-950 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-600"
          />
        </div>
        <button
          type="submit"
          className="px-4 py-2 rounded bg-green-700 hover:bg-green-600 text-sm font-medium transition-colors"
        >
          Add
        </button>
      </form>

      {loading && <p className="text-gray-500 text-sm">Loading…</p>}
      {!loading && contacts.length === 0 && <p className="text-gray-500 text-sm">No contacts yet.</p>}
      <div className="space-y-2">
        {contacts.map(c => (
          <div key={c.id} className="rounded-lg border border-gray-800 bg-gray-900 p-3 flex items-start justify-between gap-3">
            <div className="min-w-0 space-y-0.5">
              <p className="text-sm font-medium text-gray-200">{c.display_name || c.did}</p>
              {c.display_name && <p className="text-xs text-gray-500 font-mono truncate">{c.did}</p>}
              {c.notes && <p className="text-xs text-gray-500">{c.notes}</p>}
            </div>
            <button
              onClick={() => del(c.id)}
              className="flex-shrink-0 text-xs px-2.5 py-1 rounded border border-red-800 text-red-400 hover:bg-red-900/30 transition-colors"
            >
              Remove
            </button>
          </div>
        ))}
      </div>
    </div>
  )
}
