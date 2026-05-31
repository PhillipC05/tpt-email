// F7.2: Service worker — intercepts navigation to .tpt names.
// When the user types "alice.tpt" or "alice.tpt/" in the address bar,
// Chrome tries to navigate to https://alice.tpt/ which will fail.
// We intercept webNavigation and redirect to the registry resolver.

const TPT_PATTERN = /^https?:\/\/([a-z0-9][a-z0-9-]{0,62})\.tpt(\/.*)?$/

async function getSettings() {
  return new Promise(resolve => {
    chrome.storage.sync.get(
      { registryUrl: 'http://localhost:8080', apiKey: '' },
      resolve,
    )
  })
}

async function resolveTPT(name) {
  const { registryUrl } = await getSettings()
  const res = await fetch(`${registryUrl}/api/v1/registry/resolve/${encodeURIComponent(name)}`)
  if (!res.ok) return null
  return res.json()
}

// Intercept navigation to *.tpt URLs.
chrome.webNavigation.onBeforeNavigate.addListener(async (details) => {
  if (details.frameId !== 0) return
  const match = details.url.match(TPT_PATTERN)
  if (!match) return

  const name = match[1]
  const path = match[2] || '/'
  const record = await resolveTPT(name)

  if (!record) {
    // Name not found — let it fail naturally or show error page.
    return
  }

  // Redirect to the gateway IP / DID document for now.
  // In production this would redirect to the resolved A record.
  const { registryUrl } = await getSettings()
  const redirectUrl = `${registryUrl}/api/v1/registry/resolve/${name}`
  chrome.tabs.update(details.tabId, { url: redirectUrl })
})

// Message handler for popup and content script.
chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg.type === 'RESOLVE_NAME') {
    resolveTPT(msg.name).then(sendResponse).catch(() => sendResponse(null))
    return true // async
  }
  if (msg.type === 'VERIFY_DID') {
    verifyDID(msg.did).then(sendResponse).catch(() => sendResponse(null))
    return true
  }
})

async function verifyDID(did) {
  // Fetch DID document from the did:web endpoint.
  // did:web:alice.tpt → https://alice.tpt/.well-known/did.json
  const { registryUrl } = await getSettings()
  try {
    const record = await fetch(
      `${registryUrl}/api/v1/registry/resolve/${encodeURIComponent(did.replace('did:web:', ''))}`,
    ).then(r => r.ok ? r.json() : null)
    return record
  } catch {
    return null
  }
}
