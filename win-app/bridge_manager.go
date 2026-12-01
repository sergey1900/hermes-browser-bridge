//go:build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"
)

type BridgeManager struct {
	mu                 sync.Mutex
	Config             AppConfig
	IsFirstLaunch      bool
	Overall            OverallStatus
	ExtHealth          LinkHealth
	TunnelHealth       LinkHealth
	VDSHealth          LinkHealth
	ExtMode            string
	isActive           bool
	reconnectDelay     time.Duration
	autoPortFreeTries  int
	instanceID         string
	stopHealthCh       chan struct{}
	cdp                *CDPBridgeServer
	ssh                *SSHTunnelManager
	OnStatusUpdated    func()
}

func NewBridgeManager() *BridgeManager {
	first := !configExists()
	cfg := loadConfig()
	m := &BridgeManager{
		Config:         cfg,
		IsFirstLaunch:  first,
		Overall:        StatusStopped,
		ExtHealth:      LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")},
		TunnelHealth:   LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")},
		VDSHealth:      LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")},
		ExtMode:        "auto",
		reconnectDelay: 2 * time.Second,
		instanceID:     newUUID(),
		cdp:            NewCDPBridgeServer(),
		ssh:            &SSHTunnelManager{},
	}

	m.cdp.OnExtensionChanged = func(connected bool, mode string) {
		m.mu.Lock()
		if mode != "" {
			m.ExtMode = mode
		}
		if !m.isActive {
			m.ExtHealth = LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")}
		} else if connected {
			m.ExtHealth = LinkHealth{State: HealthOK, Message: tr("Подключено ("+m.ExtMode+")", "Connected ("+m.ExtMode+")")}
		} else {
			p := m.selectedProfileLocked()
			m.ExtHealth = LinkHealth{State: HealthWarning, Message: tr(fmt.Sprintf("Ожидание Chrome-расширения (порт %d)", p.ExtensionWSPort), fmt.Sprintf("Waiting for Chrome extension (port %d)", p.ExtensionWSPort))}
		}
		m.recomputeLocked()
		m.mu.Unlock()
		m.notifyUI()
	}

	m.cdp.OnServerError = func(msg string) {
		m.mu.Lock()
		m.ExtHealth = LinkHealth{State: HealthError, Message: msg}
		m.recomputeLocked()
		m.mu.Unlock()
		m.notifyUI()
	}

	m.ssh.OnConnected = func() {
		m.mu.Lock()
		m.reconnectDelay = 2 * time.Second
		m.autoPortFreeTries = 0
		p := m.selectedProfileLocked()
		m.TunnelHealth = LinkHealth{State: HealthOK, Message: tr(fmt.Sprintf("Активен (→ %s:%d)", p.SSHDestination(), p.RemoteCDPPort), fmt.Sprintf("Active (→ %s:%d)", p.SSHDestination(), p.RemoteCDPPort))}
		m.recomputeLocked()
		autoCfg := m.Config.AutoConfigureHermes
		m.mu.Unlock()
		m.notifyUI()

		if autoCfg {
			go m.ensureHermesCdpConfigured()
		}
		go m.VerifyVDSEndpoint()
	}

	m.ssh.OnDisconnect = func(reason string, portBusy bool) {
		m.mu.Lock()
		m.TunnelHealth = LinkHealth{State: HealthError, Message: reason}
		m.VDSHealth = LinkHealth{State: HealthWarning, Message: tr("Нет туннеля", "No tunnel")}
		active := m.isActive
		m.recomputeLocked()
		m.mu.Unlock()
		m.notifyUI()

		if active {
			go m.handleTunnelDisconnect(portBusy)
		}
	}

	return m
}

func (m *BridgeManager) SelectedProfile() BridgeProfile {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.selectedProfileLocked()
}

func (m *BridgeManager) selectedProfileLocked() BridgeProfile {
	for _, p := range m.Config.Profiles {
		if p.ID == m.Config.SelectedProfileID {
			return p
		}
	}
	return m.Config.Profiles[0]
}

func (m *BridgeManager) StartBridge() {
	m.mu.Lock()
	if m.stopHealthCh != nil {
		close(m.stopHealthCh)
		m.stopHealthCh = nil
	}
	m.reconnectDelay = 2 * time.Second
	m.autoPortFreeTries = 0
	m.isActive = true
	p := m.selectedProfileLocked()
	m.Overall = StatusStarting
	m.ExtHealth = LinkHealth{State: HealthConnecting, Message: tr("Запуск локального CDP...", "Starting local CDP...")}
	m.TunnelHealth = LinkHealth{State: HealthConnecting, Message: tr("Подключение к "+p.SSHDestination()+"...", "Connecting to "+p.SSHDestination()+"...")}
	m.VDSHealth = LinkHealth{State: HealthConnecting, Message: tr("Ожидание туннеля...", "Waiting for tunnel...")}
	m.mu.Unlock()
	m.notifyUI()

	if err := m.cdp.Start(p.LocalCDPPort, p.ExtensionWSPort); err != nil {
		m.mu.Lock()
		m.ExtHealth = LinkHealth{State: HealthError, Message: err.Error()}
		m.Overall = StatusError
		m.mu.Unlock()
		m.notifyUI()
		return
	}

	m.mu.Lock()
	if m.cdp.IsExtensionConnected() {
		m.ExtHealth = LinkHealth{State: HealthOK, Message: tr("Подключено ("+m.ExtMode+")", "Connected ("+m.ExtMode+")")}
	} else {
		m.ExtHealth = LinkHealth{State: HealthWarning, Message: tr(fmt.Sprintf("Ожидание Chrome-расширения (порт %d)", p.ExtensionWSPort), fmt.Sprintf("Waiting for Chrome extension (port %d)", p.ExtensionWSPort))}
	}
	stopCh := make(chan struct{})
	m.stopHealthCh = stopCh
	m.recomputeLocked()
	m.mu.Unlock()
	m.notifyUI()

	m.claimOwnershipAndStartTunnel(p)

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				if m.ssh.IsRunning() {
					m.VerifyVDSEndpoint()
				}
			}
		}
	}()
}

func (m *BridgeManager) claimOwnershipAndStartTunnel(p BridgeProfile) {
	go func() {
		port := p.RemoteCDPPort
		cmd := fmt.Sprintf(
			`mkdir -p ~/.hermes && printf '%%s' '%s' > ~/.hermes/bridge_owner; (fuser -k %d/tcp 2>/dev/null || (ss -ltnp 'sport = :%d' | grep -o 'pid=[0-9]*' | cut -d= -f2 | xargs -r kill)); sleep 0.3`,
			m.instanceID, port, port,
		)
		_, _ = m.ssh.RunRemoteCommand(p, cmd)
		m.mu.Lock()
		active := m.isActive
		m.mu.Unlock()
		if active {
			m.ssh.Start(p)
		}
	}()
}

func (m *BridgeManager) handleTunnelDisconnect(portBusy bool) {
	p := m.SelectedProfile()
	owner, err := m.ssh.RunRemoteCommand(p, "cat ~/.hermes/bridge_owner 2>/dev/null || true")
	if err == nil {
		owner = trim(owner)
		if owner != "" && owner != m.instanceID {
			logger.Info("Bridge taken over by another device (" + owner + "). Stopping local bridge.")
			m.stopBridgeWithNotice(tr("Отключено: перехвачено другим компьютером", "Disconnected: taken over by another computer"))
			return
		}
	}

	m.mu.Lock()
	active := m.isActive
	autoRec := m.Config.AutoReconnect
	tries := m.autoPortFreeTries
	if active && portBusy && tries < 2 {
		m.autoPortFreeTries++
		m.TunnelHealth = LinkHealth{State: HealthConnecting, Message: tr(fmt.Sprintf("Освобождение порта %d на VDS...", p.RemoteCDPPort), fmt.Sprintf("Freeing port %d on VDS...", p.RemoteCDPPort))}
		m.recomputeLocked()
		m.mu.Unlock()
		m.notifyUI()
		m.freeRemotePort()
		return
	}
	m.mu.Unlock()

	if active && autoRec && !portBusy {
		m.scheduleReconnect()
	}
}

func (m *BridgeManager) stopBridgeWithNotice(msg string) {
	m.mu.Lock()
	m.isActive = false
	if m.stopHealthCh != nil {
		close(m.stopHealthCh)
		m.stopHealthCh = nil
	}
	m.ExtHealth = LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")}
	m.TunnelHealth = LinkHealth{State: HealthWarning, Message: msg}
	m.VDSHealth = LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")}
	m.Overall = StatusStopped
	m.mu.Unlock()

	m.ssh.Stop()
	m.cdp.Stop()
	m.notifyUI()
}

func (m *BridgeManager) StopBridge() {
	m.mu.Lock()
	m.isActive = false
	if m.stopHealthCh != nil {
		close(m.stopHealthCh)
		m.stopHealthCh = nil
	}
	m.ExtHealth = LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")}
	m.TunnelHealth = LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")}
	m.VDSHealth = LinkHealth{State: HealthStopped, Message: tr("Остановлено", "Stopped")}
	m.Overall = StatusStopped
	m.mu.Unlock()

	m.ssh.Stop()
	m.cdp.Stop()
	logger.Info("Bridge stopped")
	m.notifyUI()
}

func (m *BridgeManager) ToggleBridge() {
	m.mu.Lock()
	active := m.isActive
	m.mu.Unlock()
	if active {
		m.StopBridge()
	} else {
		m.StartBridge()
	}
}

func (m *BridgeManager) OnSystemWake() {
	m.mu.Lock()
	active := m.isActive
	if !active {
		m.mu.Unlock()
		return
	}
	m.reconnectDelay = 2 * time.Second
	m.TunnelHealth = LinkHealth{State: HealthConnecting, Message: tr("Переподключение после сна...", "Reconnecting after wake...")}
	p := m.selectedProfileLocked()
	m.recomputeLocked()
	m.mu.Unlock()
	m.notifyUI()

	logger.Info("System woke from sleep - restarting SSH tunnel")
	m.ssh.Start(p)
}

func (m *BridgeManager) scheduleReconnect() {
	m.mu.Lock()
	delay := m.reconnectDelay
	m.reconnectDelay = delay * 2
	if m.reconnectDelay > 30*time.Second {
		m.reconnectDelay = 30 * time.Second
	}
	m.TunnelHealth = LinkHealth{State: HealthConnecting, Message: tr(fmt.Sprintf("Переподключение через %dс...", int(delay.Seconds())), fmt.Sprintf("Reconnecting in %ds...", int(delay.Seconds())))}
	m.recomputeLocked()
	m.mu.Unlock()
	m.notifyUI()

	logger.Info(fmt.Sprintf("Scheduling SSH reconnect in %ds", int(delay.Seconds())))
	time.Sleep(delay)

	m.mu.Lock()
	if !m.isActive {
		m.mu.Unlock()
		return
	}
	p := m.selectedProfileLocked()
	m.TunnelHealth = LinkHealth{State: HealthConnecting, Message: tr("Переподключение...", "Reconnecting...")}
	m.recomputeLocked()
	m.mu.Unlock()
	m.notifyUI()

	m.ssh.Start(p)
}

func (m *BridgeManager) VerifyVDSEndpoint() {
	p := m.SelectedProfile()
	m.mu.Lock()
	m.VDSHealth = LinkHealth{State: HealthConnecting, Message: tr("Проверка VDS...", "Checking VDS...")}
	m.mu.Unlock()
	m.notifyUI()

	out, err := m.ssh.RunRemoteCommand(p, fmt.Sprintf("curl -sf http://127.0.0.1:%d/json/version", p.RemoteCDPPort))
	m.mu.Lock()
	if err != nil {
		m.VDSHealth = LinkHealth{State: HealthError, Message: tr(fmt.Sprintf("VDS не видит порт %d: %v", p.RemoteCDPPort, err), fmt.Sprintf("VDS cannot reach port %d: %v", p.RemoteCDPPort, err))}
	} else if strings.Contains(out, "hermes-bridge") {
		m.VDSHealth = LinkHealth{State: HealthOK, Message: tr(fmt.Sprintf("Hermes видит браузер (:%d)", p.RemoteCDPPort), fmt.Sprintf("Hermes sees browser (:%d)", p.RemoteCDPPort))}
	} else {
		m.VDSHealth = LinkHealth{State: HealthWarning, Message: tr(fmt.Sprintf("Порт %d отвечает, но не нашим мостом", p.RemoteCDPPort), fmt.Sprintf("Port %d responds, but not via our bridge", p.RemoteCDPPort))}
	}
	m.recomputeLocked()
	m.mu.Unlock()
	m.notifyUI()
}

func (m *BridgeManager) freeRemotePort() {
	p := m.SelectedProfile()
	port := p.RemoteCDPPort
	logger.Info(fmt.Sprintf("Attempting to free remote port %d on %s", port, p.SSHDestination()))
	cmd := fmt.Sprintf("fuser -k %d/tcp 2>/dev/null || (ss -ltnp 'sport = :%d' | grep -o 'pid=[0-9]*' | cut -d= -f2 | xargs -r kill); sleep 0.5; ss -ltn | grep -q ':%d ' && echo BUSY || echo FREE", port, port, port)
	out, err := m.ssh.RunRemoteCommand(p, cmd)
	if err != nil {
		logger.Error("Failed to free remote port: " + err.Error())
		return
	}
	logger.Info("Free remote port result: " + out)
	if strings.Contains(out, "FREE") {
		m.mu.Lock()
		active := m.isActive
		m.mu.Unlock()
		if active {
			m.ssh.Start(p)
		}
	}
}

func (m *BridgeManager) ensureHermesCdpConfigured() {
	p := m.SelectedProfile()
	cdpURL := fmt.Sprintf("http://127.0.0.1:%d", p.RemoteCDPPort)
	cmd := fmt.Sprintf(`if command -v hermes >/dev/null 2>&1; then cur=$(grep -E '^\s*cdp_url:' ~/.hermes/config.yaml 2>/dev/null | head -n1 | awk '{print $2}'); if [ "$cur" != "%s" ]; then hermes config set browser.cdp_url "%s" >/dev/null && echo UPDATED; else echo OK; fi; else echo NO_HERMES; fi`, cdpURL, cdpURL)
	out, err := m.ssh.RunRemoteCommand(p, cmd)
	if err != nil {
		logger.Warn("Auto-configure Hermes check failed: " + err.Error())
		return
	}
	if strings.Contains(out, "UPDATED") {
		logger.Info("Automatically configured Hermes browser.cdp_url = " + cdpURL)
	}
}

func (m *BridgeManager) recomputeLocked() {
	if !m.isActive {
		m.Overall = StatusStopped
		return
	}
	if m.TunnelHealth.State == HealthError || m.ExtHealth.State == HealthError {
		m.Overall = StatusError
		return
	}
	if m.ExtHealth.State == HealthOK && m.TunnelHealth.State == HealthOK && m.VDSHealth.State == HealthOK {
		m.Overall = StatusRunning
	} else if m.TunnelHealth.State == HealthConnecting {
		m.Overall = StatusStarting
	} else {
		m.Overall = StatusDegraded
	}
}

func (m *BridgeManager) notifyUI() {
	if m.OnStatusUpdated != nil {
		m.OnStatusUpdated()
	}
}

func (m *BridgeManager) SaveAllConfig() {
	m.mu.Lock()
	cfg := m.Config
	m.mu.Unlock()
	saveConfig(cfg)
	updateWindowsStartup(cfg.LaunchAtLogin)
}

func updateWindowsStartup(enabled bool) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if enabled {
		exe, err := os.Executable()
		if err == nil {
			_ = k.SetStringValue("HermesBrowserBridge", `"`+exe+`"`)
		}
	} else {
		_ = k.DeleteValue("HermesBrowserBridge")
	}
}
