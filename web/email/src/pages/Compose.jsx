import { useState } from 'react'
import { api } from '../api.js'

const MESSAGE_TYPES = ['personal', 'transactional', 'marketing', 'newsletter', 'notification', 'receipt']

export default function Compose({ onSent }) {
  const [form, setForm] = useState({ to: '', type: 'personal', subject: '', body: '' })
  const [status, setStatus] = useState(null) // null | 'sending' | 'ok' | string (error)

  function set(field) {
    return e => setForm(f => ({ ...f, [field]: e.target.value }))
  }

  async function send(e) {
    e.preventDefault()
    setStatus('sending')
    try {
      await api.sendMessage(form)
      setStatus('ok')
      setForm({ to: '', type: 'personal', subject: '', body: '' })
      if (onSent) onSent()
    } catch (err) {
      setStatus(err.message || 'Send failed')
    }
  }

  return (
    <div className="h-full overflow-y-auto p-6 max-w-2xl mx-auto">
      <h2 className="text-lg font-semibold text-gray-100 mb-6">Compose Message</h2>

      <form onSubmit={send} className="space-y-4">
        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1">To</label>
          <input
            type="text"
            value={form.to}
            onChange={set('to')}
            placeholder="user@example.com or did:web:example.com"
            required
            className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-500"
          />
        </div>

        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1">Message Type</label>
          <select
            value={form.type}
            onChange={set('type')}
            className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 focus:outline-none focus:border-green-500"
          >
            {MESSAGE_TYPES.map(t => (
              <option key={t} value={t}>{t}</option>
            ))}
          </select>
        </div>

        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1">Subject</label>
          <input
            type="text"
            value={form.subject}
            onChange={set('subject')}
            placeholder="Subject"
            required
            className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-500"
          />
        </div>

        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1">Body</label>
          <textarea
            value={form.body}
            onChange={set('body')}
            rows={10}
            placeholder="Message body…"
            className="w-full bg-gray-800 border border-gray-700 rounded px-3 py-2 text-sm text-gray-100 placeholder-gray-500 focus:outline-none focus:border-green-500 resize-y font-mono"
          />
        </div>

        {status === 'ok' && (
          <div className="text-sm text-green-400 bg-green-900/30 border border-green-800 rounded px-3 py-2">
            Message sent successfully.
          </div>
        )}
        {status && status !== 'ok' && status !== 'sending' && (
          <div className="text-sm text-red-400 bg-red-900/30 border border-red-800 rounded px-3 py-2">
            {status}
          </div>
        )}

        <div className="flex gap-3 pt-2">
          <button
            type="submit"
            disabled={status === 'sending'}
            className="px-4 py-2 bg-green-600 hover:bg-green-500 disabled:opacity-50 text-white text-sm font-medium rounded transition-colors"
          >
            {status === 'sending' ? 'Sending…' : 'Send'}
          </button>
        </div>
      </form>
    </div>
  )
}
