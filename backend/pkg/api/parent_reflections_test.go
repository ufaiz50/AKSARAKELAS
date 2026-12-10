package api

import (
	"encoding/json"
	"testing"

	"golang-rest-api-template/pkg/models"
)

func TestAppendParentReflectionHistory(t *testing.T) {
	item := models.ParentReflection{}
	item.HistoryJSON = appendParentReflectionHistory(item, "created", "Refleksi awal", "draft")
	item.HistoryJSON = appendParentReflectionHistory(item, "confirmed", "Refleksi awal", "confirmed")

	var history []parentReflectionHistoryItem
	if err := json.Unmarshal([]byte(item.HistoryJSON), &history); err != nil {
		t.Fatalf("invalid history JSON: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("expected 2 history items, got %d", len(history))
	}
	if history[0].Action != "created" || history[1].Status != "confirmed" {
		t.Fatalf("unexpected history sequence %#v", history)
	}
}
