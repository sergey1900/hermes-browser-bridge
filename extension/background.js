const DEFAULT_SETTINGS = {
  bridgePort: 9223,
  mode: "auto", // "auto" | "manual"
  blockedDomains: "", // newline-separated host substrings
  activateWorkingTab: true
};

let ws = null;
let reconnectTimer = null;
let reconnectDelayMs = 1000;
let settings = { ...DEFAULT_SETTINGS };

// tabId -> { sessionId, targetId, manualAllowed }
const attachedTabs = new Map();
// sessionId -> tabId
const sessionToTab = new Map();
// tabIds explicitly allowed in manual mode
const manualAllowedTabs = new Set();

let nextSessionCounter = 1;
let discoverTargetsEnabled = false;
let autoAttachEnabled = false;

async function loadSettings() {
  const stored = await chrome.storage.local.get(DEFAULT_SETTINGS);
  settings = { ...DEFAULT_SETTINGS, ...stored };
}

function getBlockedList() {
  return (settings.blockedDomains || "")
    .split(/\r?\n/)
    .map((s) => s.trim().toLowerCase())
    .filter(Boolean);
}

function isUrlAllowed(url) {
  if (!url) return false;
  const lower = url.toLowerCase();
  if (
    lower.startsWith("chrome://") ||
    lower.startsWith("chrome-extension://") ||
    lower.startsWith("devtools://") ||
    lower.startsWith("edge://") ||
    lower.startsWith("about:blank#")
  ) {
    return false;
  }
  try {
    const host = new URL(url).hostname.toLowerCase();
    for (const blocked of getBlockedList()) {
      if (host === blocked || host.endsWith("." + blocked) || lower.includes(blocked)) {
        return false;
      }
    }
  } catch {
    // non-URL like about:blank
  }
  return true;
}

function isTabAllowed(tab) {
  if (!tab || typeof tab.id !== "number") return false;
  if (!isUrlAllowed(tab.url || "")) return false;
  if (settings.mode === "manual") {
    return manualAllowedTabs.has(tab.id);
  }
  return true;
}

function targetIdForTab(tabId) {
  return `tab-${tabId}`;
}

function parseTabId(targetId) {
  if (typeof targetId !== "string") return null;
  if (targetId.startsWith("tab-")) {
    const n = Number(targetId.slice(4));
    return Number.isInteger(n) ? n : null;
  }
  const n = Number(targetId);
  return Number.isInteger(n) ? n : null;
}

function toTargetInfo(tab) {
  return {
    targetId: targetIdForTab(tab.id),
    type: "page",
    title: tab.title || "",
    url: tab.url || "about:blank",
    attached: attachedTabs.has(tab.id),
    canAccessOpener: false,
    browserContextId: "default"
  };
}

function sendWs(obj) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(obj));
  }
}

function updateBadge(connected) {
  chrome.action.setBadgeText({ text: connected ? "ON" : "" });
  if (connected) {
    chrome.action.setBadgeBackgroundColor({ color: "#22c55e" });
  }
}

function scheduleReconnect() {
  if (reconnectTimer) return;
  const delay = reconnectDelayMs;
  reconnectDelayMs = Math.min(reconnectDelayMs * 2, 15000);
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null;
    connectWebSocket();
  }, delay);
}

async function connectWebSocket() {
  await loadSettings();
  if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
    return;
  }

  const url = `ws://127.0.0.1:${settings.bridgePort}`;
  try {
    ws = new WebSocket(url);
  } catch {
    updateBadge(false);
    scheduleReconnect();
    return;
  }

  ws.onopen = () => {
    reconnectDelayMs = 1000;
    updateBadge(true);
    sendWs({
      type: "hello",
      userAgent: navigator.userAgent,
      mode: settings.mode,
      attachedCount: attachedTabs.size
    });
  };

  ws.onmessage = async (event) => {
    let msg;
    try {
      msg = JSON.parse(event.data);
    } catch {
      return;
    }

    if (msg.type === "ping") {
      sendWs({ type: "pong" });
      return;
    }

    if (msg.type === "bridge_request") {
      await handleBridgeRequest(msg);
      return;
    }

    if (msg.type === "cdp") {
      await handleCdpCommand(msg);
    }
  };

  ws.onclose = () => {
    ws = null;
    updateBadge(false);
    scheduleReconnect();
  };

  ws.onerror = () => {
    // onclose will handle reconnect
  };
}

async function ensureTabActive(tabId) {
  if (!settings.activateWorkingTab) return;
  try {
    const tab = await chrome.tabs.get(tabId);
    if (tab && !tab.active) {
      await chrome.tabs.update(tabId, { active: true });
    }
  } catch {
    // ignore if tab closed
  }
}

async function attachTab(tabId) {
  if (attachedTabs.has(tabId)) {
    await ensureTabActive(tabId);
    return attachedTabs.get(tabId).sessionId;
  }

  const tab = await chrome.tabs.get(tabId);
  if (!isTabAllowed(tab)) {
    throw new Error(`Tab ${tabId} is not allowed in current mode (${settings.mode}) or URL is restricted.`);
  }

  await ensureTabActive(tabId);
  await chrome.debugger.attach({ tabId }, "1.3");
  const sessionId = `session-${tabId}-${nextSessionCounter++}`;
  const targetId = targetIdForTab(tabId);
  attachedTabs.set(tabId, { sessionId, targetId });
  sessionToTab.set(sessionId, tabId);

  sendWs({
    type: "cdp_event",
    method: "Target.attachedToTarget",
    params: {
      sessionId,
      targetInfo: toTargetInfo(tab),
      waitingForDebugger: false
    }
  });

  return sessionId;
}

async function detachTab(tabId) {
  const info = attachedTabs.get(tabId);
  if (!info) return;
  attachedTabs.delete(tabId);
  sessionToTab.delete(info.sessionId);
  try {
    await chrome.debugger.detach({ tabId });
  } catch {
    // already detached
  }
  sendWs({
    type: "cdp_event",
    method: "Target.detachedFromTarget",
    params: {
      sessionId: info.sessionId,
      targetId: info.targetId
    }
  });
}

async function handleBridgeRequest(msg) {
  const { requestId, action, params = {} } = msg;
  try {
    let result = null;
    if (action === "listTargets") {
      const tabs = await chrome.tabs.query({});
      result = tabs.filter(isTabAllowed).map(toTargetInfo);
    } else if (action === "createTarget") {
      const tab = await chrome.tabs.create({ url: params.url || "about:blank", active: true });
      if (settings.mode === "manual") {
        manualAllowedTabs.add(tab.id);
      }
      result = toTargetInfo(tab);
    } else if (action === "closeTarget") {
      const tabId = parseTabId(params.targetId);
      if (tabId !== null) {
        await chrome.tabs.remove(tabId);
      }
      result = { closed: true };
    } else if (action === "status") {
      result = {
        mode: settings.mode,
        attachedTabs: Array.from(attachedTabs.keys())
      };
    }
    sendWs({ type: "bridge_response", requestId, result });
  } catch (err) {
    sendWs({
      type: "bridge_response",
      requestId,
      error: err?.message || String(err)
    });
  }
}

async function handleCdpCommand(msg) {
  const { id, method, params = {}, sessionId } = msg;

  const reply = (result) => sendWs({ type: "cdp_response", id, sessionId, result });
  const replyError = (message, code = -32000) =>
    sendWs({ type: "cdp_response", id, sessionId, error: { code, message } });

  try {
    // Session-scoped command -> forward directly to chrome.debugger
    if (sessionId) {
      const tabId = sessionToTab.get(sessionId);
      if (tabId === undefined) {
        replyError(`Unknown sessionId: ${sessionId}`);
        return;
      }
      if (
        method === "Page.navigate" ||
        method === "Page.bringToFront" ||
        method === "Runtime.evaluate" ||
        method.startsWith("Input.")
      ) {
        await ensureTabActive(tabId);
      }
      const res = await chrome.debugger.sendCommand({ tabId }, method, params);
      reply(res || {});
      return;
    }

    // Browser-level CDP methods
    switch (method) {
      case "Browser.getVersion": {
        const ua = navigator.userAgent;
        const chromeMatch = ua.match(/Chrome\/([\d.]+)/);
        const product = chromeMatch ? `Chrome/${chromeMatch[1]}` : "Chrome/158.0.0.0";
        reply({
          protocolVersion: "1.3",
          product,
          revision: "@hermes-bridge",
          userAgent: ua,
          jsVersion: ""
        });
        return;
      }

      case "Browser.getWindowForTarget": {
        const tabId = parseTabId(params.targetId);
        if (tabId === null) {
          replyError("Invalid targetId");
          return;
        }
        const tab = await chrome.tabs.get(tabId);
        reply({
          windowId: tab.windowId,
          bounds: { left: 0, top: 0, width: 1280, height: 800, windowState: "normal" }
        });
        return;
      }

      case "Target.getTargets": {
        const tabs = await chrome.tabs.query({});
        const targetInfos = tabs.filter(isTabAllowed).map(toTargetInfo);
        reply({ targetInfos });
        return;
      }

      case "Target.setDiscoverTargets": {
        discoverTargetsEnabled = Boolean(params.discover);
        reply({});
        if (discoverTargetsEnabled) {
          const tabs = await chrome.tabs.query({});
          for (const tab of tabs.filter(isTabAllowed)) {
            sendWs({
              type: "cdp_event",
              method: "Target.targetCreated",
              params: { targetInfo: toTargetInfo(tab) }
            });
          }
        }
        return;
      }

      case "Target.setAutoAttach": {
        autoAttachEnabled = Boolean(params.autoAttach);
        reply({});
        return;
      }

      case "Target.attachToTarget": {
        const tabId = parseTabId(params.targetId);
        if (tabId === null) {
          replyError(`Invalid targetId: ${params.targetId}`);
          return;
        }
        const newSessionId = await attachTab(tabId);
        reply({ sessionId: newSessionId });
        return;
      }

      case "Target.detachFromTarget": {
        if (params.sessionId && sessionToTab.has(params.sessionId)) {
          await detachTab(sessionToTab.get(params.sessionId));
        } else if (params.targetId) {
          const tabId = parseTabId(params.targetId);
          if (tabId !== null) await detachTab(tabId);
        }
        reply({});
        return;
      }

      case "Target.createTarget": {
        const tab = await chrome.tabs.create({
          url: params.url || "about:blank",
          active: params.background ? false : true
        });
        if (settings.mode === "manual") {
          manualAllowedTabs.add(tab.id);
        }
        reply({ targetId: targetIdForTab(tab.id) });
        return;
      }

      case "Target.activateTarget": {
        const tabId = parseTabId(params.targetId);
        if (tabId !== null) {
          const tab = await chrome.tabs.update(tabId, { active: true });
          if (tab.windowId) {
            await chrome.windows.update(tab.windowId, { focused: true });
          }
        }
        reply({});
        return;
      }

      case "Target.closeTarget": {
        const tabId = parseTabId(params.targetId);
        if (tabId !== null) {
          await chrome.tabs.remove(tabId);
          reply({ success: true });
        } else {
          reply({ success: false });
        }
        return;
      }

      case "Target.getBrowserContexts": {
        reply({ browserContextIds: ["default"] });
        return;
      }

      default: {
        // Fallback: if a browser-level command isn't implemented, try active allowed tab or return empty/error
        replyError(`Unsupported browser-level CDP method: ${method}`, -32601);
        return;
      }
    }
  } catch (err) {
    replyError(err?.message || String(err));
  }
}

// Forward debugger events from Chrome to Mac app
chrome.debugger.onEvent.addListener((source, method, params) => {
  const info = attachedTabs.get(source.tabId);
  if (!info) return;
  sendWs({
    type: "cdp_event",
    sessionId: info.sessionId,
    method,
    params: params || {}
  });
});

// Handle user clicking "Cancel" on the Chrome debugger infobar or tab closing
chrome.debugger.onDetach.addListener((source, reason) => {
  const info = attachedTabs.get(source.tabId);
  if (!info) return;
  attachedTabs.delete(source.tabId);
  sessionToTab.delete(info.sessionId);
  sendWs({
    type: "cdp_event",
    method: "Target.detachedFromTarget",
    params: {
      sessionId: info.sessionId,
      targetId: info.targetId,
      reason
    }
  });
});

chrome.tabs.onRemoved.addListener((tabId) => {
  manualAllowedTabs.delete(tabId);
  if (attachedTabs.has(tabId)) {
    detachTab(tabId);
  }
});

// Messages from popup UI
chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  (async () => {
    if (msg.type === "getStatus") {
      const [activeTab] = await chrome.tabs.query({ active: true, currentWindow: true });
      sendResponse({
        connected: Boolean(ws && ws.readyState === WebSocket.OPEN),
        settings,
        attachedCount: attachedTabs.size,
        activeTab: activeTab
          ? {
              id: activeTab.id,
              title: activeTab.title,
              url: activeTab.url,
              attached: attachedTabs.has(activeTab.id),
              manualAllowed: manualAllowedTabs.has(activeTab.id)
            }
          : null
      });
    } else if (msg.type === "updateSettings") {
      const oldPort = settings.bridgePort;
      settings = { ...settings, ...msg.settings };
      await chrome.storage.local.set(settings);
      if (oldPort !== settings.bridgePort && ws) {
        ws.close();
      }
      sendResponse({ ok: true });
    } else if (msg.type === "toggleTab") {
      const tabId = msg.tabId;
      if (attachedTabs.has(tabId)) {
        manualAllowedTabs.delete(tabId);
        await detachTab(tabId);
      } else {
        manualAllowedTabs.add(tabId);
        await attachTab(tabId);
      }
      sendResponse({ ok: true });
    } else if (msg.type === "detachAll") {
      for (const tabId of Array.from(attachedTabs.keys())) {
        await detachTab(tabId);
      }
      manualAllowedTabs.clear();
      sendResponse({ ok: true });
    } else if (msg.type === "reconnect") {
      if (ws) ws.close();
      reconnectDelayMs = 1000;
      await connectWebSocket();
      sendResponse({ ok: true });
    }
  })();
  return true;
});

// Keep service worker alive / reconnected via alarm
chrome.alarms.create("keepalive", { periodInMinutes: 0.4 });
chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === "keepalive") {
    if (!ws || ws.readyState === WebSocket.CLOSED) {
      connectWebSocket();
    } else if (ws.readyState === WebSocket.OPEN) {
      sendWs({ type: "ping" });
    }
  }
});

connectWebSocket();
