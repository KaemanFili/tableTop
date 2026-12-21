package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
)

func TestMapPadding(t *testing.T) {
	if defaultMapEditor().Padding != 5 {
		t.Fatal("unexpected default padding")
	}
	for _, test := range []struct {
		padding, width, x string
		cols, rows        int // zero indicates rejection
	}{
		{"0", "127.2", "0.8", 128, 2},
		{"63", "1", "0", 127, 128},
		{"5", "118", "10", 128, 12},
		{"5", "118.01", "0", 0, 0},
		{"5", "10", "10.01", 0, 0},
		{"5", "10", "-0.01", 0, 0},
		{"5", "NaN", "0", 0, 0},
		{"", "10", "0", 0, 0},
		{"-1", "10", "0", 0, 0},
		{"64", "10", "0", 0, 0},
		{"2.5", "10", "0", 0, 0},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.Form = url.Values{"name": {"Map"}, "padding": {test.padding}, "width": {test.width}, "height": {"1.2"}, "offsetX": {test.x}, "offsetY": {"0"}}
		data := defaultMapEditor()
		err := parseMapForm(r, &data)
		if (err == nil) != (test.cols != 0) || (err == nil && (data.GridWidth != test.cols || data.GridHeight != test.rows)) {
			t.Errorf("%+v: got %dx%d, %v", test, data.GridWidth, data.GridHeight, err)
		}
		if test.padding == "64" && data.Padding != 64 {
			t.Fatal("padding lost on validation error")
		}
	}
}

func TestRectangularBoardLifecycle(t *testing.T) {
	dir := t.TempDir()
	maps, err := persistence.NewMapLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	state := model.NewState()
	ws := NewWebSocketHandler(state)
	mux := http.NewServeMux()
	newTestEndpointHandler(t, state, ws, newTestLibrary(t), maps).RegisterRoutes(mux)
	create := func(width string) *httptest.ResponseRecorder {
		fields := map[string]string{"width": width, "height": "5.5", "offsetX": "2", "offsetY": "2.5", "padding": "2"}
		req := libraryRequest(t, "Map", "", "", testPNG(t, 4, 2), fields)
		req.URL, _ = url.Parse("/map-library?gm=true")
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}
	request := func(method, path, body string, want int) {
		t.Helper()
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(method, path+"?gm=true", strings.NewReader(body)))
		if res.Code != want {
			t.Fatalf("%s: %d %s", path, res.Code, res.Body.String())
		}
	}
	if res := create("86"); res.Header().Get("HX-Trigger") != "mapSaved" {
		t.Fatal(res.Body.String())
	}
	id := ws.currentMap.ID
	request("POST", "/unit", "", 200)
	if u := state.Units()[0]; u.Left != 1780 || u.Top != 190 {
		t.Fatalf("incorrect spawn: %+v", u)
	}
	if res := create("20"); res.Header().Get("HX-Trigger") != "" || ws.currentMap.ID != id {
		t.Fatal("smaller grid would hide a token")
	}
	state.UpdateUnitPosition(state.Units()[0].ID, 100, 100)
	request("POST", "/board/ping", `{"x":3599,"y":399}`, 204)
	request("POST", "/board/ping", `{"x":3599,"y":400}`, 400)
	for id, point := range []string{`{"x":90,"y":10}`, `{"x":90.1,"y":10}`, `{"x":5,"y":10.1}`} {
		if err := ws.updatePen("user", []byte(`{"type":"penStroke","id":"`+strconv.Itoa(id+1)+`","points":[`+point+`]}`)); err != nil {
			t.Fatal(err)
		}
		if err := ws.updateFog("user", []byte(`{"type":"fogMark","id":"1","mode":"paint","width":1,"points":[`+point+`]}`)); err != nil {
			t.Fatal(err)
		}
		if err := ws.updateRuler("user", []byte(`{"type":"rulerChanged","start":{"x":1,"y":1},"end":`+point+`}`)); err != nil {
			t.Fatal(err)
		}
		if len(ws.strokes) != 1 || len(ws.fogMarks) != 1 || ws.rulers["user"].End.X != 90 {
			t.Fatalf("bad live bounds for %s", point)
		}
	}
	request("POST", "/board/save", "", 204)
	reloaded, err := persistence.NewMapLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := reloaded.LoadMap(id)
	if err != nil || m.GridWidth != 90 || m.GridHeight != 10 || m.Board == nil || m.Board.ValidateForMap(&m) != nil || m.Board.Validate() == nil {
		t.Fatalf("invalid round trip: %+v, %v", m, err)
	}
	m.Board.Fog[0].Points[0].Y = 11
	if err := reloaded.SaveBoard(m, *m.Board); err == nil {
		t.Fatal("saved out-of-bounds fog")
	}
	if res := create("20"); res.Header().Get("HX-Trigger") != "" || ws.currentMap.ID != id {
		t.Fatal("smaller grid displaced live drawings")
	}
	request("DELETE", "/map-library/"+id, "", 409)
	request("POST", "/map-library/"+id+"/load", "", 200)
	if len(ws.strokes) != 1 || len(ws.fogMarks) != 1 || len(ws.rulers) != 1 {
		t.Fatal("lost saved drawings")
	}
}
