package api_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/api"
	"github.com/AmarKhoirudin/waha-go/internal/config"
	"github.com/AmarKhoirudin/waha-go/internal/engine"
	"github.com/AmarKhoirudin/waha-go/internal/models"
	"github.com/AmarKhoirudin/waha-go/internal/store"
	"github.com/AmarKhoirudin/waha-go/internal/webhook"
	"github.com/AmarKhoirudin/waha-go/internal/ws"
	"github.com/gorilla/websocket"
)

func setupTestServer(t *testing.T, apiKey string) (*httptest.Server, *store.AppStore, *ws.Hub, *webhook.Dispatcher) {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{
		Host:              "127.0.0.1",
		Port:              "0",
		APIKey:            apiKey,
		DashboardEnabled:  true,
		DashboardUsername: "admin",
		DashboardPassword: "secret",
		SwaggerEnabled:    true,
		DataDir:           dir,
		MediaDir:          dir + "/media",
		BaseURL:           "http://localhost:3000",
		DownloadMedia:     false,
		MaxMediaSizeMB:    10,
		LogLevel:          "info",
	}

	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	hub := ws.NewHub()
	disp := webhook.NewDispatcher(cfg, st)
	mgr := engine.NewManager(cfg, st, disp, hub)
	t.Cleanup(mgr.Shutdown)

	srv := api.NewServer(cfg, mgr)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, st, hub, disp
}

func TestPingHealthVersionAndOpenAPI(t *testing.T) {
	ts, _, _, _ := setupTestServer(t, "")

	for _, path := range []string{"/ping", "/health", "/api/server/version", "/api/server/status", "/openapi.json"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s failed: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", path, resp.StatusCode)
		}
	}

	// Swagger HTML
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "SwaggerUIBundle") {
		t.Fatalf("expected Swagger UI HTML on /")
	}
}

func TestAPIKeySHA512AndDashboardBasicAuth(t *testing.T) {
	plainKey := "super-secret-waha-key"
	sum := sha512.Sum512([]byte(plainKey))
	hashed := "sha512:" + hex.EncodeToString(sum[:])

	ts, _, _, _ := setupTestServer(t, hashed)

	// Without key -> 401
	resp, err := http.Get(ts.URL + "/api/sessions?all=true")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without X-Api-Key, got %d", resp.StatusCode)
	}

	// With valid plain key verified against sha512 hash -> 200
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/sessions?all=true", nil)
	req.Header.Set("X-Api-Key", plainKey)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with valid X-Api-Key, got %d", resp.StatusCode)
	}

	// Dashboard without Basic Auth -> 401
	resp, _ = http.Get(ts.URL + "/dashboard")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /dashboard without auth, got %d", resp.StatusCode)
	}

	// Dashboard with Basic Auth -> 200 + HTML
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/dashboard", nil)
	req.SetBasicAuth("admin", "secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	htmlBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(htmlBytes), "WAHA Dashboard") {
		t.Fatalf("expected 200 WAHA Dashboard HTML, got %d", resp.StatusCode)
	}
}

func TestSessionCRUDWithoutConnecting(t *testing.T) {
	ts, _, _, _ := setupTestServer(t, "")

	startFalse := false
	createBody, _ := json.Marshal(models.SessionCreateRequest{
		Name:  "sales-bot",
		Start: &startFalse,
		Config: &models.SessionConfig{
			Metadata: map[string]any{"team": "sales"},
			Webhooks: []models.WebhookConfig{
				{URL: "https://example.com/hook", Events: []string{"message"}},
			},
		},
	})

	// Create
	resp, err := http.Post(ts.URL+"/api/sessions", "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatal(err)
	}
	var created models.SessionInfo
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || created.Name != "sales-bot" || created.Status != models.SessionStatusStopped {
		t.Fatalf("unexpected create response: status=%d info=%+v", resp.StatusCode, created)
	}

	// List (?all=true)
	resp, _ = http.Get(ts.URL + "/api/sessions?all=true")
	var list []models.SessionInfo
	_ = json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list) != 1 || list[0].Name != "sales-bot" {
		t.Fatalf("expected 1 session, got %+v", list)
	}

	// Update config
	updBody, _ := json.Marshal(models.SessionUpdateRequest{
		Config: &models.SessionConfig{Metadata: map[string]any{"team": "support"}},
	})
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/sessions/sales-bot", bytes.NewReader(updBody))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = http.DefaultClient.Do(req)
	var updated models.SessionInfo
	_ = json.NewDecoder(resp.Body).Decode(&updated)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || updated.Config.Metadata["team"] != "support" {
		t.Fatalf("unexpected update response: status=%d info=%+v", resp.StatusCode, updated)
	}

	// Delete
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/api/sessions/sales-bot", nil)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d", resp.StatusCode)
	}
}

func TestWebhookHMACSignatureAndRetry(t *testing.T) {
	_, st, _, disp := setupTestServer(t, "")
	hmacSecret := "my-hmac-key"

	var attempts int32
	var receivedSig, receivedAlgo, receivedCustom string
	var receivedBody []byte

	hookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		receivedBody, _ = io.ReadAll(r.Body)
		receivedSig = r.Header.Get("X-Webhook-Hmac")
		receivedAlgo = r.Header.Get("X-Webhook-Hmac-Algorithm")
		receivedCustom = r.Header.Get("X-Custom-Token")
		w.WriteHeader(http.StatusOK)
	}))
	defer hookServer.Close()

	evt := models.WAHAWebhookEvent{
		ID:        "evt_123",
		Timestamp: time.Now().UnixMilli(),
		Event:     models.EventMessage,
		Session:   "default",
		Payload:   map[string]any{"body": "hello"},
	}

	disp.Dispatch(evt, []models.WebhookConfig{
		{
			URL:    hookServer.URL,
			Events: []string{models.EventMessage},
			HMAC:   &models.HMACConfig{Key: hmacSecret},
			Retries: &models.RetriesConfig{
				Attempts:     2,
				DelaySeconds: 1,
				Policy:       "constant",
			},
			CustomHeaders: []models.CustomHeader{
				{Name: "X-Custom-Token", Value: "tok-99"},
			},
		},
	})

	// Wait for retry to complete
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(&attempts) >= 2 && len(receivedBody) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	if atomic.LoadInt32(&attempts) != 2 {
		t.Fatalf("expected 2 attempts (1 fail + 1 retry), got %d", attempts)
	}
	if receivedAlgo != "sha512" || receivedCustom != "tok-99" {
		t.Fatalf("unexpected headers: algo=%q custom=%q", receivedAlgo, receivedCustom)
	}

	mac := hmac.New(sha512.New, []byte(hmacSecret))
	mac.Write(receivedBody)
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	if receivedSig != expectedSig {
		t.Fatalf("HMAC mismatch: got %q want %q", receivedSig, expectedSig)
	}

	logs, err := st.ListWebhookLogs("default", 10)
	if err != nil || len(logs) < 2 {
		t.Fatalf("expected >=2 logged webhook attempts, got %d (err=%v)", len(logs), err)
	}
}

func TestWebSocketBroadcast(t *testing.T) {
	ts, _, hub, _ := setupTestServer(t, "")
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws?session=default&events=message"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}
	defer conn.Close()

	// Broadcast non-matching session (should be ignored) and matching event
	hub.Broadcast(models.WAHAWebhookEvent{ID: "evt_skip", Event: "message", Session: "other"})
	hub.Broadcast(models.WAHAWebhookEvent{ID: "evt_hit", Event: "message", Session: "default", Payload: map[string]any{"body": "ping"}})

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ws read failed: %v", err)
	}
	var got models.WAHAWebhookEvent
	if err := json.Unmarshal(msg, &got); err != nil {
		t.Fatalf("unmarshal ws event: %v", err)
	}
	if got.ID != "evt_hit" {
		t.Fatalf("expected evt_hit, got %+v", got)
	}
}

func TestJIDNormalization(t *testing.T) {
	jid, err := engine.ParseChatID("6281234567890@c.us")
	if err != nil || jid.String() != "6281234567890@s.whatsapp.net" {
		t.Fatalf("unexpected jid: %v err=%v", jid, err)
	}
	if got := engine.FormatWAHAChatID(jid); got != "6281234567890@c.us" {
		t.Fatalf("expected @c.us format, got %q", got)
	}

	cid := engine.FormatMessageID(true, "6281234567890@c.us", "3EB012345")
	fromMe, chat, raw, ok := engine.ParseMessageID(cid)
	if !ok || !fromMe || chat != "6281234567890@c.us" || raw != "3EB012345" {
		t.Fatalf("failed composite message ID roundtrip: %v %q %q %v", fromMe, chat, raw, ok)
	}
}
