package engine

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"log"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/config"
	"github.com/AmarKhoirudin/waha-go/internal/models"
	"github.com/AmarKhoirudin/waha-go/internal/store"
	"github.com/AmarKhoirudin/waha-go/internal/webhook"
	"github.com/AmarKhoirudin/waha-go/internal/ws"
	"github.com/google/uuid"
	qrcode "github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	_ "modernc.org/sqlite"
)

type Session struct {
	Name   string
	cfg    *config.Config
	store  *store.AppStore
	hooks  *webhook.Dispatcher
	wsHub  *ws.Hub

	mu          sync.RWMutex
	sessionCfg  *models.SessionConfig
	status      models.SessionStatus
	qrCode      string
	qrUpdatedAt time.Time
	client      *whatsmeow.Client
	db          *sql.DB
	container   *sqlstore.Container
	cancelRun   context.CancelFunc
	lastErr     string
}

func newSession(name string, sCfg *models.SessionConfig, cfg *config.Config, appStore *store.AppStore, hooks *webhook.Dispatcher, wsHub *ws.Hub) *Session {
	if sCfg == nil {
		sCfg = &models.SessionConfig{}
	}
	return &Session{
		Name:       name,
		cfg:        cfg,
		store:      appStore,
		hooks:      hooks,
		wsHub:      wsHub,
		sessionCfg: sCfg,
		status:     models.SessionStatusStopped,
	}
}

func (s *Session) Info() models.SessionInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	info := models.SessionInfo{
		Name:   s.Name,
		Status: s.status,
		Config: s.sessionCfg,
		Engine: &models.EngineInfo{Engine: config.EngineName},
	}
	if s.client != nil && s.client.Store != nil && s.client.Store.ID != nil {
		info.Me = s.meInfoLocked()
	}
	return info
}

func (s *Session) Me() *models.MeInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.meInfoLocked()
}

func (s *Session) meInfoLocked() *models.MeInfo {
	if s.client == nil || s.client.Store == nil || s.client.Store.ID == nil {
		return nil
	}
	me := &models.MeInfo{
		ID:       FormatWAHAChatID(*s.client.Store.ID),
		PushName: s.client.Store.PushName,
	}
	if !s.client.Store.LID.IsEmpty() {
		me.LID = s.client.Store.LID.ToNonAD().String()
	}
	return me
}

func (s *Session) Status() models.SessionStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func (s *Session) UpdateConfig(newCfg *models.SessionConfig) {
	if newCfg == nil {
		newCfg = &models.SessionConfig{}
	}
	s.mu.Lock()
	s.sessionCfg = newCfg
	s.mu.Unlock()
}

func (s *Session) GetConfig() *models.SessionConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessionCfg
}

func (s *Session) setStatus(st models.SessionStatus) {
	s.mu.Lock()
	prev := s.status
	s.status = st
	if st != models.SessionStatusScanQRCode {
		s.qrCode = ""
	}
	s.mu.Unlock()

	if prev != st {
		s.emitEvent(models.EventSessionStatus, map[string]any{
			"name":   s.Name,
			"status": string(st),
		})
	}
}

func (s *Session) emitEvent(eventName string, payload any) {
	s.mu.RLock()
	sCfg := s.sessionCfg
	me := s.meInfoLocked()
	s.mu.RUnlock()

	var metadata map[string]any
	var sessionHooks []models.WebhookConfig
	if sCfg != nil {
		metadata = sCfg.Metadata
		sessionHooks = sCfg.Webhooks
	}

	evt := models.WAHAWebhookEvent{
		ID:        "evt_" + strings.ReplaceAll(uuid.NewString(), "-", ""),
		Timestamp: time.Now().UnixMilli(),
		Event:     eventName,
		Session:   s.Name,
		Metadata:  metadata,
		Me:        me,
		Payload:   payload,
		Engine:    config.EngineName,
		Environment: models.WAHAEnvironment{
			Version: config.Version,
			Engine:  config.EngineName,
			Tier:    config.TierName,
			Browser: nil,
		},
	}

	if s.wsHub != nil {
		s.wsHub.Broadcast(evt)
	}
	if s.hooks != nil {
		s.hooks.Dispatch(evt, sessionHooks)
	}
}

func (s *Session) sessionDBPath() string {
	return filepath.Join(s.cfg.DataDir, "sessions", s.Name+".db")
}

// Start opens the session's SQLite device store and connects to WhatsApp.
func (s *Session) Start() error {
	s.mu.Lock()
	if s.status == models.SessionStatusStarting || s.status == models.SessionStatusWorking || s.status == models.SessionStatusScanQRCode {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()

	s.setStatus(models.SessionStatusStarting)

	sessionsDir := filepath.Join(s.cfg.DataDir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0755); err != nil {
		s.setStatus(models.SessionStatusFailed)
		return fmt.Errorf("create sessions dir: %w", err)
	}

	dbPath := s.sessionDBPath()
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		s.setStatus(models.SessionStatusFailed)
		return fmt.Errorf("open session sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	logLevel := "WARN"
	if s.cfg.LogLevel == "debug" || (s.sessionCfg != nil && s.sessionCfg.Debug) {
		logLevel = "DEBUG"
	}
	dbLogger := waLog.Stdout("DB/"+s.Name, logLevel, false)
	cliLogger := waLog.Stdout("WA/"+s.Name, logLevel, false)

	ctx, cancel := context.WithCancel(context.Background())

	container := sqlstore.NewWithDB(db, "sqlite3", dbLogger)
	if err := container.Upgrade(ctx); err != nil {
		cancel()
		db.Close()
		s.setStatus(models.SessionStatusFailed)
		return fmt.Errorf("upgrade whatsmeow store: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		cancel()
		db.Close()
		s.setStatus(models.SessionStatusFailed)
		return fmt.Errorf("get device store: %w", err)
	}

	cli := whatsmeow.NewClient(deviceStore, cliLogger)
	cli.EnableAutoReconnect = true
	cli.AutoTrustIdentity = true
	cli.SetForceActiveDeliveryReceipts(true)

	// Optional per-session HTTP/SOCKS proxy
	if s.sessionCfg != nil && s.sessionCfg.Proxy != nil && s.sessionCfg.Proxy.Server != "" {
		proxyAddr := s.sessionCfg.Proxy.Server
		if !strings.Contains(proxyAddr, "://") {
			proxyAddr = "http://" + proxyAddr
		}
		if u, err := url.Parse(proxyAddr); err == nil {
			if s.sessionCfg.Proxy.Username != "" {
				u.User = url.UserPassword(s.sessionCfg.Proxy.Username, s.sessionCfg.Proxy.Password)
			}
			_ = cli.SetProxyAddress(u.String())
		}
	}

	cli.AddEventHandler(s.handleWAEvent)

	s.mu.Lock()
	s.db = db
	s.container = container
	s.client = cli
	s.cancelRun = cancel
	s.lastErr = ""
	s.mu.Unlock()

	if cli.Store.ID == nil {
		// Needs QR scan or phone pairing code
		qrChan, err := cli.GetQRChannel(ctx)
		if err != nil {
			s.Stop()
			s.setStatus(models.SessionStatusFailed)
			return fmt.Errorf("get QR channel: %w", err)
		}
		if err := cli.Connect(); err != nil {
			s.Stop()
			s.setStatus(models.SessionStatusFailed)
			return fmt.Errorf("connect whatsapp: %w", err)
		}
		go s.watchQRChannel(ctx, qrChan)
	} else {
		if err := cli.Connect(); err != nil {
			s.Stop()
			s.setStatus(models.SessionStatusFailed)
			return fmt.Errorf("connect whatsapp: %w", err)
		}
	}

	return nil
}

func (s *Session) watchQRChannel(ctx context.Context, qrChan <-chan whatsmeow.QRChannelItem) {
	for {
		select {
		case <-ctx.Done():
			return
		case evt, ok := <-qrChan:
			if !ok {
				return
			}
			switch evt.Event {
			case "code":
				s.mu.Lock()
				s.qrCode = evt.Code
				s.qrUpdatedAt = time.Now()
				s.mu.Unlock()
				s.setStatus(models.SessionStatusScanQRCode)
				if s.cfg.PrintQR {
					if q, err := qrcode.New(evt.Code, qrcode.Low); err == nil {
						fmt.Printf("\n[WAHA] Scan QR for session %q:\n%s\n", s.Name, q.ToSmallString(false))
					}
				}
			case "success":
				s.mu.Lock()
				s.qrCode = ""
				s.mu.Unlock()
				s.setStatus(models.SessionStatusWorking)
			case "timeout":
				log.Printf("[session:%s] QR code timed out; restarting login flow or waiting", s.Name)
				s.mu.Lock()
				s.qrCode = ""
				s.mu.Unlock()
				// Keep status STOPPED or FAILED when QR expires
				s.Stop()
			default:
				log.Printf("[session:%s] QR event: %s", s.Name, evt.Event)
			}
		}
	}
}

// Stop disconnects the WhatsApp websocket and closes the per-session SQLite handle cleanly.
func (s *Session) Stop() {
	s.mu.Lock()
	cancel := s.cancelRun
	cli := s.client
	db := s.db
	s.cancelRun = nil
	s.client = nil
	s.container = nil
	s.db = nil
	s.qrCode = ""
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if cli != nil {
		cli.Disconnect()
	}
	if db != nil {
		_ = db.Close()
	}
	s.setStatus(models.SessionStatusStopped)
}

// Logout unlinks the WhatsApp device and removes the session device database.
func (s *Session) Logout(ctx context.Context) error {
	s.mu.RLock()
	cli := s.client
	s.mu.RUnlock()

	if cli != nil && cli.IsConnected() && cli.Store.ID != nil {
		_ = cli.Logout(ctx)
	}
	s.Stop()
	_ = os.Remove(s.sessionDBPath())
	_ = os.Remove(s.sessionDBPath() + "-wal")
	_ = os.Remove(s.sessionDBPath() + "-shm")
	return nil
}

// Restart stops and starts the session again.
func (s *Session) Restart() error {
	s.Stop()
	time.Sleep(250 * time.Millisecond)
	return s.Start()
}

// GetQR returns the current raw QR string if session is in SCAN_QR_CODE state.
func (s *Session) GetQR() (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.status != models.SessionStatusScanQRCode || s.qrCode == "" {
		return "", fmt.Errorf("session %q is not in SCAN_QR_CODE state (current: %s)", s.Name, s.status)
	}
	return s.qrCode, nil
}

// GetQRPNG generates PNG bytes for the current QR code.
func (s *Session) GetQRPNG() ([]byte, error) {
	code, err := s.GetQR()
	if err != nil {
		return nil, err
	}
	return qrcode.Encode(code, qrcode.Medium, 320)
}

// RequestPairingCode requests an 8-character WhatsApp phone pairing code (no QR scan needed).
func (s *Session) RequestPairingCode(ctx context.Context, phone string) (string, error) {
	cli, err := s.requireClient()
	if err != nil {
		return "", err
	}
	digits := cleanPhone(phone)
	if digits == "" {
		return "", fmt.Errorf("invalid phoneNumber")
	}
	code, err := cli.PairPhone(ctx, digits, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		return "", err
	}
	return code, nil
}

func (s *Session) requireClient() (*whatsmeow.Client, error) {
	s.mu.RLock()
	cli := s.client
	s.mu.RUnlock()
	if cli == nil {
		return nil, fmt.Errorf("session %q is not running", s.Name)
	}
	return cli, nil
}

func (s *Session) requireWorkingClient() (*whatsmeow.Client, error) {
	s.mu.RLock()
	cli := s.client
	st := s.status
	s.mu.RUnlock()
	if cli == nil || st != models.SessionStatusWorking {
		return nil, fmt.Errorf("session %q is not in WORKING state (current: %s)", s.Name, st)
	}
	return cli, nil
}

// --- WhatsApp Event Mapping to WAHA Events ---

func (s *Session) handleWAEvent(rawEvt any) {
	switch evt := rawEvt.(type) {
	case *events.Connected:
		s.setStatus(models.SessionStatusWorking)
		// Inform WhatsApp server we're available so pushname & receipts work smoothly
		if cli, err := s.requireClient(); err == nil {
			_ = cli.SendPresence(context.Background(), types.PresenceAvailable)
		}

	case *events.Disconnected:
		if s.Status() == models.SessionStatusWorking {
			s.emitEvent(models.EventStateChange, map[string]any{"state": "DISCONNECTED"})
		}

	case *events.LoggedOut:
		log.Printf("[session:%s] logged out remotely (reason=%v)", s.Name, evt.Reason)
		go func() {
			s.Stop()
			_ = os.Remove(s.sessionDBPath())
		}()

	case *events.StreamReplaced:
		log.Printf("[session:%s] stream replaced by another connection", s.Name)
		s.emitEvent(models.EventStateChange, map[string]any{"state": "CONFLICT"})

	case *events.Message:
		s.handleIncomingMessage(evt)

	case *events.Receipt:
		s.handleReceipt(evt)

	case *events.Presence:
		s.emitEvent(models.EventPresenceUpdate, map[string]any{
			"id": FormatWAHAChatID(evt.From),
			"presences": []map[string]any{
				{
					"participant":        FormatWAHAChatID(evt.From),
					"lastKnownPresence":  presenceLabel(!evt.Unavailable),
					"lastSeen":           evt.LastSeen.Unix(),
				},
			},
		})

	case *events.ChatPresence:
		pres := "paused"
		if evt.State == types.ChatPresenceComposing {
			if evt.Media == types.ChatPresenceMediaAudio {
				pres = "recording"
			} else {
				pres = "typing"
			}
		}
		s.emitEvent(models.EventPresenceUpdate, map[string]any{
			"id": FormatWAHAChatID(evt.Chat),
			"presences": []map[string]any{
				{
					"participant":       FormatWAHAChatID(evt.Sender),
					"lastKnownPresence": pres,
				},
			},
		})

	case *events.JoinedGroup:
		s.emitEvent(models.EventGroupV2Join, map[string]any{
			"timestamp": time.Now().UnixMilli(),
			"group": map[string]any{
				"id":          FormatWAHAChatID(evt.JID),
				"subject":     evt.Name,
				"description": evt.Topic,
			},
		})

	case *events.GroupInfo:
		groupID := FormatWAHAChatID(evt.JID)
		if evt.Name != nil || evt.Topic != nil || evt.Locked != nil || evt.Announce != nil {
			s.emitEvent(models.EventGroupV2Update, map[string]any{
				"timestamp": evt.Timestamp.UnixMilli(),
				"group": map[string]any{
					"id": groupID,
				},
			})
		}
		if len(evt.Join) > 0 {
			s.emitEvent(models.EventGroupV2Participant, map[string]any{
				"group":        map[string]any{"id": groupID},
				"type":         "join",
				"participants": formatParticipantList(evt.Join),
				"timestamp":    evt.Timestamp.UnixMilli(),
			})
		}
		if len(evt.Leave) > 0 {
			s.emitEvent(models.EventGroupV2Participant, map[string]any{
				"group":        map[string]any{"id": groupID},
				"type":         "leave",
				"participants": formatParticipantList(evt.Leave),
				"timestamp":    evt.Timestamp.UnixMilli(),
			})
		}
		if len(evt.Promote) > 0 {
			s.emitEvent(models.EventGroupV2Participant, map[string]any{
				"group":        map[string]any{"id": groupID},
				"type":         "promote",
				"participants": formatParticipantList(evt.Promote),
				"timestamp":    evt.Timestamp.UnixMilli(),
			})
		}
		if len(evt.Demote) > 0 {
			s.emitEvent(models.EventGroupV2Participant, map[string]any{
				"group":        map[string]any{"id": groupID},
				"type":         "demote",
				"participants": formatParticipantList(evt.Demote),
				"timestamp":    evt.Timestamp.UnixMilli(),
			})
		}

	case *events.CallOffer:
		s.emitEvent(models.EventCallReceived, map[string]any{
			"id":        evt.CallID,
			"from":      FormatWAHAChatID(evt.CallCreator),
			"timestamp": evt.Timestamp.Unix(),
			"isVideo":   false,
			"isGroup":   !evt.GroupJID.IsEmpty(),
		})

	case *events.CallTerminate:
		s.emitEvent(models.EventCallRejected, map[string]any{
			"id":        evt.CallID,
			"from":      FormatWAHAChatID(evt.CallCreator),
			"timestamp": evt.Timestamp.Unix(),
			"reason":    evt.Reason,
		})
	}
}

func (s *Session) shouldIgnoreChat(chat types.JID) bool {
	s.mu.RLock()
	cfg := s.sessionCfg
	s.mu.RUnlock()
	if cfg == nil || cfg.Ignore == nil {
		return false
	}
	if cfg.Ignore.Status && chat == types.StatusBroadcastJID {
		return true
	}
	if cfg.Ignore.Groups && chat.Server == types.GroupServer {
		return true
	}
	if cfg.Ignore.Channels && chat.Server == types.NewsletterServer {
		return true
	}
	if cfg.Ignore.Broadcast && chat.Server == types.BroadcastServer && chat != types.StatusBroadcastJID {
		return true
	}
	return false
}

func (s *Session) handleIncomingMessage(evt *events.Message) {
	if s.shouldIgnoreChat(evt.Info.Chat) {
		return
	}

	// Unwrap deviceSent / ephemeral / viewOnce wrappers
	msg := unwrapMessage(evt.Message)
	if msg == nil {
		return
	}

	chatID := FormatWAHAChatID(evt.Info.Chat)
	senderID := FormatWAHAChatID(evt.Info.Sender)

	// Reaction event
	if react := msg.GetReactionMessage(); react != nil {
		targetID := ""
		if react.Key != nil {
			targetID = react.Key.GetID()
		}
		s.emitEvent(models.EventMessageReaction, map[string]any{
			"id":        FormatMessageID(evt.Info.IsFromMe, chatID, evt.Info.ID),
			"from":      chatID,
			"fromMe":    evt.Info.IsFromMe,
			"timestamp": evt.Info.Timestamp.Unix(),
			"reaction": map[string]any{
				"text":      react.GetText(),
				"messageId": FormatMessageID(react.GetKey().GetFromMe(), chatID, targetID),
			},
		})
		return
	}

	// Protocol message: Revoke or Edit
	if protoMsg := msg.GetProtocolMessage(); protoMsg != nil {
		switch protoMsg.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			revokedID := ""
			if protoMsg.Key != nil {
				revokedID = protoMsg.Key.GetID()
			}
			s.emitEvent(models.EventMessageRevoked, map[string]any{
				"after": map[string]any{
					"id":        FormatMessageID(evt.Info.IsFromMe, chatID, evt.Info.ID),
					"from":      chatID,
					"timestamp": evt.Info.Timestamp.Unix(),
				},
				"revokedMessageId": revokedID,
			})
			return
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			editedText := ""
			if em := protoMsg.GetEditedMessage(); em != nil {
				editedText = extractBodyText(em)
			}
			targetID := ""
			if protoMsg.Key != nil {
				targetID = protoMsg.Key.GetID()
			}
			s.emitEvent(models.EventMessageEdited, map[string]any{
				"id":              FormatMessageID(evt.Info.IsFromMe, chatID, targetID),
				"from":            chatID,
				"fromMe":          evt.Info.IsFromMe,
				"body":            editedText,
				"editedMessageId": targetID,
				"timestamp":       evt.Info.Timestamp.Unix(),
			})
			return
		}
	}

	// Poll vote
	if pollUpdate := msg.GetPollUpdateMessage(); pollUpdate != nil {
		s.emitEvent(models.EventPollVote, map[string]any{
			"poll": map[string]any{
				"id": pollUpdate.GetPollCreationMessageKey().GetID(),
			},
			"vote": map[string]any{
				"id":        evt.Info.ID,
				"from":      senderID,
				"timestamp": evt.Info.Timestamp.Unix(),
			},
		})
		return
	}

	// Build standard WAHA WAMessage
	waMsg := s.buildWAMessage(evt, msg, chatID, senderID)

	// Persist in local SQLite cache
	if s.store != nil {
		chatName := evt.Info.PushName
		if evt.Info.IsGroup {
			chatName = "" // keep existing group subject if cached
		}
		_ = s.store.SaveMessage(s.Name, chatID, chatName, waMsg)
	}

	// WAHA emits `message.any` for ALL messages (including fromMe) and `message` for incoming (!fromMe)
	s.emitEvent(models.EventMessageAny, waMsg)
	if !evt.Info.IsFromMe {
		s.emitEvent(models.EventMessage, waMsg)
	}
}

func (s *Session) buildWAMessage(evt *events.Message, msg *waE2E.Message, chatID, senderID string) *models.WAMessage {
	meID := ""
	if me := s.Me(); me != nil {
		meID = me.ID
	}

	from := chatID
	to := meID
	if evt.Info.IsFromMe {
		from = meID
		to = chatID
	}

	waMsg := &models.WAMessage{
		ID:        FormatMessageID(evt.Info.IsFromMe, chatID, evt.Info.ID),
		Timestamp: evt.Info.Timestamp.Unix(),
		From:      from,
		FromMe:    evt.Info.IsFromMe,
		Source:    "app",
		To:        to,
		Body:      extractBodyText(msg),
		Ack:       1,
		AckName:   ackName(1),
		PushName:  evt.Info.PushName,
	}
	if evt.Info.IsGroup {
		waMsg.Participant = senderID
		waMsg.From = chatID
	}

	// Location
	if loc := msg.GetLocationMessage(); loc != nil {
		waMsg.Location = &models.WALocation{
			Latitude:    loc.GetDegreesLatitude(),
			Longitude:   loc.GetDegreesLongitude(),
			Description: loc.GetName(),
		}
	}

	// Contacts / VCard
	if c := msg.GetContactMessage(); c != nil {
		waMsg.VCards = []string{c.GetVcard()}
	} else if ca := msg.GetContactsArrayMessage(); ca != nil {
		for _, item := range ca.GetContacts() {
			waMsg.VCards = append(waMsg.VCards, item.GetVcard())
		}
	}

	// Reply info
	if ctxInfo := extractContextInfo(msg); ctxInfo != nil && ctxInfo.GetStanzaID() != "" {
		waMsg.ReplyTo = &models.ReplyInfo{
			ID:          ctxInfo.GetStanzaID(),
			Participant: ctxInfo.GetParticipant(),
			Body:        extractBodyText(ctxInfo.GetQuotedMessage()),
		}
	}

	// Media detection + optional local download
	if mediaMeta := s.extractAndSaveMedia(evt.Info.ID, msg); mediaMeta != nil {
		waMsg.HasMedia = true
		waMsg.Media = mediaMeta
	}

	return waMsg
}

func (s *Session) extractAndSaveMedia(msgID string, msg *waE2E.Message) *models.WAMedia {
	var mimetype, filename string
	hasMedia := false

	switch {
	case msg.GetImageMessage() != nil:
		hasMedia = true
		mimetype = msg.GetImageMessage().GetMimetype()
	case msg.GetVideoMessage() != nil:
		hasMedia = true
		mimetype = msg.GetVideoMessage().GetMimetype()
	case msg.GetAudioMessage() != nil:
		hasMedia = true
		mimetype = msg.GetAudioMessage().GetMimetype()
	case msg.GetDocumentMessage() != nil:
		hasMedia = true
		mimetype = msg.GetDocumentMessage().GetMimetype()
		filename = msg.GetDocumentMessage().GetFileName()
	case msg.GetStickerMessage() != nil:
		hasMedia = true
		mimetype = msg.GetStickerMessage().GetMimetype()
	}

	if !hasMedia {
		return nil
	}

	meta := &models.WAMedia{
		Mimetype: mimetype,
		Filename: filename,
	}

	if !s.cfg.DownloadMedia {
		return meta
	}

	cli, err := s.requireClient()
	if err != nil {
		return meta
	}

	data, err := cli.DownloadAny(context.Background(), msg)
	if err != nil || len(data) == 0 {
		return meta
	}

	ext := ".bin"
	if filename != "" && filepath.Ext(filename) != "" {
		ext = filepath.Ext(filename)
	} else if exts, _ := mime.ExtensionsByType(mimetype); len(exts) > 0 {
		ext = exts[0]
	}

	safeName := fmt.Sprintf("%s%s", msgID, ext)
	dir := filepath.Join(s.cfg.MediaDir, s.Name)
	if err := os.MkdirAll(dir, 0755); err == nil {
		fullPath := filepath.Join(dir, safeName)
		if err := os.WriteFile(fullPath, data, 0644); err == nil {
			meta.URL = fmt.Sprintf("%s/api/files/%s/%s", s.cfg.BaseURL, s.Name, safeName)
			meta.Size = int64(len(data))
			if meta.Filename == "" {
				meta.Filename = safeName
			}
		}
	}

	return meta
}

func (s *Session) handleReceipt(evt *events.Receipt) {
	ack := 1
	switch evt.Type {
	case types.ReceiptTypeDelivered:
		ack = 2
	case types.ReceiptTypeRead, types.ReceiptTypeReadSelf:
		ack = 3
	case types.ReceiptTypePlayed, types.ReceiptTypePlayedSelf:
		ack = 4
	}
	chatID := FormatWAHAChatID(evt.Chat)
	for _, rawID := range evt.MessageIDs {
		fullID := FormatMessageID(true, chatID, rawID)
		if s.store != nil {
			_ = s.store.UpdateMessageAck(s.Name, fullID, ack, ackName(ack))
		}
		s.emitEvent(models.EventMessageAck, map[string]any{
			"id":        fullID,
			"from":      chatID,
			"fromMe":    true,
			"ack":       ack,
			"ackName":   ackName(ack),
			"timestamp": evt.Timestamp.Unix(),
		})
	}
}

func unwrapMessage(m *waE2E.Message) *waE2E.Message {
	if m == nil {
		return nil
	}
	if d := m.GetDeviceSentMessage(); d != nil && d.GetMessage() != nil {
		m = d.GetMessage()
	}
	if e := m.GetEphemeralMessage(); e != nil && e.GetMessage() != nil {
		m = e.GetMessage()
	}
	if v := m.GetViewOnceMessage(); v != nil && v.GetMessage() != nil {
		m = v.GetMessage()
	}
	if v2 := m.GetViewOnceMessageV2(); v2 != nil && v2.GetMessage() != nil {
		m = v2.GetMessage()
	}
	if doc := m.GetDocumentWithCaptionMessage(); doc != nil && doc.GetMessage() != nil {
		m = doc.GetMessage()
	}
	return m
}

func extractBodyText(m *waE2E.Message) string {
	if m == nil {
		return ""
	}
	if m.GetConversation() != "" {
		return m.GetConversation()
	}
	if ext := m.GetExtendedTextMessage(); ext != nil {
		return ext.GetText()
	}
	if img := m.GetImageMessage(); img != nil {
		return img.GetCaption()
	}
	if vid := m.GetVideoMessage(); vid != nil {
		return vid.GetCaption()
	}
	if doc := m.GetDocumentMessage(); doc != nil {
		return doc.GetCaption()
	}
	if poll := m.GetPollCreationMessage(); poll != nil {
		return poll.GetName()
	}
	if poll3 := m.GetPollCreationMessageV3(); poll3 != nil {
		return poll3.GetName()
	}
	return ""
}

func extractContextInfo(m *waE2E.Message) *waE2E.ContextInfo {
	if m == nil {
		return nil
	}
	switch {
	case m.GetExtendedTextMessage() != nil:
		return m.GetExtendedTextMessage().GetContextInfo()
	case m.GetImageMessage() != nil:
		return m.GetImageMessage().GetContextInfo()
	case m.GetVideoMessage() != nil:
		return m.GetVideoMessage().GetContextInfo()
	case m.GetDocumentMessage() != nil:
		return m.GetDocumentMessage().GetContextInfo()
	case m.GetAudioMessage() != nil:
		return m.GetAudioMessage().GetContextInfo()
	}
	return nil
}

func presenceLabel(online bool) string {
	if online {
		return "online"
	}
	return "offline"
}

func formatParticipantList(jids []types.JID) []map[string]string {
	out := make([]map[string]string, 0, len(jids))
	for _, j := range jids {
		out = append(out, map[string]string{"id": FormatWAHAChatID(j)})
	}
	return out
}

// GetQRBase64 returns WAHA Base64File representation of the QR code.
func (s *Session) GetQRBase64() (*models.Base64File, error) {
	pngBytes, err := s.GetQRPNG()
	if err != nil {
		return nil, err
	}
	return &models.Base64File{
		Mimetype: "image/png",
		Data:     base64.StdEncoding.EncodeToString(pngBytes),
	}, nil
}
