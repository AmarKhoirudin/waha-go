package webhook

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/config"
	"github.com/AmarKhoirudin/waha-go/internal/models"
	"github.com/AmarKhoirudin/waha-go/internal/store"
	"github.com/google/uuid"
)

type Dispatcher struct {
	cfg    *config.Config
	store  *store.AppStore
	client *http.Client
}

func NewDispatcher(cfg *config.Config, st *store.AppStore) *Dispatcher {
	return &Dispatcher{
		cfg:   cfg,
		store: st,
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// Dispatch sends a WAHAWebhookEvent asynchronously to all matching webhooks (session-level + global env hook).
func (d *Dispatcher) Dispatch(evt models.WAHAWebhookEvent, sessionHooks []models.WebhookConfig) {
	hooks := make([]models.WebhookConfig, 0, len(sessionHooks)+1)
	hooks = append(hooks, sessionHooks...)

	if d.cfg.HookURL != "" {
		globalHook := models.WebhookConfig{
			URL:    d.cfg.HookURL,
			Events: d.cfg.HookEvents,
			Retries: &models.RetriesConfig{
				Attempts:     d.cfg.HookRetries,
				DelaySeconds: d.cfg.HookRetryDelay,
				Policy:       d.cfg.HookRetryPolicy,
			},
		}
		if d.cfg.HookHMACKey != "" {
			globalHook.HMAC = &models.HMACConfig{Key: d.cfg.HookHMACKey}
		}
		hooks = append(hooks, globalHook)
	}

	if len(hooks) == 0 {
		return
	}

	bodyBytes, err := json.Marshal(evt)
	if err != nil {
		return
	}

	for _, hook := range hooks {
		if strings.TrimSpace(hook.URL) == "" {
			continue
		}
		if !matchesEvent(hook.Events, evt.Event) {
			continue
		}
		h := hook
		go d.deliver(h, evt, bodyBytes)
	}
}

func matchesEvent(configured []string, event string) bool {
	if len(configured) == 0 {
		return false
	}
	for _, c := range configured {
		if c == "*" || c == event {
			return true
		}
	}
	return false
}

func (d *Dispatcher) deliver(hook models.WebhookConfig, evt models.WAHAWebhookEvent, body []byte) {
	attempts := 3
	delaySec := 2
	policy := "exponential"

	if hook.Retries != nil {
		if hook.Retries.Attempts > 0 {
			attempts = hook.Retries.Attempts
		}
		if hook.Retries.DelaySeconds > 0 {
			delaySec = hook.Retries.DelaySeconds
		}
		if hook.Retries.Policy != "" {
			policy = strings.ToLower(hook.Retries.Policy)
		}
	}

	reqID := uuid.NewString()
	tsStr := strconv.FormatInt(evt.Timestamp, 10)

	var sig string
	if hook.HMAC != nil && hook.HMAC.Key != "" {
		mac := hmac.New(sha512.New, []byte(hook.HMAC.Key))
		mac.Write(body)
		sig = hex.EncodeToString(mac.Sum(nil))
	}

	for attempt := 1; attempt <= attempts; attempt++ {
		start := time.Now()
		req, err := http.NewRequest(http.MethodPost, hook.URL, bytes.NewReader(body))
		if err != nil {
			d.logDelivery(evt, hook.URL, 0, attempt, false, err.Error(), time.Since(start))
			return
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "WAHA-Go/"+config.Version)
		req.Header.Set("X-Webhook-Request-Id", reqID)
		req.Header.Set("X-Webhook-Timestamp", tsStr)
		if sig != "" {
			req.Header.Set("X-Webhook-Hmac", sig)
			req.Header.Set("X-Webhook-Hmac-Algorithm", "sha512")
		}
		for _, ch := range hook.CustomHeaders {
			if ch.Name != "" {
				req.Header.Set(ch.Name, ch.Value)
			}
		}

		resp, err := d.client.Do(req)
		dur := time.Since(start)

		if err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()

			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				d.logDelivery(evt, hook.URL, resp.StatusCode, attempt, true, "", dur)
				return
			}
			d.logDelivery(evt, hook.URL, resp.StatusCode, attempt, false, fmt.Sprintf("HTTP %d", resp.StatusCode), dur)
		} else {
			d.logDelivery(evt, hook.URL, 0, attempt, false, err.Error(), dur)
		}

		if attempt < attempts {
			wait := computeDelay(policy, delaySec, attempt)
			time.Sleep(wait)
		}
	}
	log.Printf("[webhook] failed after %d attempts: session=%s event=%s url=%s", attempts, evt.Session, evt.Event, hook.URL)
}

func computeDelay(policy string, baseSec, attempt int) time.Duration {
	if baseSec <= 0 {
		baseSec = 1
	}
	switch policy {
	case "constant":
		return time.Duration(baseSec) * time.Second
	case "linear":
		return time.Duration(baseSec*attempt) * time.Second
	default: // exponential
		mult := 1 << (attempt - 1)
		return time.Duration(baseSec*mult) * time.Second
	}
}

func (d *Dispatcher) logDelivery(evt models.WAHAWebhookEvent, url string, status, attempt int, success bool, errMsg string, dur time.Duration) {
	if d.store == nil {
		return
	}
	_ = d.store.SaveWebhookLog(models.WebhookDeliveryLog{
		ID:         uuid.NewString(),
		Session:    evt.Session,
		Event:      evt.Event,
		URL:        url,
		StatusCode: status,
		Attempt:    attempt,
		Success:    success,
		Error:      errMsg,
		DurationMs: dur.Milliseconds(),
		Timestamp:  time.Now().UnixMilli(),
	})
}
