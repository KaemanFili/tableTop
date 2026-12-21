package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"tableTop/main/internal/app/model"
	"tableTop/main/internal/app/persistence"
	"tableTop/main/internal/auth"
)

const maxMapImageBytes = 10 << 20

type mapEditorData struct {
	model.MapDefinition
	Padding int
	Error   string
	Saved   bool
}

func (h *EndpointHandler) requireMapGM(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !auth.IsGM(r) {
		http.Error(w, "Only a GM can manage maps.", http.StatusForbidden)
		return false
	}
	if h.mapLibrary == nil {
		http.Error(w, "Map storage is unavailable. Restart the server.", http.StatusServiceUnavailable)
		return false
	}
	return true
}

func (h *EndpointHandler) renderMapEditor(w http.ResponseWriter, data mapEditorData) {
	var rendered bytes.Buffer
	if err := h.indexTemplate.ExecuteTemplate(&rendered, "map-editor", data); err != nil {
		log.Println("Render map editor:", err)
		http.Error(w, "The map form could not be opened. Restart the server.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(rendered.Bytes())
}

func (h *EndpointHandler) newMapForm(w http.ResponseWriter, r *http.Request) {
	if !h.requireMapGM(w, r) {
		return
	}
	h.renderMapEditor(w, defaultMapEditor())
}

func defaultMapEditor() mapEditorData {
	return mapEditorData{MapDefinition: model.MapDefinition{Width: 20, Height: 20}, Padding: model.DefaultGridPadding}
}

func (h *EndpointHandler) createMap(w http.ResponseWriter, r *http.Request) {
	if !h.requireMapGM(w, r) {
		return
	}
	data := defaultMapEditor()
	fail := func(message string) {
		data.Error = message
		h.renderMapEditor(w, data)
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxMapImageBytes+(64<<10))
	if err := r.ParseMultipartForm(maxMapImageBytes + (64 << 10)); err != nil {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
		fail("Choose a PNG, JPEG, or GIF map image up to 10 MB.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	if err := parseMapForm(r, &data); err != nil {
		fail(err.Error())
		return
	}
	image, err := readMapImage(r)
	if err != nil {
		fail(err.Error())
		return
	}
	ws := h.webSocketHandler
	ws.boardMutex.Lock()
	defer ws.boardMutex.Unlock()
	board := ws.snapshotBoardLocked()
	if !boardFits(&board, &data.MapDefinition) {
		fail("Current board content won’t fit. Increase the grid size or save and clear the board first.")
		return
	}
	definition, err := h.mapLibrary.Create(data.MapDefinition, image)
	if err != nil {
		log.Println("Save map:", err)
		if errors.Is(err, persistence.ErrStorageLimit) {
			fail(err.Error())
			return
		}
		fail("The map could not be saved. Please try again.")
		return
	}
	ws.currentMap = &definition
	message, _ := json.Marshal(struct {
		Type string              `json:"type"`
		Map  model.MapDefinition `json:"map"`
	}{"boardMapChanged", definition})
	ws.broadcastUnitsLocked(message)
	w.Header().Set("HX-Trigger", "mapSaved")
	data.MapDefinition, data.Saved = definition, true
	h.renderMapEditor(w, data)
}

// Update the definition before validation so errors preserve submitted values.
func parseMapForm(r *http.Request, data *mapEditorData) error {
	definition := &data.MapDefinition
	definition.Name = strings.TrimSpace(r.FormValue("name"))
	_, padded := r.Form["padding"]
	if padded {
		padding, err := strconv.Atoi(r.FormValue("padding"))
		if err != nil {
			return errors.New("Enter padding between 0 and 63 whole grid squares.")
		}
		data.Padding = padding
	}
	for name, value := range map[string]*float64{
		"width": &definition.Width, "height": &definition.Height,
		"offsetX": &definition.OffsetX, "offsetY": &definition.OffsetY,
	} {
		parsed, err := strconv.ParseFloat(r.FormValue(name), 64)
		if err != nil {
			return errors.New("Enter valid grid dimensions and position.")
		}
		*value = parsed
	}
	if padded {
		if err := definition.SetPadding(data.Padding); err != nil {
			return err
		}
	}
	return definition.Validate()
}

func readMapImage(r *http.Request) ([]byte, error) {
	file, header, err := r.FormFile("image")
	if err != nil {
		return nil, errors.New("Choose a map image.")
	}
	defer file.Close()
	if header.Size > maxMapImageBytes {
		return nil, errors.New("The map image must be 10 MB or smaller.")
	}
	upload, err := io.ReadAll(io.LimitReader(file, maxMapImageBytes+1))
	if err != nil || len(upload) > maxMapImageBytes {
		return nil, errors.New("The map image could not be read or is larger than 10 MB.")
	}
	return normalizeUnitImage(upload)
}

func (h *EndpointHandler) mapImage(w http.ResponseWriter, r *http.Request) {
	if h.mapLibrary == nil {
		http.NotFound(w, r)
		return
	}
	path, data, err := h.mapLibrary.Artwork(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "The map image is unavailable.", http.StatusServiceUnavailable)
		}
		return
	}
	if data != nil {
		servePluginImage(w, r, data)
		return
	}
	serveBoardImageFile(w, r, path)
}

// Changing the background must not strand a token outside the playable area.
func boardFits(board *model.SavedBoard, target *model.MapDefinition) bool {
	width, height := target.GridSize()
	for _, unit := range board.Units {
		if unit.Left >= width*model.CellPixels || unit.Top >= height*model.CellPixels {
			return false
		}
	}
	return board.ValidateBounds(target) == nil
}

// Snapshot slices share live drawing points; use only while holding boardMutex.
func (ws *WebSocketHandler) snapshotBoardLocked() model.SavedBoard {
	board := model.SavedBoard{Units: ws.state.Units(), Fog: ws.fogMarks}
	for _, stroke := range ws.strokes {
		// A saved stroke is complete even if its author is still drawing live.
		stroke.Finished = true
		board.Strokes = append(board.Strokes, stroke)
	}
	for _, ruler := range ws.rulers {
		board.Rulers = append(board.Rulers, ruler)
	}
	return board
}

func (h *EndpointHandler) saveBoard(w http.ResponseWriter, r *http.Request) {
	if !h.requireMapGM(w, r) {
		return
	}
	ws := h.webSocketHandler
	ws.boardMutex.Lock()
	defer ws.boardMutex.Unlock()
	if ws.currentMap == nil {
		http.Error(w, "Create or load a map before saving.", http.StatusConflict)
		return
	}
	board := ws.snapshotBoardLocked()
	if err := board.ValidateForMap(ws.currentMap); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	saved, err := h.mapLibrary.SaveMap(*ws.currentMap, board)
	if err != nil {
		log.Println("Save board:", err)
		if errors.Is(err, model.ErrCapacity) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if errors.Is(err, persistence.ErrStorageLimit) {
			http.Error(w, err.Error(), http.StatusInsufficientStorage)
			return
		}
		http.Error(w, "The map could not be saved. Please try again.", http.StatusInternalServerError)
		return
	}
	if saved.ID != ws.currentMap.ID {
		saved.Board = nil
		ws.currentMap = &saved
		ws.broadcastValueLocked(map[string]any{"type": "boardMapChanged", "map": saved})
	}
	w.Header().Set("X-Map-ID", saved.ID)
	w.WriteHeader(http.StatusNoContent)
}
