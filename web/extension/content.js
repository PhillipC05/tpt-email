// F7.3 + F7.4 + F7.5: Content script — detects sender addresses in Gmail/Outlook,
// injects a TFEP identity badge, and shows a verify panel on click.

const BADGE_CLASS = 'tfep-badge'
const PROCESSED_ATTR = 'data-tfep-checked'
const PANEL_ID = 'tfep-verify-panel'

// Inject panel stylesheet once.
;(function injectStyles() {
  if (document.getElementById('tfep-styles')) return
  const s = document.createElement('style')
  s.id = 'tfep-styles'
  s.textContent = `
    .tfep-badge {
      display: inline-flex; align-items: center; gap: 4px;
      font-size: 11px; font-weight: 600; padding: 1px 6px;
      border-radius: 999px; margin-left: 6px; vertical-align: middle;
      font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
      cursor: pointer; white-space: nowrap; user-select: none;
    }
    #tfep-verify-panel {
      position: fixed; z-index: 2147483647;
      top: 60px; right: 20px; width: 340px;
      background: #111827; border: 1px solid #374151; border-radius: 12px;
      box-shadow: 0 8px 32px rgba(0,0,0,0.6);
      font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
      font-size: 12px; color: #d1d5db; overflow: hidden;
    }
    #tfep-verify-panel .panel-header {
      display: flex; align-items: center; justify-content: space-between;
      padding: 12px 16px; background: #1f2937; border-bottom: 1px solid #374151;
    }
    #tfep-verify-panel .panel-title {
      font-size: 13px; font-weight: 600; color: #f3f4f6;
    }
    #tfep-verify-panel .panel-close {
      background: none; border: none; color: #6b7280; cursor: pointer;
      font-size: 16px; line-height: 1; padding: 0 2px;
    }
    #tfep-verify-panel .panel-close:hover { color: #d1d5db; }
    #tfep-verify-panel .panel-body { padding: 14px 16px; }
    #tfep-verify-panel .badge-row {
      margin-bottom: 12px;
    }
    #tfep-verify-panel .pill {
      display: inline-block; padding: 2px 10px; border-radius: 999px;
      font-size: 11px; font-weight: 700;
    }
    #tfep-verify-panel .pill-verified   { background:#14532d33; border:1px solid #16a34a55; color:#22c55e; }
    #tfep-verify-panel .pill-identified { background:#1e3a5f33; border:1px solid #2563eb55; color:#60a5fa; }
    #tfep-verify-panel .pill-unknown    { background:#1f293733; border:1px solid #37415155; color:#9ca3af; }
    #tfep-verify-panel .pill-blocked    { background:#450a0a33; border:1px solid #7f1d1d55; color:#f87171; }
    #tfep-verify-panel .row {
      display: flex; gap: 8px; margin-bottom: 6px; align-items: flex-start;
    }
    #tfep-verify-panel .row-label {
      color: #6b7280; flex-shrink: 0; width: 70px; padding-top: 1px;
    }
    #tfep-verify-panel .row-value {
      color: #d1d5db; word-break: break-all; flex: 1;
    }
    #tfep-verify-panel .section-title {
      font-size: 10px; font-weight: 700; text-transform: uppercase;
      letter-spacing: 0.08em; color: #6b7280; margin: 12px 0 6px;
    }
    #tfep-verify-panel .mono { font-family: monospace; font-size: 11px; }
    #tfep-verify-panel .loading { color: #6b7280; font-style: italic; }
    #tfep-verify-panel .error-msg { color: #f87171; }
  `
  document.head.appendChild(s)
})()

function didToDomain(did) {
  return did?.replace('did:web:', '') || null
}

async function lookupSender(domain) {
  const name = domain.replace(/\.tpt$/, '')
  return new Promise(resolve => {
    chrome.runtime.sendMessage({ type: 'RESOLVE_NAME', name }, resolve)
  })
}

async function fetchDIDDoc(did) {
  return new Promise(resolve => {
    chrome.runtime.sendMessage({ type: 'VERIFY_DID', did }, resolve)
  })
}

function tier(record) {
  if (!record) return 'unknown'
  if (record.dormant) return 'identified'
  return 'verified'
}

const TIER_LABEL = {
  verified: '✓ TFEP Verified',
  identified: '~ TFEP Identified',
  unknown: '? TFEP Unknown',
  blocked: '✗ TFEP Blocked',
}

const TIER_COLOR = {
  verified:   { bg: '#22c55e22', border: '#22c55e55', fg: '#22c55e' },
  identified: { bg: '#3b82f622', border: '#3b82f655', fg: '#60a5fa' },
  unknown:    { bg: '#6b728022', border: '#6b728055', fg: '#9ca3af' },
  blocked:    { bg: '#ef444422', border: '#ef444455', fg: '#f87171' },
}

function makeBadge(t, did) {
  const badge = document.createElement('span')
  badge.className = BADGE_CLASS
  const c = TIER_COLOR[t] || TIER_COLOR.unknown
  badge.style.cssText = `background:${c.bg}; border:1px solid ${c.border}; color:${c.fg};`
  badge.textContent = TIER_LABEL[t] || '? TFEP Unknown'
  badge.setAttribute('title', `Click to verify: ${did || 'unknown'}`)
  badge._tfepDID = did
  badge._tfepTier = t
  return badge
}

// Panel singleton — only one open at a time.
let currentPanel = null

function showPanel(badge, record) {
  if (currentPanel) currentPanel.remove()

  const panel = document.createElement('div')
  panel.id = PANEL_ID
  currentPanel = panel

  const t = tier(record)
  const c = TIER_COLOR[t] || TIER_COLOR.unknown
  const did = badge._tfepDID || 'unknown'
  const domain = didToDomain(did) || did
  const ageStr = record
    ? (() => {
        const days = Math.floor((Date.now() - new Date(record.registered_at).getTime()) / 86400000)
        return days === 0 ? 'today' : `${days} days ago`
      })()
    : '—'

  panel.innerHTML = `
    <div class="panel-header">
      <span class="panel-title">Sender Verification</span>
      <button class="panel-close" title="Close">✕</button>
    </div>
    <div class="panel-body">
      <div class="badge-row">
        <span class="pill pill-${t}" style="border-color:${c.border};color:${c.fg};background:${c.bg}">
          ${TIER_LABEL[t]}
        </span>
      </div>
      <div class="row"><span class="row-label">Domain</span><span class="row-value">${domain}</span></div>
      <div class="row"><span class="row-label">DID</span><span class="row-value mono">${did}</span></div>
      ${record ? `
        <div class="row"><span class="row-label">Name</span><span class="row-value">${record.name}.tpt</span></div>
        <div class="row"><span class="row-label">Registered</span><span class="row-value">${ageStr}</span></div>
        <div class="row"><span class="row-label">Pubkey</span><span class="row-value mono">${record.owner_pubkey?.slice(0, 20)}…</span></div>
        ${record.dormant ? '<div class="row"><span class="row-label">Status</span><span class="row-value" style="color:#f59e0b">Dormant — no DID doc deployed</span></div>' : ''}
      ` : '<div class="row error-msg">Not found in TPT registry</div>'}
      <div class="section-title">DID Document</div>
      <div id="tfep-did-doc" class="loading">Loading…</div>
    </div>
  `

  document.body.appendChild(panel)

  panel.querySelector('.panel-close').addEventListener('click', () => {
    panel.remove()
    currentPanel = null
  })

  // Fetch and render DID document.
  fetchDIDDoc(did).then(doc => {
    const el = panel.querySelector('#tfep-did-doc')
    if (!el) return
    if (!doc) {
      el.innerHTML = '<span class="error-msg">DID document not available</span>'
      return
    }
    const vms = doc.verificationMethod || []
    const keyTypes = vms.map(vm => `<div class="row mono" style="margin-bottom:4px">
      <span class="row-label">${vm.type?.replace('VerificationKey2020', '')?.replace('KeyAgreementKey2020', ' KEX')}</span>
      <span class="row-value">${vm.publicKeyMultibase?.slice(0, 22)}…</span>
    </div>`).join('')
    el.className = ''
    el.innerHTML = keyTypes || '<span class="loading">No verification methods</span>'
  }).catch(() => {
    const el = panel.querySelector('#tfep-did-doc')
    if (el) el.innerHTML = '<span class="error-msg">Failed to load DID document</span>'
  })
}

async function processSenderEl(el, email) {
  el.setAttribute(PROCESSED_ATTR, '1')
  const domain = email?.split('@')[1]?.trim()
  if (!domain) return

  const record = await lookupSender(domain)
  const t = tier(record)
  const did = record?.did || 'did:web:' + domain
  const badge = makeBadge(t, did)
  badge._tfepRecord = record

  badge.addEventListener('click', e => {
    e.stopPropagation()
    if (currentPanel) { currentPanel.remove(); currentPanel = null; return }
    showPanel(badge, record)
  })

  el.parentElement?.insertBefore(badge, el.nextSibling)
}

async function processGmail() {
  const senderEls = document.querySelectorAll('.gD:not([' + PROCESSED_ATTR + '])')
  for (const el of senderEls) {
    const email = el.getAttribute('email') || el.textContent
    await processSenderEl(el, email)
  }
}

async function processOutlook() {
  const senderEls = document.querySelectorAll(
    '[data-testid="senderName"]:not([' + PROCESSED_ATTR + '])',
  )
  for (const el of senderEls) {
    const text = el.textContent
    const emailMatch = text.match(/<([^>]+)>/) || [null, text]
    const email = emailMatch[1] || text
    await processSenderEl(el, email)
  }
}

// Close panel on outside click.
document.addEventListener('click', e => {
  if (currentPanel && !currentPanel.contains(e.target)) {
    currentPanel.remove()
    currentPanel = null
  }
})

function isGmail() { return location.hostname === 'mail.google.com' }

const observer = new MutationObserver(() => {
  if (isGmail()) processGmail()
  else processOutlook()
})

observer.observe(document.body, { childList: true, subtree: true })

if (isGmail()) processGmail()
else processOutlook()
