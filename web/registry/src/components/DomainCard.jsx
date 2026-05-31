export default function DomainCard({ record, expanded = false }) {
  const age = Math.floor((Date.now() - new Date(record.registered_at).getTime()) / (1000 * 60 * 60 * 24))

  return (
    <div className={`rounded-xl border ${record.dormant ? 'border-yellow-800 bg-yellow-900/10' : 'border-gray-800 bg-gray-900'} p-4 space-y-2`}>
      <div className="flex items-start justify-between gap-2">
        <div>
          <span className="font-semibold text-gray-100">{record.name}</span>
          <span className="text-gray-500">.tpt</span>
        </div>
        <div className="flex gap-2 flex-shrink-0">
          {record.dormant && (
            <span className="text-xs px-2 py-0.5 rounded-full bg-yellow-800/40 text-yellow-400 border border-yellow-700">dormant</span>
          )}
          <span className="text-xs px-2 py-0.5 rounded-full bg-gray-800 text-gray-400 border border-gray-700">
            {age === 0 ? 'today' : `${age}d old`}
          </span>
        </div>
      </div>

      <p className="text-xs text-gray-400 break-all font-mono">{record.did}</p>

      {expanded && (
        <div className="pt-2 border-t border-gray-800 space-y-1 text-xs">
          <Row label="Owner key" value={record.owner_pubkey} mono />
          <Row label="Registered" value={new Date(record.registered_at).toLocaleDateString()} />
          {record.fee_tx && <Row label="Fee tx" value={record.fee_tx} mono />}
          {record.metadata && Object.keys(JSON.parse(record.metadata || '{}')).length > 0 && (
            <div>
              <span className="text-gray-500">Metadata: </span>
              <pre className="text-gray-300 mt-1 bg-gray-950 rounded p-2 overflow-auto">
                {JSON.stringify(JSON.parse(record.metadata), null, 2)}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  )
}

function Row({ label, value, mono }) {
  return (
    <p className="flex gap-2 items-start">
      <span className="text-gray-500 flex-shrink-0">{label}:</span>
      <span className={`text-gray-300 break-all ${mono ? 'font-mono' : ''}`}>{value}</span>
    </p>
  )
}
