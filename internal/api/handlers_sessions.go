package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/AmarKhoirudin/waha-go/internal/models"
)

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	includeAll := queryBool(r, "all", false)
	writeJSON(w, http.StatusOK, s.manager.List(includeAll))
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req models.SessionCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	info, err := s.manager.Create(req)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request, name string) {
	sess, err := s.manager.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sess.Info())
}

func (s *Server) handleUpdateSession(w http.ResponseWriter, r *http.Request, name string) {
	var req models.SessionUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	info, err := s.manager.Update(name, req.Config)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request, name string) {
	if err := s.manager.Delete(r.Context(), name); err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "name": name})
}

func (s *Server) handleSessionMe(w http.ResponseWriter, r *http.Request, name string) {
	sess, err := s.manager.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	me := sess.Me()
	if me == nil {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	writeJSON(w, http.StatusOK, me)
}

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request, name string) {
	info, err := s.manager.EnsureAndStart(name, nil)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleStopSession(w http.ResponseWriter, r *http.Request, name string) {
	info, err := s.manager.Stop(name)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleRestartSession(w http.ResponseWriter, r *http.Request, name string) {
	info, err := s.manager.Restart(name)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleLogoutSession(w http.ResponseWriter, r *http.Request, name string) {
	info, err := s.manager.Logout(r.Context(), name)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// Legacy WAHA endpoints: POST /api/sessions/start, /api/sessions/stop, /api/sessions/logout
func (s *Server) handleLegacySessionAction(w http.ResponseWriter, r *http.Request, action string) {
	var req models.SessionActionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	name := sessionOrDefault(req.Name)
	switch action {
	case "start":
		info, err := s.manager.EnsureAndStart(name, req.Config)
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, info)
	case "stop":
		info, err := s.manager.Stop(name)
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, info)
	case "logout":
		info, err := s.manager.Logout(r.Context(), name)
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, info)
	}
}

// GET /api/{session}/auth/qr
// Supports:
//   - ?format=raw  -> {"value": "..."}
//   - ?format=image or Accept: application/json -> {"mimetype":"image/png","data":"base64..."}
//   - default / Accept: image/png -> raw PNG bytes
func (s *Server) handleAuthQR(w http.ResponseWriter, r *http.Request, name string) {
	sess, err := s.manager.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	accept := strings.ToLower(r.Header.Get("Accept"))

	if format == "raw" {
		val, err := sess.GetQR()
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, models.QRCodeValue{Value: val})
		return
	}

	if format == "image" || (format == "" && strings.Contains(accept, "application/json") && !strings.Contains(accept, "image/png")) {
		b64, err := sess.GetQRBase64()
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, b64)
		return
	}

	pngBytes, err := sess.GetQRPNG()
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pngBytes)
}

// POST /api/{session}/auth/request-code
func (s *Server) handleRequestCode(w http.ResponseWriter, r *http.Request, name string) {
	sess, err := s.manager.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var req models.RequestCodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	code, err := sess.RequestPairingCode(r.Context(), req.PhoneNumber)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.PairingCodeResponse{Code: code})
}

// GET /api/screenshot?session=default
func (s *Server) handleScreenshot(w http.ResponseWriter, r *http.Request) {
	name := sessionOrDefault(r.URL.Query().Get("session"))
	sess, err := s.manager.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if pngBytes, err := sess.GetQRPNG(); err == nil {
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pngBytes)
		return
	}
	writeError(w, http.StatusNotFound, fmt.Sprintf("screenshot unavailable for session %q (status: %s; GOWS engine is headless)", name, sess.Status()))
}

func (s *Server) handleWebhookLogs(w http.ResponseWriter, r *http.Request, sessionName string) {
	limit := queryInt(r, "limit", 50)
	if sessionName == "" {
		sessionName = r.URL.Query().Get("session")
	}
	logs, err := s.manager.Store().ListWebhookLogs(sessionName, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, logs)
}
