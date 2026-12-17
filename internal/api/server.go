package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/config"
	"github.com/AmarKhoirudin/waha-go/internal/engine"
)

type Server struct {
	cfg       *config.Config
	manager   *engine.Manager
	startedAt time.Time
	workerID  string
}

func NewServer(cfg *config.Config, manager *engine.Manager) *Server {
	host, _ := os.Hostname()
	if host == "" {
		host = "waha-go"
	}
	return &Server{
		cfg:       cfg,
		manager:   manager,
		startedAt: time.Now(),
		workerID:  host,
	}
}

func (s *Server) Handler() http.Handler {
	return s.recoverMiddleware(s.corsMiddleware(s.logMiddleware(http.HandlerFunc(s.dispatch))))
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Api-Key, Accept")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[panic] %s %s: %v", r.Method, r.URL.Path, rec)
				writeError(w, http.StatusInternalServerError, fmt.Sprintf("internal error: %v", rec))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.LogLevel == "debug" {
			log.Printf("[http] %s %s", r.Method, r.URL.RequestURI())
		}
		next.ServeHTTP(w, r)
	})
}

// requireAPIKey validates X-Api-Key header or ?api_key= query param, or valid Dashboard Basic Auth.
func (s *Server) requireAPIKey(w http.ResponseWriter, r *http.Request) bool {
	if s.cfg.APIKey == "" {
		return true
	}
	key := strings.TrimSpace(r.Header.Get("X-Api-Key"))
	if key == "" {
		key = strings.TrimSpace(r.URL.Query().Get("api_key"))
	}
	if key == "" {
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			key = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if key != "" && s.cfg.VerifyAPIKey(key) {
		return true
	}
	// Also allow authenticated Dashboard user (Basic Auth) to call API from the built-in Dashboard
	if s.checkDashboardBasicAuth(r) {
		return true
	}

	writeError(w, http.StatusUnauthorized, "Unauthorized: invalid or missing X-Api-Key")
	return false
}

func (s *Server) checkDashboardBasicAuth(r *http.Request) bool {
	if s.cfg.DashboardUsername == "" && s.cfg.DashboardPassword == "" {
		return false
	}
	user, pass, ok := r.BasicAuth()
	if !ok {
		return false
	}
	uOK := subtle.ConstantTimeCompare([]byte(user), []byte(s.cfg.DashboardUsername)) == 1
	pOK := subtle.ConstantTimeCompare([]byte(pass), []byte(s.cfg.DashboardPassword)) == 1
	return uOK && pOK
}

func (s *Server) requireDashboardAuth(w http.ResponseWriter, r *http.Request) bool {
	if s.cfg.DashboardUsername == "" && s.cfg.DashboardPassword == "" {
		return true
	}
	if s.checkDashboardBasicAuth(r) {
		return true
	}
	w.Header().Set("WWW-Authenticate", `Basic realm="WAHA Dashboard"`)
	http.Error(w, "Authentication required", http.StatusUnauthorized)
	return false
}

func (s *Server) requireSwaggerAuth(w http.ResponseWriter, r *http.Request) bool {
	if s.cfg.SwaggerUsername == "" && s.cfg.SwaggerPassword == "" {
		return true
	}
	user, pass, ok := r.BasicAuth()
	if ok &&
		subtle.ConstantTimeCompare([]byte(user), []byte(s.cfg.SwaggerUsername)) == 1 &&
		subtle.ConstantTimeCompare([]byte(pass), []byte(s.cfg.SwaggerPassword)) == 1 {
		return true
	}
	w.Header().Set("WWW-Authenticate", `Basic realm="WAHA Swagger"`)
	http.Error(w, "Authentication required", http.StatusUnauthorized)
	return false
}

// --- JSON & Query Helpers ---

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"statusCode": status,
		"message":    msg,
		"error":      http.StatusText(status),
	})
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<20))
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return nil
}

func queryInt(r *http.Request, key string, fallback int) int {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func queryBool(r *http.Request, key string, fallback bool) bool {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func sessionOrDefault(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "default"
	}
	return name
}

func statusFromErr(err error) int {
	if err == nil {
		return http.StatusOK
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "not found"):
		return http.StatusNotFound
	case strings.Contains(msg, "already exists"):
		return http.StatusConflict
	case strings.Contains(msg, "not in working"), strings.Contains(msg, "not in scan_qr_code"), strings.Contains(msg, "not running"):
		return http.StatusUnprocessableEntity
	case strings.Contains(msg, "invalid"), strings.Contains(msg, "required"), strings.Contains(msg, "empty"):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}
