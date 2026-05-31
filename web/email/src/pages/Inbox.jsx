import { useState, useEffect, useCallback } from 'react'
import { api } from '../api.js'
import { TIER_COLOR } from '../App.jsx'

const TYPE_ICON = {
  personal: '👤', transactional: '🧾', marketing: '📢',
  automated: '🤖', receipt: '✅', bounce: '↩️',
}

// Safe plain-text renderer — strips any HTML tags for security.
function safeText(raw) {
  if (!raw) return ''
  // Decode base64 mime parts if needed (very naive; gateway stores raw MIME).
  return raw.replace(/<[^>]*>/g, '').trim()
}

// Group messages by thread_id, returning sorted thread list newest-first.
function groupThreads(messages) {
  const threads = new Map()
  for (const m of messages) {
    const tid = m.thread_id || m.id
    if (!threads.has(tid)) threads.set(tid, [])
    threads.get(tid).push(m)
  }
  // Sort each thread oldest-first, threads newest-first by latest message.
  const sorted = [...threads.values()].map(msgs =>
    msgs.sort((a, b) => new Date(a.received_at) - new Date(b.received_at))
  )
  sorted.sort((a, b) => new Date(b[b.length - 1].received_at) - new Date(a[a.length - 1].received_at))
  return sorted
}

export default function Inbox() {
  const [messages, setMessages] = useState([])
  const [selectedThread, setSelectedThread] = useState(null) // array of messages
  const [selectedMsg, setSelectedMsg] = useState(null)
  const [filter, setFilter] = useState({ tier: '', type: '' })
  const [loading, setLoading] = useState(true)
  const [viewMode, setViewMode] = useState('threads') // 'threads' | 'flat'

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const msgs = await api.messages(Object.fromEntries(
        Object.entries(filter).filter(([, v]) => v)
      ))
      setMessages(msgs || [])
    } finally {
      setLoading(false)
    }
  }, [filter])

  useEffect(() => { load() }, [load])

  const release = async (id) => { await api.releaseMessage(id); load() }
  const del = async (id) => {
    await api.deleteMessage(id)
    setSelectedMsg(null)
    if (selectedThread?.length === 1) setSelectedThread(null)
    load()
  }

  const threads = groupThreads(messages)

  return (
    <div className="flex h-full">
      {/* List pane */}
      <div className="w-80 flex-shrink-0 border-r border-gray-800 flex flex-col">
        {/* Filters + view toggle */}
        <div className="p-3 border-b border-gray-800 space-y-2">
          <div className="flex gap-1">
            <button onClick={() => setViewMode('threads')}
              className={`flex-1 text-xs py-1 rounded transition-colors ${viewMode === 'threads' ? 'bg-gray-700 text-gray-100' : 'text-gray-500 hover:text-gray-300'}`}>
              Threads
            </button>
            <button onClick={() => setViewMode('flat')}
              className={`flex-1 text-xs py-1 rounded transition-colors ${viewMode === 'flat' ? 'bg-gray-700 text-gray-100' : 'text-gray-500 hover:text-gray-300'}`}>
              All messages
            </button>
          </div>
          <div className="flex gap-1">
            <select value={filter.tier} onChange={e => setFilter(f => ({ ...f, tier: e.target.value }))}
              className="flex-1 bg-gray-900 border border-gray-700 rounded px-2 py-1 text-xs text-gray-300 focus:outline-none">
              <option value="">All tiers</option>
              {['verified', 'identified', 'unknown', 'blocked'].map(t => <option key={t} value={t}>{t}</option>)}
            </select>
            <select value={filter.type} onChange={e => setFilter(f => ({ ...f, type: e.target.value }))}
              className="flex-1 bg-gray-900 border border-gray-700 rounded px-2 py-1 text-xs text-gray-300 focus:outline-none">
              <option value="">All types</option>
              {['personal', 'transactional', 'marketing', 'automated', 'receipt', 'bounce'].map(t => <option key={t} value={t}>{t}</option>)}
            </select>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto">
          {loading && <p className="text-gray-500 text-xs p-4">Loading…</p>}
          {!loading && messages.length === 0 && <p className="text-gray-500 text-xs p-4">No messages.</p>}

          {viewMode === 'threads' && threads.map(thread => {
            const latest = thread[thread.length - 1]
            const isSelected = selectedThread?.[0]?.thread_id === latest.thread_id ||
              selectedThread?.[0]?.id === latest.id
            return (
              <button key={latest.thread_id || latest.id} onClick={() => { setSelectedThread(thread); setSelectedMsg(thread[thread.length - 1]) }}
                className={`w-full text-left px-4 py-3 border-b border-gray-800 hover:bg-gray-900 transition-colors ${isSelected ? 'bg-gray-900' : ''}`}>
                <div className="flex items-center gap-2 mb-1">
                  <span className={`text-xs px-1.5 py-0.5 rounded border ${TIER_COLOR[latest.tier] || ''}`}>{latest.tier}</span>
                  <span className="text-xs text-gray-500">{TYPE_ICON[latest.message_type] || '📧'}</span>
                  {thread.length > 1 && <span className="text-xs text-gray-600 ml-auto">{thread.length} messages</span>}
                  {latest.spoof_warning && <span className="text-xs text-yellow-400">⚠</span>}
                </div>
                <p className="text-sm font-medium text-gray-200 truncate">{latest.subject || '(no subject)'}</p>
                <p className="text-xs text-gray-500 truncate">{latest.sender_did}</p>
                <p className="text-xs text-gray-600 mt-0.5">{new Date(latest.received_at).toLocaleString()}</p>
              </button>
            )
          })}

          {viewMode === 'flat' && messages.map(m => (
            <button key={m.id} onClick={() => { setSelectedThread(null); setSelectedMsg(m) }}
              className={`w-full text-left px-4 py-3 border-b border-gray-800 hover:bg-gray-900 transition-colors ${selectedMsg?.id === m.id && !selectedThread ? 'bg-gray-900' : ''}`}>
              <div className="flex items-center gap-2 mb-1">
                <span className={`text-xs px-1.5 py-0.5 rounded border ${TIER_COLOR[m.tier] || ''}`}>{m.tier}</span>
                <span className="text-xs text-gray-500">{TYPE_ICON[m.message_type] || '📧'}</span>
                {m.spoof_warning && <span className="text-xs text-yellow-400">⚠</span>}
              </div>
              <p className="text-sm font-medium text-gray-200 truncate">{m.subject || '(no subject)'}</p>
              <p className="text-xs text-gray-500 truncate">{m.sender_did}</p>
              <p className="text-xs text-gray-600 mt-0.5">{new Date(m.received_at).toLocaleString()}</p>
            </button>
          ))}
        </div>
      </div>

      {/* Detail pane */}
      <div className="flex-1 overflow-y-auto">
        {!selectedMsg ? (
          <div className="h-full flex items-center justify-center text-gray-600 text-sm">Select a message to read it</div>
        ) : (
          <div className="flex flex-col h-full">
            {/* Thread message list (when in thread view) */}
            {selectedThread && selectedThread.length > 1 && (
              <div className="flex gap-2 px-6 pt-4 pb-2 border-b border-gray-800 overflow-x-auto flex-shrink-0">
                {selectedThread.map((m, i) => (
                  <button key={m.id} onClick={() => setSelectedMsg(m)}
                    className={`flex-shrink-0 px-3 py-1.5 rounded-lg text-xs border transition-colors ${selectedMsg.id === m.id ? 'border-green-700 bg-green-900/20 text-green-300' : 'border-gray-700 bg-gray-900 text-gray-400 hover:text-gray-200'}`}>
                    #{i + 1} · {new Date(m.received_at).toLocaleDateString()}
                  </button>
                ))}
              </div>
            )}

            {/* Message detail */}
            <div className="flex-1 overflow-y-auto p-6">
              <MessageDetail
                msg={selectedMsg}
                onRelease={() => release(selectedMsg.id).then(load)}
                onDelete={() => del(selectedMsg.id)}
              />
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

function MessageDetail({ msg, onRelease, onDelete }) {
  const bodyText = safeText(msg.raw_mime_text || msg.body || '')

  return (
    <div className="max-w-2xl space-y-4">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2 className="text-lg font-semibold text-gray-100">{msg.subject || '(no subject)'}</h2>
          <p className="text-xs text-gray-500 mt-1 font-mono">{msg.sender_did}</p>
        </div>
        <div className="flex gap-2 flex-shrink-0">
          {msg.tier !== 'verified' && (
            <button onClick={onRelease}
              className="text-xs px-3 py-1.5 rounded bg-green-800/40 text-green-400 border border-green-700 hover:bg-green-700/40 transition-colors">
              Release
            </button>
          )}
          <button onClick={onDelete}
            className="text-xs px-3 py-1.5 rounded bg-red-900/30 text-red-400 border border-red-800 hover:bg-red-800/40 transition-colors">
            Delete
          </button>
        </div>
      </div>

      <div className="flex flex-wrap gap-2">
        <Badge value={msg.tier} color={TIER_COLOR[msg.tier]} />
        <Badge value={`${TYPE_ICON[msg.message_type] || ''} ${msg.message_type}`} />
        {msg.spoof_warning && <Badge value="⚠ Spoof warning" color="bg-yellow-900/30 text-yellow-400 border-yellow-700" />}
      </div>

      <div className="rounded-lg border border-gray-800 bg-gray-900 p-4 space-y-2 text-xs font-mono">
        <Row label="From" value={msg.sender_did} />
        <Row label="Domain" value={msg.sender_domain} />
        <Row label="To" value={msg.recipient_did} />
        <Row label="Thread" value={msg.thread_id} />
        <Row label="Received" value={new Date(msg.received_at).toISOString()} />
      </div>

      {/* F6.13: Message body rendering */}
      {bodyText ? (
        <div className="rounded-lg border border-gray-800 bg-gray-900 p-4">
          <p className="text-xs text-gray-500 mb-2">Message body</p>
          <pre className="text-sm text-gray-200 whitespace-pre-wrap font-sans break-words">{bodyText}</pre>
        </div>
      ) : (
        <div className="rounded-lg border border-gray-800 bg-gray-900 p-4">
          <p className="text-xs text-gray-500">No body content available. Use the CLI to view raw MIME:</p>
          <code className="text-xs text-gray-400 mt-1 block">tfep-gateway queue list --thread {msg.thread_id}</code>
        </div>
      )}

      {msg.tfep_envelope && (
        <details className="rounded-lg border border-gray-800">
          <summary className="px-4 py-2 text-xs text-gray-400 cursor-pointer hover:text-gray-200">TFEP Envelope</summary>
          <pre className="px-4 pb-4 text-xs text-gray-300 overflow-auto">
            {JSON.stringify(JSON.parse(msg.tfep_envelope), null, 2)}
          </pre>
        </details>
      )}
    </div>
  )
}

function Badge({ value, color = 'bg-gray-800 text-gray-400 border-gray-700' }) {
  return <span className={`text-xs px-2 py-0.5 rounded-full border ${color}`}>{value}</span>
}

function Row({ label, value }) {
  return (
    <div className="flex gap-2">
      <span className="text-gray-500 flex-shrink-0">{label}:</span>
      <span className="text-gray-300 break-all">{value}</span>
    </div>
  )
}
