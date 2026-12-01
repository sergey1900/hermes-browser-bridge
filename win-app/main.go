//go:build windows

package main

func main() {
	mgr := NewBridgeManager()
	RunWinUI(mgr)
}
