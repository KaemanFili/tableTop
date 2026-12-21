package handlers

import (
	"encoding/json"

	"tableTop/main/internal/app/model"
)

// Coordinates are grid squares so every board uses the same distance and location.
type rulerPoint = model.BoardPoint

type boardRuler = model.BoardRuler

func (h *WebSocketHandler) updateRuler(id string, data []byte) error {
	var ruler boardRuler
	if json.Unmarshal(data, &ruler) != nil || ruler.Type != "rulerChanged" {
		return nil
	}
	ruler.ID = id
	if ruler.Clear {
		ruler.Start, ruler.End = nil, nil
	}
	h.boardMutex.Lock()
	defer h.boardMutex.Unlock()
	if ruler.Generation != h.boardGeneration || (!ruler.Clear && (!h.currentMap.ContainsPoint(ruler.Start) || !h.currentMap.ContainsPoint(ruler.End))) {
		return nil
	}
	if _, exists := h.rulers[id]; !exists && !ruler.Clear && len(h.rulers) >= model.MaxTabletopMembers {
		return model.ErrCapacity
	}
	if ruler.Clear {
		delete(h.rulers, id)
	} else {
		h.rulers[id] = ruler
	}
	message, _ := json.Marshal(ruler)
	h.broadcastUnitsLocked(message)
	return nil
}
