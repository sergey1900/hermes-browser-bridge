//go:build windows

package main

import (
	"syscall"
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")
)

var isRussian = detectRussian()

func detectRussian() bool {
	r, _, _ := procGetUserDefaultUILanguage.Call()
	primaryLang := r & 0x3FF
	return primaryLang == 0x19 // LANG_RUSSIAN
}

func tr(ru, en string) string {
	if isRussian {
		return ru
	}
	return en
}
