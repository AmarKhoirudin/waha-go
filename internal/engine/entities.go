package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/models"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// --- Chats ---

func (s *Session) ListChats(limit, offset int) ([]models.ChatSummary, error) {
	if s.store == nil {
		return []models.ChatSummary{}, nil
	}
	return s.store.ListChats(s.Name, limit, offset)
}

func (s *Session) ListChatMessages(chatID string, limit, offset int) ([]models.WAMessage, error) {
	jid, err := ParseChatID(chatID)
	if err != nil {
		return nil, err
	}
	if s.store == nil {
		return []models.WAMessage{}, nil
	}
	return s.store.ListMessages(s.Name, FormatWAHAChatID(jid), limit, offset)
}

func (s *Session) GetChatMessage(messageID string) (*models.WAMessage, error) {
	if s.store == nil {
		return nil, fmt.Errorf("store unavailable")
	}
	msg, _, err := s.store.GetMessage(s.Name, messageID)
	return msg, err
}

func (s *Session) DeleteChat(ctx context.Context, chatID string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	_ = cli.SendAppState(ctx, appstate.BuildDeleteChat(jid, time.Now(), nil, false))
	if s.store != nil {
		return s.store.DeleteChat(s.Name, FormatWAHAChatID(jid))
	}
	return nil
}

func (s *Session) ClearChatMessages(chatID string) error {
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	if s.store != nil {
		return s.store.ClearChatMessages(s.Name, FormatWAHAChatID(jid))
	}
	return nil
}

func (s *Session) ArchiveChat(ctx context.Context, chatID string, archive bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	if err := cli.SendAppState(ctx, appstate.BuildArchive(jid, archive, time.Now(), nil)); err != nil {
		return err
	}
	if s.store != nil {
		_ = s.store.SetChatFlags(s.Name, FormatWAHAChatID(jid), nil, &archive, nil)
	}
	return nil
}

func (s *Session) PinChat(ctx context.Context, chatID string, pin bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	if err := cli.SendAppState(ctx, appstate.BuildPin(jid, pin)); err != nil {
		return err
	}
	if s.store != nil {
		_ = s.store.SetChatFlags(s.Name, FormatWAHAChatID(jid), nil, nil, &pin)
	}
	return nil
}

func (s *Session) MarkChatUnread(ctx context.Context, chatID string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	if err := cli.SendAppState(ctx, appstate.BuildMarkChatAsRead(jid, false, time.Now(), nil)); err != nil {
		return err
	}
	if s.store != nil {
		one := 1
		_ = s.store.SetChatFlags(s.Name, FormatWAHAChatID(jid), &one, nil, nil)
	}
	return nil
}

func (s *Session) MuteChat(ctx context.Context, chatID string, duration time.Duration) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	mute := duration > 0
	return cli.SendAppState(ctx, appstate.BuildMute(jid, mute, duration))
}

// --- Contacts ---

func (s *Session) GetAllContacts(ctx context.Context) ([]models.ContactInfo, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	contacts, err := cli.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.ContactInfo, 0, len(contacts))
	for jid, info := range contacts {
		out = append(out, models.ContactInfo{
			ID:          FormatWAHAChatID(jid),
			Number:      jid.User,
			Name:        info.FullName,
			PushName:    info.PushName,
			ShortName:   info.FirstName,
			IsMyContact: info.FullName != "",
			IsGroup:     jid.Server == types.GroupServer,
		})
	}
	return out, nil
}

func (s *Session) GetContact(ctx context.Context, contactID string) (*models.ContactInfo, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(contactID)
	if err != nil {
		return nil, err
	}
	info, err := cli.Store.Contacts.GetContact(ctx, jid)
	if err != nil {
		return nil, err
	}
	return &models.ContactInfo{
		ID:          FormatWAHAChatID(jid),
		Number:      jid.User,
		Name:        info.FullName,
		PushName:    info.PushName,
		ShortName:   info.FirstName,
		IsMyContact: info.Found,
		IsGroup:     jid.Server == types.GroupServer,
	}, nil
}

func (s *Session) CheckNumberExists(ctx context.Context, phone string) (*models.ContactCheckResult, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	digits := cleanPhone(phone)
	if digits == "" {
		return nil, fmt.Errorf("invalid phone number")
	}
	resps, err := cli.IsOnWhatsApp(ctx, []string{"+" + digits})
	if err != nil {
		return nil, err
	}
	if len(resps) == 0 || !resps[0].IsIn {
		return &models.ContactCheckResult{NumberExists: false}, nil
	}
	return &models.ContactCheckResult{
		NumberExists: true,
		ChatID:       FormatWAHAChatID(resps[0].JID),
	}, nil
}

func (s *Session) GetContactAbout(ctx context.Context, contactID string) (string, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return "", err
	}
	jid, err := ParseChatID(contactID)
	if err != nil {
		return "", err
	}
	infoMap, err := cli.GetUserInfo(ctx, []types.JID{jid})
	if err != nil {
		return "", err
	}
	if u, ok := infoMap[jid]; ok {
		return u.Status, nil
	}
	return "", nil
}

func (s *Session) GetProfilePictureURL(ctx context.Context, chatID string, preview bool) (string, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return "", err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return "", err
	}
	pic, err := cli.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{
		Preview: preview,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "404") || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return "", nil
		}
		return "", err
	}
	if pic == nil {
		return "", nil
	}
	return pic.URL, nil
}

func (s *Session) SetContactBlocked(ctx context.Context, contactID string, block bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(contactID)
	if err != nil {
		return err
	}
	action := events.BlocklistChangeActionUnblock
	if block {
		action = events.BlocklistChangeActionBlock
	}
	_, err = cli.UpdateBlocklist(ctx, jid, action, "")
	return err
}

// --- Groups ---

func mapGroupInfo(g *types.GroupInfo) models.GroupInfoResponse {
	parts := make([]models.GroupParticipantInfo, 0, len(g.Participants))
	for _, p := range g.Participants {
		role := "participant"
		if p.IsSuperAdmin {
			role = "superadmin"
		} else if p.IsAdmin {
			role = "admin"
		}
		parts = append(parts, models.GroupParticipantInfo{
			ID:           FormatWAHAChatID(p.JID),
			Role:         role,
			IsAdmin:      p.IsAdmin,
			IsSuperAdmin: p.IsSuperAdmin,
		})
	}
	return models.GroupInfoResponse{
		ID:           FormatWAHAChatID(g.JID),
		Subject:      g.Name,
		Description:  g.Topic,
		Owner:        FormatWAHAChatID(g.OwnerJID),
		CreatedAt:    g.GroupCreated.Unix(),
		Announce:     g.IsAnnounce,
		Locked:       g.IsLocked,
		Participants: parts,
	}
}

func (s *Session) GetGroups(ctx context.Context) ([]models.GroupInfoResponse, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	groups, err := cli.GetJoinedGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.GroupInfoResponse, 0, len(groups))
	for _, g := range groups {
		out = append(out, mapGroupInfo(g))
	}
	return out, nil
}

func (s *Session) GetGroup(ctx context.Context, groupID string) (*models.GroupInfoResponse, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return nil, err
	}
	g, err := cli.GetGroupInfo(ctx, jid)
	if err != nil {
		return nil, err
	}
	res := mapGroupInfo(g)
	return &res, nil
}

func (s *Session) CreateGroup(ctx context.Context, req models.GroupCreateRequest) (*models.GroupInfoResponse, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jids := make([]types.JID, 0, len(req.Participants))
	for _, p := range req.Participants {
		j, err := ParseChatID(p.ID)
		if err != nil {
			return nil, err
		}
		jids = append(jids, j)
	}
	g, err := cli.CreateGroup(ctx, whatsmeow.ReqCreateGroup{
		Name:         req.Name,
		Participants: jids,
	})
	if err != nil {
		return nil, err
	}
	res := mapGroupInfo(g)
	return &res, nil
}

func (s *Session) LeaveGroup(ctx context.Context, groupID string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return err
	}
	return cli.LeaveGroup(ctx, jid)
}

func (s *Session) SetGroupSubject(ctx context.Context, groupID, subject string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return err
	}
	return cli.SetGroupName(ctx, jid, subject)
}

func (s *Session) SetGroupDescription(ctx context.Context, groupID, description string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return err
	}
	return cli.SetGroupTopic(ctx, jid, "", "", description)
}

func (s *Session) GetGroupInviteCode(ctx context.Context, groupID string, reset bool) (string, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return "", err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return "", err
	}
	return cli.GetGroupInviteLink(ctx, jid, reset)
}

func (s *Session) JoinGroupWithCode(ctx context.Context, code string) (string, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return "", err
	}
	code = strings.TrimPrefix(strings.TrimSpace(code), "https://chat.whatsapp.com/")
	jid, err := cli.JoinGroupWithLink(ctx, code)
	if err != nil {
		return "", err
	}
	return FormatWAHAChatID(jid), nil
}

func (s *Session) UpdateGroupParticipants(ctx context.Context, groupID string, req models.GroupParticipantsRequest, action whatsmeow.ParticipantChange) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return err
	}
	jids := make([]types.JID, 0, len(req.Participants))
	for _, p := range req.Participants {
		pj, err := ParseChatID(p.ID)
		if err != nil {
			return err
		}
		jids = append(jids, pj)
	}
	_, err = cli.UpdateGroupParticipants(ctx, jid, jids, action)
	return err
}

func (s *Session) SetGroupAnnounce(ctx context.Context, groupID string, adminsOnly bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return err
	}
	return cli.SetGroupAnnounce(ctx, jid, adminsOnly)
}

func (s *Session) SetGroupLocked(ctx context.Context, groupID string, adminsOnly bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return err
	}
	return cli.SetGroupLocked(ctx, jid, adminsOnly)
}

func (s *Session) SetGroupPicture(ctx context.Context, groupID string, file *models.RemoteOrBinaryFile) (string, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return "", err
	}
	jid, err := ParseChatID(groupID)
	if err != nil {
		return "", err
	}
	if file == nil {
		return cli.SetGroupPhoto(ctx, jid, nil)
	}
	data, _, _, err := s.loadMediaBytes(ctx, *file)
	if err != nil {
		return "", err
	}
	return cli.SetGroupPhoto(ctx, jid, data)
}

// --- Profile ---

func (s *Session) GetMyProfile(ctx context.Context) (map[string]any, error) {
	if _, err := s.requireWorkingClient(); err != nil {
		return nil, err
	}
	me := s.Me()
	if me == nil {
		return nil, fmt.Errorf("profile unavailable")
	}
	picURL, _ := s.GetProfilePictureURL(ctx, me.ID, false)
	return map[string]any{
		"id":      me.ID,
		"name":    me.PushName,
		"picture": picURL,
	}, nil
}

func (s *Session) SetProfileName(ctx context.Context, name string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	return cli.SendAppState(ctx, appstate.BuildSettingPushName(name))
}

func (s *Session) SetProfileStatus(ctx context.Context, status string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	return cli.SetStatusMessage(ctx, types.SetStatusInput{Text: &status})
}

// --- Presence ---

func (s *Session) SetPresence(ctx context.Context, req models.PresenceRequest) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	switch strings.ToLower(req.Presence) {
	case "online", "available":
		return cli.SendPresence(ctx, types.PresenceAvailable)
	case "offline", "unavailable":
		return cli.SendPresence(ctx, types.PresenceUnavailable)
	case "typing":
		return s.SetChatTyping(ctx, req.ChatID, true, false)
	case "recording":
		return s.SetChatTyping(ctx, req.ChatID, true, true)
	case "paused":
		return s.SetChatTyping(ctx, req.ChatID, false, false)
	default:
		return fmt.Errorf("unsupported presence value %q", req.Presence)
	}
}

func (s *Session) SubscribePresence(ctx context.Context, chatID string) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(chatID)
	if err != nil {
		return err
	}
	return cli.SubscribePresence(ctx, jid)
}

// --- Channels (Newsletters) ---

func mapNewsletter(nl *types.NewsletterMetadata) models.ChannelInfo {
	info := models.ChannelInfo{
		ID:              nl.ID.String(),
		Name:            nl.ThreadMeta.Name.Text,
		Description:     nl.ThreadMeta.Description.Text,
		Invite:          nl.ThreadMeta.InviteCode,
		SubscriberCount: nl.ThreadMeta.SubscriberCount,
		Verified:        nl.ThreadMeta.VerificationState == types.NewsletterVerificationStateVerified,
	}
	if nl.ViewerMeta != nil {
		info.Role = string(nl.ViewerMeta.Role)
	}
	if nl.ThreadMeta.Picture != nil {
		info.Picture = nl.ThreadMeta.Picture.URL
	}
	return info
}

func (s *Session) ListChannels(ctx context.Context) ([]models.ChannelInfo, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	list, err := cli.GetSubscribedNewsletters(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.ChannelInfo, 0, len(list))
	for _, nl := range list {
		out = append(out, mapNewsletter(nl))
	}
	return out, nil
}

func (s *Session) CreateChannel(ctx context.Context, req models.ChannelCreateRequest) (*models.ChannelInfo, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	nl, err := cli.CreateNewsletter(ctx, whatsmeow.CreateNewsletterParams{
		Name:        req.Name,
		Description: req.Description,
	})
	if err != nil {
		return nil, err
	}
	res := mapNewsletter(nl)
	return &res, nil
}

func (s *Session) GetChannel(ctx context.Context, id string) (*models.ChannelInfo, error) {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return nil, err
	}
	jid, err := ParseChatID(id)
	if err != nil {
		return nil, err
	}
	nl, err := cli.GetNewsletterInfo(ctx, jid)
	if err != nil {
		return nil, err
	}
	res := mapNewsletter(nl)
	return &res, nil
}

func (s *Session) FollowChannel(ctx context.Context, id string, follow bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(id)
	if err != nil {
		return err
	}
	if follow {
		return cli.FollowNewsletter(ctx, jid)
	}
	return cli.UnfollowNewsletter(ctx, jid)
}

func (s *Session) MuteChannel(ctx context.Context, id string, mute bool) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(id)
	if err != nil {
		return err
	}
	return cli.NewsletterToggleMute(ctx, jid, mute)
}

// --- Calls ---

func (s *Session) RejectCall(ctx context.Context, req models.CallRejectRequest) error {
	cli, err := s.requireWorkingClient()
	if err != nil {
		return err
	}
	jid, err := ParseChatID(req.From)
	if err != nil {
		return err
	}
	return cli.RejectCall(ctx, jid, req.ID)
}
