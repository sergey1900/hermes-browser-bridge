//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procShowWindow            = user32.NewProc("ShowWindow")
	procUpdateWindow          = user32.NewProc("UpdateWindow")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	procAppendMenuW           = user32.NewProc("AppendMenuW")
	procTrackPopupMenu        = user32.NewProc("TrackPopupMenu")
	procDestroyMenu           = user32.NewProc("DestroyMenu")
	procGetCursorPos          = user32.NewProc("GetCursorPos")
	procSendMessageW          = user32.NewProc("SendMessageW")
	procSetWindowTextW        = user32.NewProc("SetWindowTextW")
	procGetWindowTextW        = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW  = user32.NewProc("GetWindowTextLengthW")
	procEnableWindow          = user32.NewProc("EnableWindow")
	procCreateIconIndirect    = user32.NewProc("CreateIconIndirect")
	procDestroyIcon           = user32.NewProc("DestroyIcon")
	procLoadCursorW           = user32.NewProc("LoadCursorW")
	procGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	procGetDC                 = user32.NewProc("GetDC")
	procReleaseDC             = user32.NewProc("ReleaseDC")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	procCreateFontW             = gdi32.NewProc("CreateFontW")
	procCreateCompatibleDC      = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC                = gdi32.NewProc("DeleteDC")
	procCreateDIBSection        = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap            = gdi32.NewProc("CreateBitmap")
	procDeleteObject            = gdi32.NewProc("DeleteObject")
	procGetStockObject          = gdi32.NewProc("GetStockObject")

	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
)

const (
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmCommand         = 0x0111
	wmSetFont         = 0x0030
	wmApp             = 0x8000
	wmTray            = wmApp + 1
	wmRefreshUI       = wmApp + 2
	wmRefreshLogs     = wmApp + 3
	wmPowerBroadcast  = 0x0218
	pbtResumeAuto     = 0x0012
	wmLButtonUp       = 0x0202
	wmRButtonUp       = 0x0205

	wsOverlappedWindow = 0x00CF0000
	wsMaximizeBox      = 0x00010000
	wsThickFrame       = 0x00040000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsTabStop          = 0x00010000
	wsBorder           = 0x00800000
	wsVScroll          = 0x00200000
	wsExClientEdge     = 0x00000200

	bsPushButton    = 0x00000000
	bsDefPushButton = 0x00000001
	bsAutoCheckBox  = 0x00000003
	bsAutoRadio     = 0x00000009
	bmGetCheck      = 0x00F0
	bmSetCheck      = 0x00F1
	bstChecked      = 1
	bstUnchecked    = 0

	esAutoHScroll = 0x0080
	esAutoVScroll = 0x0040
	esMultiline   = 0x0004
	esPassword    = 0x0020
	esReadOnly    = 0x0800

	cbsDropDownList = 0x0003
	cbAddString     = 0x0143
	cbResetContent  = 0x014B
	cbSetCurSel     = 0x014E
	cbGetCurSel     = 0x0147
	cbnSelChange    = 1

	enChange = 0x0300

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfGrayed    = 0x00000001
	tpmRightBtn = 0x0002
	tpmBottom   = 0x0020

	swShow    = 5
	swHide    = 0
	idcArrow  = 32512
	colorWindow = 5
)

const (
	idMenuToggle = 1001
	idMenuCheck  = 1002
	idMenuSett   = 1003
	idMenuLogs   = 1004
	idMenuQuit   = 1005

	idProfCombo   = 2001
	idProfAdd     = 2002
	idProfDel     = 2003
	idNameEdit    = 2004
	idAuthKey     = 2005
	idAuthPass    = 2006
	idAliasEdit   = 2007
	idHostEdit    = 2008
	idUserEdit    = 2009
	idSSHPortEdit = 2010
	idKeyPathEdit = 2011
	idKeyBrowse   = 2012
	idKeyTextEdit = 2013
	idPassEdit    = 2014
	idLocalCDP    = 2015
	idRemoteCDP   = 2016
	idExtWSPort   = 2017
	idChkAutoCfg  = 2018
	idChkAutoRec  = 2019
	idChkAutoStr  = 2020
	idChkStartup  = 2021
	idSaveBtn     = 2022

	idLogsEdit  = 3001
	idLogsClear = 3002
	idLogsOpen  = 3003
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

type WinUI struct {
	mgr         *BridgeManager
	trayHwnd    uintptr
	settHwnd    uintptr
	logsHwnd    uintptr
	uiFont      uintptr
	monoFont    uintptr
	iconStopped uintptr
	iconActive  uintptr

	// Settings controls
	cProfCombo   uintptr
	cProfDel     uintptr
	cNameEdit    uintptr
	cAuthKey     uintptr
	cAuthPass    uintptr
	cAliasEdit   uintptr
	cHostEdit    uintptr
	cUserEdit    uintptr
	cSSHPortEdit uintptr
	cKeyPathEdit uintptr
	cKeyBrowse   uintptr
	cKeyTextEdit uintptr
	cPassLabel   uintptr
	cPassEdit    uintptr
	cAliasLabel  uintptr
	cKeyPathLbl  uintptr
	cKeyTextLbl  uintptr
	cLocalCDP    uintptr
	cRemoteCDP   uintptr
	cExtWSPort   uintptr
	cChkAutoCfg  uintptr
	cChkAutoRec  uintptr
	cChkAutoStr  uintptr
	cChkStartup  uintptr

	cLogsEdit uintptr
}

var globalUI *WinUI

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func RunWinUI(mgr *BridgeManager) {
	runtime.LockOSThread()
	ui := &WinUI{mgr: mgr}
	globalUI = ui

	ui.uiFont = createFont("Segoe UI", 16, 400)
	ui.monoFont = createFont("Consolas", 15, 400)
	ui.iconStopped = createHTrayIcon(false)
	ui.iconActive = createHTrayIcon(true)

	ui.registerClass("HermesTrayClass", syscall.NewCallback(trayWndProc))
	ui.registerClass("HermesSettingsClass", syscall.NewCallback(settingsWndProc))
	ui.registerClass("HermesLogsClass", syscall.NewCallback(logsWndProc))

	ui.trayHwnd, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("HermesTrayClass"))),
		uintptr(unsafe.Pointer(utf16Ptr("HermesBrowserBridgeTray"))),
		0, 0, 0, 0, 0, 0, 0, 0, 0,
	)

	ui.addTrayIcon()

	mgr.OnStatusUpdated = func() {
		if ui.trayHwnd != 0 {
			procPostMessageW.Call(ui.trayHwnd, wmRefreshUI, 0, 0)
		}
	}
	logger.onLog = func() {
		if ui.logsHwnd != 0 {
			procPostMessageW.Call(ui.logsHwnd, wmRefreshLogs, 0, 0)
		}
	}

	if mgr.IsFirstLaunch {
		ui.showSettings()
	} else if mgr.Config.AutoStartOnLaunch {
		go mgr.StartBridge()
	}

	var msg msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (ui *WinUI) registerClass(name string, proc uintptr) {
	cur, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   proc,
		hCursor:       cur,
		hbrBackground: uintptr(colorWindow + 1),
		lpszClassName: utf16Ptr(name),
		hIcon:         ui.iconActive,
		hIconSm:       ui.iconActive,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
}

func (ui *WinUI) addTrayIcon() {
	nid := notifyIconDataW{
		cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:             ui.trayHwnd,
		uID:              1,
		uFlags:           nifMessage | nifIcon | nifTip,
		uCallbackMessage: wmTray,
		hIcon:            ui.iconStopped,
	}
	copy(nid.szTip[:], syscall.StringToUTF16("Hermes Browser Bridge"))
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (ui *WinUI) updateTrayIcon() {
	ui.mgr.mu.Lock()
	st := ui.mgr.Overall
	ui.mgr.mu.Unlock()

	icon := ui.iconStopped
	if st != StatusStopped {
		icon = ui.iconActive
	}
	nid := notifyIconDataW{
		cbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:   ui.trayHwnd,
		uID:    1,
		uFlags: nifIcon | nifTip,
		hIcon:  icon,
	}
	tip := "Hermes Browser Bridge — " + st.Label()
	copy(nid.szTip[:], syscall.StringToUTF16(tip))
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (ui *WinUI) removeTrayIcon() {
	nid := notifyIconDataW{
		cbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
		hWnd:   ui.trayHwnd,
		uID:    1,
	}
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (ui *WinUI) showTrayMenu() {
	ui.mgr.mu.Lock()
	st := ui.mgr.Overall
	ext := ui.mgr.ExtHealth.Message
	tun := ui.mgr.TunnelHealth.Message
	vds := ui.mgr.VDSHealth.Message
	active := ui.mgr.isActive
	ui.mgr.mu.Unlock()

	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)

	appendMenu(menu, mfString|mfGrayed, 0, "Hermes Browser Bridge — "+st.Label())
	if active {
		appendMenu(menu, mfString, idMenuToggle, tr("Остановить всё", "Stop All"))
	} else {
		appendMenu(menu, mfString, idMenuToggle, tr("Запустить мост", "Start Bridge"))
	}
	appendMenu(menu, mfSeparator, 0, "")
	appendMenu(menu, mfString|mfGrayed, 0, tr("Chrome-расширение: ", "Chrome Extension: ")+ext)
	appendMenu(menu, mfString|mfGrayed, 0, tr("SSH-туннель: ", "SSH Tunnel: ")+tun)
	appendMenu(menu, mfString|mfGrayed, 0, "VDS / Hermes: "+vds)
	appendMenu(menu, mfSeparator, 0, "")
	if active {
		appendMenu(menu, mfString, idMenuCheck, tr("Проверить связь с VDS", "Check VDS Connection"))
	}
	appendMenu(menu, mfString, idMenuSett, tr("Настройки...", "Settings..."))
	appendMenu(menu, mfString, idMenuLogs, tr("Логи...", "Logs..."))
	appendMenu(menu, mfSeparator, 0, "")
	appendMenu(menu, mfString, idMenuQuit, tr("Выход", "Quit"))

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(ui.trayHwnd)
	procTrackPopupMenu.Call(menu, tpmRightBtn|tpmBottom, uintptr(pt.x), uintptr(pt.y), 0, ui.trayHwnd, 0)
}

func appendMenu(menu uintptr, flags uint32, id uintptr, text string) {
	procAppendMenuW.Call(menu, uintptr(flags), id, uintptr(unsafe.Pointer(utf16Ptr(text))))
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	ui := globalUI
	switch msg {
	case wmTray:
		if lParam == wmLButtonUp || lParam == wmRButtonUp {
			ui.showTrayMenu()
		}
		return 0
	case wmRefreshUI:
		ui.updateTrayIcon()
		return 0
	case wmPowerBroadcast:
		if wParam == pbtResumeAuto {
			go ui.mgr.OnSystemWake()
		}
		return 1
	case wmCommand:
		switch wParam & 0xFFFF {
		case idMenuToggle:
			go ui.mgr.ToggleBridge()
		case idMenuCheck:
			go ui.mgr.VerifyVDSEndpoint()
		case idMenuSett:
			ui.showSettings()
		case idMenuLogs:
			ui.showLogs()
		case idMenuQuit:
			ui.mgr.StopBridge()
			ui.removeTrayIcon()
			procPostQuitMessage.Call(0)
		}
		return 0
	case wmDestroy:
		ui.removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// MARK: - Settings Window

func (ui *WinUI) showSettings() {
	if ui.settHwnd != 0 {
		procShowWindow.Call(ui.settHwnd, swShow)
		procSetForegroundWindow.Call(ui.settHwnd)
		ui.loadSettingsToControls()
		return
	}

	sw, _, _ := procGetSystemMetrics.Call(0)
	sh, _, _ := procGetSystemMetrics.Call(1)
	w, h := int32(540), int32(620)
	x := (int32(sw) - w) / 2
	y := (int32(sh) - h) / 2

	style := uintptr(wsOverlappedWindow &^ wsMaximizeBox &^ wsThickFrame)
	ui.settHwnd, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("HermesSettingsClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("Настройки — Hermes Browser Bridge", "Settings — Hermes Browser Bridge")))),
		style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, 0, 0,
	)

	ui.buildSettingsControls(ui.settHwnd)
	ui.loadSettingsToControls()
	procShowWindow.Call(ui.settHwnd, swShow)
	procUpdateWindow.Call(ui.settHwnd)
	procSetForegroundWindow.Call(ui.settHwnd)
}

func (ui *WinUI) ctrl(class, text string, style uint32, exStyle uint32, x, y, w, h int32, parent uintptr, id uintptr, font uintptr) uintptr {
	hw, _, _ := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(utf16Ptr(class))),
		uintptr(unsafe.Pointer(utf16Ptr(text))),
		uintptr(wsChild|wsVisible|style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		parent, id, 0, 0,
	)
	if font != 0 {
		procSendMessageW.Call(hw, wmSetFont, font, 1)
	}
	return hw
}

func (ui *WinUI) buildSettingsControls(parent uintptr) {
	f := ui.uiFont
	y := int32(14)

	ui.ctrl("STATIC", tr("Профиль:", "Profile:"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cProfCombo = ui.ctrl("COMBOBOX", "", cbsDropDownList|wsTabStop, 0, 152, y, 286, 200, parent, idProfCombo, f)
	ui.ctrl("BUTTON", "+", bsPushButton|wsTabStop, 0, 444, y-1, 30, 25, parent, idProfAdd, f)
	ui.cProfDel = ui.ctrl("BUTTON", "-", bsPushButton|wsTabStop, 0, 480, y-1, 30, 25, parent, idProfDel, f)
	y += 34

	ui.ctrl("STATIC", tr("Название:", "Name:"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cNameEdit = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 152, y, 358, 24, parent, idNameEdit, f)
	y += 32

	ui.ctrl("STATIC", tr("Авторизация SSH:", "SSH Auth:"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cAuthKey = ui.ctrl("BUTTON", tr("Ключ", "Key"), bsAutoRadio|wsTabStop, 0, 152, y, 120, 22, parent, idAuthKey, f)
	ui.cAuthPass = ui.ctrl("BUTTON", tr("Логин и пароль", "Username & Password"), bsAutoRadio|wsTabStop, 0, 280, y, 200, 22, parent, idAuthPass, f)
	y += 32

	ui.cAliasLabel = ui.ctrl("STATIC", tr("Alias ~/.ssh/config:", "SSH Config Alias:"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cAliasEdit = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 152, y, 358, 24, parent, idAliasEdit, f)
	y += 32

	ui.ctrl("STATIC", tr("Хост (IP / домен):", "Host (IP / domain):"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cHostEdit = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 152, y, 358, 24, parent, idHostEdit, f)
	y += 32

	ui.ctrl("STATIC", tr("Логин:", "Username:"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cUserEdit = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 152, y, 210, 24, parent, idUserEdit, f)
	ui.ctrl("STATIC", tr("Порт:", "Port:"), 0, 0, 372, y+3, 45, 20, parent, 0, f)
	ui.cSSHPortEdit = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 422, y, 88, 24, parent, idSSHPortEdit, f)
	y += 32

	// Key fields (shown in Key mode)
	ui.cKeyPathLbl = ui.ctrl("STATIC", tr("SSH-ключ (файл):", "SSH Key (file):"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cKeyPathEdit = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 152, y, 268, 24, parent, idKeyPathEdit, f)
	ui.cKeyBrowse = ui.ctrl("BUTTON", tr("Выбрать...", "Browse..."), bsPushButton|wsTabStop, 0, 426, y-1, 84, 25, parent, idKeyBrowse, f)

	// Password field (shares row with key path when Password mode is selected)
	ui.cPassLabel = ui.ctrl("STATIC", tr("Пароль SSH:", "SSH Password:"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cPassEdit = ui.ctrl("EDIT", "", esAutoHScroll|esPassword|wsTabStop, wsExClientEdge, 152, y, 358, 24, parent, idPassEdit, f)
	y += 32

	ui.cKeyTextLbl = ui.ctrl("STATIC", tr("Или ключ текстом:", "Or paste key:"), 0, 0, 16, y+3, 130, 20, parent, 0, f)
	ui.cKeyTextEdit = ui.ctrl("EDIT", "", esMultiline|esAutoVScroll|wsVScroll|wsTabStop, wsExClientEdge, 152, y, 358, 68, parent, idKeyTextEdit, ui.monoFont)
	y += 78

	// Ports row
	ui.ctrl("STATIC", tr("Локальный CDP", "Local CDP"), 0, 0, 16, y, 150, 18, parent, 0, f)
	ui.ctrl("STATIC", tr("Удалённый VDS", "Remote VDS"), 0, 0, 190, y, 150, 18, parent, 0, f)
	ui.ctrl("STATIC", tr("Расширение WS", "Extension WS"), 0, 0, 364, y, 150, 18, parent, 0, f)
	y += 20
	ui.cLocalCDP = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 16, y, 150, 24, parent, idLocalCDP, f)
	ui.cRemoteCDP = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 190, y, 150, 24, parent, idRemoteCDP, f)
	ui.cExtWSPort = ui.ctrl("EDIT", "", esAutoHScroll|wsTabStop, wsExClientEdge, 364, y, 146, 24, parent, idExtWSPort, f)
	y += 36

	// Checkboxes
	ui.cChkAutoCfg = ui.ctrl("BUTTON", tr("Автоматически настраивать Hermes на сервере (browser.cdp_url)", "Automatically configure Hermes on server (browser.cdp_url)"), bsAutoCheckBox|wsTabStop, 0, 16, y, 494, 22, parent, idChkAutoCfg, f)
	y += 26
	ui.cChkAutoRec = ui.ctrl("BUTTON", tr("Автоматически переподключаться при обрыве и после сна", "Auto-reconnect on disconnect and wake"), bsAutoCheckBox|wsTabStop, 0, 16, y, 494, 22, parent, idChkAutoRec, f)
	y += 26
	ui.cChkAutoStr = ui.ctrl("BUTTON", tr("Запускать мост автоматически при старте приложения", "Start bridge automatically on app launch"), bsAutoCheckBox|wsTabStop, 0, 16, y, 494, 22, parent, idChkAutoStr, f)
	y += 26
	ui.cChkStartup = ui.ctrl("BUTTON", tr("Запускать приложение при входе в Windows", "Launch app at Windows startup"), bsAutoCheckBox|wsTabStop, 0, 16, y, 494, 22, parent, idChkStartup, f)
	y += 36

	ui.ctrl("BUTTON", tr("Сохранить", "Save"), bsDefPushButton|wsTabStop, 0, 410, y, 100, 30, parent, idSaveBtn, f)
}

func (ui *WinUI) loadSettingsToControls() {
	ui.mgr.mu.Lock()
	cfg := ui.mgr.Config
	p := ui.mgr.selectedProfileLocked()
	ui.mgr.mu.Unlock()

	procSendMessageW.Call(ui.cProfCombo, cbResetContent, 0, 0)
	selIdx := 0
	for i, prof := range cfg.Profiles {
		procSendMessageW.Call(ui.cProfCombo, cbAddString, 0, uintptr(unsafe.Pointer(utf16Ptr(prof.Name))))
		if prof.ID == p.ID {
			selIdx = i
		}
	}
	procSendMessageW.Call(ui.cProfCombo, cbSetCurSel, uintptr(selIdx), 0)
	procEnableWindow.Call(ui.cProfDel, boolPtr(len(cfg.Profiles) > 1))

	setText(ui.cNameEdit, p.Name)
	setText(ui.cAliasEdit, p.SSHAlias)
	setText(ui.cHostEdit, p.Host)
	setText(ui.cUserEdit, p.User)
	setText(ui.cSSHPortEdit, strconv.Itoa(p.SSHPort))
	setText(ui.cKeyPathEdit, p.IdentityFilePath)
	setText(ui.cKeyTextEdit, loadPrivateKey(p.ID))
	setText(ui.cPassEdit, loadPassword(p.ID))
	setText(ui.cLocalCDP, strconv.Itoa(p.LocalCDPPort))
	setText(ui.cRemoteCDP, strconv.Itoa(p.RemoteCDPPort))
	setText(ui.cExtWSPort, strconv.Itoa(p.ExtensionWSPort))

	if p.SSHTargetMode == AuthModePassword {
		procSendMessageW.Call(ui.cAuthKey, bmSetCheck, bstUnchecked, 0)
		procSendMessageW.Call(ui.cAuthPass, bmSetCheck, bstChecked, 0)
	} else {
		procSendMessageW.Call(ui.cAuthKey, bmSetCheck, bstChecked, 0)
		procSendMessageW.Call(ui.cAuthPass, bmSetCheck, bstUnchecked, 0)
	}

	setCheck(ui.cChkAutoCfg, cfg.AutoConfigureHermes)
	setCheck(ui.cChkAutoRec, cfg.AutoReconnect)
	setCheck(ui.cChkAutoStr, cfg.AutoStartOnLaunch)
	setCheck(ui.cChkStartup, cfg.LaunchAtLogin)

	ui.updateSettingsVisibility()
}

func (ui *WinUI) updateSettingsVisibility() {
	isPass := getCheck(ui.cAuthPass)
	hasAlias := !isPass && trim(getText(ui.cAliasEdit)) != ""

	show(ui.cAliasLabel, !isPass)
	show(ui.cAliasEdit, !isPass)
	show(ui.cKeyPathLbl, !isPass)
	show(ui.cKeyPathEdit, !isPass)
	show(ui.cKeyBrowse, !isPass)
	show(ui.cKeyTextLbl, !isPass)
	show(ui.cKeyTextEdit, !isPass)

	show(ui.cPassLabel, isPass)
	show(ui.cPassEdit, isPass)

	procEnableWindow.Call(ui.cHostEdit, boolPtr(!hasAlias))
	procEnableWindow.Call(ui.cUserEdit, boolPtr(!hasAlias))
	procEnableWindow.Call(ui.cSSHPortEdit, boolPtr(!hasAlias))
	procEnableWindow.Call(ui.cKeyPathEdit, boolPtr(!hasAlias))
	procEnableWindow.Call(ui.cKeyBrowse, boolPtr(!hasAlias))
	procEnableWindow.Call(ui.cKeyTextEdit, boolPtr(!hasAlias))
}

func (ui *WinUI) saveSettingsFromControls() {
	ui.mgr.mu.Lock()
	p := ui.mgr.selectedProfileLocked()
	ui.mgr.mu.Unlock()

	p.Name = trim(getText(ui.cNameEdit))
	if p.Name == "" {
		p.Name = tr("Мой сервер", "My Server")
	}
	if getCheck(ui.cAuthPass) {
		p.SSHTargetMode = AuthModePassword
	} else {
		p.SSHTargetMode = AuthModeManual
	}
	p.SSHAlias = trim(getText(ui.cAliasEdit))
	p.Host = trim(getText(ui.cHostEdit))
	p.User = trim(getText(ui.cUserEdit))
	p.SSHPort = parseIntOr(getText(ui.cSSHPortEdit), 22)
	p.IdentityFilePath = trim(getText(ui.cKeyPathEdit))
	p.LocalCDPPort = parseIntOr(getText(ui.cLocalCDP), 9222)
	p.RemoteCDPPort = parseIntOr(getText(ui.cRemoteCDP), 9222)
	p.ExtensionWSPort = parseIntOr(getText(ui.cExtWSPort), 9223)

	if p.SSHTargetMode == AuthModePassword {
		savePassword(getText(ui.cPassEdit), p.ID)
	} else {
		savePrivateKey(getText(ui.cKeyTextEdit), p.ID)
	}

	ui.mgr.mu.Lock()
	for i := range ui.mgr.Config.Profiles {
		if ui.mgr.Config.Profiles[i].ID == p.ID {
			ui.mgr.Config.Profiles[i] = p
			break
		}
	}
	ui.mgr.Config.AutoConfigureHermes = getCheck(ui.cChkAutoCfg)
	ui.mgr.Config.AutoReconnect = getCheck(ui.cChkAutoRec)
	ui.mgr.Config.AutoStartOnLaunch = getCheck(ui.cChkAutoStr)
	ui.mgr.Config.LaunchAtLogin = getCheck(ui.cChkStartup)
	ui.mgr.mu.Unlock()

	ui.mgr.SaveAllConfig()
}

func (ui *WinUI) browseKeyFile() {
	buf := make([]uint16, 1024)
	home, _ := os.UserHomeDir()
	initDir := filepath.Join(home, ".ssh")
	var initPtr *uint16
	if _, err := os.Stat(initDir); err == nil {
		initPtr = utf16Ptr(initDir)
	}
	ofn := openFileNameW{
		lStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:       ui.settHwnd,
		lpstrFile:       &buf[0],
		nMaxFile:        uint32(len(buf)),
		lpstrInitialDir: initPtr,
		lpstrTitle:      utf16Ptr(tr("Выберите файл SSH-ключа", "Select SSH Key File")),
		flags:           0x00001800, // OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST
	}
	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret != 0 {
		setText(ui.cKeyPathEdit, syscall.UTF16ToString(buf))
	}
}

func settingsWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	ui := globalUI
	switch msg {
	case wmCommand:
		id := wParam & 0xFFFF
		code := (wParam >> 16) & 0xFFFF
		switch id {
		case idProfCombo:
			if code == cbnSelChange {
				idx, _, _ := procSendMessageW.Call(ui.cProfCombo, cbGetCurSel, 0, 0)
				ui.mgr.mu.Lock()
				if int(idx) >= 0 && int(idx) < len(ui.mgr.Config.Profiles) {
					ui.mgr.Config.SelectedProfileID = ui.mgr.Config.Profiles[idx].ID
				}
				ui.mgr.mu.Unlock()
				ui.mgr.SaveAllConfig()
				ui.loadSettingsToControls()
			}
		case idProfAdd:
			np := defaultProfile()
			np.Name = tr("Новый профиль", "New Profile")
			ui.mgr.mu.Lock()
			ui.mgr.Config.Profiles = append(ui.mgr.Config.Profiles, np)
			ui.mgr.Config.SelectedProfileID = np.ID
			ui.mgr.mu.Unlock()
			ui.mgr.SaveAllConfig()
			ui.loadSettingsToControls()
		case idProfDel:
			ui.mgr.mu.Lock()
			if len(ui.mgr.Config.Profiles) > 1 {
				rem := ui.mgr.Config.SelectedProfileID
				deletePassword(rem)
				deletePrivateKey(rem)
				filtered := make([]BridgeProfile, 0, len(ui.mgr.Config.Profiles)-1)
				for _, p := range ui.mgr.Config.Profiles {
					if p.ID != rem {
						filtered = append(filtered, p)
					}
				}
				ui.mgr.Config.Profiles = filtered
				ui.mgr.Config.SelectedProfileID = filtered[0].ID
			}
			ui.mgr.mu.Unlock()
			ui.mgr.SaveAllConfig()
			ui.loadSettingsToControls()
		case idAuthKey, idAuthPass:
			ui.updateSettingsVisibility()
		case idAliasEdit:
			if code == enChange {
				ui.updateSettingsVisibility()
			}
		case idKeyBrowse:
			ui.browseKeyFile()
		case idSaveBtn:
			ui.saveSettingsFromControls()
			procShowWindow.Call(hwnd, swHide)
		}
		return 0
	case wmClose:
		procShowWindow.Call(hwnd, swHide)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// MARK: - Logs Window

func (ui *WinUI) showLogs() {
	if ui.logsHwnd != 0 {
		procShowWindow.Call(ui.logsHwnd, swShow)
		procSetForegroundWindow.Call(ui.logsHwnd)
		setText(ui.cLogsEdit, logger.Text())
		return
	}
	sw, _, _ := procGetSystemMetrics.Call(0)
	sh, _, _ := procGetSystemMetrics.Call(1)
	w, h := int32(640), int32(420)
	x := (int32(sw) - w) / 2
	y := (int32(sh) - h) / 2

	ui.logsHwnd, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("HermesLogsClass"))),
		uintptr(unsafe.Pointer(utf16Ptr(tr("Логи — Hermes Browser Bridge", "Logs — Hermes Browser Bridge")))),
		wsOverlappedWindow,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, 0, 0,
	)
	ui.ctrl("BUTTON", tr("Очистить", "Clear"), bsPushButton|wsTabStop, 0, 12, 10, 90, 26, ui.logsHwnd, idLogsClear, ui.uiFont)
	ui.ctrl("BUTTON", tr("Открыть папку", "Open Folder"), bsPushButton|wsTabStop, 0, 110, 10, 120, 26, ui.logsHwnd, idLogsOpen, ui.uiFont)
	ui.cLogsEdit = ui.ctrl("EDIT", "", esMultiline|esReadOnly|esAutoVScroll|wsVScroll, wsExClientEdge, 12, 44, 600, 324, ui.logsHwnd, idLogsEdit, ui.monoFont)
	setText(ui.cLogsEdit, logger.Text())

	procShowWindow.Call(ui.logsHwnd, swShow)
	procUpdateWindow.Call(ui.logsHwnd)
	procSetForegroundWindow.Call(ui.logsHwnd)
}

func logsWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	ui := globalUI
	switch msg {
	case wmRefreshLogs:
		if ui.cLogsEdit != 0 {
			setText(ui.cLogsEdit, logger.Text())
		}
		return 0
	case wmCommand:
		switch wParam & 0xFFFF {
		case idLogsClear:
			logger.Clear()
		case idLogsOpen:
			cmd := exec.Command("explorer.exe", "/select,"+logFilePath())
			_ = cmd.Start()
		}
		return 0
	case wmClose:
		procShowWindow.Call(hwnd, swHide)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// MARK: - Helpers & H Tray Icon Drawing

func createFont(name string, height int32, weight int32) uintptr {
	h, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16Ptr(name))),
	)
	return h
}

func createHTrayIcon(active bool) uintptr {
	const sz = 16
	bmi := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       sz,
		biHeight:      -sz, // top-down
		biPlanes:      1,
		biBitCount:    32,
		biCompression: 0, // BI_RGB
	}
	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)
	memDC, _, _ := procCreateCompatibleDC.Call(hdc)
	defer procDeleteDC.Call(memDC)

	var bitsPtr unsafe.Pointer
	hbmColor, _, _ := procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	defer procDeleteObject.Call(hbmColor)

	pixels := unsafe.Slice((*uint32)(bitsPtr), sz*sz)
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			inBox := x >= 1 && x <= 14 && y >= 1 && y <= 14 &&
				!((x == 1 || x == 14) && (y == 1 || y == 14))
			inBorder := inBox && (x == 1 || x == 14 || y == 1 || y == 14 ||
				((x == 2 || x == 13) && (y == 2 || y == 13)))
			inH := (x >= 4 && x <= 5 && y >= 4 && y <= 11) ||
				(x >= 10 && x <= 11 && y >= 4 && y <= 11) ||
				(x >= 4 && x <= 11 && y >= 7 && y <= 8)

			if !inBox {
				pixels[y*sz+x] = 0x00000000
				continue
			}
			if active {
				// Solid white square with dark H
				if inH {
					pixels[y*sz+x] = 0xFF18181B
				} else {
					pixels[y*sz+x] = 0xFFFFFFFF
				}
			} else {
				// Dark square with white outline and white H
				if inBorder || inH {
					pixels[y*sz+x] = 0xFFFFFFFF
				} else {
					pixels[y*sz+x] = 0xCC18181B
				}
			}
		}
	}

	hbmMask, _, _ := procCreateBitmap.Call(sz, sz, 1, 1, 0)
	defer procDeleteObject.Call(hbmMask)

	ii := iconInfo{
		fIcon:    1,
		hbmMask:  hbmMask,
		hbmColor: hbmColor,
	}
	hicon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return hicon
}

func setText(hwnd uintptr, s string) {
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(utf16Ptr(s))))
}

func getText(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func setCheck(hwnd uintptr, val bool) {
	v := uintptr(bstUnchecked)
	if val {
		v = bstChecked
	}
	procSendMessageW.Call(hwnd, bmSetCheck, v, 0)
}

func getCheck(hwnd uintptr) bool {
	r, _, _ := procSendMessageW.Call(hwnd, bmGetCheck, 0, 0)
	return r == bstChecked
}

func show(hwnd uintptr, visible bool) {
	if visible {
		procShowWindow.Call(hwnd, swShow)
	} else {
		procShowWindow.Call(hwnd, swHide)
	}
}

func boolPtr(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

func parseIntOr(s string, def int) int {
	v, err := strconv.Atoi(trim(s))
	if err != nil || v <= 0 {
		return def
	}
	return v
}
