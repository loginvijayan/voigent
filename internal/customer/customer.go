// Package customer is the caller memory: who called, in which language, and
// what they told us. Keyed by (business, phone number).
package customer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/voigent/voigent/internal/i18n"
)

// Profile is what the agent remembers about a caller.
type Profile struct {
	BusinessID string    `json:"business_id"`
	Phone      string    `json:"phone"`
	Name       string    `json:"name,omitempty"`     // the caller
	Patients   []string  `json:"patients,omitempty"` // people the caller books for (self, family)
	Language   i18n.Lang `json:"language,omitempty"`
	Notes      []string  `json:"notes,omitempty"`
	// WhatsApp consent captured on the call (DPDP); no messages are sent without it.
	WhatsAppOptIn   bool      `json:"whatsapp_opt_in"`
	WhatsAppOptInAt time.Time `json:"whatsapp_opt_in_at,omitempty"`
	// Separate consent for marketing templates (post-visit review request, S1).
	MarketingOptIn bool      `json:"marketing_opt_in"`
	Calls          int       `json:"calls"`
	FirstSeen      time.Time `json:"first_seen"`
	LastSeen       time.Time `json:"last_seen"`
}

// Store persists profiles. Implementations must be safe for concurrent use.
type Store interface {
	Get(ctx context.Context, businessID, phone string) (Profile, bool, error)
	Save(ctx context.Context, p Profile) error
}

// MemStore is an in-memory Store for development and tests.
type MemStore struct {
	mu sync.RWMutex
	m  map[string]Profile
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{m: map[string]Profile{}} }

func (s *MemStore) Get(_ context.Context, businessID, phone string) (Profile, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.m[businessID+"|"+phone]
	return p, ok, nil
}

func (s *MemStore) Save(_ context.Context, p Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[p.BusinessID+"|"+p.Phone] = p
	return nil
}

// IsAnonymous reports a withheld or unusable caller ID. Such callers must
// not share a profile or see each other's bookings.
func IsAnonymous(phone string) bool {
	p := strings.ToLower(strings.TrimSpace(phone))
	switch p {
	case "", "anonymous", "unknown", "private", "restricted", "unavailable", "withheld", "+266696687", "+7378742833", "+2562533":
		return true
	}
	digits := 0
	for _, r := range p {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits == 0 // a value with no digits at all isn't a phone number
}

// AnonymousKey returns a unique per-conversation key for a withheld caller.
func AnonymousKey() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "anon:" + hex.EncodeToString(b)
}

// Touch loads the caller's profile (creating it on first contact) and records the call.
func Touch(ctx context.Context, s Store, businessID, phone string, now time.Time) (Profile, error) {
	p, ok, err := s.Get(ctx, businessID, phone)
	if err != nil {
		return Profile{}, err
	}
	if !ok {
		p = Profile{BusinessID: businessID, Phone: phone, FirstSeen: now}
	}
	p.Calls++
	p.LastSeen = now
	return p, s.Save(ctx, p)
}
