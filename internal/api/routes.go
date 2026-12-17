package api

import (
	"net/http"
	"net/url"
	"strings"
)

func (s *Server) dispatch(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path

	// Public health / ping endpoints (WAHA standard)
	switch p {
	case "/ping":
		writeJSON(w, http.StatusOK, map[string]string{"message": "pong"})
		return
	case "/health":
		writeJSON(w, http.StatusOK, map[string]any{
			"status":   "ok",
			"engine":   "GOWS",
			"sessions": len(s.manager.List(true)),
		})
		return
	case "/", "/swagger", "/swagger/":
		if !s.cfg.SwaggerEnabled {
			http.NotFound(w, r)
			return
		}
		if !s.requireSwaggerAuth(w, r) {
			return
		}
		s.serveSwaggerUI(w, r)
		return
	case "/openapi.json", "/swagger/doc.json":
		if !s.cfg.SwaggerEnabled {
			http.NotFound(w, r)
			return
		}
		if !s.requireSwaggerAuth(w, r) {
			return
		}
		s.serveOpenAPISpec(w, r)
		return
	case "/dashboard", "/dashboard/":
		if !s.cfg.DashboardEnabled {
			http.NotFound(w, r)
			return
		}
		if !s.requireDashboardAuth(w, r) {
			return
		}
		s.serveDashboard(w, r)
		return
	case "/ws":
		if !s.requireAPIKey(w, r) {
			return
		}
		s.manager.WSHub().ServeWS(w, r)
		return
	}

	// All REST API endpoints live under /api/...
	if !strings.HasPrefix(p, "/api/") && p != "/api" {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}

	// Media files can optionally be fetched via URL
	rawTrim := strings.TrimPrefix(p, "/api/")
	rawParts := splitPath(rawTrim)

	if len(rawParts) >= 3 && rawParts[0] == "files" && r.Method == http.MethodGet {
		s.handleMediaFile(w, r, rawParts[1], rawParts[2])
		return
	}

	// Protect all /api/* routes with API Key (or Dashboard Basic Auth)
	if !s.requireAPIKey(w, r) {
		return
	}

	if len(rawParts) == 0 {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}

	// 1. Concrete top-level WAHA routes
	switch rawParts[0] {
	case "version":
		if r.Method == http.MethodGet {
			s.handleServerVersion(w, r)
			return
		}
	case "screenshot":
		if r.Method == http.MethodGet {
			s.handleScreenshot(w, r)
			return
		}
	case "server":
		s.dispatchServer(w, r, rawParts[1:])
		return
	case "sessions":
		s.dispatchSessions(w, r, rawParts[1:])
		return
	case "contacts":
		s.handleContactsRoute(w, r, rawParts[1:])
		return
	case "sendText":
		if r.Method == http.MethodPost || r.Method == http.MethodGet {
			s.handleSendText(w, r)
			return
		}
	case "sendImage":
		if r.Method == http.MethodPost {
			s.handleSendMedia(w, r, "image")
			return
		}
	case "sendFile":
		if r.Method == http.MethodPost {
			s.handleSendMedia(w, r, "file")
			return
		}
	case "sendVideo":
		if r.Method == http.MethodPost {
			s.handleSendMedia(w, r, "video")
			return
		}
	case "sendVoice":
		if r.Method == http.MethodPost {
			s.handleSendMedia(w, r, "voice")
			return
		}
	case "sendLocation":
		if r.Method == http.MethodPost {
			s.handleSendLocation(w, r)
			return
		}
	case "sendContactVcard":
		if r.Method == http.MethodPost {
			s.handleSendContactVcard(w, r)
			return
		}
	case "sendPoll":
		if r.Method == http.MethodPost {
			s.handleSendPoll(w, r)
			return
		}
	case "sendLinkCustomPreview":
		if r.Method == http.MethodPost {
			s.handleSendLinkPreview(w, r)
			return
		}
	case "forwardMessage":
		if r.Method == http.MethodPost {
			s.handleForwardMessage(w, r)
			return
		}
	case "sendSeen":
		if r.Method == http.MethodPost {
			s.handleSendSeen(w, r)
			return
		}
	case "startTyping":
		if r.Method == http.MethodPost {
			s.handleTyping(w, r, true)
			return
		}
	case "stopTyping":
		if r.Method == http.MethodPost {
			s.handleTyping(w, r, false)
			return
		}
	case "reaction":
		if r.Method == http.MethodPut || r.Method == http.MethodPost {
			s.handleReaction(w, r)
			return
		}
	case "star":
		if r.Method == http.MethodPut || r.Method == http.MethodPost {
			s.handleStar(w, r)
			return
		}
	}

	// 2. Session-scoped routes: /api/{session}/{resource}/...
	if len(rawParts) >= 2 {
		sessionName := rawParts[0]
		resource := rawParts[1]
		sub := rawParts[2:]

		switch resource {
		case "auth":
			if len(sub) == 1 && sub[0] == "qr" && r.Method == http.MethodGet {
				s.handleAuthQR(w, r, sessionName)
				return
			}
			if len(sub) == 1 && sub[0] == "request-code" && r.Method == http.MethodPost {
				s.handleRequestCode(w, r, sessionName)
				return
			}
		case "chats":
			s.handleChatsRoute(w, r, sessionName, sub)
			return
		case "groups":
			s.handleGroupsRoute(w, r, sessionName, sub)
			return
		case "profile":
			s.handleProfileRoute(w, r, sessionName, sub)
			return
		case "presence":
			s.handlePresenceRoute(w, r, sessionName, sub)
			return
		case "status":
			s.handleStatusRoute(w, r, sessionName, sub)
			return
		case "channels":
			s.handleChannelsRoute(w, r, sessionName, sub)
			return
		case "calls":
			s.handleCallsRoute(w, r, sessionName, sub)
			return
		}
	}

	writeError(w, http.StatusNotFound, "API endpoint not found: "+r.Method+" "+p)
}

func (s *Server) dispatchSessions(w http.ResponseWriter, r *http.Request, sub []string) {
	// /api/sessions
	if len(sub) == 0 {
		switch r.Method {
		case http.MethodGet:
			s.handleListSessions(w, r)
			return
		case http.MethodPost:
			s.handleCreateSession(w, r)
			return
		}
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Legacy WAHA POST /api/sessions/start | stop | logout
	if len(sub) == 1 && r.Method == http.MethodPost {
		switch sub[0] {
		case "start", "stop", "logout":
			s.handleLegacySessionAction(w, r, sub[0])
			return
		}
	}

	name := sub[0]
	// /api/sessions/{session}
	if len(sub) == 1 {
		switch r.Method {
		case http.MethodGet:
			s.handleGetSession(w, r, name)
			return
		case http.MethodPut:
			s.handleUpdateSession(w, r, name)
			return
		case http.MethodDelete:
			s.handleDeleteSession(w, r, name)
			return
		}
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// /api/sessions/{session}/{action}
	if len(sub) == 2 {
		switch sub[1] {
		case "me":
			if r.Method == http.MethodGet {
				s.handleSessionMe(w, r, name)
				return
			}
		case "start":
			if r.Method == http.MethodPost {
				s.handleStartSession(w, r, name)
				return
			}
		case "stop":
			if r.Method == http.MethodPost {
				s.handleStopSession(w, r, name)
				return
			}
		case "restart":
			if r.Method == http.MethodPost {
				s.handleRestartSession(w, r, name)
				return
			}
		case "logout":
			if r.Method == http.MethodPost {
				s.handleLogoutSession(w, r, name)
				return
			}
		}
	}

	// /api/sessions/{session}/webhooks/logs
	if len(sub) == 3 && sub[1] == "webhooks" && sub[2] == "logs" && r.Method == http.MethodGet {
		s.handleWebhookLogs(w, r, name)
		return
	}

	writeError(w, http.StatusNotFound, "session endpoint not found")
}

func (s *Server) dispatchServer(w http.ResponseWriter, r *http.Request, sub []string) {
	if len(sub) == 1 && r.Method == http.MethodGet {
		switch sub[0] {
		case "version":
			s.handleServerVersion(w, r)
			return
		case "status":
			s.handleServerStatus(w, r)
			return
		case "environment":
			s.handleServerEnvironment(w, r)
			return
		}
	}
	if len(sub) == 2 && sub[0] == "webhooks" && sub[1] == "logs" && r.Method == http.MethodGet {
		s.handleWebhookLogs(w, r, "")
		return
	}
	writeError(w, http.StatusNotFound, "server endpoint not found")
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	raw := strings.Split(p, "/")
	out := make([]string, 0, len(raw))
	for _, seg := range raw {
		if seg == "" {
			continue
		}
		if decoded, err := url.PathUnescape(seg); err == nil {
			out = append(out, decoded)
		} else {
			out = append(out, seg)
		}
	}
	return out
}
