package engine

import (
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

// ParseChatID converts WAHA chatId formats (e.g. "628123456@c.us", "628123456", "12345@g.us", "status@broadcast", "123@newsletter", "123@lid")
// into a whatsmeow types.JID.
func ParseChatID(raw string) (types.JID, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return types.EmptyJID, fmt.Errorf("chatId is required")
	}
	if s == "status@broadcast" {
		return types.StatusBroadcastJID, nil
	}
	// Strip leading "+" for phone numbers without domain
	if !strings.Contains(s, "@") {
		digits := cleanPhone(s)
		if digits == "" {
			return types.EmptyJID, fmt.Errorf("invalid chatId: %s", raw)
		}
		return types.NewJID(digits, types.DefaultUserServer), nil
	}

	parts := strings.SplitN(s, "@", 2)
	user, server := parts[0], strings.ToLower(parts[1])
	switch server {
	case "c.us", "s.whatsapp.net":
		user = cleanPhone(user)
		if user == "" {
			return types.EmptyJID, fmt.Errorf("invalid user in chatId: %s", raw)
		}
		return types.NewJID(user, types.DefaultUserServer), nil
	case "g.us":
		return types.NewJID(user, types.GroupServer), nil
	case "broadcast":
		return types.NewJID(user, types.BroadcastServer), nil
	case "newsletter":
		return types.NewJID(user, types.NewsletterServer), nil
	case "lid":
		return types.NewJID(user, types.HiddenUserServer), nil
	default:
		jid, err := types.ParseJID(s)
		if err != nil {
			return types.EmptyJID, fmt.Errorf("invalid chatId %q: %w", raw, err)
		}
		return jid, nil
	}
}

// FormatWAHAChatID formats a whatsmeow JID into WAHA's standard chatId string (e.g. "@c.us" for individual users).
func FormatWAHAChatID(jid types.JID) string {
	if jid.IsEmpty() {
		return ""
	}
	nonAD := jid.ToNonAD()
	switch nonAD.Server {
	case types.DefaultUserServer:
		return nonAD.User + "@c.us"
	default:
		return nonAD.String()
	}
}

// FormatMessageID builds WAHA's composite message ID: "{fromMe}_{chatId}_{rawId}".
func FormatMessageID(fromMe bool, chatID, rawID string) string {
	fm := "false"
	if fromMe {
		fm = "true"
	}
	return fmt.Sprintf("%s_%s_%s", fm, chatID, rawID)
}

// ParseMessageID extracts (fromMe, chatID, rawID) from either a WAHA composite ID or a raw message ID.
func ParseMessageID(id string) (fromMe bool, chatID string, rawID string, isComposite bool) {
	parts := strings.SplitN(id, "_", 3)
	if len(parts) == 3 && (parts[0] == "true" || parts[0] == "false") && strings.Contains(parts[1], "@") {
		return parts[0] == "true", parts[1], parts[2], true
	}
	return false, "", id, false
}

func cleanPhone(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ackName(ack int) string {
	switch ack {
	case -1:
		return "ERROR"
	case 0:
		return "PENDING"
	case 1:
		return "SERVER"
	case 2:
		return "DEVICE"
	case 3:
		return "READ"
	case 4:
		return "PLAYED"
	default:
		return "UNKNOWN"
	}
}
