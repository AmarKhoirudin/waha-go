package models

// SessionStatus mirrors WAHA's exact session status enum.
type SessionStatus string

const (
	SessionStatusStopped    SessionStatus = "STOPPED"
	SessionStatusStarting   SessionStatus = "STARTING"
	SessionStatusScanQRCode SessionStatus = "SCAN_QR_CODE"
	SessionStatusWorking    SessionStatus = "WORKING"
	SessionStatusFailed     SessionStatus = "FAILED"
)

// WAHA event names.
const (
	EventSessionStatus      = "session.status"
	EventMessage            = "message"
	EventMessageAny         = "message.any"
	EventMessageAck         = "message.ack"
	EventMessageReaction    = "message.reaction"
	EventMessageRevoked     = "message.revoked"
	EventMessageEdited      = "message.edited"
	EventPresenceUpdate     = "presence.update"
	EventGroupV2Join        = "group.v2.join"
	EventGroupV2Leave       = "group.v2.leave"
	EventGroupV2Update      = "group.v2.update"
	EventGroupV2Participant = "group.v2.participants"
	EventCallReceived       = "call.received"
	EventCallAccepted       = "call.accepted"
	EventCallRejected       = "call.rejected"
	EventPollVote           = "poll.vote"
	EventStateChange        = "state.change"
	EventEngineEvent        = "engine.event"
)

var AllEvents = []string{
	EventSessionStatus,
	EventMessage,
	EventMessageAny,
	EventMessageAck,
	EventMessageReaction,
	EventMessageRevoked,
	EventMessageEdited,
	EventPresenceUpdate,
	EventGroupV2Join,
	EventGroupV2Leave,
	EventGroupV2Update,
	EventGroupV2Participant,
	EventCallReceived,
	EventCallAccepted,
	EventCallRejected,
	EventPollVote,
	EventStateChange,
	EventEngineEvent,
}

// --- Session DTOs ---

type SessionInfo struct {
	Name   string         `json:"name"`
	Status SessionStatus  `json:"status"`
	Config *SessionConfig `json:"config,omitempty"`
	Me     *MeInfo        `json:"me,omitempty"`
	Engine *EngineInfo    `json:"engine,omitempty"`
}

type MeInfo struct {
	ID       string `json:"id"`
	LID      string `json:"lid,omitempty"`
	PushName string `json:"pushName"`
}

type EngineInfo struct {
	Engine string `json:"engine"`
}

type SessionConfig struct {
	Metadata map[string]any  `json:"metadata,omitempty"`
	Proxy    *ProxyConfig    `json:"proxy,omitempty"`
	Debug    bool            `json:"debug,omitempty"`
	Ignore   *IgnoreConfig   `json:"ignore,omitempty"`
	Webhooks []WebhookConfig `json:"webhooks,omitempty"`
	Noweb    *StoreConfig    `json:"noweb,omitempty"`
}

type IgnoreConfig struct {
	Status    bool `json:"status,omitempty"`
	Groups    bool `json:"groups,omitempty"`
	Channels  bool `json:"channels,omitempty"`
	Broadcast bool `json:"broadcast,omitempty"`
}

type StoreConfig struct {
	Store *StoreOptions `json:"store,omitempty"`
}

type StoreOptions struct {
	Enabled  bool `json:"enabled"`
	FullSync bool `json:"fullSync"`
}

type ProxyConfig struct {
	Server   string `json:"server"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type WebhookConfig struct {
	URL           string            `json:"url"`
	Events        []string          `json:"events"`
	HMAC          *HMACConfig       `json:"hmac,omitempty"`
	Retries       *RetriesConfig    `json:"retries,omitempty"`
	CustomHeaders []CustomHeader    `json:"customHeaders,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

type HMACConfig struct {
	Key string `json:"key"`
}

type RetriesConfig struct {
	DelaySeconds int    `json:"delaySeconds,omitempty"`
	Attempts     int    `json:"attempts,omitempty"`
	Policy       string `json:"policy,omitempty"` // linear | exponential | constant
}

type CustomHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type SessionCreateRequest struct {
	Name   string         `json:"name"`
	Start  *bool          `json:"start,omitempty"`
	Config *SessionConfig `json:"config,omitempty"`
}

type SessionUpdateRequest struct {
	Config *SessionConfig `json:"config"`
}

type SessionActionRequest struct {
	Name   string         `json:"name"`
	Config *SessionConfig `json:"config,omitempty"`
}

// --- Auth DTOs ---

type QRCodeValue struct {
	Value string `json:"value"`
}

type Base64File struct {
	Mimetype string `json:"mimetype"`
	Data     string `json:"data"`
}

type RequestCodeRequest struct {
	PhoneNumber string `json:"phoneNumber"`
	Method      string `json:"method,omitempty"`
}

type PairingCodeResponse struct {
	Code string `json:"code"`
}

// --- Media & Messaging DTOs ---

type RemoteOrBinaryFile struct {
	Mimetype string `json:"mimetype,omitempty"`
	Filename string `json:"filename,omitempty"`
	URL      string `json:"url,omitempty"`
	Data     string `json:"data,omitempty"` // base64
}

type SendTextRequest struct {
	Session        string `json:"session"`
	ChatID         string `json:"chatId"`
	Text           string `json:"text"`
	ReplyTo        string `json:"reply_to,omitempty"`
	LinkPreview    *bool  `json:"linkPreview,omitempty"`
	LinkPreviewHQ  bool   `json:"linkPreviewHighQuality,omitempty"`
}

type SendMediaRequest struct {
	Session  string             `json:"session"`
	ChatID   string             `json:"chatId"`
	File     RemoteOrBinaryFile `json:"file"`
	Caption  string             `json:"caption,omitempty"`
	ReplyTo  string             `json:"reply_to,omitempty"`
	AsNote   bool               `json:"asNote,omitempty"`
	Convert  bool               `json:"convert,omitempty"`
}

type SendLocationRequest struct {
	Session   string  `json:"session"`
	ChatID    string  `json:"chatId"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Title     string  `json:"title,omitempty"`
	Address   string  `json:"address,omitempty"`
	ReplyTo   string  `json:"reply_to,omitempty"`
}

type ContactVcard struct {
	FullName     string `json:"fullName"`
	Organization string `json:"organization,omitempty"`
	WhatsappID   string `json:"whatsappId,omitempty"`
	PhoneNumber  string `json:"phoneNumber,omitempty"`
	Vcard        string `json:"vcard,omitempty"`
}

type SendContactVcardRequest struct {
	Session  string         `json:"session"`
	ChatID   string         `json:"chatId"`
	Contacts []ContactVcard `json:"contacts"`
	ReplyTo  string         `json:"reply_to,omitempty"`
}

type PollPayload struct {
	Name            string   `json:"name"`
	Options         []string `json:"options"`
	MultipleAnswers bool     `json:"multipleAnswers,omitempty"`
}

type SendPollRequest struct {
	Session string      `json:"session"`
	ChatID  string      `json:"chatId"`
	Poll    PollPayload `json:"poll"`
	ReplyTo string      `json:"reply_to,omitempty"`
}

type LinkPreviewData struct {
	URL         string              `json:"url"`
	Title       string              `json:"title"`
	Description string              `json:"description,omitempty"`
	Image       *RemoteOrBinaryFile `json:"image,omitempty"`
}

type SendLinkPreviewRequest struct {
	Session               string          `json:"session"`
	ChatID                string          `json:"chatId"`
	Text                  string          `json:"text"`
	Preview               LinkPreviewData `json:"preview"`
	LinkPreviewHighQuality bool           `json:"linkPreviewHighQuality,omitempty"`
	ReplyTo               string          `json:"reply_to,omitempty"`
}

type ForwardMessageRequest struct {
	Session   string `json:"session"`
	ChatID    string `json:"chatId"`
	MessageID string `json:"messageId"`
}

type SendSeenRequest struct {
	Session     string   `json:"session"`
	ChatID      string   `json:"chatId"`
	MessageID   string   `json:"messageId,omitempty"`
	MessageIDs  []string `json:"messageIds,omitempty"`
	Participant string   `json:"participant,omitempty"`
}

type ChatActionRequest struct {
	Session string `json:"session"`
	ChatID  string `json:"chatId"`
}

type ReactionRequest struct {
	Session   string `json:"session"`
	MessageID string `json:"messageId"`
	ChatID    string `json:"chatId,omitempty"`
	Reaction  string `json:"reaction"`
}

type StarRequest struct {
	Session   string `json:"session"`
	ChatID    string `json:"chatId"`
	MessageID string `json:"messageId"`
	Star      bool   `json:"star"`
}

type EditMessageRequest struct {
	Text string `json:"text"`
}

// --- Message Response / Webhook Payload DTOs ---

type WAMedia struct {
	URL      string `json:"url,omitempty"`
	Mimetype string `json:"mimetype,omitempty"`
	Filename string `json:"filename,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

type WALocation struct {
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Description string  `json:"description,omitempty"`
}

type WAMessage struct {
	ID          string      `json:"id"`
	Timestamp   int64       `json:"timestamp"`
	From        string      `json:"from"`
	FromMe      bool        `json:"fromMe"`
	Source      string      `json:"source,omitempty"`
	To          string      `json:"to,omitempty"`
	Participant string      `json:"participant,omitempty"`
	Body        string      `json:"body"`
	HasMedia    bool        `json:"hasMedia"`
	Media       *WAMedia    `json:"media,omitempty"`
	Ack         int         `json:"ack"`
	AckName     string      `json:"ackName"`
	Location    *WALocation `json:"location,omitempty"`
	VCards      []string    `json:"vCards,omitempty"`
	ReplyTo     *ReplyInfo  `json:"replyTo,omitempty"`
	PushName    string      `json:"_notifyName,omitempty"`
	Data        any         `json:"_data,omitempty"`
}

type ReplyInfo struct {
	ID          string `json:"id"`
	Participant string `json:"participant,omitempty"`
	Body        string `json:"body,omitempty"`
}

// --- Webhook Event Envelope ---

type WAHAEnvironment struct {
	Version string  `json:"version"`
	Engine  string  `json:"engine"`
	Tier    string  `json:"tier"`
	Browser *string `json:"browser"`
}

type WAHAWebhookEvent struct {
	ID          string          `json:"id"`
	Timestamp   int64           `json:"timestamp"`
	Event       string          `json:"event"`
	Session     string          `json:"session"`
	Metadata    map[string]any  `json:"metadata,omitempty"`
	Me          *MeInfo         `json:"me,omitempty"`
	Payload     any             `json:"payload"`
	Engine      string          `json:"engine"`
	Environment WAHAEnvironment `json:"environment"`
}

type WebhookDeliveryLog struct {
	ID           string `json:"id"`
	Session      string `json:"session"`
	Event        string `json:"event"`
	URL          string `json:"url"`
	StatusCode   int    `json:"statusCode"`
	Attempt      int    `json:"attempt"`
	Success      bool   `json:"success"`
	Error        string `json:"error,omitempty"`
	DurationMs   int64  `json:"durationMs"`
	Timestamp    int64  `json:"timestamp"`
}

// --- Chats, Contacts, Groups, Profile, Presence, Status, Channels ---

type ChatSummary struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Picture          string     `json:"picture,omitempty"`
	LastMessage      *WAMessage `json:"lastMessage,omitempty"`
	UnreadCount      int        `json:"unreadCount"`
	Archived         bool       `json:"archived"`
	Pinned           bool       `json:"pinned"`
	Timestamp        int64      `json:"timestamp"`
}

type ContactInfo struct {
	ID          string `json:"id"`
	Number      string `json:"number,omitempty"`
	Name        string `json:"name,omitempty"`
	PushName    string `json:"pushname,omitempty"`
	ShortName   string `json:"shortName,omitempty"`
	IsMe        bool   `json:"isMe,omitempty"`
	IsGroup     bool   `json:"isGroup,omitempty"`
	IsMyContact bool   `json:"isMyContact,omitempty"`
	IsBlocked   bool   `json:"isBlocked,omitempty"`
}

type ContactCheckResult struct {
	NumberExists bool   `json:"numberExists"`
	ChatID       string `json:"chatId,omitempty"`
}

type GroupCreateRequest struct {
	Name         string               `json:"name"`
	Participants []GroupParticipantID `json:"participants"`
}

type GroupParticipantID struct {
	ID string `json:"id"`
}

type GroupParticipantsRequest struct {
	Participants []GroupParticipantID `json:"participants"`
}

type GroupSubjectRequest struct {
	Subject string `json:"subject"`
}

type GroupDescriptionRequest struct {
	Description string `json:"description"`
}

type GroupJoinRequest struct {
	Code string `json:"code"`
}

type GroupSecurityRequest struct {
	AdminsOnly bool `json:"adminsOnly"`
}

type GroupInfoResponse struct {
	ID           string                 `json:"id"`
	Subject      string                 `json:"subject"`
	Description  string                 `json:"description,omitempty"`
	Owner        string                 `json:"owner,omitempty"`
	CreatedAt    int64                  `json:"createdAt,omitempty"`
	Announce     bool                   `json:"announce"`
	Locked       bool                   `json:"locked"`
	Participants []GroupParticipantInfo `json:"participants"`
}

type GroupParticipantInfo struct {
	ID           string `json:"id"`
	Role         string `json:"role"` // participant | admin | superadmin
	IsAdmin      bool   `json:"isAdmin"`
	IsSuperAdmin bool   `json:"isSuperAdmin"`
}

type ProfileNameRequest struct {
	Name string `json:"name"`
}

type ProfileStatusRequest struct {
	Status string `json:"status"`
}

type PresenceRequest struct {
	ChatID   string `json:"chatId,omitempty"`
	Presence string `json:"presence"` // offline | online | typing | recording | paused
}

type StatusTextRequest struct {
	Text            string   `json:"text"`
	BackgroundColor string   `json:"backgroundColor,omitempty"`
	Font            int      `json:"font,omitempty"`
	Contacts        []string `json:"contacts,omitempty"`
}

type StatusMediaRequest struct {
	File     RemoteOrBinaryFile `json:"file"`
	Caption  string             `json:"caption,omitempty"`
	Contacts []string           `json:"contacts,omitempty"`
}

type CallRejectRequest struct {
	From string `json:"from"`
	ID   string `json:"id"`
}

type ChannelCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type ChannelInfo struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description,omitempty"`
	Invite          string `json:"invite,omitempty"`
	Role            string `json:"role,omitempty"`
	SubscriberCount int    `json:"subscriberCount,omitempty"`
	Verified        bool   `json:"verified,omitempty"`
	Picture         string `json:"picture,omitempty"`
}

type ServerVersion struct {
	Version string  `json:"version"`
	Engine  string  `json:"engine"`
	Tier    string  `json:"tier"`
	Browser *string `json:"browser"`
}

type ServerStatus struct {
	StartTimestamp int64 `json:"startTimestamp"`
	Uptime         int64 `json:"uptime"`
	Worker         struct {
		ID string `json:"id"`
	} `json:"worker"`
}
