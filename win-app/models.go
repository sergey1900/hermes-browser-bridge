//go:build windows

package main

import (
	"crypto/rand"
	"fmt"
)

type SSHTargetMode string

const (
	AuthModeManual   SSHTargetMode = "manual"
	AuthModePassword SSHTargetMode = "password"
)

type BridgeProfile struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	SSHTargetMode    SSHTargetMode `json:"sshTargetMode"`
	SSHAlias         string        `json:"sshAlias"`
	Host             string        `json:"host"`
	User             string        `json:"user"`
	SSHPort          int           `json:"sshPort"`
	IdentityFilePath string        `json:"identityFilePath"`
	LocalCDPPort     int           `json:"localCdpPort"`
	RemoteCDPPort    int           `json:"remoteCdpPort"`
	ExtensionWSPort  int           `json:"extensionWsPort"`
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08X-%04X-%04X-%04X-%012X", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func defaultProfile() BridgeProfile {
	return BridgeProfile{
		ID:               newUUID(),
		Name:             tr("Мой сервер", "My Server"),
		SSHTargetMode:    AuthModeManual,
		SSHAlias:         "",
		Host:             "",
		User:             "root",
		SSHPort:          22,
		IdentityFilePath: "",
		LocalCDPPort:     9222,
		RemoteCDPPort:    9222,
		ExtensionWSPort:  9223,
	}
}

func (p BridgeProfile) UsesAlias() bool {
	return p.SSHTargetMode == AuthModeManual && trim(p.SSHAlias) != ""
}

func (p BridgeProfile) SSHDestination() string {
	if p.UsesAlias() {
		return trim(p.SSHAlias)
	}
	u := trim(p.User)
	h := trim(p.Host)
	if u == "" {
		return h
	}
	return u + "@" + h
}

type AppConfig struct {
	Profiles            []BridgeProfile `json:"profiles"`
	SelectedProfileID   string          `json:"selectedProfileId"`
	AutoReconnect       bool            `json:"autoReconnect"`
	AutoStartOnLaunch   bool            `json:"autoStartOnLaunch"`
	LaunchAtLogin       bool            `json:"launchAtLogin"`
	AutoConfigureHermes bool            `json:"autoConfigureHermes"`
}

func defaultConfig() AppConfig {
	p := defaultProfile()
	return AppConfig{
		Profiles:            []BridgeProfile{p},
		SelectedProfileID:   p.ID,
		AutoReconnect:       true,
		AutoStartOnLaunch:   false,
		LaunchAtLogin:       false,
		AutoConfigureHermes: true,
	}
}

type OverallStatus int

const (
	StatusStopped OverallStatus = iota
	StatusStarting
	StatusRunning
	StatusDegraded
	StatusError
)

func (s OverallStatus) Label() string {
	switch s {
	case StatusStopped:
		return tr("Остановлен", "Stopped")
	case StatusStarting:
		return tr("Запуск...", "Starting...")
	case StatusRunning:
		return tr("Работает", "Running")
	case StatusDegraded:
		return tr("Частично работает", "Degraded")
	case StatusError:
		return tr("Ошибка", "Error")
	default:
		return ""
	}
}

type HealthState int

const (
	HealthStopped HealthState = iota
	HealthConnecting
	HealthOK
	HealthWarning
	HealthError
)

type LinkHealth struct {
	State   HealthState
	Message string
}
