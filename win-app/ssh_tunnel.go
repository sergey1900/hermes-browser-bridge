//go:build windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type SSHTunnelManager struct {
	mu           sync.Mutex
	cmd          *exec.Cmd
	intentional  bool
	OnConnected  func()
	OnDisconnect func(reason string, portBusy bool)
}

func findSSHExe() string {
	sysSSH := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
	if _, err := os.Stat(sysSSH); err == nil {
		return sysSSH
	}
	if p, err := exec.LookPath("ssh.exe"); err == nil {
		return p
	}
	return "ssh"
}

func (m *SSHTunnelManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cmd != nil && m.cmd.Process != nil
}

func (m *SSHTunnelManager) Start(p BridgeProfile) {
	m.Stop()

	m.mu.Lock()
	m.intentional = false
	m.mu.Unlock()

	args := []string{
		"-N", "-T",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=30",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=10",
		"-R", fmt.Sprintf("%d:127.0.0.1:%d", p.RemoteCDPPort, p.LocalCDPPort),
	}
	args = append(args, m.authArgs(p)...)

	cmd := exec.Command(findSSHExe(), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if env := m.sshEnv(p); env != nil {
		cmd.Env = env
	}

	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		logger.Error("Failed to start ssh.exe: " + err.Error())
		if m.OnDisconnect != nil {
			m.OnDisconnect(err.Error(), false)
		}
		return
	}

	m.mu.Lock()
	m.cmd = cmd
	m.mu.Unlock()

	logger.Info(fmt.Sprintf("Starting SSH tunnel to %s (-R %d:127.0.0.1:%d)", p.SSHDestination(), p.RemoteCDPPort, p.LocalCDPPort))

	go func(c *exec.Cmd) {
		time.Sleep(1200 * time.Millisecond)
		m.mu.Lock()
		stillSame := m.cmd == c && !m.intentional
		m.mu.Unlock()
		if stillSame && m.OnConnected != nil {
			m.OnConnected()
		}
	}(cmd)

	go func(c *exec.Cmd) {
		err := c.Wait()
		m.mu.Lock()
		intentional := m.intentional
		if m.cmd == c {
			m.cmd = nil
		}
		m.mu.Unlock()

		if intentional {
			return
		}
		errText := trim(stderrBuf.String())
		if errText != "" {
			logger.Warn("ssh: " + errText)
		}
		lower := strings.ToLower(errText)
		portBusy := strings.Contains(lower, "remote port forwarding failed") || strings.Contains(lower, "address already in use")
		authFailed := strings.Contains(lower, "permission denied") || strings.Contains(lower, "authentication failed")

		var reason string
		if portBusy {
			reason = tr(fmt.Sprintf("Порт %d занят на VDS (старый туннель)", p.RemoteCDPPort), fmt.Sprintf("Port %d is busy on VDS (stale tunnel)", p.RemoteCDPPort))
		} else if authFailed {
			reason = tr("Ошибка авторизации SSH (проверьте логин/пароль или ключ)", "SSH authentication failed (check credentials or key)")
		} else if errText != "" {
			reason = errText
		} else if err != nil {
			reason = err.Error()
		} else {
			reason = "SSH exited"
		}

		logger.Error("SSH tunnel terminated: " + reason)
		if m.OnDisconnect != nil {
			m.OnDisconnect(reason, portBusy)
		}
	}(cmd)
}

func (m *SSHTunnelManager) Stop() {
	m.mu.Lock()
	m.intentional = true
	c := m.cmd
	m.cmd = nil
	m.mu.Unlock()

	if c != nil && c.Process != nil {
		_ = c.Process.Kill()
		logger.Info("SSH tunnel stopped")
	}
}

func (m *SSHTunnelManager) RunRemoteCommand(p BridgeProfile, remoteCmd string) (string, error) {
	args := []string{"-o", "ConnectTimeout=6"}
	args = append(args, m.authArgs(p)...)
	args = append(args, remoteCmd)

	cmd := exec.Command(findSSHExe(), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if env := m.sshEnv(p); env != nil {
		cmd.Env = env
	}

	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	if err := cmd.Run(); err != nil {
		msg := trim(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return trim(outBuf.String()), nil
}

func (m *SSHTunnelManager) authArgs(p BridgeProfile) []string {
	var args []string
	if p.SSHTargetMode == AuthModePassword {
		args = append(args,
			"-o", "PubkeyAuthentication=no",
			"-o", "PreferredAuthentications=password,keyboard-interactive",
			"-o", "NumberOfPasswordPrompts=1",
			"-o", "StrictHostKeyChecking=accept-new",
			"-p", fmt.Sprintf("%d", p.SSHPort),
		)
	} else if p.UsesAlias() {
		args = append(args, "-o", "BatchMode=yes")
	} else {
		args = append(args,
			"-o", "BatchMode=yes",
			"-o", "StrictHostKeyChecking=accept-new",
			"-p", fmt.Sprintf("%d", p.SSHPort),
		)
		kp := expandTilde(trim(p.IdentityFilePath))
		if kp != "" {
			args = append(args, "-i", kp, "-o", "IdentitiesOnly=yes")
		} else if _, err := os.Stat(keyFilePath(p.ID)); err == nil {
			restrictFileACL(keyFilePath(p.ID))
			args = append(args, "-i", keyFilePath(p.ID), "-o", "IdentitiesOnly=yes")
		}
	}
	args = append(args, p.SSHDestination())
	return args
}

func (m *SSHTunnelManager) sshEnv(p BridgeProfile) []string {
	if p.SSHTargetMode != AuthModePassword {
		return nil
	}
	askpass := ensureAskpassCmd()
	if askpass == "" {
		return nil
	}
	pw := loadPassword(p.ID)
	env := os.Environ()
	env = append(env,
		"SSH_ASKPASS="+askpass,
		"SSH_ASKPASS_REQUIRE=force",
		"DISPLAY=dummy:0",
		"HERMES_SSH_PASS="+pw,
	)
	return env
}

func ensureAskpassCmd() string {
	p := filepath.Join(appDataDir(), "askpass.cmd")
	content := "@echo off\r\necho %HERMES_SSH_PASS%\r\n"
	if _, err := os.Stat(p); err != nil {
		if err := os.WriteFile(p, []byte(content), 0o700); err != nil {
			return ""
		}
	}
	return p
}

func expandTilde(p string) string {
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}
