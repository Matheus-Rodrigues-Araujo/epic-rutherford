package domain

import (
	"encoding/json"
	"testing"
	"time"
)

func TestReconstruct(t *testing.T) {
	now := time.Now()
	events := []Event{
		{
			ID:        1,
			TicketID:  42,
			EventType: "ticket_created",
			Payload: json.RawMessage(`{
				"title": "Bug in login screen",
				"description": "User cannot login with Google account",
				"status": "OPEN",
				"assigned_to": "alice@crm.com",
				"priority": "HIGH"
			}`),
			CreatedAt: now.Add(-10 * time.Minute),
		},
		{
			ID:        2,
			TicketID:  42,
			EventType: "ticket_forwarded",
			Payload: json.RawMessage(`{
				"assigned_to": "bob@crm.com",
				"status": "IN_PROGRESS"
			}`),
			CreatedAt: now.Add(-5 * time.Minute),
		},
		{
			ID:        3,
			TicketID:  42,
			EventType: "ticket_resolved",
			Payload:   json.RawMessage(`{"status": "RESOLVED"}`),
			CreatedAt: now,
		},
	}

	state := Reconstruct(events)

	if state.ID != 42 {
		t.Errorf("Expected ID 42, got %d", state.ID)
	}
	if state.Title != "Bug in login screen" {
		t.Errorf("Expected Title 'Bug in login screen', got '%s'", state.Title)
	}
	if state.AssignedTo != "bob@crm.com" {
		t.Errorf("Expected AssignedTo 'bob@crm.com', got '%s'", state.AssignedTo)
	}
	if state.Status != "RESOLVED" {
		t.Errorf("Expected Status 'RESOLVED', got '%s'", state.Status)
	}
	if state.Priority != "HIGH" {
		t.Errorf("Expected Priority 'HIGH', got '%s'", state.Priority)
	}
	if !state.UpdatedAt.Equal(now) {
		t.Errorf("Expected UpdatedAt to match last event timestamp, got %v", state.UpdatedAt)
	}
}
