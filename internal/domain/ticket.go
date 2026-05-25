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

// AppointmentState represents the state of a technician service appointment.
type AppointmentState struct {
	Technician         string    `json:"technician"`
	ScheduledTime      time.Time `json:"scheduled_time"`
	Status             string    `json:"status"`
	CancellationReason string    `json:"cancellation_reason"`
}

// TicketState is the reconstructed state of a ticket at a given timestamp.
type TicketState struct {
	ID             int               `json:"id"`
	AtendimentoID  int               `json:"atendimento_id"`
	Title          string            `json:"title"`
	Description    string            `json:"description"`
	Status         string            `json:"status"`
	AssignedTo     string            `json:"assigned_to"`
	Priority       string            `json:"priority"`
	Type           string            `json:"type"`            // "SUPPORT" or "RETENTION"
	ContractID     string            `json:"contract_id"`     // only for RETENTION
	ContractStatus string            `json:"contract_status"` // "ACTIVE" or "CANCELLED"
	Appointment    *AppointmentState `json:"appointment,omitempty"`
	Errors         []string          `json:"errors,omitempty"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// Reconstruct builds the state of a ticket by sequentially applying the given events.
func Reconstruct(events []Event) TicketState {
	var state TicketState
	for _, event := range events {
		state.UpdatedAt = event.CreatedAt
		switch event.EventType {
		case "ticket_created":
			var p struct {
				AtendimentoID  int    `json:"atendimento_id"`
				Title          string `json:"title"`
				Description    string `json:"description"`
				Status         string `json:"status"`
				AssignedTo     string `json:"assigned_to"`
				Priority       string `json:"priority"`
				Type           string `json:"type"`
				ContractID     string `json:"contract_id"`
				ContractStatus string `json:"contract_status"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				state.ID = event.TicketID
				state.AtendimentoID = p.AtendimentoID
				state.Title = p.Title
				state.Description = p.Description
				state.Status = p.Status
				state.AssignedTo = p.AssignedTo
				state.Priority = p.Priority
				state.Type = p.Type
				if state.Type == "" {
					state.Type = "SUPPORT"
				}
				state.ContractID = p.ContractID
				state.ContractStatus = p.ContractStatus
				if state.Type == "RETENTION" && state.ContractStatus == "" {
					state.ContractStatus = "ACTIVE"
				}
			}
		case "ticket_assigned":
			var p struct {
				AssignedTo string `json:"assigned_to"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				if p.AssignedTo != "" {
					state.AssignedTo = p.AssignedTo
				}
			}
		case "ticket_forwarded":
			// Forwarded status update
			var p struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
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
		case "appointment_scheduled":
			var p struct {
				Technician    string    `json:"technician"`
				ScheduledTime time.Time `json:"scheduled_time"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				state.Appointment = &AppointmentState{
					Technician:    p.Technician,
					ScheduledTime: p.ScheduledTime,
					Status:        "SCHEDULED",
				}
			}
		case "appointment_rescheduled":
			var p struct {
				ScheduledTime time.Time `json:"scheduled_time"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				if state.Appointment != nil {
					state.Appointment.ScheduledTime = p.ScheduledTime
				}
			}
		case "appointment_cancelled":
			var p struct {
				Reason string `json:"reason"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				if state.Appointment != nil {
					state.Appointment.Status = "CANCELLED"
					state.Appointment.CancellationReason = p.Reason
				}
			}
		case "appointment_status_changed":
			var p struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				if state.Appointment != nil {
					state.Appointment.Status = p.Status
				}
			}
		case "contract_cancelled":
			state.ContractStatus = "CANCELLED"
		case "system_error":
			var p struct {
				Message string `json:"message"`
			}
			if err := json.Unmarshal(event.Payload, &p); err == nil {
				state.Errors = append(state.Errors, p.Message)
			} else {
				state.Errors = append(state.Errors, "Unknown error recorded")
			}
		}
	}
	return state
}
