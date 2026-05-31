const KEY = localStorage.getItem('tfep_api_key') || ''

async function req(method, path, body) {
  const res = await fetch('/api/v1' + path, {
    method,
    headers: {
      ...(KEY ? { Authorization: `Bearer ${KEY}` } : {}),
      ...(body ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  if (res.status === 204) return null
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`)
  return data
}

export const api = {
  messages: (params = {}) => {
    const q = new URLSearchParams(params).toString()
    return req('GET', `/messages${q ? '?' + q : ''}`)
  },
  getMessage: (id) => req('GET', `/messages/${id}`),
  releaseMessage: (id) => req('POST', `/messages/${id}/release`),
  deleteMessage: (id) => req('DELETE', `/messages/${id}`),
  permits: () => req('GET', '/permits'),
  issuePermit: (body) => req('POST', '/permits', body),
  revokePermit: (id) => req('DELETE', `/permits/${id}`),
  contacts: () => req('GET', '/contacts'),
  addContact: (body) => req('POST', '/contacts', body),
  deleteContact: (id) => req('DELETE', `/contacts/${id}`),
  stats: () => req('GET', '/stats'),
  sendMessage: (body) => req('POST', '/send', body),
  send: (body) => req('POST', '/send', body),
  registryResolve: (name) => req('GET', `/registry/resolve/${encodeURIComponent(name)}`),
}

export function setApiKey(key) {
  localStorage.setItem('tfep_api_key', key)
  location.reload()
}
