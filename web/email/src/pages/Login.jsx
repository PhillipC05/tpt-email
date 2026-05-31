import { useState } from 'react'
import { setApiKey } from '../api.js'

export default function Login() {
  const [key, setKey] = useState('')
  const [error, setError] = useState(null)

  const submit = async (e) => {
    e.preventDefault()
    if (!key.trim()) { setError('API key is required'); return }
    // Quick validation: hit /healthz with this key.
    try {
      const res = await fetch('/api/v1/stats', {
        headers: { Authorization: `Bearer ${key.trim()}` },
      })
      if (res.status === 401) { setError('Invalid API key'); return }
      setApiKey(key.trim())
    } catch {
      // Network error — save anyway for offline use.
      setApiKey(key.trim())
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-gray-950 px-4">
      <div className="w-full max-w-sm space-y-6">
        <div className="text-center space-y-2">
          <div className="w-12 h-12 rounded-full bg-green-500 flex items-center justify-center text-gray-950 font-bold text-xl mx-auto">T</div>
          <h1 className="text-xl font-semibold">TFEP Webmail</h1>
          <p className="text-gray-400 text-sm">Enter your gateway API key to continue.</p>
        </div>

        <form onSubmit={submit} className="space-y-4">
          {error && (
            <div className="rounded-lg border border-red-800 bg-red-900/20 p-3 text-sm text-red-300">{error}</div>
          )}
          <div className="space-y-1.5">
            <label className="block text-sm font-medium text-gray-300">API Key</label>
            <input
              type="password"
              required
              value={key}
              onChange={e => setKey(e.target.value)}
              placeholder="Bearer token from config.yaml → api.key"
              className="w-full bg-gray-900 border border-gray-700 rounded-lg px-4 py-3 text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-500 font-mono text-sm"
              autoFocus
            />
          </div>
          <button
            type="submit"
            className="w-full py-3 rounded-lg bg-green-700 hover:bg-green-600 font-medium transition-colors"
          >
            Sign in
          </button>
        </form>

        <p className="text-center text-xs text-gray-600">
          Find your key in <code className="text-gray-500">config.yaml</code> under <code className="text-gray-500">api.key</code>
        </p>
      </div>
    </div>
  )
}
