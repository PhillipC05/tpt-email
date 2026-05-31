// F7.7: Dedicated settings / options page logic.

const DEFAULTS = {
  registryUrl: 'http://localhost:8080',
  apiKey: '',
  badgeGmail: true,
  badgeOutlook: true,
  interceptNav: true,
}

function load(cb) {
  chrome.storage.sync.get(DEFAULTS, cb)
}

function save(data, cb) {
  chrome.storage.sync.set(data, cb)
}

// Toggle helper.
function initToggle(id, key, settings) {
  const btn = document.getElementById(id)
  let state = settings[key]

  function render() {
    btn.classList.toggle('on', state)
    btn.setAttribute('aria-checked', String(state))
  }

  render()
  btn.addEventListener('click', () => {
    state = !state
    render()
  })

  // Return getter so save can collect current value.
  return () => ({ [key]: state })
}

document.addEventListener('DOMContentLoaded', () => {
  load(settings => {
    document.getElementById('registry-url').value = settings.registryUrl
    document.getElementById('api-key').value = settings.apiKey || ''

    const getGmail   = initToggle('toggle-gmail',   'badgeGmail',   settings)
    const getOutlook = initToggle('toggle-outlook', 'badgeOutlook', settings)
    const getNav     = initToggle('toggle-nav',     'interceptNav', settings)

    document.getElementById('save-btn').addEventListener('click', () => {
      const data = {
        registryUrl: document.getElementById('registry-url').value.trim() || DEFAULTS.registryUrl,
        apiKey: document.getElementById('api-key').value.trim(),
        ...getGmail(),
        ...getOutlook(),
        ...getNav(),
      }
      save(data, () => {
        const status = document.getElementById('save-status')
        status.classList.add('show')
        setTimeout(() => status.classList.remove('show'), 2000)
      })
    })
  })
})
