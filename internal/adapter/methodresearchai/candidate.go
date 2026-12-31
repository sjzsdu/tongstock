package methodresearchai

// Reading the method a model writes. The compiler wants types, a model
// writes what it means to write, and the two disagree often enough to
// matter: a universe as a list, a percentage as a string, a position as
// an object. This file reads the model's answer into the shape the
// compiler accepts, without guessing at a value that is not there.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/sjzsdu/tongstock/internal/methods"
)

// candidateFieldsAsString are the candidate's fields the compiler reads as
// one string.
var candidateFieldsAsString = []string{"name", "description", "source_kind", "source_text", "universe", "position_mode"}

// candidateFieldsAsList are the candidate's fields the compiler reads as a
// list.
var candidateFieldsAsList = []string{"board_filter", "market_state", "feature_deps"}

// candidateFieldsAsInt are the candidate's fields the compiler reads as a
// whole number.
var candidateFieldsAsInt = []string{"max_positions", "holding_max_days", "holding_min_days"}

// candidateFieldsAsFloat are the candidate's fields the compiler reads as a
// fraction.
var candidateFieldsAsFloat = []string{"position_pct", "stop_loss_pct", "take_profit_pct", "trailing_stop_pct"}

// coerceCandidate reads one candidate out of the model's answer.
func coerceCandidate(raw json.RawMessage) (methods.Candidate, error) {
	if len(raw) == 0 {
		return methods.Candidate{}, nil
	}
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return methods.Candidate{}, err
	}
	if generic == nil {
		return methods.Candidate{}, nil
	}
	flattenPosition(generic)
	flattenHolding(generic)
	for _, key := range candidateFieldsAsString {
		coerceToString(generic, key)
	}
	for _, key := range candidateFieldsAsList {
		coerceToList(generic, key)
	}
	for _, key := range candidateFieldsAsInt {
		coerceToInt(generic, key)
	}
	for _, key := range candidateFieldsAsFloat {
		coerceToFloat(generic, key)
	}
	cleaned, err := json.Marshal(generic)
	if err != nil {
		return methods.Candidate{}, err
	}
	var candidate methods.Candidate
	if err := json.Unmarshal(cleaned, &candidate); err != nil {
		return methods.Candidate{}, err
	}
	return candidate, nil
}

// flattenPosition reads a position object into the flat fields the
// candidate uses.
func flattenPosition(generic map[string]any) {
	value, ok := generic["position"]
	if !ok {
		return
	}
	object, ok := value.(map[string]any)
	if !ok {
		delete(generic, "position")
		return
	}
	if _, exists := generic["position_mode"]; !exists {
		if mode, ok := object["mode"].(string); ok {
			generic["position_mode"] = mode
		}
	}
	if _, exists := generic["position_pct"]; !exists {
		if pct, ok := object["pct_equity"]; ok {
			generic["position_pct"] = pct
		}
	}
	if _, exists := generic["position_lots"]; !exists {
		if lots, ok := object["fixed_lots"]; ok {
			generic["position_lots"] = lots
		}
	}
	delete(generic, "position")
}

// flattenHolding reads a holding object into the flat fields the candidate
// uses.
func flattenHolding(generic map[string]any) {
	value, ok := generic["holding"]
	if !ok {
		return
	}
	object, ok := value.(map[string]any)
	if !ok {
		delete(generic, "holding")
		return
	}
	pairs := map[string]string{
		"max_days":          "holding_max_days",
		"min_days":          "holding_min_days",
		"stop_loss_pct":     "stop_loss_pct",
		"take_profit_pct":   "take_profit_pct",
		"trailing_stop_pct": "trailing_stop_pct",
	}
	for from, to := range pairs {
		if _, exists := generic[to]; exists {
			continue
		}
		if v, ok := object[from]; ok {
			generic[to] = v
		}
	}
	delete(generic, "holding")
}

// coerceToString reads a field the compiler wants as one string.
func coerceToString(generic map[string]any, key string) {
	value, ok := generic[key]
	if !ok {
		return
	}
	switch typed := value.(type) {
	case []any:
		if len(typed) == 0 {
			delete(generic, key)
			return
		}
		generic[key] = fmt.Sprintf("%v", typed[0])
	case nil:
		delete(generic, key)
	}
}

// coerceToList reads a field the compiler wants as a list.
func coerceToList(generic map[string]any, key string) {
	value, ok := generic[key]
	if !ok {
		return
	}
	switch typed := value.(type) {
	case string:
		generic[key] = []any{typed}
	case nil:
		delete(generic, key)
	}
}

// coerceToInt reads a field the compiler wants as a whole number.
func coerceToInt(generic map[string]any, key string) {
	value, ok := generic[key]
	if !ok {
		return
	}
	switch typed := value.(type) {
	case string:
		number, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			delete(generic, key)
			return
		}
		generic[key] = number
	case float64:
		generic[key] = int(typed)
	case nil:
		delete(generic, key)
	}
}

// coerceToFloat reads a field the compiler wants as a fraction.
func coerceToFloat(generic map[string]any, key string) {
	value, ok := generic[key]
	if !ok {
		return
	}
	switch typed := value.(type) {
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			delete(generic, key)
			return
		}
		generic[key] = number
	case int:
		generic[key] = float64(typed)
	case nil:
		delete(generic, key)
	}
}
