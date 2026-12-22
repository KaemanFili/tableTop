package handlers

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"tableTop/main/internal/auth"
	"tableTop/main/internal/dice"
)

type diceRoll struct {
	dice.Result
	Type       string `json:"type"`
	ID         string `json:"id"`
	RequestID  string `json:"requestId"`
	Private    bool   `json:"private,omitempty"`
	RollerName string `json:"rollerName"`
}

type diceRollRequest struct {
	dice.Request
	RequestID string `json:"requestId"`
	Private   bool   `json:"private"`
}

func (h *EndpointHandler) rollDice(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	request, err := decodeDiceRollRequest(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if request.Private && !auth.IsGM(r) {
		http.Error(w, "Only a GM can roll privately.", http.StatusForbidden)
		return
	}
	result, err := dice.Roll(request.Request, h.dicePresets)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, dice.ErrRandom) {
			status = http.StatusInternalServerError
		}
		http.Error(w, err.Error(), status)
		return
	}
	data, _ := json.Marshal(diceRoll{
		Result: result, Type: "diceRolled", ID: rand.Text(), RequestID: request.RequestID,
		Private: request.Private, RollerName: diceRollerName(r),
	})
	if !request.Private {
		h.webSocketHandler.broadcastUnits(data)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

func decodeDiceRollRequest(body io.Reader) (diceRollRequest, error) {
	var request diceRollRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || len(request.RequestID) == 0 || len(request.RequestID) > 64 {
		return diceRollRequest{}, errors.New("Choose dice groups to roll.")
	}
	return request, nil
}

func diceRollerName(r *http.Request) string {
	if user := auth.CurrentUser(r); user != nil {
		return user.Name
	}
	if auth.IsGM(r) {
		return "GM"
	}
	return "Player"
}
