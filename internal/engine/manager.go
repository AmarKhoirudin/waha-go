package engine

import (
	"context"
	"fmt"
	"log"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/AmarKhoirudin/waha-go/internal/config"
	"github.com/AmarKhoirudin/waha-go/internal/models"
	"github.com/AmarKhoirudin/waha-go/internal/store"
	"github.com/AmarKhoirudin/waha-go/internal/webhook"
	"github.com/AmarKhoirudin/waha-go/internal/ws"
)

var validSessionName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type Manager struct {
	cfg      *config.Config
	store    *store.AppStore
	hooks    *webhook.Dispatcher
	wsHub    *ws.Hub
	mu       sync.RWMutex
	sessions map[string]*Session
}

func NewManager(cfg *config.Config, st *store.AppStore, hooks *webhook.Dispatcher, wsHub *ws.Hub) *Manager {
	return &Manager{
		cfg:      cfg,
		store:    st,
		hooks:    hooks,
		wsHub:    wsHub,
		sessions: make(map[string]*Session),
	}
}

// Boot restores saved sessions from SQLite and starts sessions listed in WHATSAPP_START_SESSION.
func (m *Manager) Boot() {
	if m.store != nil {
		saved, err := m.store.ListSessions()
		if err != nil {
			log.Printf("[manager] load saved sessions: %v", err)
		} else {
			for _, item := range saved {
				sess := newSession(item.Name, item.Config, m.cfg, m.store, m.hooks, m.wsHub)
				m.mu.Lock()
				m.sessions[item.Name] = sess
				m.mu.Unlock()
				if item.AutoStart && m.cfg.RestartAllOnBoot {
					go func(s *Session) {
						if err := s.Start(); err != nil {
							log.Printf("[manager] auto-start %q failed: %v", s.Name, err)
						}
					}(sess)
				}
			}
		}
	}

	// Also auto-create & start sessions specified in WHATSAPP_START_SESSION
	for _, name := range m.cfg.StartSessions {
		if !validSessionName.MatchString(name) {
			continue
		}
		if _, err := m.Get(name); err != nil {
			startTrue := true
			if _, err := m.Create(models.SessionCreateRequest{
				Name:  name,
				Start: &startTrue,
			}); err != nil {
				log.Printf("[manager] start env session %q: %v", name, err)
			}
		} else {
			_ = m.Start(name)
		}
	}
}

// Shutdown cleanly stops all running sessions.
func (m *Manager) Shutdown() {
	m.mu.RLock()
	list := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		list = append(list, s)
	}
	m.mu.RUnlock()

	for _, s := range list {
		s.Stop()
	}
}

func (m *Manager) List(includeAll bool) []models.SessionInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]models.SessionInfo, 0, len(m.sessions))
	for _, s := range m.sessions {
		info := s.Info()
		if !includeAll && info.Status == models.SessionStatusStopped {
			continue
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func (m *Manager) Get(name string) (*Session, error) {
	if name == "" {
		name = "default"
	}
	m.mu.RLock()
	s, ok := m.sessions[name]
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("session %q not found", name)
	}
	return s, nil
}

func (m *Manager) Create(req models.SessionCreateRequest) (models.SessionInfo, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "default"
	}
	if !validSessionName.MatchString(name) {
		return models.SessionInfo{}, fmt.Errorf("invalid session name %q (allowed: a-z, A-Z, 0-9, -, _)", name)
	}

	shouldStart := true
	if req.Start != nil {
		shouldStart = *req.Start
	}

	m.mu.Lock()
	if _, exists := m.sessions[name]; exists {
		m.mu.Unlock()
		return models.SessionInfo{}, fmt.Errorf("session %q already exists", name)
	}
	sess := newSession(name, req.Config, m.cfg, m.store, m.hooks, m.wsHub)
	m.sessions[name] = sess
	m.mu.Unlock()

	if m.store != nil {
		_ = m.store.SaveSession(name, req.Config, shouldStart)
	}

	if shouldStart {
		if err := sess.Start(); err != nil {
			return sess.Info(), err
		}
	}
	return sess.Info(), nil
}

func (m *Manager) Update(name string, cfg *models.SessionConfig) (models.SessionInfo, error) {
	sess, err := m.Get(name)
	if err != nil {
		return models.SessionInfo{}, err
	}
	sess.UpdateConfig(cfg)
	if m.store != nil {
		_ = m.store.SaveSession(sess.Name, cfg, sess.Status() != models.SessionStatusStopped)
	}
	return sess.Info(), nil
}

func (m *Manager) Start(name string) error {
	sess, err := m.Get(name)
	if err != nil {
		// WAHA convenience: starting a non-existent session creates it if using legacy /api/sessions/start
		return err
	}
	if m.store != nil {
		_ = m.store.SetSessionAutoStart(sess.Name, true)
	}
	return sess.Start()
}

func (m *Manager) EnsureAndStart(name string, cfg *models.SessionConfig) (models.SessionInfo, error) {
	if name == "" {
		name = "default"
	}
	sess, err := m.Get(name)
	if err != nil {
		startTrue := true
		return m.Create(models.SessionCreateRequest{
			Name:   name,
			Start:  &startTrue,
			Config: cfg,
		})
	}
	if cfg != nil {
		sess.UpdateConfig(cfg)
		if m.store != nil {
			_ = m.store.SaveSession(sess.Name, cfg, true)
		}
	}
	if err := sess.Start(); err != nil {
		return sess.Info(), err
	}
	return sess.Info(), nil
}

func (m *Manager) Stop(name string) (models.SessionInfo, error) {
	sess, err := m.Get(name)
	if err != nil {
		return models.SessionInfo{}, err
	}
	sess.Stop()
	if m.store != nil {
		_ = m.store.SetSessionAutoStart(sess.Name, false)
	}
	return sess.Info(), nil
}

func (m *Manager) Restart(name string) (models.SessionInfo, error) {
	sess, err := m.Get(name)
	if err != nil {
		return models.SessionInfo{}, err
	}
	if err := sess.Restart(); err != nil {
		return sess.Info(), err
	}
	return sess.Info(), nil
}

func (m *Manager) Logout(ctx context.Context, name string) (models.SessionInfo, error) {
	sess, err := m.Get(name)
	if err != nil {
		return models.SessionInfo{}, err
	}
	if err := sess.Logout(ctx); err != nil {
		return sess.Info(), err
	}
	if m.store != nil {
		_ = m.store.SetSessionAutoStart(sess.Name, false)
	}
	return sess.Info(), nil
}

func (m *Manager) Delete(ctx context.Context, name string) error {
	sess, err := m.Get(name)
	if err != nil {
		return err
	}
	_ = sess.Logout(ctx)
	_ = os.RemoveAll(m.cfg.MediaDir + "/" + sess.Name)

	m.mu.Lock()
	delete(m.sessions, sess.Name)
	m.mu.Unlock()

	if m.store != nil {
		_ = m.store.DeleteSession(sess.Name)
	}
	return nil
}

func (m *Manager) Store() *store.AppStore {
	return m.store
}

func (m *Manager) WSHub() *ws.Hub {
	return m.wsHub
}
