package notifier

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/securefile"
)

const (
	PushChannelTypeBark     = "bark"
	PushChannelTypeFeishu   = "feishu"
	PushChannelTypeDingTalk = "dingtalk"
	PushChannelTypeTelegram = "telegram"
	PushChannelTypeDiscord  = "discord"
	PushChannelTypeSlack    = "slack"
	PushChannelTypeWebhook  = "webhook"

	PushChannelSourceStore = "store"
	PushChannelSourceEnv   = "env"

	ClickModeAuto = "auto"
	ClickModeApp  = "app"
	ClickModeWeb  = "web"
	ClickModeNone = "none"

	maxStoredPushChannels = 32
)

var (
	// ErrChannelNotFound indicates the requested external push channel ID does not exist.
	ErrChannelNotFound = errors.New("push channel not found")
	// ErrReadOnlyEnvChannel indicates an attempt to mutate or delete a read-only .env channel.
	ErrReadOnlyEnvChannel = errors.New("environment-configured push channel is read-only")
	// ErrInvalidChannel indicates a validation failure on channel fields or URLs.
	ErrInvalidChannel = errors.New("invalid push channel")
)

var canonicalPushEventOrder = []string{
	"action",
	"proceed",
	"complete",
	"stall",
	"quota",
	"cockpit",
}

// PushChannel represents one configured external push destination (persisted in store or derived from .env).
type PushChannel struct {
	ID            string   `json:"id"`
	Type          string   `json:"type"` // "bark" | "feishu" | "dingtalk" | "telegram" | "discord" | "slack" | "webhook"
	Name          string   `json:"name"`
	Enabled       bool     `json:"enabled"`
	Source        string   `json:"source"` // "store" | "env"
	Lang          string   `json:"lang,omitempty"`
	Events        []string `json:"events,omitempty"`
	URL           string   `json:"url,omitempty"`
	Secret        string   `json:"secret,omitempty"`
	BotToken      string   `json:"bot_token,omitempty"`
	ChatID        string   `json:"chat_id,omitempty"`
	EncryptionKey string   `json:"encryption_key,omitempty"`
	Group         string   `json:"group,omitempty"`
	IconURL       string   `json:"icon_url,omitempty"`
	AutoRecall    *bool    `json:"auto_recall,omitempty"`
	ClickMode     string   `json:"click_mode,omitempty"` // "auto" | "app" | "web" | "none"
	WebBaseURL    string   `json:"web_base_url,omitempty"`
}

// EffectiveAutoRecall reports whether Bark approval auto-recall is enabled (defaults to true for Bark).
func (c PushChannel) EffectiveAutoRecall() bool {
	if c.Type != PushChannelTypeBark {
		return false
	}
	if c.AutoRecall == nil {
		return true
	}
	return *c.AutoRecall
}

// EffectiveClickMode returns the normalized click mode (defaulting to "auto").
func (c PushChannel) EffectiveClickMode() string {
	switch strings.ToLower(strings.TrimSpace(c.ClickMode)) {
	case ClickModeApp:
		return ClickModeApp
	case ClickModeWeb:
		return ClickModeWeb
	case ClickModeNone:
		return ClickModeNone
	default:
		return ClickModeAuto
	}
}

// MaskedPushChannel is the secret-free public view returned by all push channel REST endpoints.
// Plaintext url, secret, bot_token, and encryption_key are NEVER included.
type MaskedPushChannel struct {
	ID               string   `json:"id"`
	Type             string   `json:"type"`
	Name             string   `json:"name"`
	Enabled          bool     `json:"enabled"`
	Source           string   `json:"source"`
	Lang             string   `json:"lang"`
	Events           []string `json:"events"`
	URLMasked        string   `json:"url_masked"`
	HasURL           bool     `json:"has_url"`
	HasSecret        bool     `json:"has_secret"`
	HasBotToken      bool     `json:"has_bot_token"`
	ChatID           string   `json:"chat_id"`
	HasEncryptionKey bool     `json:"has_encryption_key"`
	Group            string   `json:"group"`
	IconURL          string   `json:"icon_url"`
	AutoRecall       bool     `json:"auto_recall"`
	ClickMode        string   `json:"click_mode"`
	WebBaseURL       string   `json:"web_base_url"`
}

// Mask returns a MaskedPushChannel view with all credentials stripped and URL tokens redacted.
func (c PushChannel) Mask() MaskedPushChannel {
	events := make([]string, len(c.Events))
	copy(events, c.Events)
	return MaskedPushChannel{
		ID:               c.ID,
		Type:             c.Type,
		Name:             c.Name,
		Enabled:          c.Enabled,
		Source:           c.Source,
		Lang:             c.Lang,
		Events:           events,
		URLMasked:        MaskChannelURL(c.Type, c.URL),
		HasURL:           strings.TrimSpace(c.URL) != "",
		HasSecret:        strings.TrimSpace(c.Secret) != "",
		HasBotToken:      strings.TrimSpace(c.BotToken) != "",
		ChatID:           strings.TrimSpace(c.ChatID),
		HasEncryptionKey: strings.TrimSpace(c.EncryptionKey) != "",
		Group:            c.Group,
		IconURL:          c.IconURL,
		AutoRecall:       c.EffectiveAutoRecall(),
		ClickMode:        c.EffectiveClickMode(),
		WebBaseURL:       c.WebBaseURL,
	}
}

// PushChannelInput is the request payload accepted by POST/PUT /api/v1/push/channels and draft test endpoints.
type PushChannelInput struct {
	ID                 string   `json:"id,omitempty"`
	Type               string   `json:"type"`
	Name               string   `json:"name"`
	Enabled            *bool    `json:"enabled,omitempty"`
	Lang               string   `json:"lang,omitempty"`
	Events             []string `json:"events,omitempty"`
	URL                string   `json:"url,omitempty"`
	Secret             string   `json:"secret,omitempty"`
	ClearSecret        bool     `json:"clear_secret,omitempty"`
	BotToken           string   `json:"bot_token,omitempty"`
	ClearBotToken      bool     `json:"clear_bot_token,omitempty"`
	ChatID             string   `json:"chat_id,omitempty"`
	EncryptionKey      string   `json:"encryption_key,omitempty"`
	ClearEncryptionKey bool     `json:"clear_encryption_key,omitempty"`
	Group              string   `json:"group,omitempty"`
	IconURL            string   `json:"icon_url,omitempty"`
	AutoRecall         *bool    `json:"auto_recall,omitempty"`
	ClickMode          string   `json:"click_mode,omitempty"`
	WebBaseURL         string   `json:"web_base_url,omitempty"`
}

// WebhookChannelStore persists user-configured external push channels atomically with 0600 permissions
// and merges read-only channels configured via environment variables (whose enabled/disabled toggle
// state can be persisted separately without altering env credentials or config).
type WebhookChannelStore struct {
	mu           sync.RWMutex
	filePath     string
	channels     []PushChannel
	envDisabled  map[string]bool
	urlValidator func(string) error
	envProvider  func() []config.EnvPushChannel
}

type envChannelToggleState struct {
	DisabledIDs []string `json:"disabled_ids"`
}

// NewWebhookChannelStore creates a store backed by filePath (or in-memory when filePath == "").
func NewWebhookChannelStore(filePath string) (*WebhookChannelStore, error) {
	s := &WebhookChannelStore{
		filePath:     strings.TrimSpace(filePath),
		channels:     make([]PushChannel, 0),
		envDisabled:  make(map[string]bool),
		urlValidator: func(u string) error { return ValidateWebhookURL(u, nil) },
		envProvider:  config.GetEnvPushChannels,
	}
	if s.filePath != "" {
		if err := s.load(); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("load push channels store %s: %w", s.filePath, err)
		}
		if err := securefile.Restrict(s.filePath); err != nil && !os.IsNotExist(err) {
			slog.Warn("[WebhookStore] failed to enforce private permissions", "path", s.filePath, "err", err)
		}
		if envPath := s.envStatePath(); envPath != "" {
			if err := s.loadEnvState(); err != nil && !os.IsNotExist(err) {
				slog.Warn("[WebhookStore] failed to load env channel toggle state; defaulting enabled", "path", envPath, "err", err)
			}
			if err := securefile.Restrict(envPath); err != nil && !os.IsNotExist(err) {
				slog.Warn("[WebhookStore] failed to enforce private permissions", "path", envPath, "err", err)
			}
		}
	}
	return s, nil
}

// SetURLValidator sets the SSRF-aware URL validation hook applied when creating/updating channels.
func (s *WebhookChannelStore) SetURLValidator(fn func(string) error) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if fn != nil {
		s.urlValidator = fn
	} else {
		s.urlValidator = func(u string) error { return ValidateWebhookURL(u, nil) }
	}
	s.mu.Unlock()
}

// ListAll returns all channels (merged env channels + stored channels) with full secrets for internal dispatch.
func (s *WebhookChannelStore) ListAll() []PushChannel {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	envFn := s.envProvider
	var disabledEnv map[string]bool
	if len(s.envDisabled) > 0 {
		disabledEnv = make(map[string]bool, len(s.envDisabled))
		for k, v := range s.envDisabled {
			if v {
				disabledEnv[k] = true
			}
		}
	}
	stored := make([]PushChannel, len(s.channels))
	for i, ch := range s.channels {
		stored[i] = clonePushChannel(ch)
	}
	s.mu.RUnlock()

	envChannels := loadEnvChannels(envFn)
	for i := range envChannels {
		if disabledEnv[envChannels[i].ID] {
			envChannels[i].Enabled = false
		}
	}
	out := make([]PushChannel, 0, len(envChannels)+len(stored))
	out = append(out, envChannels...)
	out = append(out, stored...)
	return out
}

// ListMasked returns secret-masked views of all channels for API responses.
func (s *WebhookChannelStore) ListMasked() []MaskedPushChannel {
	all := s.ListAll()
	out := make([]MaskedPushChannel, 0, len(all))
	for _, ch := range all {
		out = append(out, ch.Mask())
	}
	return out
}

// ListEnabled returns all enabled channels (env + store).
func (s *WebhookChannelStore) ListEnabled() []PushChannel {
	all := s.ListAll()
	out := make([]PushChannel, 0, len(all))
	for _, ch := range all {
		if ch.Enabled {
			out = append(out, ch)
		}
	}
	return out
}

// HasEnabledChannels reports whether at least one external push channel is enabled
// without cloning stored channels or scanning env vars when a stored channel is active.
func (s *WebhookChannelStore) HasEnabledChannels() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	for i := range s.channels {
		if s.channels[i].Enabled {
			s.mu.RUnlock()
			return true
		}
	}
	envFn := s.envProvider
	var disabledEnv map[string]bool
	if len(s.envDisabled) > 0 {
		disabledEnv = make(map[string]bool, len(s.envDisabled))
		for k, v := range s.envDisabled {
			if v {
				disabledEnv[k] = true
			}
		}
	}
	s.mu.RUnlock()

	if envFn == nil {
		return false
	}
	for _, sp := range envFn() {
		if !disabledEnv[sp.ID] {
			return true
		}
	}
	return false
}

// HasEnabledChannelMatching reports whether any enabled stored or env push channel satisfies pred
// without cloning stored channels on the hot dispatch path.
func (s *WebhookChannelStore) HasEnabledChannelMatching(pred func(PushChannel) bool) bool {
	if s == nil || pred == nil {
		return false
	}
	s.mu.RLock()
	for i := range s.channels {
		if s.channels[i].Enabled && pred(s.channels[i]) {
			s.mu.RUnlock()
			return true
		}
	}
	envFn := s.envProvider
	var disabledEnv map[string]bool
	if len(s.envDisabled) > 0 {
		disabledEnv = make(map[string]bool, len(s.envDisabled))
		for k, v := range s.envDisabled {
			if v {
				disabledEnv[k] = true
			}
		}
	}
	s.mu.RUnlock()

	if envFn == nil {
		return false
	}
	for _, ch := range loadEnvChannels(envFn) {
		if !disabledEnv[ch.ID] && ch.Enabled && pred(ch) {
			return true
		}
	}
	return false
}

// Get looks up a channel by ID across both stored and env channels.
func (s *WebhookChannelStore) Get(id string) (PushChannel, bool) {
	id = strings.TrimSpace(id)
	if s == nil || id == "" {
		return PushChannel{}, false
	}
	for _, ch := range s.ListAll() {
		if ch.ID == id {
			return ch, true
		}
	}
	return PushChannel{}, false
}

// Create validates, persists, and returns a new stored push channel (masked).
func (s *WebhookChannelStore) Create(input PushChannelInput) (MaskedPushChannel, error) {
	if s == nil {
		return MaskedPushChannel{}, fmt.Errorf("%w: store is nil", ErrInvalidChannel)
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	ch, err := s.normalizeAndValidate(PushChannel{
		ID:            "ch-" + randomChannelHex(8),
		Type:          input.Type,
		Name:          input.Name,
		Enabled:       enabled,
		Source:        PushChannelSourceStore,
		Lang:          input.Lang,
		Events:        input.Events,
		URL:           input.URL,
		Secret:        input.Secret,
		BotToken:      input.BotToken,
		ChatID:        input.ChatID,
		EncryptionKey: input.EncryptionKey,
		Group:         input.Group,
		IconURL:       input.IconURL,
		AutoRecall:    input.AutoRecall,
		ClickMode:     input.ClickMode,
		WebBaseURL:    input.WebBaseURL,
	}, false)
	if err != nil {
		return MaskedPushChannel{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.channels) >= maxStoredPushChannels {
		return MaskedPushChannel{}, fmt.Errorf("%w: maximum of %d push channels reached", ErrInvalidChannel, maxStoredPushChannels)
	}
	s.channels = append(s.channels, ch)
	if err := s.saveLocked(); err != nil {
		s.channels = s.channels[:len(s.channels)-1]
		return MaskedPushChannel{}, err
	}
	return ch.Mask(), nil
}

// Update modifies an existing stored push channel while preserving blank secret fields
// unless explicit clear_* flags are set. For env channels, allows toggle-only enable/disable
// updates (persisted in a private sibling state file) while rejecting any config/credential mutations.
func (s *WebhookChannelStore) Update(id string, input PushChannelInput) (MaskedPushChannel, error) {
	id = strings.TrimSpace(id)
	if s == nil || id == "" {
		return MaskedPushChannel{}, ErrChannelNotFound
	}
	s.mu.RLock()
	envFn := s.envProvider
	s.mu.RUnlock()
	for _, envCh := range loadEnvChannels(envFn) {
		if envCh.ID == id {
			if !isToggleOnlyInput(input) {
				return MaskedPushChannel{}, ErrReadOnlyEnvChannel
			}
			return s.setEnvChannelEnabled(envCh, *input.Enabled)
		}
	}

	s.mu.Lock()
	idx := -1
	for i := range s.channels {
		if s.channels[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return MaskedPushChannel{}, ErrChannelNotFound
	}
	existing := clonePushChannel(s.channels[idx])
	validator := s.urlValidator
	s.mu.Unlock()

	merged := mergeChannelInput(existing, input)
	validated, err := validateChannelWith(merged, validator, false)
	if err != nil {
		return MaskedPushChannel{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Re-locate in case slice changed while unlocked.
	idx = -1
	for i := range s.channels {
		if s.channels[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return MaskedPushChannel{}, ErrChannelNotFound
	}
	prev := s.channels[idx]
	s.channels[idx] = validated
	if err := s.saveLocked(); err != nil {
		s.channels[idx] = prev
		return MaskedPushChannel{}, err
	}
	return validated.Mask(), nil
}

// Delete removes a stored push channel by ID. Rejects deleting env channels.
func (s *WebhookChannelStore) Delete(id string) error {
	id = strings.TrimSpace(id)
	if s == nil || id == "" {
		return ErrChannelNotFound
	}
	s.mu.RLock()
	envFn := s.envProvider
	s.mu.RUnlock()
	for _, envCh := range loadEnvChannels(envFn) {
		if envCh.ID == id {
			return ErrReadOnlyEnvChannel
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.channels {
		if s.channels[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrChannelNotFound
	}
	prev := append([]PushChannel(nil), s.channels...)
	s.channels = append(s.channels[:idx], s.channels[idx+1:]...)
	if err := s.saveLocked(); err != nil {
		s.channels = prev
		return err
	}
	return nil
}

// ResolveDraft builds a validated PushChannel from a draft test payload.
// When input.ID references an existing stored channel, blank secret fields inherit from that channel
// ONLY when both channel type and destination URL are unchanged.
// Read-only environment channels cannot be overridden through draft testing; use /{id}/test instead.
func (s *WebhookChannelStore) ResolveDraft(input PushChannelInput) (PushChannel, error) {
	var base PushChannel
	if id := strings.TrimSpace(input.ID); id != "" {
		existing, ok := s.Get(id)
		if !ok {
			return PushChannel{}, ErrChannelNotFound
		}
		if existing.Source == PushChannelSourceEnv {
			return PushChannel{}, ErrReadOnlyEnvChannel
		}
		base = mergeChannelInput(existing, input)
	} else {
		enabled := true
		if input.Enabled != nil {
			enabled = *input.Enabled
		}
		base = PushChannel{
			ID:            "draft-test",
			Type:          input.Type,
			Name:          input.Name,
			Enabled:       enabled,
			Source:        PushChannelSourceStore,
			Lang:          input.Lang,
			Events:        input.Events,
			URL:           input.URL,
			Secret:        input.Secret,
			BotToken:      input.BotToken,
			ChatID:        input.ChatID,
			EncryptionKey: input.EncryptionKey,
			Group:         input.Group,
			IconURL:       input.IconURL,
			AutoRecall:    input.AutoRecall,
			ClickMode:     input.ClickMode,
			WebBaseURL:    input.WebBaseURL,
		}
	}
	return s.normalizeAndValidate(base, true)
}

func isToggleOnlyInput(in PushChannelInput) bool {
	return in.Enabled != nil &&
		strings.TrimSpace(in.Type) == "" &&
		strings.TrimSpace(in.Name) == "" &&
		strings.TrimSpace(in.Lang) == "" &&
		in.Events == nil &&
		strings.TrimSpace(in.URL) == "" &&
		strings.TrimSpace(in.Secret) == "" &&
		!in.ClearSecret &&
		strings.TrimSpace(in.BotToken) == "" &&
		!in.ClearBotToken &&
		strings.TrimSpace(in.ChatID) == "" &&
		strings.TrimSpace(in.EncryptionKey) == "" &&
		!in.ClearEncryptionKey &&
		strings.TrimSpace(in.Group) == "" &&
		strings.TrimSpace(in.IconURL) == "" &&
		in.AutoRecall == nil &&
		strings.TrimSpace(in.ClickMode) == "" &&
		strings.TrimSpace(in.WebBaseURL) == ""
}

func mergeChannelInput(existing PushChannel, input PushChannelInput) PushChannel {
	out := clonePushChannel(existing)
	if isToggleOnlyInput(input) {
		out.Enabled = *input.Enabled
		return out
	}

	prevType := strings.ToLower(strings.TrimSpace(existing.Type))
	nextType := prevType
	if trimmedType := strings.ToLower(strings.TrimSpace(input.Type)); trimmedType != "" {
		nextType = trimmedType
		out.Type = trimmedType
	}
	typeChanged := nextType != prevType

	if strings.TrimSpace(input.Name) != "" {
		out.Name = input.Name
	}
	if input.Enabled != nil {
		out.Enabled = *input.Enabled
	}
	out.Lang = input.Lang
	if input.Events != nil {
		out.Events = append([]string(nil), input.Events...)
	}

	// Never carry over stored URLs or credentials across provider type changes, and never
	// carry over stored secrets/tokens/keys when the destination URL changes.
	incomingURL := strings.TrimSpace(input.URL)
	urlChanged := incomingURL != "" && incomingURL != strings.TrimSpace(existing.URL)

	if typeChanged {
		out.URL = incomingURL
		out.Secret = strings.TrimSpace(input.Secret)
		if input.ClearSecret {
			out.Secret = ""
		}
		out.BotToken = strings.TrimSpace(input.BotToken)
		if input.ClearBotToken {
			out.BotToken = ""
		}
		out.ChatID = strings.TrimSpace(input.ChatID)
		out.EncryptionKey = strings.TrimSpace(input.EncryptionKey)
		if input.ClearEncryptionKey {
			out.EncryptionKey = ""
		}
		out.Group = input.Group
		out.IconURL = input.IconURL
		if input.AutoRecall != nil {
			v := *input.AutoRecall
			out.AutoRecall = &v
		} else {
			out.AutoRecall = nil
		}
		if strings.TrimSpace(input.ClickMode) != "" {
			out.ClickMode = input.ClickMode
		} else {
			out.ClickMode = ClickModeAuto
		}
		out.WebBaseURL = input.WebBaseURL
		return out
	}

	// Same provider type: preserve existing URL/secrets when incoming field is blank,
	// unless destination URL changed or clear_* is explicitly requested.
	if incomingURL != "" {
		out.URL = incomingURL
	}
	if input.ClearSecret {
		out.Secret = ""
	} else if strings.TrimSpace(input.Secret) != "" {
		out.Secret = input.Secret
	} else if urlChanged {
		out.Secret = ""
	}
	if input.ClearBotToken {
		out.BotToken = ""
	} else if strings.TrimSpace(input.BotToken) != "" {
		out.BotToken = input.BotToken
	} else if urlChanged {
		out.BotToken = ""
	}
	if strings.TrimSpace(input.ChatID) != "" || nextType != PushChannelTypeTelegram {
		out.ChatID = input.ChatID
	}
	if input.ClearEncryptionKey {
		out.EncryptionKey = ""
	} else if strings.TrimSpace(input.EncryptionKey) != "" {
		out.EncryptionKey = input.EncryptionKey
	} else if urlChanged {
		out.EncryptionKey = ""
	}
	out.Group = input.Group
	out.IconURL = input.IconURL
	if input.AutoRecall != nil {
		v := *input.AutoRecall
		out.AutoRecall = &v
	}
	if strings.TrimSpace(input.ClickMode) != "" {
		out.ClickMode = input.ClickMode
	}
	out.WebBaseURL = input.WebBaseURL
	return out
}

func (s *WebhookChannelStore) normalizeAndValidate(ch PushChannel, allowDefaultName bool) (PushChannel, error) {
	s.mu.RLock()
	validator := s.urlValidator
	s.mu.RUnlock()
	return validateChannelWith(ch, validator, allowDefaultName)
}

func validateChannelWith(ch PushChannel, urlValidator func(string) error, allowDefaultName bool) (PushChannel, error) {
	ch.Type = strings.ToLower(strings.TrimSpace(ch.Type))
	switch ch.Type {
	case PushChannelTypeBark, PushChannelTypeFeishu, PushChannelTypeDingTalk, PushChannelTypeTelegram, PushChannelTypeDiscord, PushChannelTypeSlack, PushChannelTypeWebhook:
	default:
		return PushChannel{}, fmt.Errorf("%w: unsupported channel type %q", ErrInvalidChannel, ch.Type)
	}

	ch.Name = strings.TrimSpace(ch.Name)
	if ch.Name == "" {
		if allowDefaultName {
			ch.Name = defaultChannelNameForType(ch.Type)
		} else {
			return PushChannel{}, fmt.Errorf("%w: channel name is required", ErrInvalidChannel)
		}
	}
	if len([]rune(ch.Name)) > 64 {
		ch.Name = string([]rune(ch.Name)[:64])
	}

	if ch.Source == "" {
		ch.Source = PushChannelSourceStore
	}

	rawLang := strings.TrimSpace(ch.Lang)
	if rawLang == "" {
		ch.Lang = ""
	} else {
		normLang := i18n.NormalizeLang(rawLang)
		if normLang == "" {
			return PushChannel{}, fmt.Errorf("%w: unsupported language %q", ErrInvalidChannel, rawLang)
		}
		ch.Lang = normLang
	}

	normEvents, err := normalizePushEvents(ch.Events)
	if err != nil {
		return PushChannel{}, err
	}
	ch.Events = normEvents

	ch.URL = strings.TrimSpace(ch.URL)
	ch.Secret = strings.TrimSpace(ch.Secret)
	ch.BotToken = strings.TrimSpace(ch.BotToken)
	ch.ChatID = strings.TrimSpace(ch.ChatID)
	ch.EncryptionKey = strings.TrimSpace(ch.EncryptionKey)
	ch.Group = strings.TrimSpace(ch.Group)
	ch.IconURL = strings.TrimSpace(ch.IconURL)
	ch.WebBaseURL = strings.TrimRight(strings.TrimSpace(ch.WebBaseURL), "/")

	if ch.ClickMode != "" {
		switch strings.ToLower(strings.TrimSpace(ch.ClickMode)) {
		case ClickModeAuto, ClickModeApp, ClickModeWeb, ClickModeNone:
			ch.ClickMode = strings.ToLower(strings.TrimSpace(ch.ClickMode))
		default:
			return PushChannel{}, fmt.Errorf("%w: unsupported click_mode %q", ErrInvalidChannel, ch.ClickMode)
		}
	} else {
		ch.ClickMode = ClickModeAuto
	}

	if ch.WebBaseURL != "" {
		if err := validateDisplayHTTPURL(ch.WebBaseURL, "web_base_url"); err != nil {
			return PushChannel{}, err
		}
	}
	if ch.IconURL != "" {
		if err := validateDisplayHTTPURL(ch.IconURL, "icon_url"); err != nil {
			return PushChannel{}, err
		}
	}

	if urlValidator == nil {
		urlValidator = func(u string) error { return ValidateWebhookURL(u, nil) }
	}

	switch ch.Type {
	case PushChannelTypeBark:
		if ch.Group == "" {
			ch.Group = "Antigravity"
		}
		if ch.AutoRecall == nil {
			t := true
			ch.AutoRecall = &t
		}
		if ch.EncryptionKey != "" && len(ch.EncryptionKey) != 32 {
			return PushChannel{}, fmt.Errorf("%w: bark encryption_key must be exactly 32 ASCII bytes (AES-256-GCM)", ErrInvalidChannel)
		}
		endpoints, parseErr := parseBarkEndpoints(ch.URL, ch.Secret)
		if parseErr != nil {
			return PushChannel{}, fmt.Errorf("%w: %v", ErrInvalidChannel, parseErr)
		}
		for _, ep := range endpoints {
			if err := urlValidator(ep.EndpointURL); err != nil {
				return PushChannel{}, fmt.Errorf("%w: %v", ErrInvalidChannel, err)
			}
		}

	case PushChannelTypeFeishu, PushChannelTypeDingTalk, PushChannelTypeDiscord, PushChannelTypeSlack, PushChannelTypeWebhook:
		if ch.URL == "" {
			return PushChannel{}, fmt.Errorf("%w: webhook url is required", ErrInvalidChannel)
		}
		if err := urlValidator(ch.URL); err != nil {
			return PushChannel{}, fmt.Errorf("%w: %v", ErrInvalidChannel, err)
		}

	case PushChannelTypeTelegram:
		if ch.BotToken == "" {
			return PushChannel{}, fmt.Errorf("%w: telegram bot_token is required", ErrInvalidChannel)
		}
		if strings.ContainsAny(ch.BotToken, " \t\r\n/?#") {
			return PushChannel{}, fmt.Errorf("%w: invalid telegram bot_token format", ErrInvalidChannel)
		}
		if ch.ChatID == "" {
			return PushChannel{}, fmt.Errorf("%w: telegram chat_id is required", ErrInvalidChannel)
		}
		if ch.URL != "" {
			if err := validateTelegramAPIBaseURL(ch.URL, urlValidator); err != nil {
				return PushChannel{}, fmt.Errorf("%w: %v", ErrInvalidChannel, err)
			}
		}
	}

	return ch, nil
}

func validateTelegramAPIBaseURL(raw string, urlValidator func(string) error) error {
	trimmed := strings.TrimSpace(raw)
	if strings.ContainsAny(trimmed, "?#") {
		return fmt.Errorf("telegram custom api base url must not contain query parameters or fragments")
	}
	if u, err := url.Parse(trimmed); err != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("telegram custom api base url must not contain query parameters or fragments")
	}
	if urlValidator != nil {
		return urlValidator(trimmed)
	}
	return nil
}

func validateDisplayHTTPURL(raw, field string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return fmt.Errorf("%w: invalid %s", ErrInvalidChannel, field)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%w: %s must use http or https", ErrInvalidChannel, field)
	}
	if u.User != nil {
		return fmt.Errorf("%w: %s must not embed credentials", ErrInvalidChannel, field)
	}
	return nil
}

func normalizePushEvents(events []string) ([]string, error) {
	if len(events) == 0 {
		return nil, nil
	}
	allowed := make(map[string]bool, len(canonicalPushEventOrder))
	for _, ev := range canonicalPushEventOrder {
		allowed[ev] = true
	}
	seen := make(map[string]bool, len(events))
	for _, raw := range events {
		ev := strings.ToLower(strings.TrimSpace(raw))
		if ev == "" {
			continue
		}
		if !allowed[ev] {
			return nil, fmt.Errorf("%w: unsupported event filter %q", ErrInvalidChannel, raw)
		}
		seen[ev] = true
	}
	if len(seen) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(seen))
	for _, ev := range canonicalPushEventOrder {
		if seen[ev] {
			out = append(out, ev)
		}
	}
	return out, nil
}

func defaultChannelNameForType(chType string) string {
	switch chType {
	case PushChannelTypeBark:
		return "Bark"
	case PushChannelTypeFeishu:
		return "Feishu"
	case PushChannelTypeDingTalk:
		return "DingTalk"
	case PushChannelTypeTelegram:
		return "Telegram"
	case PushChannelTypeDiscord:
		return "Discord"
	case PushChannelTypeSlack:
		return "Slack"
	default:
		return "Webhook"
	}
}

// loadEnvChannels converts Multigravity-scoped env push channel specs (MGY_* / MULTIGRAVITY_*
// process env vars or legacy unprefixed keys declared explicitly inside Multigravity's .env)
// into read-only PushChannel records. Ambient unprefixed host shell variables are filtered out
// upstream in config.GetEnvPushChannels so unrelated host services are never auto-enabled.
func loadEnvChannels(envFn func() []config.EnvPushChannel) []PushChannel {
	if envFn == nil {
		return nil
	}
	specs := envFn()
	if len(specs) == 0 {
		return nil
	}
	out := make([]PushChannel, 0, len(specs))
	for _, sp := range specs {
		var recall *bool
		if sp.AutoRecall != nil {
			v := *sp.AutoRecall
			recall = &v
		} else if sp.Type == PushChannelTypeBark {
			v := true
			recall = &v
		}
		out = append(out, PushChannel{
			ID:            sp.ID,
			Type:          sp.Type,
			Name:          sp.Name,
			Enabled:       true,
			Source:        PushChannelSourceEnv,
			URL:           sp.URL,
			Secret:        sp.Secret,
			BotToken:      sp.BotToken,
			ChatID:        sp.ChatID,
			EncryptionKey: sp.EncryptionKey,
			Group:         sp.Group,
			IconURL:       sp.IconURL,
			AutoRecall:    recall,
			ClickMode:     ClickModeAuto,
			WebBaseURL:    sp.WebBaseURL,
		})
	}
	return out
}

func clonePushChannel(ch PushChannel) PushChannel {
	cp := ch
	if len(ch.Events) > 0 {
		cp.Events = append([]string(nil), ch.Events...)
	}
	if ch.AutoRecall != nil {
		v := *ch.AutoRecall
		cp.AutoRecall = &v
	}
	return cp
}

// MaskChannelURL produces a display-safe masked summary of a push channel URL,
// ensuring embedded device keys, webhook tokens, userinfo, and query secrets are never exposed.
func MaskChannelURL(chType, rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	if chType == PushChannelTypeBark && !strings.Contains(rawURL, "://") {
		parts := splitCommaNonEmpty(rawURL)
		if len(parts) == 0 {
			return ""
		}
		first := "https://api.day.app/" + maskSecretSegment(parts[0])
		if len(parts) > 1 {
			return fmt.Sprintf("%s (+%d)", first, len(parts)-1)
		}
		return first
	}
	// Handle comma-separated Bark full URLs gracefully.
	if chType == PushChannelTypeBark && strings.Contains(rawURL, ",") {
		parts := splitCommaNonEmpty(rawURL)
		if len(parts) > 1 && strings.Contains(parts[1], "://") {
			return fmt.Sprintf("%s (+%d)", MaskChannelURL(chType, parts[0]), len(parts)-1)
		}
	}

	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return maskSecretSegment(rawURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	base := scheme + "://" + u.Host

	cleanPath := strings.TrimRight(u.Path, "/")
	if cleanPath != "" {
		segs := strings.Split(cleanPath, "/")
		switch chType {
		case PushChannelTypeTelegram:
			for i := range segs {
				if strings.HasPrefix(strings.ToLower(segs[i]), "bot") && len(segs[i]) > 3 {
					segs[i] = "bot***"
				}
			}
		case PushChannelTypeDiscord:
			// Standard Discord webhook: /api[/vN]/webhooks/<id>/<token>[/slack|/github]
			// Always mask the token segment after /webhooks/<id>/, falling back to the last segment.
			maskedToken := false
			for i := 0; i < len(segs); i++ {
				if strings.EqualFold(segs[i], "webhooks") && i+2 < len(segs) && segs[i+2] != "" {
					segs[i+2] = maskSecretSegment(segs[i+2])
					maskedToken = true
					break
				}
			}
			if !maskedToken {
				lastIdx := len(segs) - 1
				if lastIdx >= 0 && segs[lastIdx] != "" {
					segs[lastIdx] = maskSecretSegment(segs[lastIdx])
				}
			}
		case PushChannelTypeSlack:
			// Standard Slack Incoming Webhook: /services/<T_ID>/<B_ID>/<token>
			// Mask every secret segment after /services/, falling back to the last segment.
			maskedService := false
			for i := 0; i < len(segs); i++ {
				if strings.EqualFold(segs[i], "services") && i+1 < len(segs) {
					for j := i + 1; j < len(segs); j++ {
						if segs[j] != "" {
							segs[j] = maskSecretSegment(segs[j])
							maskedService = true
						}
					}
					break
				}
			}
			if !maskedService {
				lastIdx := len(segs) - 1
				if lastIdx >= 0 && segs[lastIdx] != "" {
					segs[lastIdx] = maskSecretSegment(segs[lastIdx])
				}
			}
		default:
			lastIdx := len(segs) - 1
			if lastIdx >= 0 && segs[lastIdx] != "" {
				if !(chType == PushChannelTypeDingTalk && segs[lastIdx] == "send") && segs[lastIdx] != "push" {
					if chType == PushChannelTypeBark && strings.Contains(segs[lastIdx], ",") {
						keys := splitCommaNonEmpty(segs[lastIdx])
						if len(keys) > 0 {
							segs[lastIdx] = maskSecretSegment(keys[0])
							if len(keys) > 1 {
								segs[lastIdx] += fmt.Sprintf(" (+%d)", len(keys)-1)
							}
						}
					} else {
						segs[lastIdx] = maskSecretSegment(segs[lastIdx])
					}
				}
			}
		}
		base += strings.Join(segs, "/")
	}

	if u.RawQuery != "" {
		q := u.Query()
		if len(q) > 0 {
			keys := make([]string, 0, len(q))
			for k := range q {
				keys = append(keys, k)
			}
			// Sort keys for deterministic masked display.
			for i := 0; i < len(keys); i++ {
				for j := i + 1; j < len(keys); j++ {
					if keys[j] < keys[i] {
						keys[i], keys[j] = keys[j], keys[i]
					}
				}
			}
			pairs := make([]string, 0, len(keys))
			for _, k := range keys {
				pairs = append(pairs, k+"=***")
			}
			base += "?" + strings.Join(pairs, "&")
		}
	}
	return base
}

func maskSecretSegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= 12 {
		return "***"
	}
	return string(runes[:4]) + "***" + string(runes[len(runes)-4:])
}

func splitCommaNonEmpty(s string) []string {
	raw := strings.Split(s, ",")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func randomChannelHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func (s *WebhookChannelStore) load() error {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	var list []PushChannel
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.channels = make([]PushChannel, 0, len(list))
	for _, ch := range list {
		if strings.TrimSpace(ch.ID) == "" || strings.TrimSpace(ch.Type) == "" {
			continue
		}
		ch.Source = PushChannelSourceStore
		s.channels = append(s.channels, ch)
	}
	return nil
}

func (s *WebhookChannelStore) saveLocked() error {
	if s.filePath == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.channels, "", "  ")
	if err != nil {
		return err
	}
	return securefile.WriteFileAtomic(s.filePath, data)
}

func (s *WebhookChannelStore) envStatePath() string {
	if s == nil || s.filePath == "" {
		return ""
	}
	if strings.HasSuffix(strings.ToLower(s.filePath), ".json") {
		return s.filePath[:len(s.filePath)-len(".json")] + "_env_state.json"
	}
	return s.filePath + ".env_state.json"
}

func (s *WebhookChannelStore) setEnvChannelEnabled(envCh PushChannel, enabled bool) (MaskedPushChannel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.envDisabled == nil {
		s.envDisabled = make(map[string]bool)
	}
	prevDisabled := s.envDisabled[envCh.ID]
	if enabled {
		delete(s.envDisabled, envCh.ID)
	} else {
		s.envDisabled[envCh.ID] = true
	}
	if err := s.saveEnvStateLocked(); err != nil {
		if prevDisabled {
			s.envDisabled[envCh.ID] = true
		} else {
			delete(s.envDisabled, envCh.ID)
		}
		return MaskedPushChannel{}, err
	}
	envCh.Enabled = enabled
	return envCh.Mask(), nil
}

func (s *WebhookChannelStore) loadEnvState() error {
	envPath := s.envStatePath()
	if envPath == "" {
		return nil
	}
	data, err := os.ReadFile(envPath)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	var st envChannelToggleState
	if err := json.Unmarshal(data, &st); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.envDisabled = make(map[string]bool, len(st.DisabledIDs))
	for _, rawID := range st.DisabledIDs {
		if id := strings.TrimSpace(rawID); id != "" {
			s.envDisabled[id] = true
		}
	}
	return nil
}

func (s *WebhookChannelStore) saveEnvStateLocked() error {
	envPath := s.envStatePath()
	if envPath == "" {
		return nil
	}
	disabledIDs := make([]string, 0, len(s.envDisabled))
	for id, disabled := range s.envDisabled {
		if disabled && strings.TrimSpace(id) != "" {
			disabledIDs = append(disabledIDs, id)
		}
	}
	sort.Strings(disabledIDs)
	data, err := json.MarshalIndent(envChannelToggleState{DisabledIDs: disabledIDs}, "", "  ")
	if err != nil {
		return err
	}
	return securefile.WriteFileAtomic(envPath, data)
}
