---
name: hermes-browser-bridge
description: "How to work safely and effectively with the user's live desktop Chrome browser connected through Hermes Browser Bridge (CDP over reverse SSH tunnel)."
version: 1.0.0
author: Hermes Browser Bridge
license: MIT
metadata:
  hermes:
    tags: [browser, cdp, chrome, bridge, remote-browser]
---

# Hermes Browser Bridge

Your `browser_exec`, `browser_cdp`, and `browser_dialog` tools are **not** running against a disposable headless browser on this server. They are connected via a reverse SSH tunnel (`127.0.0.1:9222`) to the **user's live, personal Chrome browser** on their local computer through **Hermes Browser Bridge** (a desktop bridge app + Chrome extension).

## When to Use

- Any task that uses `browser_exec`, `browser_cdp`, or `browser_dialog`
- When the user asks to read, inspect, fill out, or interact with tabs in their desktop browser
- When diagnosing browser connection errors on `127.0.0.1:9222`

Keep this mental model in mind on every browser task.

## Core Rules

1. **Never treat the browser as a disposable sandbox.**
   - Do **not** close tabs you did not open unless the user explicitly asks.
   - Do **not** clear cookies, cache, browsing history, or storage.
   - Do **not** attempt to kill, restart, or relaunch the browser process.

2. **Inspect existing tabs before opening new ones.**
   - When the user asks you to read, summarize, or act on "the current page", "this tab", or "what I have open", check existing targets/tabs first instead of opening a blank tab.
   - When starting an independent task (searching, researching, checking a new URL), open a new tab (`new_tab(url)`) so you do not overwrite what the user is currently reading. You may close only the tabs you created when finished, or leave them open if the user will want to inspect the result.

3. **Respect authenticated sessions and sensitive actions.**
   - This is the user's real browser with their active logins.
   - Never perform irreversible or sensitive actions (purchases, payments, deleting accounts/records, sending emails or messages, changing passwords/security settings) without explicit confirmation from the user.
   - Never extract or echo sensitive tokens, passwords, or private cookies into chat output.

4. **Be transparent about visible browser state.**
   - Because Chrome's `chrome.debugger` API is attached on demand, the user sees a Chrome infobar (*"Hermes Browser Bridge" started debugging this browser*) on active tabs and can click **Cancel** at any time to revoke access.
   - If a tab detaches mid-task (`Target.detachedFromTarget` or session closed), assume the user closed the tab or clicked Cancel—do not loop aggressively; inform the user.

5. **Diagnose bridge disconnects accurately.**
   - If `http://127.0.0.1:9222` is unreachable, timed out, or returns a bridge error (`Chrome extension is not connected`), **do not** try to install Chromium/Playwright on the server or report missing Linux libraries like `libnspr4`.
   - Instead, clearly tell the user:
     > "I cannot reach your browser right now. Please make sure Chrome is open with the **Hermes Browser Bridge** extension enabled and that the **Hermes Browser Bridge** desktop app is running and connected."

6. **Respect extension access restrictions.**
   - The extension may run in **Auto** mode (attaches on demand) or **Manual** mode (only user-approved tabs), and may have a domain blocklist.
   - If `Target.attachToTarget` or tab listing is rejected for a specific tab or domain, explain that the tab is restricted by the user's extension settings rather than retrying repeatedly.
