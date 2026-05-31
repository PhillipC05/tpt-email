// F7.6: Toolbar popup logic.

async function getSettings() {
  return new Promise(resolve =>
    chrome.storage.sync.get({ registryUrl: 'http://localhost:8080', apiKey: '' }, resolve)
  )
}

async function resolve(nameOrDID) {
  const { registryUrl } = await getSettings()
  const name = nameOrDID.replace(/^did:web:/, '').replace(/\.tpt$/, '')
  const res = await fetch(`${registryUrl}/api/v1/registry/resolve/${encodeURIComponent(name)}`)
  if (!res.ok) return null
  return res.json()
}

function renderResult(container, record, input) {
  if (!record) {
    container.className = 'show'
    container.innerHTML = `<span class="badge error">Not found</span><div class="field"><span class="field-label">Name</span><span class="field-value">${input}</span></div><div class="field"><span class="field-label">Status</span><span class="field-value" style="color:#f87171">Not registered in this registry</span></div>`
    return
  }
  const tierClass = record.dormant ? 'unknown' : 'verified'
  const tierLabel = record.dormant ? 'Dormant' : 'Registered'
  const age = Math.floor((Date.now() - new Date(record.registered_at).getTime()) / 86400000)
  container.className = 'show'
  container.innerHTML = `
    <span class="badge ${tierClass}">${tierLabel}</span>
    <div class="field"><span class="field-label">Name</span><span class="field-value">${record.name}.tpt</span></div>
    <div class="field"><span class="field-label">DID</span><span class="field-value">${record.did}</span></div>
    <div class="field"><span class="field-label">Age</span><span class="field-value">${age === 0 ? 'today' : age + ' days'}</span></div>
    <div class="field"><span class="field-label">Pubkey</span><span class="field-value">${record.owner_pubkey.slice(0, 12)}…</span></div>
  `
}

document.addEventListener('DOMContentLoaded', async () => {
  const settings = await getSettings()
  document.getElementById('registry-url').value = settings.registryUrl

  // Lookup button.
  const btn = document.getElementById('lookup-btn')
  const input = document.getElementById('lookup-input')
  const result = document.getElementById('result')

  btn.addEventListener('click', async () => {
    const q = input.value.trim()
    if (!q) return
    btn.textContent = 'Looking up…'
    btn.disabled = true
    try {
      const record = await resolve(q)
      renderResult(result, record, q)
    } catch (e) {
      result.className = 'show'
      result.innerHTML = `<span class="badge error">Error</span><div class="field-value" style="color:#f87171">${e.message}</div>`
    } finally {
      btn.textContent = 'Look up'
      btn.disabled = false
    }
  })

  input.addEventListener('keydown', e => { if (e.key === 'Enter') btn.click() })

  // Save settings.
  document.getElementById('save-btn').addEventListener('click', () => {
    const url = document.getElementById('registry-url').value.trim()
    chrome.storage.sync.set({ registryUrl: url || 'http://localhost:8080' }, () => {
      const status = document.getElementById('save-status')
      status.style.display = 'block'
      setTimeout(() => { status.style.display = 'none' }, 1500)
    })
  })

  // Open registry link.
  document.getElementById('open-registry').addEventListener('click', e => {
    e.preventDefault()
    chrome.tabs.create({ url: settings.registryUrl })
  })

  // Open settings page.
  document.getElementById('open-settings').addEventListener('click', e => {
    e.preventDefault()
    chrome.runtime.openOptionsPage()
  })

  // Pre-fill with current tab's hostname if it's a .tpt domain.
  chrome.tabs.query({ active: true, currentWindow: true }, tabs => {
    const url = tabs[0]?.url
    if (url) {
      try {
        const hostname = new URL(url).hostname
        if (hostname.endsWith('.tpt')) {
          input.value = hostname.replace(/\.tpt$/, '')
        }
      } catch {}
    }
  })
})
