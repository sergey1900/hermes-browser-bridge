**English** | [Русский](README.ru.md)

# Hermes Browser Bridge (v1.0.1)

Connects your local Google Chrome browser (on **macOS** or **Windows**) to a remote **Hermes Agent** running on a VPS/VDS over a reverse SSH tunnel—without launching Chrome with CLI debug flags or maintaining a separate browser profile.

## How It Works

1. **Chrome Extension (Manifest V3)** attaches to tabs on demand via `chrome.debugger` (auto mode or manual per-tab approval + optional domain blocklist + auto-focuses the tab the agent is working in).
2. **Hermes Browser Bridge** (macOS menu bar app / Windows system tray app) exposes a local CDP endpoint (`127.0.0.1:9222`) and forwards it to your remote server over a reverse SSH tunnel (`ssh -R`).
3. **Hermes Agent** sees `http://127.0.0.1:9222` on the server and controls your live desktop Chrome tabs directly.

## Features

- **macOS & Windows** native tray/menu-bar apps (`H` icon inverts when active), zero external runtime dependencies.
- One-click **Start / Stop** from the menu bar or system tray.
- Connects to your regular, already-running Chrome without CLI flags.
- **Single-owner takeover:** if you start the bridge on a second computer, the previous computer's tunnel is cleanly severed and stopped so Hermes never mixes up browsers.
- **Auto-focus working tab:** automatically switches Chrome to the tab the agent is currently interacting with (can be toggled in the extension popup).
- SSH authentication via `~/.ssh/config` alias, key file (browse or paste text), or username/password.
- Automatic reconnect on network drop or system wake, and automatic cleanup of stale remote ports.
- Automatic `browser.cdp_url` setup on the remote Hermes server (can be toggled in Settings).
- Bilingual UI: Russian (when OS/Chrome is set to Russian) and English (all other locales).

## What's Included in the Release Archives

- **macOS (`HermesBrowserBridge-v1.0.1-macOS.zip`):** `HermesBrowserBridge.app`, `extension/`, `SKILL.md`, `README.md`, `README.ru.md`
- **Windows (`HermesBrowserBridge-v1.0.1-Windows.zip`):** `HermesBrowserBridge.exe`, `extension/`, `SKILL.md`, `README.md`, `README.ru.md`

## Quick Start

### 1. Install the Desktop App

#### macOS (13+)
1. Move `HermesBrowserBridge.app` to `/Applications`.
2. Since the app is not notarized with an Apple Developer ID, remove the quarantine attribute once before opening:
   ```bash
   xattr -cr /Applications/HermesBrowserBridge.app
   ```
3. Launch **Hermes Browser Bridge**. On first launch, Settings opens automatically—configure your server and click **Save**.

#### Windows (10 / 11, x64)
1. Requires the built-in Windows OpenSSH Client (`ssh.exe`, included in Windows 10/11 by default).
2. Place `HermesBrowserBridge.exe` in a convenient folder and run it (if SmartScreen prompts for an unsigned app, click **More info → Run anyway**).
3. On first launch, Settings opens automatically—configure your server and click **Save**.

### 2. Install the Chrome Extension
1. Open `chrome://extensions` in Google Chrome.
2. Enable **Developer mode** (top right).
3. Click **Load unpacked** and select the `extension/` folder.

### 3. (Optional) Install the Hermes Skill
Give `SKILL.md` to your Hermes Agent (for example, send it in chat or place it in `~/.hermes/skills/web/hermes-browser-bridge/SKILL.md`) so Hermes knows not to close your personal tabs or treat the browser as a disposable headless instance.

### 4. Connect
Click the **H** icon in the menu bar / system tray → **Start Bridge**. Once all three indicators turn green, ask Hermes to read or interact with your open tabs.

## Config, Keys & Logs Locations

### macOS
- **Config:** `~/Library/Application Support/HermesBrowserBridge/config.json`
- **SSH Passwords (`0600`):** `~/Library/Application Support/HermesBrowserBridge/secrets.json`
- **Pasted SSH Keys (`0600`):** `~/Library/Application Support/HermesBrowserBridge/keys/`
- **Logs:** `~/Library/Logs/HermesBrowserBridge/bridge.log`

### Windows
- **Config:** `%APPDATA%\HermesBrowserBridge\config.json`
- **SSH Passwords:** `%APPDATA%\HermesBrowserBridge\secrets.json`
- **Pasted SSH Keys:** `%APPDATA%\HermesBrowserBridge\keys\`
- **Logs:** `%LOCALAPPDATA%\HermesBrowserBridge\bridge.log`
