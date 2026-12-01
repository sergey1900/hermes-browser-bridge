//go:build windows

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func trim(s string) string {
	return strings.TrimSpace(s)
}

func appDataDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Roaming")
	}
	dir := filepath.Join(base, "HermesBrowserBridge")
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

func configPath() string {
	return filepath.Join(appDataDir(), "config.json")
}

func secretsPath() string {
	return filepath.Join(appDataDir(), "secrets.json")
}

func keysDir() string {
	dir := filepath.Join(appDataDir(), "keys")
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

func configExists() bool {
	_, err := os.Stat(configPath())
	return err == nil
}

func loadConfig() AppConfig {
	data, err := os.ReadFile(configPath())
	if err != nil {
		cfg := defaultConfig()
		saveConfig(cfg)
		return cfg
	}
	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil || len(cfg.Profiles) == 0 {
		cfg = defaultConfig()
		saveConfig(cfg)
		return cfg
	}
	for i := range cfg.Profiles {
		if cfg.Profiles[i].SSHTargetMode == "alias" {
			cfg.Profiles[i].SSHTargetMode = AuthModeManual
		}
		if cfg.Profiles[i].LocalCDPPort == 0 {
			cfg.Profiles[i].LocalCDPPort = 9222
		}
		if cfg.Profiles[i].RemoteCDPPort == 0 {
			cfg.Profiles[i].RemoteCDPPort = 9222
		}
		if cfg.Profiles[i].ExtensionWSPort == 0 {
			cfg.Profiles[i].ExtensionWSPort = 9223
		}
		if cfg.Profiles[i].SSHPort == 0 {
			cfg.Profiles[i].SSHPort = 22
		}
	}
	return cfg
}

func saveConfig(cfg AppConfig) {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(configPath(), data, 0o600)
}

func loadSecrets() map[string]string {
	data, err := os.ReadFile(secretsPath())
	if err != nil {
		return map[string]string{}
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return map[string]string{}
	}
	return m
}

func saveSecrets(m map[string]string) {
	data, err := json.Marshal(m)
	if err != nil {
		return
	}
	p := secretsPath()
	_ = os.WriteFile(p, data, 0o600)
	restrictFileACL(p)
}

func savePassword(password, profileID string) {
	m := loadSecrets()
	if password == "" {
		delete(m, profileID)
	} else {
		m[profileID] = password
	}
	saveSecrets(m)
}

func loadPassword(profileID string) string {
	return loadSecrets()[profileID]
}

func deletePassword(profileID string) {
	m := loadSecrets()
	delete(m, profileID)
	saveSecrets(m)
}

func keyFilePath(profileID string) string {
	return filepath.Join(keysDir(), profileID+".key")
}

func savePrivateKey(keyText, profileID string) {
	p := keyFilePath(profileID)
	normalized := strings.ReplaceAll(keyText, "\r\n", "\n")
	normalized = strings.TrimSpace(normalized)
	if normalized == "" {
		_ = os.Remove(p)
		return
	}
	_ = os.WriteFile(p, []byte(normalized+"\n"), 0o600)
	restrictFileACL(p)
}

func loadPrivateKey(profileID string) string {
	data, err := os.ReadFile(keyFilePath(profileID))
	if err != nil {
		return ""
	}
	return string(data)
}

func deletePrivateKey(profileID string) {
	_ = os.Remove(keyFilePath(profileID))
}

// restrictFileACL ensures Windows OpenSSH accepts the private key file without
// "UNPROTECTED PRIVATE KEY FILE" errors.
func restrictFileACL(path string) {
	user := os.Getenv("USERNAME")
	if user == "" {
		return
	}
	cmd := exec.Command("icacls", path, "/inheritance:r", "/grant:r", user+":F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	_ = cmd.Run()
}
