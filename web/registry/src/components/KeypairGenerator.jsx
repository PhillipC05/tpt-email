import { useState } from 'react'

// Uses the browser's SubtleCrypto API to generate an Ed25519 keypair.
// Returns hex-encoded public key and base64url private key (PKCS8).
async function generateEd25519() {
  const kp = await crypto.subtle.generateKey(
    { name: 'Ed25519' },
    true,
    ['sign', 'verify'],
  )
  const pubRaw = await crypto.subtle.exportKey('raw', kp.publicKey)
  const privPkcs8 = await crypto.subtle.exportKey('pkcs8', kp.privateKey)

  const pubHex = Array.from(new Uint8Array(pubRaw))
    .map(b => b.toString(16).padStart(2, '0')).join('')
  const privB64 = btoa(String.fromCharCode(...new Uint8Array(privPkcs8)))

  return { pubHex, privB64, privateKey: kp.privateKey, publicKey: kp.publicKey }
}

export default function KeypairGenerator({ onGenerated }) {
  const [keypair, setKeypair] = useState(null)
  const [copied, setCopied] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(null)

  const generate = async () => {
    setLoading(true); setError(null); setKeypair(null)
    try {
      const kp = await generateEd25519()
      setKeypair(kp)
      onGenerated?.(kp)
    } catch (e) {
      // Ed25519 SubtleCrypto may not be supported in older browsers.
      setError(`Key generation failed: ${e.message}. Use the CLI instead: tfep-gateway keygen --domain yourname.tpt`)
    } finally {
      setLoading(false)
    }
  }

  const copy = (text, label) => {
    navigator.clipboard.writeText(text)
    setCopied(label)
    setTimeout(() => setCopied(null), 2000)
  }

  const download = () => {
    if (!keypair) return
    const blob = new Blob([
      `PUBLIC KEY (hex):\n${keypair.pubHex}\n\nPRIVATE KEY (PKCS8 base64):\n${keypair.privB64}\n\nKEEP THE PRIVATE KEY SECRET. Do not share it.\n`
    ], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url; a.download = 'tpt-keypair.txt'; a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div className="rounded-xl border border-gray-800 bg-gray-900 p-4 space-y-3">
      <div className="flex items-center justify-between">
        <div>
          <h3 className="text-sm font-medium text-gray-200">Generate keypair in browser</h3>
          <p className="text-xs text-gray-500 mt-0.5">Uses SubtleCrypto — keys never leave your browser.</p>
        </div>
        <button
          onClick={generate}
          disabled={loading}
          className="px-3 py-1.5 rounded bg-gray-700 hover:bg-gray-600 disabled:opacity-50 text-sm font-medium transition-colors"
        >
          {loading ? 'Generating…' : keypair ? 'Regenerate' : 'Generate'}
        </button>
      </div>

      {error && <p className="text-red-400 text-xs">{error}</p>}

      {keypair && (
        <div className="space-y-2">
          <div className="rounded-lg bg-gray-950 p-3 space-y-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <p className="text-xs text-gray-500 mb-1">Public key (paste into Owner Public Key field)</p>
                <p className="text-xs text-green-400 font-mono break-all">{keypair.pubHex}</p>
              </div>
              <button
                onClick={() => copy(keypair.pubHex, 'pub')}
                className="flex-shrink-0 text-xs px-2 py-1 rounded bg-gray-800 hover:bg-gray-700 text-gray-300"
              >
                {copied === 'pub' ? 'Copied!' : 'Copy'}
              </button>
            </div>
          </div>

          <div className="rounded-lg bg-red-950/30 border border-red-900 p-3 space-y-1">
            <p className="text-xs text-red-400 font-medium">⚠ Private key — keep this secret</p>
            <p className="text-xs text-gray-400">Download and store it safely. You need it to transfer your name.</p>
            <button
              onClick={download}
              className="text-xs px-3 py-1 rounded bg-red-900/40 border border-red-800 text-red-300 hover:bg-red-800/40 transition-colors"
            >
              Download keypair
            </button>
          </div>
        </div>
      )}

      <p className="text-xs text-gray-600">
        Or use the CLI: <code className="text-gray-400">tfep-gateway keygen --domain yourname.tpt</code>
      </p>
    </div>
  )
}

// Export the sign function for use in the transfer UI.
export async function signPayload(privateKeyB64, payload) {
  const privBytes = Uint8Array.from(atob(privateKeyB64), c => c.charCodeAt(0))
  const privateKey = await crypto.subtle.importKey(
    'pkcs8', privBytes.buffer,
    { name: 'Ed25519' },
    false,
    ['sign'],
  )
  const sig = await crypto.subtle.sign('Ed25519', privateKey, new TextEncoder().encode(payload))
  return Array.from(new Uint8Array(sig)).map(b => b.toString(16).padStart(2, '0')).join('')
}
