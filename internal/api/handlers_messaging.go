package api

import (
	"net/http"

	"github.com/AmarKhoirudin/waha-go/internal/models"
)

func (s *Server) handleSendText(w http.ResponseWriter, r *http.Request) {
	var req models.SendTextRequest
	if r.Method == http.MethodGet {
		req.Session = sessionOrDefault(r.URL.Query().Get("session"))
		req.ChatID = r.URL.Query().Get("phone")
		if req.ChatID == "" {
			req.ChatID = r.URL.Query().Get("chatId")
		}
		req.Text = r.URL.Query().Get("text")
	} else {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		req.Session = sessionOrDefault(req.Session)
	}

	sess, err := s.manager.Get(req.Session)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	msg, err := sess.SendText(r.Context(), req)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleSendMedia(w http.ResponseWriter, r *http.Request, kind string) {
	var req models.SendMediaRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	var msg *models.WAMessage
	switch kind {
	case "image":
		msg, err = sess.SendImage(r.Context(), req)
	case "video":
		msg, err = sess.SendVideo(r.Context(), req)
	case "voice":
		msg, err = sess.SendVoice(r.Context(), req)
	default:
		msg, err = sess.SendFile(r.Context(), req)
	}
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleSendLocation(w http.ResponseWriter, r *http.Request) {
	var req models.SendLocationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	msg, err := sess.SendLocation(r.Context(), req)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleSendContactVcard(w http.ResponseWriter, r *http.Request) {
	var req models.SendContactVcardRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	msg, err := sess.SendContactVcard(r.Context(), req)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleSendPoll(w http.ResponseWriter, r *http.Request) {
	var req models.SendPollRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	msg, err := sess.SendPoll(r.Context(), req)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleSendLinkPreview(w http.ResponseWriter, r *http.Request) {
	var req models.SendLinkPreviewRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	msg, err := sess.SendLinkCustomPreview(r.Context(), req)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleForwardMessage(w http.ResponseWriter, r *http.Request) {
	var req models.ForwardMessageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	msg, err := sess.ForwardMessage(r.Context(), req)
	if err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleSendSeen(w http.ResponseWriter, r *http.Request) {
	var req models.SendSeenRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := sess.SendSeen(r.Context(), req); err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": true})
}

func (s *Server) handleTyping(w http.ResponseWriter, r *http.Request, typing bool) {
	var req models.ChatActionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := sess.SetChatTyping(r.Context(), req.ChatID, typing, false); err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": true})
}

func (s *Server) handleReaction(w http.ResponseWriter, r *http.Request) {
	var req models.ReactionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := sess.SendReaction(r.Context(), req); err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": true})
}

func (s *Server) handleStar(w http.ResponseWriter, r *http.Request) {
	var req models.StarRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	sess, err := s.manager.Get(sessionOrDefault(req.Session))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := sess.StarMessage(r.Context(), req); err != nil {
		writeError(w, statusFromErr(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": true})
}
