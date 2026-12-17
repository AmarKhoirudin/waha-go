package engine

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/models"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func (s *Session) loadMediaBytes(ctx context.Context, f models.RemoteOrBinaryFile) ([]byte, string, string, error) {
	maxBytes := s.cfg.MaxMediaSizeMB * 1024 * 1024
	if maxBytes <= 0 {
		maxBytes = 50 * 1024 * 1024
	}

	var data []byte
	mimeType := strings.TrimSpace(f.Mimetype)
	filename := strings.TrimSpace(f.Filename)

	if strings.TrimSpace(f.Data) != "" {
		raw := strings.TrimSpace(f.Data)
		if idx := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && idx != -1 {
			meta := raw[5:idx]
			if semi := strings.Index(meta, ";"); semi != -1 && mimeType == "" {
				mimeType = meta[:semi]
			}
			raw = raw[idx+1:]
		}
		var err error
		data, err = base64.StdEncoding.DecodeString(raw)
		if err != nil {
			data, err = base64.RawStdEncoding.DecodeString(raw)
			if err != nil {
				return nil, "", "", fmt.Errorf("invalid base64 file.data: %w", err)
			}
		}
	} else if strings.TrimSpace(f.URL) != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
		if err != nil {
			return nil, "", "", fmt.Errorf("invalid file.url: %w", err)
		}
		client := &http.Client{Timeout: 60 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", "", fmt.Errorf("download file.url: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, "", "", fmt.Errorf("download file.url returned HTTP %d", resp.StatusCode)
		}
		var errRead error
		data, errRead = io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		if errRead != nil {
			return nil, "", "", fmt.Errorf("read file.url: %w", errRead)
		}
		if int64(len(data)) > maxBytes {
			return nil, "", "", fmt.Errorf("file exceeds max size of %dMB", s.cfg.MaxMediaSizeMB)
		}
		if mimeType == "" {
			if ct := resp.Header.Get("Content-Type"); ct != "" {
				mimeType = strings.Split(ct, ";")[0]
			}
		}
		if filename == "" {
			base := path.Base(req.URL.Path)
			if base != "" && base != "/" && base != "." {
				filename = base
			}
		}
	} else {
		return nil, "", "", fmt.Errorf("either file.url or file.data must be provided")
	}

	if len(data) == 0 {
		return nil, "", "", fmt.Errorf("file content is empty")
	}
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	if filename == "" {
		filename = "file"
	}
	return data, mimeType, filename, nil
}

func (s *Session) buildReplyContext(replyTo string, chatID string) *waE2E.ContextInfo {
	if strings.TrimSpace(replyTo) == "" {
		return nil
	}
	_, _, rawID, _ := ParseMessageID(replyTo)
	ctxInfo := &waE2E.ContextInfo{
		StanzaID: proto.String(rawID),
	}
	if chatID != "" {
		ctxInfo.RemoteJID = proto.String(chatID)
	}
	return ctxInfo
}

func (s *Session) recordSentMessage(chatJID types.JID, resp whatsmeow.SendResponse, body string, hasMedia bool, media *models.WAMedia, loc *models.WALocation, vcards []string) *models.WAMessage {
	chatID := FormatWAHAChatID(chatJID)
	meID := ""
	if me := s.Me(); me != nil {
		meID = me.ID
	}
	ts := resp.Timestamp.Unix()
	if ts <= 0 {
		ts = time.Now().Unix()
	}
	msg := &models.WAMessage{
		ID:        FormatMessageID(true, chatID, resp.ID),
		Timestamp: ts,
		From:      meID,
		FromMe:    true,
		Source:    "api",
		To:        chatID,
		Body:      body,
		HasMedia:  hasMedia,
		Media:     media,
		Ack:       1,
		AckName:   ackName(1),
		Location:  loc,
		VCards:    vcards,
	}
	if s.store != nil {
		_ = s.store.SaveMessage(s.Name, chatID, "", msg)
	}
	return msg
}

func (s *Session) SendText(ctx context.Context, req models.SendTextRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}

	var waMsg *waE2E.Message
	ctxInfo := s.buildReplyContext(req.ReplyTo, jid.String())
	if ctxInfo != nil {
		waMsg = &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text:        proto.String(req.Text),
				ContextInfo: ctxInfo,
			},
		}
	} else {
		waMsg = &waE2E.Message{
			Conversation: proto.String(req.Text),
		}
	}

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Text, false, nil, nil, nil), nil
}

func (s *Session) SendImage(ctx context.Context, req models.SendMediaRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}
	data, mimeType, filename, err := s.loadMediaBytes(ctx, req.File)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(mimeType, "image/") {
		mimeType = "image/jpeg"
	}

	uploaded, err := cli.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return nil, fmt.Errorf("upload image: %w", err)
	}

	waMsg := &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{
			Caption:       proto.String(req.Caption),
			Mimetype:      proto.String(mimeType),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			ContextInfo:   s.buildReplyContext(req.ReplyTo, jid.String()),
		},
	}

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Caption, true, &models.WAMedia{
		Mimetype: mimeType,
		Filename: filename,
		Size:     int64(len(data)),
	}, nil, nil), nil
}

func (s *Session) SendVideo(ctx context.Context, req models.SendMediaRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}
	data, mimeType, filename, err := s.loadMediaBytes(ctx, req.File)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(mimeType, "video/") {
		mimeType = "video/mp4"
	}

	uploaded, err := cli.Upload(ctx, data, whatsmeow.MediaVideo)
	if err != nil {
		return nil, fmt.Errorf("upload video: %w", err)
	}

	waMsg := &waE2E.Message{
		VideoMessage: &waE2E.VideoMessage{
			Caption:       proto.String(req.Caption),
			Mimetype:      proto.String(mimeType),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			ContextInfo:   s.buildReplyContext(req.ReplyTo, jid.String()),
		},
	}
	if req.AsNote {
		waMsg.PtvMessage = waMsg.VideoMessage
		waMsg.VideoMessage = nil
	}

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Caption, true, &models.WAMedia{
		Mimetype: mimeType,
		Filename: filename,
		Size:     int64(len(data)),
	}, nil, nil), nil
}

func (s *Session) SendVoice(ctx context.Context, req models.SendMediaRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}
	data, mimeType, filename, err := s.loadMediaBytes(ctx, req.File)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(mimeType, "audio/") {
		mimeType = "audio/ogg; codecs=opus"
	}

	uploaded, err := cli.Upload(ctx, data, whatsmeow.MediaAudio)
	if err != nil {
		return nil, fmt.Errorf("upload voice: %w", err)
	}

	waMsg := &waE2E.Message{
		AudioMessage: &waE2E.AudioMessage{
			Mimetype:      proto.String(mimeType),
			PTT:           proto.Bool(true),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			ContextInfo:   s.buildReplyContext(req.ReplyTo, jid.String()),
		},
	}

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, "", true, &models.WAMedia{
		Mimetype: mimeType,
		Filename: filename,
		Size:     int64(len(data)),
	}, nil, nil), nil
}

func (s *Session) SendFile(ctx context.Context, req models.SendMediaRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}
	data, mimeType, filename, err := s.loadMediaBytes(ctx, req.File)
	if err != nil {
		return nil, err
	}

	uploaded, err := cli.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return nil, fmt.Errorf("upload document: %w", err)
	}

	waMsg := &waE2E.Message{
		DocumentMessage: &waE2E.DocumentMessage{
			Caption:       proto.String(req.Caption),
			FileName:      proto.String(filename),
			Title:         proto.String(filename),
			Mimetype:      proto.String(mimeType),
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			ContextInfo:   s.buildReplyContext(req.ReplyTo, jid.String()),
		},
	}

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Caption, true, &models.WAMedia{
		Mimetype: mimeType,
		Filename: filename,
		Size:     int64(len(data)),
	}, nil, nil), nil
}

func (s *Session) SendLocation(ctx context.Context, req models.SendLocationRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}

	waMsg := &waE2E.Message{
		LocationMessage: &waE2E.LocationMessage{
			DegreesLatitude:  proto.Float64(req.Latitude),
			DegreesLongitude: proto.Float64(req.Longitude),
			Name:             proto.String(req.Title),
			Address:          proto.String(req.Address),
			ContextInfo:      s.buildReplyContext(req.ReplyTo, jid.String()),
		},
	}

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Title, false, nil, &models.WALocation{
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
		Description: req.Title,
	}, nil), nil
}

func (s *Session) SendContactVcard(ctx context.Context, req models.SendContactVcardRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}
	if len(req.Contacts) == 0 {
		return nil, fmt.Errorf("contacts array is empty")
	}

	buildVcard := func(c models.ContactVcard) string {
		if strings.TrimSpace(c.Vcard) != "" {
			return c.Vcard
		}
		waID := cleanPhone(c.WhatsappID)
		if waID == "" {
			waID = cleanPhone(c.PhoneNumber)
		}
		phone := c.PhoneNumber
		if phone == "" && waID != "" {
			phone = "+" + waID
		}
		var b strings.Builder
		b.WriteString("BEGIN:VCARD\nVERSION:3.0\n")
		b.WriteString("FN:" + c.FullName + "\n")
		if c.Organization != "" {
			b.WriteString("ORG:" + c.Organization + ";\n")
		}
		if phone != "" {
			b.WriteString(fmt.Sprintf("TEL;type=CELL;type=VOICE;waid=%s:%s\n", waID, phone))
		}
		b.WriteString("END:VCARD")
		return b.String()
	}

	var waMsg *waE2E.Message
	var vcards []string
	if len(req.Contacts) == 1 {
		vc := buildVcard(req.Contacts[0])
		vcards = []string{vc}
		waMsg = &waE2E.Message{
			ContactMessage: &waE2E.ContactMessage{
				DisplayName: proto.String(req.Contacts[0].FullName),
				Vcard:       proto.String(vc),
				ContextInfo: s.buildReplyContext(req.ReplyTo, jid.String()),
			},
		}
	} else {
		items := make([]*waE2E.ContactMessage, 0, len(req.Contacts))
		for _, c := range req.Contacts {
			vc := buildVcard(c)
			vcards = append(vcards, vc)
			items = append(items, &waE2E.ContactMessage{
				DisplayName: proto.String(c.FullName),
				Vcard:       proto.String(vc),
			})
		}
		waMsg = &waE2E.Message{
			ContactsArrayMessage: &waE2E.ContactsArrayMessage{
				DisplayName: proto.String(req.Contacts[0].FullName),
				Contacts:    items,
				ContextInfo: s.buildReplyContext(req.ReplyTo, jid.String()),
			},
		}
	}

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Contacts[0].FullName, false, nil, nil, vcards), nil
}

func (s *Session) SendPoll(ctx context.Context, req models.SendPollRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Poll.Name) == "" || len(req.Poll.Options) < 2 {
		return nil, fmt.Errorf("poll requires a name and at least 2 options")
	}

	selectable := 1
	if req.Poll.MultipleAnswers {
		selectable = len(req.Poll.Options)
	}
	waMsg := cli.BuildPollCreation(req.Poll.Name, req.Poll.Options, selectable)

	resp, err := cli.SendMessage(ctx, jid, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Poll.Name, false, nil, nil, nil), nil
}

func (s *Session) SendLinkCustomPreview(ctx context.Context, req models.SendLinkPreviewRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}

	ext := &waE2E.ExtendedTextMessage{
		Text:        proto.String(req.Text),
		MatchedText: proto.String(req.Preview.URL),
		Title:       proto.String(req.Preview.Title),
		Description: proto.String(req.Preview.Description),
		ContextInfo: s.buildReplyContext(req.ReplyTo, jid.String()),
	}
	if req.Preview.Image != nil {
		if thumb, _, _, err := s.loadMediaBytes(ctx, *req.Preview.Image); err == nil {
			ext.JPEGThumbnail = thumb
		}
	}

	resp, err := cli.SendMessage(ctx, jid, &waE2E.Message{ExtendedTextMessage: ext})
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(jid, resp, req.Text, false, nil, nil, nil), nil
}

func (s *Session) ForwardMessage(ctx context.Context, req models.ForwardMessageRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	targetJID, err := ParseChatID(req.ChatID)
	if err != nil {
		return nil, err
	}
	if s.store == nil {
		return nil, fmt.Errorf("message store unavailable")
	}
	orig, _, err := s.store.GetMessage(s.Name, req.MessageID)
	if err != nil {
		return nil, fmt.Errorf("message %q not found in local store: %w", req.MessageID, err)
	}

	waMsg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(orig.Body),
			ContextInfo: &waE2E.ContextInfo{
				IsForwarded:     proto.Bool(true),
				ForwardingScore: proto.Uint32(1),
			},
		},
	}
	resp, err := cli.SendMessage(ctx, targetJID, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(targetJID, resp, orig.Body, false, nil, nil, nil), nil
}

func (s *Session) SendSeen(ctx context.Context, req models.SendSeenRequest) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	chatJID, err := ParseChatID(req.ChatID)
	if err != nil {
		return err
	}

	ids := make([]types.MessageID, 0)
	if req.MessageID != "" {
		_, _, rawID, _ := ParseMessageID(req.MessageID)
		ids = append(ids, rawID)
	}
	for _, mid := range req.MessageIDs {
		_, _, rawID, _ := ParseMessageID(mid)
		ids = append(ids, rawID)
	}

	senderJID := chatJID
	if req.Participant != "" {
		if pj, err := ParseChatID(req.Participant); err == nil {
			senderJID = pj
		}
	}

	if len(ids) > 0 {
		if err := cli.MarkRead(ctx, ids, time.Now(), chatJID, senderJID); err != nil {
			return err
		}
	} else {
		// Mark entire chat as read via app state
		_ = cli.SendAppState(ctx, appstate.BuildMarkChatAsRead(chatJID, true, time.Now(), nil))
	}

	if s.store != nil {
		zero := 0
		_ = s.store.SetChatFlags(s.Name, FormatWAHAChatID(chatJID), &zero, nil, nil)
	}
	return nil
}

func (s *Session) SetChatTyping(ctx context.Context, chatID string, typing bool, audio bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	state := types.ChatPresencePaused
	if typing {
		state = types.ChatPresenceComposing
	}
	media := types.ChatPresenceMediaText
	if audio {
		media = types.ChatPresenceMediaAudio
	}
	return cli.SendChatPresence(ctx, jid, state, media)
}

func (s *Session) SendReaction(ctx context.Context, req models.ReactionRequest) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	fromMe, parsedChat, rawID, isComp := ParseMessageID(req.MessageID)
	chatStr := req.ChatID
	if chatStr == "" && isComp {
		chatStr = parsedChat
	}
	chatJID, err := ParseChatID(chatStr)
	if err != nil {
		return fmt.Errorf("chatId is required when messageId is not composite: %w", err)
	}

	senderJID := chatJID
	if fromMe {
		senderJID = types.EmptyJID
	}
	waMsg := cli.BuildReaction(chatJID, senderJID, rawID, req.Reaction)
	_, err = cli.SendMessage(ctx, chatJID, waMsg)
	return err
}

func (s *Session) StarMessage(ctx context.Context, req models.StarRequest) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	fromMe, parsedChat, rawID, isComp := ParseMessageID(req.MessageID)
	chatStr := req.ChatID
	if chatStr == "" && isComp {
		chatStr = parsedChat
	}
	chatJID, err := ParseChatID(chatStr)
	if err != nil {
		return err
	}
	senderJID := types.EmptyJID
	if !fromMe {
		senderJID = chatJID
	}
	return cli.SendAppState(ctx, appstate.BuildStar(chatJID, senderJID, rawID, fromMe, req.Star))
}

func (s *Session) EditMessage(ctx context.Context, chatID, messageID, newText string) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	chatJID, err := ParseChatID(chatID)
	if err != nil {
		return nil, err
	}
	_, _, rawID, _ := ParseMessageID(messageID)
	editMsg := cli.BuildEdit(chatJID, rawID, &waE2E.Message{
		Conversation: proto.String(newText),
	})
	resp, err := cli.SendMessage(ctx, chatJID, editMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(chatJID, resp, newText, false, nil, nil, nil), nil
}

func (s *Session) DeleteMessage(ctx context.Context, chatID, messageID string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	chatJID, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	_, _, rawID, _ := ParseMessageID(messageID)
	revokeMsg := cli.BuildRevoke(chatJID, types.EmptyJID, rawID)
	if _, err := cli.SendMessage(ctx, chatJID, revokeMsg); err != nil {
		return err
	}
	if s.store != nil {
		_ = s.store.DeleteMessage(s.Name, FormatWAHAChatID(chatJID), messageID)
	}
	return nil
}

// --- Status / Stories ---

func (s *Session) SendStatusText(ctx context.Context, req models.StatusTextRequest) (*models.WAMessage, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	bg := uint32(0xFF1F2937)
	if req.BackgroundColor != "" {
		hexStr := strings.TrimPrefix(req.BackgroundColor, "#")
		if len(hexStr) == 6 {
			var parsed uint32
			if _, err := fmt.Sscanf(hexStr, "%x", &parsed); err == nil {
				bg = 0xFF000000 | parsed
			}
		}
	}
	font := waE2E.ExtendedTextMessage_FontType(req.Font)
	waMsg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:           proto.String(req.Text),
			BackgroundArgb: proto.Uint32(bg),
			TextArgb:       proto.Uint32(0xFFFFFFFF),
			Font:           &font,
		},
	}
	resp, err := cli.SendMessage(ctx, types.StatusBroadcastJID, waMsg)
	if err != nil {
		return nil, err
	}
	return s.recordSentMessage(types.StatusBroadcastJID, resp, req.Text, false, nil, nil, nil), nil
}

func (s *Session) SendStatusImage(ctx context.Context, req models.StatusMediaRequest) (*models.WAMessage, error) {
	return s.SendImage(ctx, models.SendMediaRequest{
		ChatID:  types.StatusBroadcastJID.String(),
		File:    req.File,
		Caption: req.Caption,
	})
}

func (s *Session) SendStatusVideo(ctx context.Context, req models.StatusMediaRequest) (*models.WAMessage, error) {
	return s.SendVideo(ctx, models.SendMediaRequest{
		ChatID:  types.StatusBroadcastJID.String(),
		File:    req.File,
		Caption: req.Caption,
	})
}
