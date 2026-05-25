package domain

import (
	"encoding/json"
	"time"
)

// Event represents a ticket event stored in the databases.
type Event struct {
	ID        int             `json:"id"`
	TicketID  int             `json:"ticket_id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

// TicketState is the reconstructed state of a ticket at a given timestamp.
type TicketState struct {
	ID          int       `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	AssignedTo  string    `json:"assigned_to"`
	Priority    string    `json:"priority"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Reconstruct builds the state of a ticket by sequentially applying the given events.
func Reconstruct(events []Event) TicketState {
	var state TicketState
	for _, event := range events {
		state.UpdatedAt = event.CreatedAt
		switch event.EventType {
		case "ticket_created":
			var p struct {
				Title       string `json:"title"`
				Description string `json:"description"`
				Status      string `json:"status"`
				AssignedTo  string `json:"assigned_to"`
				Priority    string `json:"priority"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				state.ID = event.TicketID
				state.Title = p.Title
				state.Description = p.Description
				state.Status = p.Status
				state.AssignedTo = p.AssignedTo
				state.Priority = p.Priority
			}
		case "ticket_forwarded":
			var p struct {
				AssignedTo string `json:"assigned_to"`
				Status     string `json:"status"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				if p.AssignedTo != "" {
					state.AssignedTo = p.AssignedTo
				}
				if p.Status != "" {
					state.Status = p.Status
				}
			}
		case "ticket_resolved":
			var p struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				if p.Status != "" {
					state.Status = p.Status
				} else {
					state.Status = "RESOLVED"
				}
			}
		}
	}
	return state
}
