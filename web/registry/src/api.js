const BASE = '/api/v1/registry'

async function req(method, path, body) {
  const res = await fetch(BASE + path, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : {},
    body: body ? JSON.stringify(body) : undefined,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`)
  return data
}

export const api = {
  resolve: (name) => req('GET', `/resolve/${encodeURIComponent(name)}`),
  search: (q) => req('GET', `/search?q=${encodeURIComponent(q)}`),
  lookup: (did) => req('GET', `/lookup?did=${encodeURIComponent(did)}`),
  register: (body) => req('POST', '/register', body),
  transfer: (body) => req('POST', '/transfer', body),
  history: (name) => req('GET', `/transfer/${encodeURIComponent(name)}/history`),
}
