import { useState } from 'react'
import { api } from '../api.js'
import { signPayload } from '../components/KeypairGenerator.jsx'

export default function TransferPage() {
  const [step, setStep] = useState(1) // 1=details, 2=sign, 3=done
  const [form, setForm] = useState({ name: '', newDid: '', newPubkey: '', privateKeyB64: '' })
  const [result, setResult] = useState(null)
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(false)
  const [sigHex, setSigHex] = useState('')
  const [ts, setTs] = useState(null)

  const set = k => e => setForm(f => ({ ...f, [k]: e.target.value }))

  const prepareSignature = async (e) => {
    e.preventDefault(); setError(null); setLoading(true)
    try {
      const timestamp = Math.floor(Date.now() / 1000)
      setTs(timestamp)
      const payload = `${form.name}|${form.newDid}|${form.newPubkey}|${timestamp}`
      const sig = await signPayload(form.privateKeyB64, payload)
      setSigHex(sig)
      setStep(2)
    } catch (err) {
      setError(`Signing failed: ${err.message}`)
    } finally {
      setLoading(false)
    }
  }

  const submit = async () => {
    setError(null); setLoading(true)
    try {
      const res = await api.transfer({
        name: form.name,
        new_did: form.newDid,
        new_owner_pubkey: form.newPubkey,
        signature: sigHex,
        timestamp: ts,
      })
      setResult(res)
      setStep(3)
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="space-y-6 max-w-lg">
      <div>
        <h2 className="text-xl font-semibold mb-1">Transfer a Name</h2>
        <p className="text-gray-400 text-sm">
          Transfer ownership to a new DID. This requires signing with your current private key.
          The transfer is permanent and recorded in the audit log.
        </p>
      </div>

      {/* Step indicators */}
      <div className="flex gap-2">
        {[
          { n: 1, label: 'Details' },
          { n: 2, label: 'Confirm' },
          { n: 3, label: 'Done' },
        ].map(s => (
          <div key={s.n} className={`flex items-center gap-1.5 text-xs ${step >= s.n ? 'text-brand-400' : 'text-gray-600'}`}>
            <span className={`w-5 h-5 rounded-full flex items-center justify-center text-xs font-bold border ${step >= s.n ? 'border-brand-500 bg-brand-900/30' : 'border-gray-700 bg-gray-900'}`}>{s.n}</span>
            {s.label}
            {s.n < 3 && <span className="text-gray-700 ml-1">→</span>}
          </div>
        ))}
      </div>

      {error && (
        <div className="rounded-lg border border-red-800 bg-red-900/20 p-3 text-sm text-red-300">{error}</div>
      )}

      {step === 1 && (
        <form onSubmit={prepareSignature} className="space-y-4">
          <Field label="Name to transfer" hint="Just the short name without .tpt">
            <div className="flex">
              <input required value={form.name} onChange={set('name')} placeholder="alice"
                className="flex-1 bg-gray-900 border border-gray-700 rounded-l-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500" />
              <span className="bg-gray-800 border border-l-0 border-gray-700 rounded-r-lg px-3 flex items-center text-gray-400 text-sm">.tpt</span>
            </div>
          </Field>

          <Field label="New owner DID">
            <input required value={form.newDid} onChange={set('newDid')} placeholder="did:web:newowner.tpt"
              className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500" />
          </Field>

          <Field label="New owner public key (Ed25519 hex)">
            <input required value={form.newPubkey} onChange={set('newPubkey')} placeholder="aabbcc… (64 hex chars)"
              pattern="[0-9a-fA-F]{64}"
              className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500 font-mono text-sm" />
          </Field>

          <Field label="Your current private key (PKCS8 base64)" hint="Paste from your downloaded keypair file. Never sent to the server — signing happens in your browser.">
            <textarea required value={form.privateKeyB64} onChange={set('privateKeyB64')} rows={3}
              placeholder="Paste PKCS8 base64 private key…"
              className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-2.5 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-brand-500 font-mono text-xs resize-none" />
          </Field>

          <button type="submit" disabled={loading}
            className="w-full py-2.5 rounded-lg bg-yellow-700 hover:bg-yellow-600 disabled:opacity-50 font-medium text-sm transition-colors">
            {loading ? 'Signing…' : 'Sign transfer →'}
          </button>
        </form>
      )}

      {step === 2 && (
        <div className="space-y-4">
          <div className="rounded-xl border border-yellow-800 bg-yellow-900/10 p-4 space-y-3">
            <h3 className="font-medium text-yellow-300">Confirm transfer</h3>
            <p className="text-sm text-gray-300">This action is <strong>permanent</strong> and cannot be undone.</p>
            <div className="space-y-1 text-xs font-mono">
              <Row label="Name" value={`${form.name}.tpt`} />
              <Row label="New DID" value={form.newDid} />
              <Row label="New pubkey" value={form.newPubkey.slice(0, 16) + '…'} />
              <Row label="Signature" value={sigHex.slice(0, 16) + '…'} />
              <Row label="Timestamp" value={new Date(ts * 1000).toISOString()} />
            </div>
          </div>
          <div className="flex gap-2">
            <button onClick={() => { setStep(1); setSigHex(''); setTs(null) }}
              className="flex-1 py-2.5 rounded-lg border border-gray-700 text-gray-300 hover:bg-gray-800 text-sm transition-colors">
              Back
            </button>
            <button onClick={submit} disabled={loading}
              className="flex-1 py-2.5 rounded-lg bg-red-700 hover:bg-red-600 disabled:opacity-50 font-medium text-sm transition-colors">
              {loading ? 'Transferring…' : 'Confirm transfer'}
            </button>
          </div>
        </div>
      )}

      {step === 3 && result && (
        <div className="rounded-xl border border-brand-700 bg-brand-900/20 p-4 space-y-2">
          <p className="font-medium text-brand-400">Transfer complete</p>
          <p className="text-sm text-gray-300"><span className="text-gray-500">Name: </span>{result.name}.tpt</p>
          <p className="text-sm text-gray-300 break-all"><span className="text-gray-500">New DID: </span>{result.new_did}</p>
          <button onClick={() => { setStep(1); setForm({ name: '', newDid: '', newPubkey: '', privateKeyB64: '' }); setResult(null) }}
            className="mt-2 text-sm text-brand-400 hover:text-brand-300">
            Transfer another →
          </button>
        </div>
      )}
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

function Row({ label, value }) {
  return (
    <p className="flex gap-2">
      <span className="text-gray-500 w-20 flex-shrink-0">{label}:</span>
      <span className="text-gray-300 break-all">{value}</span>
    </p>
  )
}
