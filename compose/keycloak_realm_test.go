package compose_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// The import is configuration, not generated credentials. Keycloak resolves
// these placeholders from the startup wrapper's mounted secret files.
func TestKeycloakNativeRealmImport(t *testing.T) {
	data, err := os.ReadFile("keycloak-realm.json")
	if err != nil {
		t.Fatal(err)
	}
	var realm struct {
		Realm               string
		Enabled             bool
		SSLRequired         string
		RegistrationAllowed bool
		Clients             []struct {
			ClientID                                                                                                  string `json:"clientId"`
			Secret                                                                                                    string
			PublicClient, StandardFlowEnabled, DirectAccessGrantsEnabled, ImplicitFlowEnabled, ServiceAccountsEnabled bool
			RedirectURIs                                                                                              []string `json:"redirectUris"`
			Attributes                                                                                                map[string]string
		}
		Users []struct {
			ID, Username           string
			Enabled, EmailVerified bool
			ClientRoles            map[string][]string
			Credentials            []struct {
				Type, Value string
				Temporary   bool
			}
		}
		IdentityProviders []struct {
			Alias   string
			Enabled bool
		}
	}
	if err := json.Unmarshal(data, &realm); err != nil {
		t.Fatal(err)
	}
	if realm.Realm != "tabletop" || !realm.Enabled || realm.SSLRequired != "all" || realm.RegistrationAllowed {
		t.Fatal("unexpected realm security settings")
	}
	if len(realm.Clients) != 1 {
		t.Fatal("expected one tabletop client")
	}
	client := realm.Clients[0]
	if client.ClientID != "tabletop" || client.Secret != "${TABLETOP_CLIENT_SECRET}" || client.PublicClient || !client.StandardFlowEnabled || client.DirectAccessGrantsEnabled || client.ImplicitFlowEnabled || client.ServiceAccountsEnabled {
		t.Fatal("expected confidential authorization-code client with mounted-secret placeholder")
	}
	if !slices.Equal(client.RedirectURIs, []string{"${TABLETOP_ORIGIN}/auth/oidc/callback"}) || client.Attributes["post.logout.redirect.uris"] != "${TABLETOP_ORIGIN}/login" || client.Attributes["pkce.code.challenge.method"] != "S256" {
		t.Fatal("redirects must use exact configured origin and PKCE")
	}
	ids := map[string]string{
		"admin":       "10000000-0000-4000-8000-000000000001",
		"player":      "10000000-0000-4000-8000-000000000002",
		"guest":       "10000000-0000-4000-8000-000000000003",
		"idp-manager": "10000000-0000-4000-8000-000000000004",
		"root":        "10000000-0000-4000-8000-000000000005",
	}
	if len(realm.Users) != len(ids) {
		t.Fatal("expected five local accounts")
	}
	for _, user := range realm.Users {
		if want, ok := ids[user.Username]; !ok || user.ID != want || !user.Enabled || !user.EmailVerified {
			t.Fatalf("unexpected local account: %s", user.Username)
		}
		delete(ids, user.Username)
		placeholder := "${TABLETOP_" + strings.ToUpper(strings.ReplaceAll(user.Username, "-", "_")) + "_PASSWORD}"
		if len(user.Credentials) != 1 || user.Credentials[0].Type != "password" || user.Credentials[0].Value != placeholder || user.Credentials[0].Temporary {
			t.Fatalf("password must come from its secret: %s", user.Username)
		}
		roles := user.ClientRoles["realm-management"]
		switch user.Username {
		case "root":
			if !slices.Contains(roles, "realm-admin") {
				t.Fatal("root must manage the realm")
			}
		case "idp-manager":
			if !slices.Contains(roles, "manage-identity-providers") || slices.Contains(roles, "realm-admin") {
				t.Fatal("identity provider manager role changed")
			}
		default:
			if len(roles) != 0 {
				t.Fatalf("unexpected realm administration: %s", user.Username)
			}
		}
	}
	if len(ids) != 0 {
		t.Fatal("missing local accounts")
	}
	aliases := map[string]bool{"google": true, "apple": true, "microsoft": true}
	if len(realm.IdentityProviders) != len(aliases) {
		t.Fatal("missing optional identity providers")
	}
	for _, provider := range realm.IdentityProviders {
		if !aliases[provider.Alias] || provider.Enabled {
			t.Fatal("external providers must start disabled")
		}
		delete(aliases, provider.Alias)
	}
	if _, err := os.Stat("seed-keycloak.py"); !os.IsNotExist(err) {
		t.Fatal("Python seeder must be removed")
	}
}
