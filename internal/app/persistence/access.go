package persistence

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

var ErrInvitation = errors.New("an administrator invitation is required to join this server")
var ErrWhitelistFull = errors.New("the server whitelist is full")

const InvitationLifetime = 24 * time.Hour
const maxAccessMembers = 256

// Browser identities are freshly generated on every invitation, unlike stable
// provider IDs. They cannot recover a missing name or reuse an old identity.
const BrowserIDPrefix = "invite:"

type Invitation struct {
	ID       string    `json:"id"`
	Expires  time.Time `json:"expires"`
	Sequence uint64    `json:"sequence,omitempty"` // Older invitations predate all removals (zero).
}

type AccessMember struct {
	ID, Name string
}

type accessDocument struct {
	Members []string          `json:"members"`
	Names   map[string]string `json:"names,omitempty"`
	Invites []Invitation      `json:"invites"`
	// Sequence numbers order issuance and removal even across restarts or clock changes.
	LastIssued     uint64            `json:"lastIssued,omitempty"`
	RemovedThrough map[string]uint64 `json:"removedThrough,omitempty"`
}

func (d accessDocument) activeInvitations(now time.Time) []Invitation {
	return slices.DeleteFunc(slices.Clone(d.Invites), func(invite Invitation) bool { return !now.Before(invite.Expires) })
}

// Prepare a private copy for a single atomic write. A failed update must not
// consume links, change display names or alter a member's removal cutoff.
func (d accessDocument) forUpdate(now time.Time) accessDocument {
	d.Members = slices.Clone(d.Members)
	d.Invites = d.activeInvitations(now)
	d.Names = maps.Clone(d.Names)
	if d.Names == nil {
		d.Names = make(map[string]string)
	}
	d.RemovedThrough = maps.Clone(d.RemovedThrough)
	if d.RemovedThrough == nil {
		d.RemovedThrough = make(map[string]uint64)
	}
	return d
}

// Only invitation hashes are persisted. The usable link is shown once to its admin.
type AccessLibrary struct {
	mu     sync.Mutex
	path   string
	admins []string
	data   accessDocument
	limits *StorageLimits
}

func NewAccessLibrary(dir string, admins []string, limits *StorageLimits) (*AccessLibrary, error) {
	if len(admins) == 0 {
		return nil, errors.New("set TABLETOP_ADMIN_USER_IDS to the account IDs of the server administrators")
	}
	for _, id := range admins {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("administrator IDs must not be empty")
		}
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	library := &AccessLibrary{path: filepath.Join(dir, "access.json"), admins: slices.Clone(admins), limits: limits}
	data, err := os.ReadFile(library.path)
	if err == nil {
		err = json.Unmarshal(data, &library.data)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return library, err
}

func (library *AccessLibrary) IsAdmin(id string) bool { return slices.Contains(library.admins, id) }

func (library *AccessLibrary) Allowed(id string) bool {
	library.mu.Lock()
	defer library.mu.Unlock()
	return library.IsAdmin(id) || slices.Contains(library.data.Members, id)
}

// Member returns a saved whitelist entry, never an administrator identity.
func (library *AccessLibrary) Member(id string) (AccessMember, bool) {
	library.mu.Lock()
	defer library.mu.Unlock()
	if library.IsAdmin(id) || !slices.Contains(library.data.Members, id) {
		return AccessMember{}, false
	}
	return AccessMember{ID: id, Name: library.data.Names[id]}, true
}

func (library *AccessLibrary) Members(admin string) []AccessMember {
	if !library.IsAdmin(admin) {
		return nil
	}
	library.mu.Lock()
	defer library.mu.Unlock()
	members := make([]AccessMember, 0, len(library.data.Members))
	for _, id := range library.data.Members {
		if !library.IsAdmin(id) {
			members = append(members, AccessMember{ID: id, Name: library.data.Names[id]})
		}
	}
	return members
}

func (library *AccessLibrary) RemoveMember(admin, id string) error {
	if !library.IsAdmin(admin) {
		return errors.New("only server administrators can remove members")
	}
	if library.IsAdmin(id) {
		return errors.New("configured administrators cannot be removed")
	}
	library.mu.Lock()
	defer library.mu.Unlock()
	proposed := library.data.forUpdate(time.Now())
	proposed.Members = slices.DeleteFunc(proposed.Members, func(member string) bool { return member == id })
	if len(proposed.Members) == len(library.data.Members) {
		return errors.New("member not found")
	}
	delete(proposed.Names, id)
	// Only a provider account can return under the same ID. Keep other
	// players' links usable without retaining retired browser credentials.
	if !strings.HasPrefix(id, BrowserIDPrefix) {
		proposed.RemovedThrough[id] = proposed.LastIssued
	}
	return library.commit(proposed)
}

func invitationHash(code string) string {
	hash := sha256.Sum256([]byte(code))
	return hex.EncodeToString(hash[:])
}

func (library *AccessLibrary) Admit(id, code string) error {
	return library.AdmitMember(id, "", code)
}

func (library *AccessLibrary) AdmitMember(id, name, code string) error {
	if library.IsAdmin(id) {
		return nil
	}
	library.mu.Lock()
	defer library.mu.Unlock()
	runes := []rune(strings.TrimSpace(name))
	name = string(runes[:min(len(runes), 80)])
	if slices.Contains(library.data.Members, id) {
		if name != "" && name != library.data.Names[id] {
			// Display metadata must never block a returning member's login.
			proposed := library.data.forUpdate(time.Now())
			proposed.Names[id] = name
			_ = library.commit(proposed)
		}
		return nil
	}
	if id == "" || code == "" {
		return ErrInvitation
	}
	proposed := library.data.forUpdate(time.Now())
	hash := invitationHash(code)
	cutoff, removed := proposed.RemovedThrough[id]
	index := slices.IndexFunc(proposed.Invites, func(invite Invitation) bool {
		return invite.ID == hash && (!removed || invite.Sequence > cutoff)
	})
	if index < 0 {
		return ErrInvitation
	}
	// Only a valid, unused link should expose capacity or prompt a retry.
	if len(proposed.Members) >= maxAccessMembers {
		return ErrWhitelistFull
	}
	proposed.Members = append(proposed.Members, id)
	proposed.Invites = slices.Delete(proposed.Invites, index, index+1)
	delete(proposed.RemovedThrough, id)
	if name != "" {
		proposed.Names[id] = name
	}
	err := library.commit(proposed)
	if name != "" && errors.Is(err, ErrStorageLimit) && !strings.HasPrefix(id, BrowserIDPrefix) {
		// A provider can resupply an optional name at the next login. A
		// browser's only name must commit together with its invitation.
		delete(proposed.Names, id)
		return library.commit(proposed)
	}
	return err
}

func (library *AccessLibrary) CreateInvitation(admin string) (string, error) {
	if !library.IsAdmin(admin) {
		return "", errors.New("only server administrators can invite players")
	}
	library.mu.Lock()
	defer library.mu.Unlock()
	if len(library.data.Members) >= maxAccessMembers {
		return "", ErrWhitelistFull
	}
	now := time.Now().UTC()
	proposed := library.data.forUpdate(now)
	if len(proposed.Invites) >= 100 {
		return "", errors.New("there are already 100 pending invitations; revoke one before creating another")
	}
	code := rand.Text()
	proposed.LastIssued++
	proposed.Invites = append(proposed.Invites, Invitation{
		ID: invitationHash(code), Expires: now.Add(InvitationLifetime), Sequence: proposed.LastIssued,
	})
	if err := library.commit(proposed); err != nil {
		return "", err
	}
	return code, nil
}

func (library *AccessLibrary) Invitations(admin string) []Invitation {
	if !library.IsAdmin(admin) {
		return nil
	}
	library.mu.Lock()
	defer library.mu.Unlock()
	return library.data.activeInvitations(time.Now())
}

func (library *AccessLibrary) RevokeInvitation(admin, id string) error {
	if !library.IsAdmin(admin) {
		return errors.New("only server administrators can revoke invitations")
	}
	library.mu.Lock()
	defer library.mu.Unlock()
	proposed := library.data.forUpdate(time.Now())
	proposed.Invites = slices.DeleteFunc(proposed.Invites, func(invite Invitation) bool { return invite.ID == id })
	return library.commit(proposed)
}

func (library *AccessLibrary) commit(data accessDocument) error {
	// Drop temporary cutoffs as soon as no older links remain. Issuance appends
	// and all deletions preserve order, so the first live link is the oldest.
	maps.DeleteFunc(data.RemovedThrough, func(_ string, cutoff uint64) bool {
		return len(data.Invites) == 0 || data.Invites[0].Sequence > cutoff
	})
	library.limits.lock()
	defer library.limits.unlock()
	err := writeJSONFile(library.path, data, library.limits)
	if errors.Is(err, ErrStorageLimit) && len(data.Members) < len(library.data.Members) {
		// Moving a nameless provider ID from members to removedThrough can
		// grow the file by the field wrapper and a uint64. Permit only this
		// bounded revocation overhead, not enrollment or ordinary writes.
		const maxCutoffGrowth = 48
		encoded, marshalErr := json.Marshal(data)
		info, statErr := os.Lstat(library.path)
		if marshalErr == nil && statErr == nil && info.Mode().IsRegular() && int64(len(encoded)+1) <= info.Size()+maxCutoffGrowth {
			err = writeStorageFile(library.path, append(encoded, '\n'), 0600, nil)
		}
	}
	if err != nil {
		return err
	}
	library.data = data
	return nil
}
