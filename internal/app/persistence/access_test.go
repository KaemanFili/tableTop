package persistence

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInvitationsAdmissionReplayExpiryAndPersistence(t *testing.T) {
	root := t.TempDir()
	access, err := NewAccessLibrary(root, []string{"admin"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewAccessLibrary(t.TempDir(), nil, nil); err == nil {
		t.Fatal("server bootstrapped without administrators")
	}
	if err := access.Admit("stranger", ""); !errors.Is(err, ErrInvitation) {
		t.Fatal("uninvited player admitted")
	}
	if err := access.Admit("admin", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := access.CreateInvitation("stranger"); err == nil {
		t.Fatal("non-admin issued an invitation")
	}
	code, err := access.CreateInvitation("admin")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "access.json"))
	if strings.Contains(string(data), code) {
		t.Fatal("usable invitation persisted in plaintext")
	}
	if err := access.Admit("player", code); err != nil {
		t.Fatal(err)
	}
	if err := access.Admit("second-player", code); !errors.Is(err, ErrInvitation) {
		t.Fatal("single-use invitation replayed")
	}
	reloaded, err := NewAccessLibrary(root, []string{"admin"}, nil)
	if err != nil || !reloaded.Allowed("player") || !reloaded.IsAdmin("admin") {
		t.Fatalf("admission did not persist: %v", err)
	}
	if err := reloaded.Admit("player", ""); err != nil {
		t.Fatal("returning member needed another invite")
	}
	code, _ = reloaded.CreateInvitation("admin")
	reloaded.data.Invites[0].Expires = time.Now().Add(-time.Second)
	if err := reloaded.Admit("new-player", code); !errors.Is(err, ErrInvitation) {
		t.Fatal("expired invitation accepted")
	}
	code, _ = reloaded.CreateInvitation("admin")
	if err := reloaded.RevokeInvitation("admin", invitationHash(code)); err != nil {
		t.Fatal(err)
	}
	if err := reloaded.Admit("new-player", code); !errors.Is(err, ErrInvitation) {
		t.Fatal("revoked invitation accepted")
	}
}

func TestAccessMembersLegacyRefreshAndRemoval(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "access.json"), []byte(`{"members":["legacy","promoted"],"invites":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	load := func() *AccessLibrary {
		t.Helper()
		access, err := NewAccessLibrary(root, []string{"admin", "promoted"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return access
	}
	access := load()
	if got := access.Members("admin"); !slices.Equal(got, []AccessMember{{ID: "legacy"}}) {
		t.Fatalf("legacy members: %v", got)
	}
	invite := func() string {
		t.Helper()
		code, err := access.CreateInvitation("admin")
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	code := invite()
	if err := access.AdmitMember("legacy", " Old ", code); err != nil {
		t.Fatal(err)
	}
	if err := access.AdmitMember("new", "Old", code); err != nil {
		t.Fatal(err)
	}
	if err := access.RevokeInvitation("admin", invitationHash(invite())); err != nil {
		t.Fatal(err)
	}
	pending := invite()
	access = load()
	if got := access.Members("promoted"); !slices.Equal(got, []AccessMember{{"legacy", "Old"}, {"new", "Old"}}) {
		t.Fatalf("persisted members: %v", got)
	}
	if access.Members("new") != nil || access.RemoveMember("new", "legacy") == nil || access.RemoveMember("admin", "missing") == nil || access.RemoveMember("admin", "promoted") == nil {
		t.Fatal("unauthorized listing or invalid removal succeeded")
	}
	if err := access.AdmitMember("legacy", strings.Repeat("界", 100), pending); err != nil {
		t.Fatal(err)
	}
	if err := access.Admit("legacy", ""); err != nil {
		t.Fatal(err)
	}
	if err := access.RemoveMember("admin", "new"); err != nil {
		t.Fatal(err)
	}
	access = load()
	if got := access.Members("admin"); !slices.Equal(got, []AccessMember{{"legacy", strings.Repeat("界", 80)}}) {
		t.Fatalf("remaining members: %v", got)
	}
	if _, ok := access.data.Names["new"]; ok || access.Allowed("new") || !errors.Is(access.Admit("new", ""), ErrInvitation) {
		t.Fatal("member or name survived removal")
	}
	if err := access.Admit("new", pending); !errors.Is(err, ErrInvitation) {
		t.Fatal("removed account rejoined with an older invitation")
	}
	if err := access.Admit("other", pending); err != nil {
		t.Fatalf("pending invitation lost for another player: %v", err)
	}
	if len(access.data.RemovedThrough) != 0 {
		t.Fatal("removal cutoff retained after the last older invitation was consumed")
	}
}

func TestInvitationCutoffSurvivesRestartAndReadmission(t *testing.T) {
	root := t.TempDir()
	load := func() *AccessLibrary {
		t.Helper()
		library, err := NewAccessLibrary(root, []string{"admin"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return library
	}
	access := load()
	invite := func() string {
		t.Helper()
		start := time.Now()
		code, err := access.CreateInvitation("admin")
		if err != nil {
			t.Fatal(err)
		}
		links := access.Invitations("admin")
		expires := links[len(links)-1].Expires
		if expires.Before(start.Add(24*time.Hour)) || expires.After(time.Now().Add(24*time.Hour)) {
			t.Fatal("new invitation does not expire after 24 hours")
		}
		return code
	}
	// A pre-upgrade file has neither a sequence nor a last-issued number.
	legacy := `{"members":["alice","bob"],"invites":[{"id":"` + invitationHash("legacy") + `","expires":"` + time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339) + `"}]}`
	if err := os.WriteFile(access.path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	access = load()
	if err := access.RemoveMember("admin", "alice"); err != nil {
		t.Fatal(err)
	}
	middle := invite()
	if err := access.RemoveMember("admin", "bob"); err != nil {
		t.Fatal(err)
	}
	access = load()
	if !errors.Is(access.Admit("alice", "legacy"), ErrInvitation) || !errors.Is(access.Admit("bob", middle), ErrInvitation) {
		t.Fatal("pre-removal links accepted after restart")
	}
	if err := access.Admit("alice", middle); err != nil {
		t.Fatalf("invitation issued between removals should work for Alice: %v", err)
	}
	if _, ok := access.data.RemovedThrough["alice"]; ok {
		t.Fatal("stale cutoff after readmission")
	}
	if err := access.Admit("bob", invite()); err != nil {
		t.Fatalf("new invitation should restore Bob: %v", err)
	}
	if err := access.RemoveMember("admin", "bob"); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(access.Admit("bob", "legacy"), ErrInvitation) {
		t.Fatal("second removal did not cover legacy links")
	}
	if err := access.Admit("carol", "legacy"); err != nil {
		t.Fatalf("unaffected player could not use legacy link: %v", err)
	}
	if len(load().data.RemovedThrough) != 0 {
		t.Fatal("unneeded cutoffs survived restart")
	}
}

func TestFailedMemberChangesPreserveAccessAndNames(t *testing.T) {
	access, err := NewAccessLibrary(t.TempDir(), []string{"admin"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	code, err := access.CreateInvitation("admin")
	if err != nil {
		t.Fatal(err)
	}
	if err := access.AdmitMember("player", "Original", code); err != nil {
		t.Fatal(err)
	}
	pending, err := access.CreateInvitation("admin")
	if err != nil {
		t.Fatal(err)
	}
	access.path = filepath.Join(t.TempDir(), "missing", "access.json")
	if err := access.AdmitMember("player", "Changed", pending); err != nil {
		t.Fatalf("failed refresh blocked login: %v", err)
	}
	if err := access.RemoveMember("admin", "player"); err == nil {
		t.Fatal("removal succeeded without storage")
	}
	if got := access.Members("admin"); !slices.Equal(got, []AccessMember{{"player", "Original"}}) || len(access.Invitations("admin")) != 1 {
		t.Fatalf("failed save changed state: %+v", access.data)
	}
}

func TestConcurrentInvitationOnlyAdmitsOnePlayer(t *testing.T) {
	access, _ := NewAccessLibrary(t.TempDir(), []string{"admin"}, nil)
	code, _ := access.CreateInvitation("admin")
	var workers sync.WaitGroup
	results := make(chan error, 2)
	for _, id := range []string{"first", "second"} {
		workers.Go(func() { results <- access.Admit(id, code) })
	}
	workers.Wait()
	close(results)
	accepted := 0
	for err := range results {
		if err == nil {
			accepted++
		} else if !errors.Is(err, ErrInvitation) {
			t.Fatal(err)
		}
	}
	if accepted != 1 {
		t.Fatalf("one invitation admitted %d players", accepted)
	}
}

func TestRemovalAtQuotaPreservesOtherInvitations(t *testing.T) {
	for _, tc := range []struct {
		name, id   string
		wantCutoff bool
	}{
		{"provider", "oidc:" + strings.Repeat("a", 64), true},
		{"browser", BrowserIDPrefix + strings.Repeat("b", 64), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			limits, _ := NewStorageLimits(root, 4096, 4096)
			load := func() *AccessLibrary {
				t.Helper()
				access, err := NewAccessLibrary(root, []string{"admin"}, limits)
				if err != nil {
					t.Fatal(err)
				}
				return access
			}
			access := load()
			first, err := access.CreateInvitation("admin")
			if err != nil {
				t.Fatal(err)
			}
			if err := access.Admit(tc.id, first); err != nil {
				t.Fatal(err)
			}
			pending, err := access.CreateInvitation("admin")
			if err != nil {
				t.Fatal(err)
			}
			limits.total = storedBytes(t, root)
			if err := access.RemoveMember("admin", tc.id); err != nil {
				t.Fatal(err)
			}
			access = load()
			_, cutoff := access.data.RemovedThrough[tc.id]
			if access.Allowed(tc.id) || cutoff != tc.wantCutoff {
				t.Fatal("incorrect persisted revocation")
			}
			if tc.wantCutoff && !errors.Is(access.Admit(tc.id, pending), ErrInvitation) {
				t.Fatal("provider readmitted by old link")
			}
			if _, err := access.CreateInvitation("admin"); !errors.Is(err, ErrStorageLimit) {
				t.Fatalf("ordinary writes bypassed quota: %v", err)
			}
			if err := access.Admit("other", pending); err != nil {
				t.Fatalf("other player lost invitation: %v", err)
			}
		})
	}
}

func TestAdmissionAtQuotaOmitsOptionalName(t *testing.T) {
	root := t.TempDir()
	limits, _ := NewStorageLimits(root, 4096, 4096)
	access, err := NewAccessLibrary(root, []string{"admin"}, limits)
	if err != nil {
		t.Fatal(err)
	}
	code, err := access.CreateInvitation("admin")
	if err != nil {
		t.Fatal(err)
	}
	limits.total = storedBytes(t, root)
	id := "oidc:" + strings.Repeat("a", 64)
	if err := access.AdmitMember(id, "Display name", code); err != nil {
		t.Fatal(err)
	}
	access, err = NewAccessLibrary(root, []string{"admin"}, limits)
	if err != nil || !slices.Equal(access.Members("admin"), []AccessMember{{ID: id}}) || len(access.Invitations("admin")) != 0 {
		t.Fatal("ID-only admission should persist and consume the invitation")
	}
	limits.total = 4096
	if err := access.AdmitMember(id, "Display name", ""); err != nil || access.Members("admin")[0].Name != "Display name" {
		t.Fatal("display name not restored on next login")
	}
}

func TestFailedAdmissionKeepsInvitationUsable(t *testing.T) {
	root := t.TempDir()
	limits, _ := NewStorageLimits(root, 4096, 4096)
	access, _ := NewAccessLibrary(root, []string{"admin"}, limits)
	code, _ := access.CreateInvitation("admin")
	// A long ID requires more metadata than removing the hashed invitation frees.
	limits.total = storedBytes(t, root)
	id := strings.Repeat("p", 512)
	if err := access.Admit(id, code); !errors.Is(err, ErrStorageLimit) {
		t.Fatalf("expected storage rejection: %v", err)
	}
	if access.Allowed(id) || len(access.Invitations("admin")) != 1 {
		t.Fatal("failed persistence consumed invitation or admitted user")
	}
	limits.total = 4096
	if err := access.Admit(id, code); err != nil {
		t.Fatal(err)
	}
}
