package handlers

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
)

func TestIndexRendersSpawnControls(t *testing.T) {
	state := model.NewState()
	handler := newTestEndpointHandler(t, state, NewWebSocketHandler(state), newTestLibrary(t))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("index status = %d, want 200", response.Code)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("index must prevent caching outdated controls")
	}
	body := response.Body.String()
	if strings.Contains(body, "{{") || strings.Contains(body, "}}") {
		t.Fatal("index contains unrendered template instructions")
	}
	if !strings.Contains(body, `aria-label="Spawn unit"`) || strings.Contains(body, "Create new unit") || strings.Contains(body, `id="pc-list"`) {
		t.Fatal("initial page must show only the Spawn unit entry")
	}
	if !strings.Contains(body, `aria-label="Hide UI"`) || !strings.Contains(body, `title="Hide UI"`) {
		t.Fatal("initial UI toggle must be labeled Hide UI")
	}
}

func TestGMButtonVisibilityIsPerRequest(t *testing.T) {
	state := model.NewState()
	handler := newTestEndpointHandler(t, state, NewWebSocketHandler(state), newTestLibrary(t))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	for _, test := range []struct {
		url  string
		isGM bool
	}{
		{"/", false},
		{"/?gm=true", true},
		{"/?gm=false", false},
		{"/?gm=", false},
		{"/?gm=invalid", false},
		{"/?other=value&gm=true", true},
		{"/", false},
	} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.url, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s: index status = %d, want 200", test.url, response.Code)
		}
		if visible := strings.Contains(response.Body.String(), `id="gm-button"`); visible != test.isGM {
			t.Errorf("%s: GM button visible = %t, want %t", test.url, visible, test.isGM)
		}
		for _, id := range []string{"utility-map", "utility-fog", "utility-fog-eraser"} {
			if visible := strings.Contains(response.Body.String(), `id="`+id+`"`); visible != test.isGM {
				t.Errorf("%s: %s visible = %t, want %t", test.url, id, visible, test.isGM)
			}
		}
	}
}

func newTestLibrary(t *testing.T) *persistence.UnitLibrary {
	t.Helper()
	library, err := persistence.NewUnitLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return library
}

func TestMenuRenderFailureDoesNotReturnPartialForm(t *testing.T) {
	handler := &EndpointHandler{
		indexTemplate: template.Must(template.New("spawn-controls").Parse(`<form id="create-unit-form"><input value="{{ .MissingField }}"></form>`)),
	}
	response := httptest.NewRecorder()
	handler.renderSpawnMenu(response, spawnMenuData{Open: true, Creating: true})
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("render failure status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Body.String(), "<form") || strings.Contains(response.Body.String(), "<input") {
		t.Fatal("render failure returned a partial form")
	}
	if !strings.Contains(response.Body.String(), "Restart the server") {
		t.Fatal("render failure should explain how to recover")
	}
}

func TestUnitSpawningRequiresPost(t *testing.T) {
	state := model.NewState()
	mux := http.NewServeMux()
	newTestEndpointHandler(t, state, NewWebSocketHandler(state), newTestLibrary(t)).RegisterRoutes(mux)
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPut} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(method, "/unit?unitID=knight", nil))
		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "POST" || state.UnitCount() != 0 {
			t.Fatalf("%s mutated the board or returned an incorrect response: %d", method, response.Code)
		}
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/unit?unitID=knight", nil))
	if response.Code != http.StatusOK || state.UnitCount() != 1 {
		t.Fatal("POST did not spawn a unit")
	}
}
