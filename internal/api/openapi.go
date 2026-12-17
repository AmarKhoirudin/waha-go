package api

import (
	"net/http"

	"github.com/AmarKhoirudin/waha-go/internal/config"
)

func (s *Server) serveSwaggerUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>WAHA — WhatsApp HTTP API (Swagger)</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui.css" />
  <style>
    body { margin: 0; background: #fafafa; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; }
    .waha-bar {
      background: #0f172a; color: #f8fafc; padding: 12px 24px;
      display: flex; align-items: center; justify-content: space-between;
      border-bottom: 2px solid #10b981;
    }
    .waha-brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-size: 16px; }
    .waha-pill { background: #10b981; color: #052e16; font-size: 11px; font-weight: 800; padding: 2px 8px; border-radius: 999px; }
    .waha-links a {
      color: #a7f3d0; text-decoration: none; font-weight: 600; font-size: 13px;
      margin-left: 16px; padding: 6px 12px; border-radius: 6px; border: 1px solid #065f46;
    }
    .waha-links a:hover { background: #065f46; color: #fff; }
  </style>
</head>
<body>
  <div class="waha-bar">
    <div class="waha-brand">
      <span>WAHA — WhatsApp HTTP API</span>
      <span class="waha-pill">GOWS / PLUS</span>
    </div>
    <div class="waha-links">
      <a href="/dashboard">Open Dashboard &rarr;</a>
      <a href="/openapi.json" target="_blank">OpenAPI JSON</a>
    </div>
  </div>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5.17.14/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function() {
      SwaggerUIBundle({
        url: '/openapi.json',
        dom_id: '#swagger-ui',
        deepLinking: true,
        persistAuthorization: true,
        presets: [SwaggerUIBundle.presets.apis],
        layout: 'BaseLayout'
      });
    };
  </script>
</body>
</html>`))
}

func (s *Server) serveOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	spec := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       "WAHA - WhatsApp HTTP API (Go / GOWS Engine)",
			"description": "WAHA-compatible WhatsApp HTTP API powered by Go & whatsmeow. Multi-session, Webhooks with HMAC-SHA512, Real-time WebSocket (`/ws`), and built-in Dashboard (`/dashboard`).",
			"version":     config.Version,
		},
		"servers": []map[string]any{
			{"url": "/", "description": "Current Server"},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"api_key": map[string]any{
					"type": "apiKey",
					"in":   "header",
					"name": "X-Api-Key",
				},
			},
		},
		"security": []map[string]any{
			{"api_key": []string{}},
		},
		"tags": []map[string]any{
			{"name": "Sessions", "description": "Multi-session lifecycle management"},
			{"name": "Auth", "description": "QR Code & Phone Pairing Code authentication"},
			{"name": "Chatting", "description": "Send text, media, polls, locations, vcards, reactions, typing & seen"},
			{"name": "Chats", "description": "Chats & message history management"},
			{"name": "Contacts", "description": "Contacts, number existence checks, blocking"},
			{"name": "Groups", "description": "WhatsApp group management"},
			{"name": "Profile", "description": "Connected WhatsApp account profile"},
			{"name": "Presence", "description": "Online/offline/typing presence"},
			{"name": "Status", "description": "WhatsApp Status / Stories"},
			{"name": "Channels", "description": "WhatsApp Channels (Newsletters)"},
			{"name": "Calls", "description": "Incoming call handling"},
			{"name": "Observability", "description": "Server status, version, health & webhook logs"},
		},
		"paths": map[string]any{
			"/api/sessions": map[string]any{
				"get": op("Sessions", "List all sessions", []any{qParam("all", "Include STOPPED sessions", "boolean")}),
				"post": opBody("Sessions", "Create a new session", map[string]any{
					"name":  "default",
					"start": true,
					"config": map[string]any{
						"metadata": map[string]any{"user.id": "123"},
						"webhooks": []map[string]any{
							{"url": "https://webhook.site/example", "events": []string{"message", "session.status"}},
						},
					},
				}),
			},
			"/api/sessions/{session}": map[string]any{
				"get":    op("Sessions", "Get session info", []any{pParam("session", "Session name")}),
				"put":    opBody("Sessions", "Update session config", map[string]any{"config": map[string]any{"webhooks": []any{}}}, pParam("session", "Session name")),
				"delete": op("Sessions", "Delete session", []any{pParam("session", "Session name")}),
			},
			"/api/sessions/{session}/me":      map[string]any{"get": op("Sessions", "Get authenticated account info", []any{pParam("session", "Session name")})},
			"/api/sessions/{session}/start":   map[string]any{"post": op("Sessions", "Start session", []any{pParam("session", "Session name")})},
			"/api/sessions/{session}/stop":    map[string]any{"post": op("Sessions", "Stop session", []any{pParam("session", "Session name")})},
			"/api/sessions/{session}/restart": map[string]any{"post": op("Sessions", "Restart session", []any{pParam("session", "Session name")})},
			"/api/sessions/{session}/logout":  map[string]any{"post": op("Sessions", "Logout and unlink session", []any{pParam("session", "Session name")})},
			"/api/{session}/auth/qr": map[string]any{
				"get": op("Auth", "Get QR code (PNG image, base64 JSON, or raw string)", []any{
					pParam("session", "Session name"),
					qParam("format", "image | raw (default PNG binary)", "string"),
				}),
			},
			"/api/{session}/auth/request-code": map[string]any{
				"post": opBody("Auth", "Request 8-digit phone pairing code", map[string]any{"phoneNumber": "6281234567890"}, pParam("session", "Session name")),
			},
			"/api/sendText": map[string]any{
				"post": opBody("Chatting", "Send text message", map[string]any{"session": "default", "chatId": "6281234567890@c.us", "text": "Hello from WAHA-Go!"}),
				"get":  op("Chatting", "Send text message via GET query params", []any{qParam("session", "Session", "string"), qParam("phone", "Phone number", "string"), qParam("text", "Message text", "string")}),
			},
			"/api/sendImage": map[string]any{
				"post": opBody("Chatting", "Send image message (URL or Base64)", map[string]any{
					"session": "default", "chatId": "6281234567890@c.us", "caption": "Look at this!",
					"file": map[string]any{"mimetype": "image/jpeg", "filename": "photo.jpg", "url": "https://example.com/photo.jpg"},
				}),
			},
			"/api/sendFile": map[string]any{
				"post": opBody("Chatting", "Send document/file message", map[string]any{
					"session": "default", "chatId": "6281234567890@c.us", "caption": "Invoice PDF",
					"file": map[string]any{"mimetype": "application/pdf", "filename": "invoice.pdf", "url": "https://example.com/invoice.pdf"},
				}),
			},
			"/api/sendVideo": map[string]any{
				"post": opBody("Chatting", "Send video message", map[string]any{
					"session": "default", "chatId": "6281234567890@c.us", "caption": "Clip", "asNote": false,
					"file": map[string]any{"mimetype": "video/mp4", "filename": "clip.mp4", "url": "https://example.com/clip.mp4"},
				}),
			},
			"/api/sendVoice": map[string]any{
				"post": opBody("Chatting", "Send voice note (PTT)", map[string]any{
					"session": "default", "chatId": "6281234567890@c.us",
					"file": map[string]any{"mimetype": "audio/ogg; codecs=opus", "url": "https://example.com/voice.ogg"},
				}),
			},
			"/api/sendLocation": map[string]any{
				"post": opBody("Chatting", "Send location pin", map[string]any{"session": "default", "chatId": "6281234567890@c.us", "latitude": -6.2088, "longitude": 106.8456, "title": "Jakarta"}),
			},
			"/api/sendContactVcard": map[string]any{
				"post": opBody("Chatting", "Send contact vCard", map[string]any{
					"session": "default", "chatId": "6281234567890@c.us",
					"contacts": []map[string]any{{"fullName": "John Doe", "organization": "WAHA", "whatsappId": "6281234567890"}},
				}),
			},
			"/api/sendPoll": map[string]any{
				"post": opBody("Chatting", "Send interactive poll", map[string]any{
					"session": "default", "chatId": "6281234567890@c.us",
					"poll": map[string]any{"name": "Best language?", "options": []string{"Go", "TypeScript", "Rust"}, "multipleAnswers": false},
				}),
			},
			"/api/sendLinkCustomPreview": map[string]any{
				"post": opBody("Chatting", "Send text with custom link preview", map[string]any{
					"session": "default", "chatId": "6281234567890@c.us", "text": "Check https://github.com",
					"preview": map[string]any{"url": "https://github.com", "title": "GitHub", "description": "Build software better"},
				}),
			},
			"/api/forwardMessage": map[string]any{
				"post": opBody("Chatting", "Forward a cached message", map[string]any{"session": "default", "chatId": "6281234567890@c.us", "messageId": "true_6281234567890@c.us_ABC123"}),
			},
			"/api/sendSeen": map[string]any{
				"post": opBody("Chatting", "Mark messages as seen/read", map[string]any{"session": "default", "chatId": "6281234567890@c.us", "messageIds": []string{"ABC123"}}),
			},
			"/api/startTyping": map[string]any{
				"post": opBody("Chatting", "Start typing indicator", map[string]any{"session": "default", "chatId": "6281234567890@c.us"}),
			},
			"/api/stopTyping": map[string]any{
				"post": opBody("Chatting", "Stop typing indicator", map[string]any{"session": "default", "chatId": "6281234567890@c.us"}),
			},
			"/api/reaction": map[string]any{
				"put": opBody("Chatting", "React to a message with emoji", map[string]any{"session": "default", "messageId": "false_6281234567890@c.us_ABC123", "reaction": "👍"}),
			},
			"/api/star": map[string]any{
				"put": opBody("Chatting", "Star or unstar a message", map[string]any{"session": "default", "chatId": "6281234567890@c.us", "messageId": "false_6281234567890@c.us_ABC123", "star": true}),
			},
			"/api/{session}/chats": map[string]any{
				"get": op("Chats", "Get cached chats list", []any{pParam("session", "Session"), qParam("limit", "Limit", "integer"), qParam("offset", "Offset", "integer")}),
			},
			"/api/{session}/chats/{chatId}/messages": map[string]any{
				"get":    op("Chats", "Get chat messages", []any{pParam("session", "Session"), pParam("chatId", "Chat ID"), qParam("limit", "Limit", "integer")}),
				"delete": op("Chats", "Clear cached messages in chat", []any{pParam("session", "Session"), pParam("chatId", "Chat ID")}),
			},
			"/api/{session}/chats/{chatId}/messages/{messageId}": map[string]any{
				"get":    op("Chats", "Get message by ID", []any{pParam("session", "Session"), pParam("chatId", "Chat ID"), pParam("messageId", "Message ID")}),
				"put":    opBody("Chats", "Edit sent message", map[string]any{"text": "Edited text"}, pParam("session", "Session"), pParam("chatId", "Chat ID"), pParam("messageId", "Message ID")),
				"delete": op("Chats", "Delete (revoke) message", []any{pParam("session", "Session"), pParam("chatId", "Chat ID"), pParam("messageId", "Message ID")}),
			},
			"/api/{session}/chats/{chatId}/archive":   map[string]any{"post": op("Chats", "Archive chat", []any{pParam("session", "Session"), pParam("chatId", "Chat ID")})},
			"/api/{session}/chats/{chatId}/unarchive": map[string]any{"post": op("Chats", "Unarchive chat", []any{pParam("session", "Session"), pParam("chatId", "Chat ID")})},
			"/api/{session}/chats/{chatId}/pin":       map[string]any{"post": op("Chats", "Pin chat", []any{pParam("session", "Session"), pParam("chatId", "Chat ID")})},
			"/api/{session}/chats/{chatId}/unpin":     map[string]any{"post": op("Chats", "Unpin chat", []any{pParam("session", "Session"), pParam("chatId", "Chat ID")})},
			"/api/{session}/chats/{chatId}/unread":    map[string]any{"post": op("Chats", "Mark chat as unread", []any{pParam("session", "Session"), pParam("chatId", "Chat ID")})},
			"/api/contacts/all":                       map[string]any{"get": op("Contacts", "Get all contacts", []any{qParam("session", "Session", "string")})},
			"/api/contacts/check-exists":              map[string]any{"get": op("Contacts", "Check if phone number is on WhatsApp", []any{qParam("session", "Session", "string"), qParam("phone", "Phone digits", "string")})},
			"/api/contacts/about":                     map[string]any{"get": op("Contacts", "Get contact About text", []any{qParam("session", "Session", "string"), qParam("contactId", "Contact ID", "string")})},
			"/api/contacts/profile-picture":           map[string]any{"get": op("Contacts", "Get contact profile picture URL", []any{qParam("session", "Session", "string"), qParam("contactId", "Contact ID", "string")})},
			"/api/contacts/block":                     map[string]any{"post": opBody("Contacts", "Block contact", map[string]any{"session": "default", "contactId": "6281234567890@c.us"})},
			"/api/contacts/unblock":                   map[string]any{"post": opBody("Contacts", "Unblock contact", map[string]any{"session": "default", "contactId": "6281234567890@c.us"})},
			"/api/{session}/groups": map[string]any{
				"get":  op("Groups", "List joined groups", []any{pParam("session", "Session")}),
				"post": opBody("Groups", "Create a new group", map[string]any{"name": "My Group", "participants": []map[string]any{{"id": "6281234567890@c.us"}}}, pParam("session", "Session")),
			},
			"/api/{session}/groups/{id}": map[string]any{
				"get":    op("Groups", "Get group info", []any{pParam("session", "Session"), pParam("id", "Group JID")}),
				"delete": op("Groups", "Leave group", []any{pParam("session", "Session"), pParam("id", "Group JID")}),
			},
			"/api/{session}/groups/{id}/invite-code":       map[string]any{"get": op("Groups", "Get group invite link", []any{pParam("session", "Session"), pParam("id", "Group JID")})},
			"/api/{session}/groups/{id}/participants/add":  map[string]any{"post": opBody("Groups", "Add participants", map[string]any{"participants": []map[string]any{{"id": "6281234567890@c.us"}}}, pParam("session", "Session"), pParam("id", "Group JID"))},
			"/api/{session}/groups/{id}/participants/remove": map[string]any{"post": opBody("Groups", "Remove participants", map[string]any{"participants": []map[string]any{{"id": "6281234567890@c.us"}}}, pParam("session", "Session"), pParam("id", "Group JID"))},
			"/api/{session}/profile":        map[string]any{"get": op("Profile", "Get own profile", []any{pParam("session", "Session")})},
			"/api/{session}/profile/name":   map[string]any{"put": opBody("Profile", "Update profile display name", map[string]any{"name": "WAHA Bot"}, pParam("session", "Session"))},
			"/api/{session}/profile/status": map[string]any{"put": opBody("Profile", "Update profile About status", map[string]any{"status": "Powered by WAHA-Go"}, pParam("session", "Session"))},
			"/api/{session}/presence":       map[string]any{"post": opBody("Presence", "Set online/offline/typing presence", map[string]any{"presence": "online"}, pParam("session", "Session"))},
			"/api/{session}/status/text":    map[string]any{"post": opBody("Status", "Post text status/story", map[string]any{"text": "Hello Stories!", "backgroundColor": "#10b981"}, pParam("session", "Session"))},
			"/api/{session}/channels":       map[string]any{"get": op("Channels", "List subscribed channels", []any{pParam("session", "Session")})},
			"/api/{session}/calls/reject":   map[string]any{"post": opBody("Calls", "Reject an incoming call", map[string]any{"from": "6281234567890@c.us", "id": "call-id"}, pParam("session", "Session"))},
			"/api/server/version":           map[string]any{"get": op("Observability", "Get WAHA server version", nil)},
			"/api/server/status":            map[string]any{"get": op("Observability", "Get server uptime & worker status", nil)},
			"/api/server/webhooks/logs":     map[string]any{"get": op("Observability", "List recent webhook delivery logs", []any{qParam("session", "Optional session filter", "string"), qParam("limit", "Limit", "integer")})},
			"/ping":                         map[string]any{"get": op("Observability", "Ping server", nil)},
			"/health":                       map[string]any{"get": op("Observability", "Health check", nil)},
		},
	}
	writeJSON(w, http.StatusOK, spec)
}

func pParam(name, desc string) map[string]any {
	return map[string]any{
		"name":        name,
		"in":          "path",
		"required":    true,
		"description": desc,
		"schema":      map[string]any{"type": "string", "default": "default"},
	}
}

func qParam(name, desc, typ string) map[string]any {
	return map[string]any{
		"name":        name,
		"in":          "query",
		"required":    false,
		"description": desc,
		"schema":      map[string]any{"type": typ},
	}
}

func op(tag, summary string, params []any) map[string]any {
	m := map[string]any{
		"tags":    []string{tag},
		"summary": summary,
		"responses": map[string]any{
			"200": map[string]any{"description": "Success"},
		},
	}
	if len(params) > 0 {
		m["parameters"] = params
	}
	return m
}

func opBody(tag, summary string, example any, params ...any) map[string]any {
	m := op(tag, summary, params)
	m["requestBody"] = map[string]any{
		"required": true,
		"content": map[string]any{
			"application/json": map[string]any{
				"example": example,
			},
		},
	}
	return m
}
