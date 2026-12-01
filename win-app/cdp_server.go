//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type CDPBridgeServer struct {
	mu              sync.Mutex
	cdpServer       *http.Server
	extServer       *http.Server
	localCDPPort    int
	extensionWSPort int

	extConn       *websocket.Conn
	extWriteMu    sync.Mutex
	extUserAgent  string
	cdpClients    map[*cdpClient]struct{}
	pendingBridge map[string]chan bridgeResult
	reqCounter    int

	OnExtensionChanged func(connected bool, mode string)
	OnServerError      func(msg string)
}

type cdpClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

type bridgeResult struct {
	result any
	err    error
}

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func NewCDPBridgeServer() *CDPBridgeServer {
	return &CDPBridgeServer{
		extUserAgent:  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36",
		cdpClients:    make(map[*cdpClient]struct{}),
		pendingBridge: make(map[string]chan bridgeResult),
	}
}

func (s *CDPBridgeServer) IsExtensionConnected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.extConn != nil
}

func (s *CDPBridgeServer) Start(localCDPPort, extensionWSPort int) error {
	s.Stop()

	s.mu.Lock()
	s.localCDPPort = localCDPPort
	s.extensionWSPort = extensionWSPort
	s.mu.Unlock()

	extLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", extensionWSPort))
	if err != nil {
		return fmt.Errorf(tr("Порт расширения %d: %v", "Extension port %d: %v"), extensionWSPort, err)
	}

	cdpLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", localCDPPort))
	if err != nil {
		_ = extLn.Close()
		return fmt.Errorf(tr("Локальный порт %d занят или недоступен: %v", "Local port %d is busy or unavailable: %v"), localCDPPort, err)
	}

	extMux := http.NewServeMux()
	extMux.HandleFunc("/", s.handleExtensionWS)
	s.extServer = &http.Server{Handler: extMux}

	cdpMux := http.NewServeMux()
	cdpMux.HandleFunc("/", s.handleCDP)
	s.cdpServer = &http.Server{Handler: cdpMux}

	go func() {
		if err := s.extServer.Serve(extLn); err != nil && err != http.ErrServerClosed {
			logger.Error(fmt.Sprintf("Extension WS server error: %v", err))
			if s.OnServerError != nil {
				s.OnServerError(err.Error())
			}
		}
	}()

	go func() {
		if err := s.cdpServer.Serve(cdpLn); err != nil && err != http.ErrServerClosed {
			logger.Error(fmt.Sprintf("CDP server error: %v", err))
			if s.OnServerError != nil {
				s.OnServerError(err.Error())
			}
		}
	}()

	logger.Info(fmt.Sprintf("CDP server listening on 127.0.0.1:%d, Extension WS on 127.0.0.1:%d", localCDPPort, extensionWSPort))
	return nil
}

func (s *CDPBridgeServer) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	s.mu.Lock()
	cdpSrv := s.cdpServer
	extSrv := s.extServer
	s.cdpServer = nil
	s.extServer = nil

	if s.extConn != nil {
		_ = s.extConn.Close()
		s.extConn = nil
	}
	for c := range s.cdpClients {
		_ = c.conn.Close()
	}
	s.cdpClients = make(map[*cdpClient]struct{})
	for id, ch := range s.pendingBridge {
		ch <- bridgeResult{err: fmt.Errorf("bridge stopped")}
		delete(s.pendingBridge, id)
	}
	s.mu.Unlock()

	if cdpSrv != nil {
		_ = cdpSrv.Shutdown(ctx)
	}
	if extSrv != nil {
		_ = extSrv.Shutdown(ctx)
	}
	if s.OnExtensionChanged != nil {
		s.OnExtensionChanged(false, "")
	}
}

func (s *CDPBridgeServer) handleExtensionWS(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	s.mu.Lock()
	if s.extConn != nil {
		_ = s.extConn.Close()
	}
	s.extConn = conn
	s.mu.Unlock()

	logger.Info("Chrome extension connected")
	if s.OnExtensionChanged != nil {
		s.OnExtensionChanged(true, "")
	}

	defer func() {
		s.mu.Lock()
		if s.extConn == conn {
			s.extConn = nil
			if s.OnExtensionChanged != nil {
				s.OnExtensionChanged(false, "")
			}
		}
		s.mu.Unlock()
		_ = conn.Close()
		logger.Warn("Chrome extension disconnected")
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		s.processExtensionJSON(data)
	}
}

func (s *CDPBridgeServer) sendToExtension(payload any) error {
	s.mu.Lock()
	conn := s.extConn
	s.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("Chrome extension is not connected")
	}
	s.extWriteMu.Lock()
	defer s.extWriteMu.Unlock()
	return conn.WriteJSON(payload)
}

func (s *CDPBridgeServer) processExtensionJSON(data []byte) {
	var msg map[string]any
	if err := json.Unmarshal(data, &msg); err != nil {
		return
	}
	typ, _ := msg["type"].(string)
	switch typ {
	case "hello":
		if ua, ok := msg["userAgent"].(string); ok && ua != "" {
			s.mu.Lock()
			s.extUserAgent = ua
			s.mu.Unlock()
		}
		mode, _ := msg["mode"].(string)
		if mode == "" {
			mode = "auto"
		}
		logger.Info("Extension hello (mode=" + mode + ")")
		if s.OnExtensionChanged != nil {
			s.OnExtensionChanged(true, mode)
		}

	case "pong":
		return

	case "bridge_response":
		reqID, _ := msg["requestId"].(string)
		s.mu.Lock()
		ch, ok := s.pendingBridge[reqID]
		if ok {
			delete(s.pendingBridge, reqID)
		}
		s.mu.Unlock()
		if !ok {
			return
		}
		if errStr, hasErr := msg["error"].(string); hasErr && errStr != "" {
			ch <- bridgeResult{err: fmt.Errorf("%s", errStr)}
		} else {
			ch <- bridgeResult{result: msg["result"]}
		}

	case "cdp_response":
		out := map[string]any{}
		if id, ok := msg["id"]; ok {
			out["id"] = id
		}
		if sid, ok := msg["sessionId"].(string); ok && sid != "" {
			out["sessionId"] = sid
		}
		if errObj, ok := msg["error"]; ok && errObj != nil {
			out["error"] = errObj
		} else {
			res := msg["result"]
			if res == nil {
				res = map[string]any{}
			}
			out["result"] = res
		}
		s.broadcastToCDP(out)

	case "cdp_event":
		out := map[string]any{
			"method": msg["method"],
			"params": msg["params"],
		}
		if out["params"] == nil {
			out["params"] = map[string]any{}
		}
		if sid, ok := msg["sessionId"].(string); ok && sid != "" {
			out["sessionId"] = sid
		}
		s.broadcastToCDP(out)
	}
}

func (s *CDPBridgeServer) broadcastToCDP(payload map[string]any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	s.mu.Lock()
	clients := make([]*cdpClient, 0, len(s.cdpClients))
	for c := range s.cdpClients {
		clients = append(clients, c)
	}
	s.mu.Unlock()

	for _, c := range clients {
		c.writeMu.Lock()
		_ = c.conn.WriteMessage(websocket.TextMessage, data)
		c.writeMu.Unlock()
	}
}

func (s *CDPBridgeServer) callExtensionBridge(action string, params map[string]any) (any, error) {
	s.mu.Lock()
	if s.extConn == nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("Chrome extension is not connected")
	}
	s.reqCounter++
	reqID := fmt.Sprintf("req-%d", s.reqCounter)
	ch := make(chan bridgeResult, 1)
	s.pendingBridge[reqID] = ch
	s.mu.Unlock()

	if params == nil {
		params = map[string]any{}
	}
	if err := s.sendToExtension(map[string]any{
		"type":      "bridge_request",
		"requestId": reqID,
		"action":    action,
		"params":    params,
	}); err != nil {
		s.mu.Lock()
		delete(s.pendingBridge, reqID)
		s.mu.Unlock()
		return nil, err
	}

	select {
	case res := <-ch:
		return res.result, res.err
	case <-time.After(4 * time.Second):
		s.mu.Lock()
		delete(s.pendingBridge, reqID)
		s.mu.Unlock()
		return nil, fmt.Errorf("extension request timed out")
	}
}

func (s *CDPBridgeServer) handleCDP(w http.ResponseWriter, r *http.Request) {
	if websocket.IsWebSocketUpgrade(r) {
		conn, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		client := &cdpClient{conn: conn}
		s.mu.Lock()
		s.cdpClients[client] = struct{}{}
		s.mu.Unlock()

		defer func() {
			s.mu.Lock()
			delete(s.cdpClients, client)
			s.mu.Unlock()
			_ = conn.Close()
		}()

		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg map[string]any
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
			if !s.IsExtensionConnected() {
				if id, ok := msg["id"]; ok {
					client.writeMu.Lock()
					_ = conn.WriteJSON(map[string]any{
						"id": id,
						"error": map[string]any{
							"code":    -32000,
							"message": "Chrome extension is not connected to Hermes Browser Bridge.",
						},
					})
					client.writeMu.Unlock()
				}
				continue
			}
			fwd := map[string]any{
				"type":   "cdp",
				"id":     msg["id"],
				"method": msg["method"],
				"params": msg["params"],
			}
			if fwd["params"] == nil {
				fwd["params"] = map[string]any{}
			}
			if sid, ok := msg["sessionId"].(string); ok && sid != "" {
				fwd["sessionId"] = sid
			}
			_ = s.sendToExtension(fwd)
		}
	}

	s.mu.Lock()
	port := s.localCDPPort
	ua := s.extUserAgent
	s.mu.Unlock()

	switch r.URL.Path {
	case "/json/version":
		ver := extractChromeVersion(ua)
		writeJSON(w, http.StatusOK, map[string]any{
			"Browser":              "Chrome/" + ver,
			"Protocol-Version":     "1.3",
			"User-Agent":           ua,
			"V8-Version":           "",
			"WebKit-Version":       "",
			"webSocketDebuggerUrl": fmt.Sprintf("ws://127.0.0.1:%d/devtools/browser/hermes-bridge", port),
		})

	case "/json/list", "/json":
		raw, err := s.callExtensionBridge("listTargets", nil)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
			return
		}
		items, _ := raw.([]any)
		mapped := make([]map[string]any, 0, len(items))
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			tid, _ := m["targetId"].(string)
			if tid == "" {
				tid = "tab-0"
			}
			mapped = append(mapped, map[string]any{
				"description":          "",
				"devtoolsFrontendUrl":  "",
				"id":                   tid,
				"title":                m["title"],
				"type":                 "page",
				"url":                  m["url"],
				"webSocketDebuggerUrl": fmt.Sprintf("ws://127.0.0.1:%d/devtools/browser/hermes-bridge", port),
			})
		}
		writeJSON(w, http.StatusOK, mapped)

	case "/json/new":
		u := r.URL.Query().Get("url")
		if u == "" {
			u = r.URL.RawQuery
		}
		if u == "" {
			u = "about:blank"
		}
		raw, err := s.callExtensionBridge("createTarget", map[string]any{"url": u})
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
			return
		}
		m, _ := raw.(map[string]any)
		tid, _ := m["targetId"].(string)
		if tid == "" {
			tid = "tab-0"
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":                   tid,
			"title":                m["title"],
			"type":                 "page",
			"url":                  m["url"],
			"webSocketDebuggerUrl": fmt.Sprintf("ws://127.0.0.1:%d/devtools/browser/hermes-bridge", port),
		})

	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Not found: " + r.URL.Path})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

var chromeVerRe = regexp.MustCompile(`Chrome/([0-9.]+)`)

func extractChromeVersion(ua string) string {
	m := chromeVerRe.FindStringSubmatch(ua)
	if len(m) == 2 {
		return m[1]
	}
	return "158.0.0.0"
}
