let currentStatus = null;

function t(key, substitutions) {
  return chrome.i18n.getMessage(key, substitutions) || key;
}

function applyStaticI18n() {
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    const msg = chrome.i18n.getMessage(key);
    if (msg) el.textContent = msg;
  });
}

function render(status) {
  currentStatus = status;
  const badge = document.getElementById("connBadge");
  if (status.connected) {
    badge.textContent = t("statusConnected", [String(status.attachedCount)]);
    badge.className = "badge on";
  } else {
    badge.textContent = t("statusDisconnected");
    badge.className = "badge off";
  }

  const mode = status.settings.mode || "auto";
  document.querySelectorAll('input[name="mode"]').forEach((el) => {
    el.checked = el.value === mode;
  });

  document.getElementById("modeHint").textContent =
    mode === "auto" ? t("modeHintAuto") : t("modeHintManual");

  document.getElementById("activateWorkingTab").checked = status.settings.activateWorkingTab !== false;
  document.getElementById("showAgentCursor").checked = status.settings.showAgentCursor !== false;
  document.getElementById("bridgePort").value = status.settings.bridgePort || 9223;
  document.getElementById("blockedDomains").value = status.settings.blockedDomains || "";

  const tabTitle = document.getElementById("tabTitle");
  const toggleBtn = document.getElementById("toggleTabBtn");
  if (status.activeTab) {
    tabTitle.textContent = status.activeTab.title || status.activeTab.url || "Tab";
    toggleBtn.disabled = false;
    toggleBtn.textContent = status.activeTab.attached ? t("detachTab") : t("attachTab");
  } else {
    tabTitle.textContent = t("noActiveTab");
    toggleBtn.disabled = true;
  }
}

async function refresh() {
  const status = await chrome.runtime.sendMessage({ type: "getStatus" });
  render(status);
}

document.querySelectorAll('input[name="mode"]').forEach((el) => {
  el.addEventListener("change", async (e) => {
    await chrome.runtime.sendMessage({
      type: "updateSettings",
      settings: { mode: e.target.value }
    });
    await refresh();
  });
});

document.getElementById("activateWorkingTab").addEventListener("change", async (e) => {
  await chrome.runtime.sendMessage({
    type: "updateSettings",
    settings: { activateWorkingTab: e.target.checked }
  });
  await refresh();
});

document.getElementById("showAgentCursor").addEventListener("change", async (e) => {
  await chrome.runtime.sendMessage({
    type: "updateSettings",
    settings: { showAgentCursor: e.target.checked }
  });
  await refresh();
});

document.getElementById("toggleTabBtn").addEventListener("click", async () => {
  if (!currentStatus?.activeTab) return;
  await chrome.runtime.sendMessage({
    type: "toggleTab",
    tabId: currentStatus.activeTab.id
  });
  await refresh();
});

document.getElementById("detachAllBtn").addEventListener("click", async () => {
  await chrome.runtime.sendMessage({ type: "detachAll" });
  await refresh();
});

document.getElementById("saveBtn").addEventListener("click", async () => {
  const port = Number(document.getElementById("bridgePort").value) || 9223;
  const blockedDomains = document.getElementById("blockedDomains").value;
  await chrome.runtime.sendMessage({
    type: "updateSettings",
    settings: { bridgePort: port, blockedDomains }
  });
  await refresh();
});

document.getElementById("reconnectBtn").addEventListener("click", async () => {
  await chrome.runtime.sendMessage({ type: "reconnect" });
  setTimeout(refresh, 400);
});

applyStaticI18n();
refresh();
