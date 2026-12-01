**English** | [Русский](README.ru.md)

# Hermes Browser Bridge (v1.0.0)

Connects your local Google Chrome browser to a remote **Hermes Agent** running on a VPS/VDS over a reverse SSH tunnel—without launching Chrome with CLI debug flags or maintaining a separate browser profile.

## How It Works

1. **Chrome Extension (Manifest V3)** attaches to tabs on demand via `chrome.debugger` (auto mode or manual per-tab approval + optional domain blocklist).
2. **HermesBrowserBridge.app** (macOS menu bar app) exposes a local CDP endpoint (`127.0.0.1:9222`) and forwards it to your remote server over a reverse SSH tunnel (`ssh -R`).
3. **Hermes Agent** sees `http://127.0.0.1:9222` on the server and controls your live desktop Chrome tabs directly.

## Features

- One-click **Start / Stop** from the macOS menu bar (`H` icon inverts when active).
- Connects to your regular, already-running Chrome without CLI flags.
- SSH authentication via `~/.ssh/config` alias, key file (browse or paste text), or username/password.
- Automatic reconnect on network drop or Mac wake, and automatic cleanup of stale remote ports.
- Automatic `browser.cdp_url` setup on the remote Hermes server (can be toggled in Settings).
- Bilingual UI: Russian (when macOS/Chrome is set to Russian) and English (all other locales).

## What's Included in the Release Archive

- `HermesBrowserBridge.app` — macOS menu bar application (macOS 13+)
- `extension/` — Chrome extension (Manifest V3)
- `SKILL.md` — optional skill teaching Hermes how to work safely with your live browser

## Quick Start

### 1. Install the macOS App
1. Move `HermesBrowserBridge.app` to `/Applications`.
2. Since the app is not notarized with an Apple Developer ID, remove the quarantine attribute once before opening:
   ```bash
   xattr -cr /Applications/HermesBrowserBridge.app
   ```
3. Launch **Hermes Browser Bridge**. On first launch, the Settings window opens automatically—configure your server connection and click **Save**.

### 2. Install the Chrome Extension
1. Open `chrome://extensions` in Google Chrome.
2. Enable **Developer mode** (top right).
3. Click **Load unpacked** and select the `extension/` folder.

### 3. (Optional) Install the Hermes Skill
Give `SKILL.md` to your Hermes Agent (for example, send it in chat or place it in `~/.hermes/skills/web/hermes-browser-bridge/SKILL.md`) so Hermes knows not to close your personal tabs or treat the browser as a disposable headless instance.

### 4. Connect
Click the **H** icon in the macOS menu bar → **Start Bridge**. Once all three indicators turn green, ask Hermes to read or interact with your open tabs.
