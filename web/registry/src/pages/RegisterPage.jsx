import { useState } from 'react'
import { api } from '../api.js'
import KeypairGenerator from '../components/KeypairGenerator.jsx'

export default function RegisterPage() {
  const [form, setForm] = useState({ name: '', did: '', owner_pubkey: '', fee_tx: '' })
  const [result, setResult] = useState(null)
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(false)

  const set = (k) => (e) => setForm(f => ({ ...f, [k]: e.target.value }))

  const submit = async (e) => {
    e.preventDefault()
    setLoading(true); setError(null); setResult(null)
    try {
      const rec = await api.register(form)
      setResult(rec)
      setForm({ name: '', did: '', owner_pubkey: '', fee_tx: '' })
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  const onKeypairGenerated = (kp) => {
    setForm(f => ({ ...f, owner_pubkey: kp.pubHex }))
  }

  return (
    <div className="space-y-6 max-w-lg">
      <div>
        <h2 className="text-xl font-semibold mb-1">Register a Name</h2>
        <p className="text-gray-400 text-sm">
          Names are permanent. You pay once and own the name for life.
          Ownership is tied to your Ed25519 public key — only your signature can transfer it.
        </p>
      </div>

      {result && (
        <div className="rounded-lg border border-brand-700 bg-brand-900/20 p-4 text-sm space-y-1">
          <p className="font-medium text-brand-400">Registered successfully</p>
          <p className="text-gray-300"><span className="text-gray-500">Name: </span>{result.name}.tpt</p>
          <p className="text-gray-300 break-all"><span className="text-gray-500">DID: </span>{result.did}</p>
        </div>
      )}

      {error && (
        <div className="rounded-lg border border-red-800 bg-red-900/20 p-4 text-sm text-red-300">
          {error}
        </div>
      )}

      <form onSubmit={submit} className="space-y-4">
        <Field label="Name" hint="Lowercase letters, digits, hyphens only. Max 63 chars.">
          <div className="flex">
            <input
              required
              value={form.name}
              onChange={set('name')}
              placeholder="yourname"
              pattern="[a-z0-9][a-z0-9\-]{0,61}[a-z0-9]|[a-z0-9]"
              className="flex-1 bg-gray-900 border border-gray-700 rounded-l-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500"
            />
            <span className="bg-gray-800 border border-l-0 border-gray-700 rounded-r-lg px-3 flex items-center text-gray-400 text-sm">.tpt</span>
          </div>
        </Field>

        <Field label="DID" hint='Your decentralized identifier, e.g. did:web:yourname.tpt'>
          <input
            required
            value={form.did}
            onChange={set('did')}
            placeholder="did:web:yourname.tpt"
            className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500"
          />
        </Field>

        <Field label="Owner Public Key (Ed25519, hex)" hint="64-character hex-encoded Ed25519 public key. Used to verify transfers.">
          <input
            required
            value={form.owner_pubkey}
            onChange={set('owner_pubkey')}
            placeholder="aabbcc…(64 hex chars)"
            pattern="[0-9a-fA-F]{64}"
            className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500 font-mono text-sm"
          />
        </Field>

        <Field label="Fee Transaction (optional in dev)" hint="Payment reference — leave blank in development mode.">
          <input
            value={form.fee_tx}
            onChange={set('fee_tx')}
            placeholder="tx-reference"
            className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500"
          />
        </Field>

        <button
          type="submit"
          disabled={loading}
          className="w-full py-2.5 rounded-lg bg-brand-600 hover:bg-brand-500 disabled:opacity-50 font-medium text-sm transition-colors"
        >
          {loading ? 'Registering…' : 'Register Name'}
        </button>
      </form>

      <KeypairGenerator onGenerated={onKeypairGenerated} />
    </div>
  )
}

function Field({ label, hint, children }) {
  return (
    <div className="space-y-1.5">
      <label className="block text-sm font-medium text-gray-300">{label}</label>
      {children}
      {hint && <p className="text-xs text-gray-500">{hint}</p>}
    </div>
  )
}
