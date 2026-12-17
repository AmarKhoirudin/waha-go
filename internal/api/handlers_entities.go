package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/config"
	"github.com/AmarKhoirudin/waha-go/internal/models"
	"go.mau.fi/whatsmeow"
)

// ==================== CHATS ====================

func (s *Server) handleChatsRoute(w http.ResponseWriter, r *http.Request, sessionName string, sub []string) {
	sess, err := s.manager.Get(sessionName)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	// /api/{session}/chats  OR  /api/{session}/chats/overview
	if len(sub) == 0 || (len(sub) == 1 && sub[0] == "overview") {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		limit := queryInt(r, "limit", 50)
		offset := queryInt(r, "offset", 0)
		chats, err := sess.ListChats(limit, offset)
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, chats)
		return
	}

	chatID := sub[0]
	rest := sub[1:]

	// /api/{session}/chats/{chatId}
	if len(rest) == 0 {
		if r.Method == http.MethodDelete {
			if err := sess.DeleteChat(r.Context(), chatID); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch rest[0] {
	case "picture":
		if r.Method == http.MethodGet {
			url, err := sess.GetProfilePictureURL(r.Context(), chatID, queryBool(r, "refresh", false))
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"url": url})
			return
		}
	case "archive":
		if r.Method == http.MethodPost {
			if err := sess.ArchiveChat(r.Context(), chatID, true); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "unarchive":
		if r.Method == http.MethodPost {
			if err := sess.ArchiveChat(r.Context(), chatID, false); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "unread":
		if r.Method == http.MethodPost {
			if err := sess.MarkChatUnread(r.Context(), chatID); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "pin":
		if r.Method == http.MethodPost {
			if err := sess.PinChat(r.Context(), chatID, true); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "unpin":
		if r.Method == http.MethodPost {
			if err := sess.PinChat(r.Context(), chatID, false); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "mute":
		if r.Method == http.MethodPost {
			var body struct {
				Duration int64 `json:"duration"` // seconds; 0 = unmute
			}
			_ = decodeJSON(r, &body)
			dur := time.Duration(body.Duration) * time.Second
			if dur == 0 {
				dur = 8 * time.Hour
			}
			if err := sess.MuteChat(r.Context(), chatID, dur); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "unmute":
		if r.Method == http.MethodPost {
			if err := sess.MuteChat(r.Context(), chatID, 0); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "messages":
		// /api/{session}/chats/{chatId}/messages
		if len(rest) == 1 {
			switch r.Method {
			case http.MethodGet:
				msgs, err := sess.ListChatMessages(chatID, queryInt(r, "limit", 50), queryInt(r, "offset", 0))
				if err != nil {
					writeError(w, statusFromErr(err), err.Error())
					return
				}
				writeJSON(w, http.StatusOK, msgs)
				return
			case http.MethodDelete:
				if err := sess.ClearChatMessages(chatID); err != nil {
					writeError(w, statusFromErr(err), err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"result": true})
				return
			}
		}
		// /api/{session}/chats/{chatId}/messages/read
		if len(rest) == 2 && rest[1] == "read" && r.Method == http.MethodPost {
			if err := sess.SendSeen(r.Context(), models.SendSeenRequest{ChatID: chatID}); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
		// /api/{session}/chats/{chatId}/messages/{messageId}
		if len(rest) == 2 {
			msgID := rest[1]
			switch r.Method {
			case http.MethodGet:
				msg, err := sess.GetChatMessage(msgID)
				if err != nil {
					writeError(w, http.StatusNotFound, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, msg)
				return
			case http.MethodPut:
				var body models.EditMessageRequest
				if err := decodeJSON(r, &body); err != nil {
					writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
					return
				}
				msg, err := sess.EditMessage(r.Context(), chatID, msgID, body.Text)
				if err != nil {
					writeError(w, statusFromErr(err), err.Error())
					return
				}
				writeJSON(w, http.StatusOK, msg)
				return
			case http.MethodDelete:
				if err := sess.DeleteMessage(r.Context(), chatID, msgID); err != nil {
					writeError(w, statusFromErr(err), err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"result": true})
				return
			}
		}
	}
	writeError(w, http.StatusNotFound, "chat endpoint not found")
}

// ==================== CONTACTS ====================

func (s *Server) handleContactsRoute(w http.ResponseWriter, r *http.Request, sub []string) {
	sessionName := sessionOrDefault(r.URL.Query().Get("session"))

	// POST endpoints may pass session in JSON body
	if len(sub) == 1 && (sub[0] == "block" || sub[0] == "unblock") && r.Method == http.MethodPost {
		var body struct {
			Session   string `json:"session"`
			ContactID string `json:"contactId"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		sess, err := s.manager.Get(sessionOrDefault(body.Session))
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := sess.SetContactBlocked(r.Context(), body.ContactID, sub[0] == "block"); err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": true})
		return
	}

	sess, err := s.manager.Get(sessionName)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	if len(sub) == 0 && r.Method == http.MethodGet {
		contactID := r.URL.Query().Get("contactId")
		if contactID == "" {
			writeError(w, http.StatusBadRequest, "contactId query parameter is required")
			return
		}
		c, err := sess.GetContact(r.Context(), contactID)
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, c)
		return
	}

	if len(sub) == 1 && r.Method == http.MethodGet {
		switch sub[0] {
		case "all":
			list, err := sess.GetAllContacts(r.Context())
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, list)
			return
		case "check-exists":
			phone := r.URL.Query().Get("phone")
			res, err := sess.CheckNumberExists(r.Context(), phone)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, res)
			return
		case "about":
			about, err := sess.GetContactAbout(r.Context(), r.URL.Query().Get("contactId"))
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"about": about})
			return
		case "profile-picture":
			picURL, err := sess.GetProfilePictureURL(r.Context(), r.URL.Query().Get("contactId"), false)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"profilePictureURL": picURL})
			return
		}
	}

	writeError(w, http.StatusNotFound, "contacts endpoint not found")
}

// ==================== GROUPS ====================

func (s *Server) handleGroupsRoute(w http.ResponseWriter, r *http.Request, sessionName string, sub []string) {
	sess, err := s.manager.Get(sessionName)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	// /api/{session}/groups
	if len(sub) == 0 {
		switch r.Method {
		case http.MethodGet:
			groups, err := sess.GetGroups(r.Context())
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, groups)
			return
		case http.MethodPost:
			var req models.GroupCreateRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			g, err := sess.CreateGroup(r.Context(), req)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, g)
			return
		}
	}

	if len(sub) == 1 && sub[0] == "count" && r.Method == http.MethodGet {
		groups, err := sess.GetGroups(r.Context())
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"count": len(groups)})
		return
	}

	if len(sub) == 1 && sub[0] == "join" && r.Method == http.MethodPost {
		var req models.GroupJoinRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		id, err := sess.JoinGroupWithCode(r.Context(), req.Code)
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": id})
		return
	}

	groupID := sub[0]
	rest := sub[1:]

	// /api/{session}/groups/{id}
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			g, err := sess.GetGroup(r.Context(), groupID)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, g)
			return
		case http.MethodDelete:
			if err := sess.LeaveGroup(r.Context(), groupID); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	}

	switch rest[0] {
	case "leave":
		if r.Method == http.MethodPost {
			if err := sess.LeaveGroup(r.Context(), groupID); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "subject":
		if r.Method == http.MethodPut {
			var req models.GroupSubjectRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			if err := sess.SetGroupSubject(r.Context(), groupID, req.Subject); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "description":
		if r.Method == http.MethodPut {
			var req models.GroupDescriptionRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			if err := sess.SetGroupDescription(r.Context(), groupID, req.Description); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "invite-code":
		if len(rest) == 1 && r.Method == http.MethodGet {
			link, err := sess.GetGroupInviteCode(r.Context(), groupID, false)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, link)
			return
		}
		if len(rest) == 2 && rest[1] == "revoke" && r.Method == http.MethodPost {
			link, err := sess.GetGroupInviteCode(r.Context(), groupID, true)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, link)
			return
		}
	case "picture":
		switch r.Method {
		case http.MethodGet:
			url, err := sess.GetProfilePictureURL(r.Context(), groupID, false)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"url": url})
			return
		case http.MethodPut:
			var body struct {
				File models.RemoteOrBinaryFile `json:"file"`
			}
			if err := decodeJSON(r, &body); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			id, err := sess.SetGroupPicture(r.Context(), groupID, &body.File)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"pictureId": id})
			return
		case http.MethodDelete:
			if _, err := sess.SetGroupPicture(r.Context(), groupID, nil); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "participants":
		if len(rest) == 1 && r.Method == http.MethodGet {
			g, err := sess.GetGroup(r.Context(), groupID)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, g.Participants)
			return
		}
		if len(rest) == 2 && r.Method == http.MethodPost {
			var req models.GroupParticipantsRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			var action whatsmeow.ParticipantChange
			switch rest[1] {
			case "add":
				action = whatsmeow.ParticipantChangeAdd
			case "remove":
				action = whatsmeow.ParticipantChangeRemove
			case "promote":
				action = whatsmeow.ParticipantChangePromote
			case "demote":
				action = whatsmeow.ParticipantChangeDemote
			default:
				writeError(w, http.StatusNotFound, "unknown participant action")
				return
			}
			if err := sess.UpdateGroupParticipants(r.Context(), groupID, req, action); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
		if len(rest) == 3 && rest[1] == "admin" && r.Method == http.MethodPost {
			var req models.GroupParticipantsRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			var action whatsmeow.ParticipantChange
			if rest[2] == "promote" {
				action = whatsmeow.ParticipantChangePromote
			} else if rest[2] == "demote" {
				action = whatsmeow.ParticipantChangeDemote
			} else {
				writeError(w, http.StatusNotFound, "unknown admin action")
				return
			}
			if err := sess.UpdateGroupParticipants(r.Context(), groupID, req, action); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	case "settings":
		// /api/{session}/groups/{id}/settings/security/info-admin-only | messages-admin-only
		if len(rest) == 3 && rest[1] == "security" && r.Method == http.MethodPut {
			var req models.GroupSecurityRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			switch rest[2] {
			case "info-admin-only":
				if err := sess.SetGroupLocked(r.Context(), groupID, req.AdminsOnly); err != nil {
					writeError(w, statusFromErr(err), err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"result": true})
				return
			case "messages-admin-only":
				if err := sess.SetGroupAnnounce(r.Context(), groupID, req.AdminsOnly); err != nil {
					writeError(w, statusFromErr(err), err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"result": true})
				return
			}
		}
	}
	writeError(w, http.StatusNotFound, "group endpoint not found")
}

// ==================== PROFILE ====================

func (s *Server) handleProfileRoute(w http.ResponseWriter, r *http.Request, sessionName string, sub []string) {
	sess, err := s.manager.Get(sessionName)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if len(sub) == 0 && r.Method == http.MethodGet {
		prof, err := sess.GetMyProfile(r.Context())
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, prof)
		return
	}
	if len(sub) == 1 && r.Method == http.MethodPut {
		switch sub[0] {
		case "name":
			var req models.ProfileNameRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			if err := sess.SetProfileName(r.Context(), req.Name); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		case "status":
			var req models.ProfileStatusRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			if err := sess.SetProfileStatus(r.Context(), req.Status); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	}
	writeError(w, http.StatusNotFound, "profile endpoint not found")
}

// ==================== PRESENCE ====================

func (s *Server) handlePresenceRoute(w http.ResponseWriter, r *http.Request, sessionName string, sub []string) {
	sess, err := s.manager.Get(sessionName)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if len(sub) == 0 && r.Method == http.MethodPost {
		var req models.PresenceRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		if err := sess.SetPresence(r.Context(), req); err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": true})
		return
	}
	if len(sub) == 2 && sub[1] == "subscribe" && r.Method == http.MethodPost {
		if err := sess.SubscribePresence(r.Context(), sub[0]); err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": true})
		return
	}
	writeError(w, http.StatusNotFound, "presence endpoint not found")
}

// ==================== STATUS / STORIES ====================

func (s *Server) handleStatusRoute(w http.ResponseWriter, r *http.Request, sessionName string, sub []string) {
	sess, err := s.manager.Get(sessionName)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if len(sub) == 1 && r.Method == http.MethodPost {
		switch sub[0] {
		case "text":
			var req models.StatusTextRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			msg, err := sess.SendStatusText(r.Context(), req)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, msg)
			return
		case "image":
			var req models.StatusMediaRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			msg, err := sess.SendStatusImage(r.Context(), req)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, msg)
			return
		case "video":
			var req models.StatusMediaRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			msg, err := sess.SendStatusVideo(r.Context(), req)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, msg)
			return
		}
	}
	writeError(w, http.StatusNotFound, "status endpoint not found")
}

// ==================== CHANNELS (NEWSLETTERS) ====================

func (s *Server) handleChannelsRoute(w http.ResponseWriter, r *http.Request, sessionName string, sub []string) {
	sess, err := s.manager.Get(sessionName)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if len(sub) == 0 {
		switch r.Method {
		case http.MethodGet:
			list, err := sess.ListChannels(r.Context())
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, list)
			return
		case http.MethodPost:
			var req models.ChannelCreateRequest
			if err := decodeJSON(r, &req); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
			ch, err := sess.CreateChannel(r.Context(), req)
			if err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, ch)
			return
		}
	}
	id := sub[0]
	rest := sub[1:]
	if len(rest) == 0 && r.Method == http.MethodGet {
		ch, err := sess.GetChannel(r.Context(), id)
		if err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, ch)
		return
	}
	if len(rest) == 1 && r.Method == http.MethodPost {
		switch rest[0] {
		case "follow":
			if err := sess.FollowChannel(r.Context(), id, true); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		case "unfollow":
			if err := sess.FollowChannel(r.Context(), id, false); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		case "mute":
			if err := sess.MuteChannel(r.Context(), id, true); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		case "unmute":
			if err := sess.MuteChannel(r.Context(), id, false); err != nil {
				writeError(w, statusFromErr(err), err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"result": true})
			return
		}
	}
	writeError(w, http.StatusNotFound, "channel endpoint not found")
}

// ==================== CALLS ====================

func (s *Server) handleCallsRoute(w http.ResponseWriter, r *http.Request, sessionName string, sub []string) {
	if len(sub) == 1 && sub[0] == "reject" && r.Method == http.MethodPost {
		sess, err := s.manager.Get(sessionName)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		var req models.CallRejectRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		if err := sess.RejectCall(r.Context(), req); err != nil {
			writeError(w, statusFromErr(err), err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": true})
		return
	}
	writeError(w, http.StatusNotFound, "calls endpoint not found")
}

// ==================== SERVER & FILES ====================

func (s *Server) handleServerVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, models.ServerVersion{
		Version: config.Version,
		Engine:  config.EngineName,
		Tier:    config.TierName,
		Browser: nil,
	})
}

func (s *Server) handleServerStatus(w http.ResponseWriter, r *http.Request) {
	var st models.ServerStatus
	st.StartTimestamp = s.startedAt.UnixMilli()
	st.Uptime = time.Since(s.startedAt).Milliseconds()
	st.Worker.ID = s.workerID
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleServerEnvironment(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"WAHA_VERSION":           config.Version,
		"WHATSAPP_DEFAULT_ENGINE": config.EngineName,
		"WAHA_TIER":              config.TierName,
		"WHATSAPP_API_PORT":      s.cfg.Port,
		"WAHA_DASHBOARD_ENABLED": s.cfg.DashboardEnabled,
		"WHATSAPP_SWAGGER_ENABLED": s.cfg.SwaggerEnabled,
		"WHATSAPP_DOWNLOAD_MEDIA": s.cfg.DownloadMedia,
		"WAHA_WS_CLIENTS":        s.manager.WSHub().ClientCount(),
		"WAHA_ALL_EVENTS":        models.AllEvents,
	})
}

func (s *Server) handleMediaFile(w http.ResponseWriter, r *http.Request, sessionName, filename string) {
	if strings.Contains(sessionName, "..") || strings.Contains(filename, "..") || strings.ContainsAny(filename, `/\`) {
		writeError(w, http.StatusBadRequest, "invalid file path")
		return
	}
	fullPath := filepath.Join(s.cfg.MediaDir, sessionName, filename)
	if _, err := os.Stat(fullPath); err != nil {
		writeError(w, http.StatusNotFound, "file not found")
		return
	}
	http.ServeFile(w, r, fullPath)
}
