# TPT Identity Browser Extension

Chrome/Firefox extension (Manifest V3) that:

- **Resolves `.tpt` names** — when you navigate to `alice.tpt`, the service worker intercepts and resolves via the registry API
- **Verifies TFEP senders** — content script injects trust badges next to sender names in Gmail and Outlook
- **Toolbar popup** — look up any name or DID, configure the registry endpoint

## Loading in Chrome (dev)

1. Open `chrome://extensions`
2. Enable **Developer mode** (top right)
3. Click **Load unpacked**
4. Select this `web/extension/` folder

## Loading in Firefox (dev)

1. Open `about:debugging#/runtime/this-firefox`
2. Click **Load Temporary Add-on**
3. Select `web/extension/manifest.json`

## Configuration

Click the extension icon → set **Registry API endpoint** to your gateway URL (default: `http://localhost:8080`).

## Icons

Generate PNG icons from the SVG before publishing:

```bash
# Requires Inkscape or similar
inkscape icons/icon.svg -w 16 -h 16 -o icons/icon16.png
inkscape icons/icon.svg -w 48 -h 48 -o icons/icon48.png
inkscape icons/icon.svg -w 128 -h 128 -o icons/icon128.png
```

Or use any SVG-to-PNG tool. The extension loads without icons in dev mode.
