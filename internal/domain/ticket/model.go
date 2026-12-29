package ticket

import (
	"encoding/json"
	"errors"
	"time"
)

const (
	// StatusOpen indica um chamado aberto.
	StatusOpen = "OPEN"
	// StatusForwarded indica um chamado encaminhado para outro atendimento.
	StatusForwarded = "FORWARDED"
	// StatusResolved indica um chamado resolvido.
	StatusResolved = "RESOLVED"
)

// ErrInvalidStatus indica que o status informado não é um dos status conhecidos de um chamado.
var ErrInvalidStatus = errors.New("status inválido: use OPEN, FORWARDED ou RESOLVED")

// ValidateStatus verifica se o status informado é um dos status conhecidos de um chamado.
func ValidateStatus(status string) error {
	switch status {
	case StatusOpen, StatusForwarded, StatusResolved:
		return nil
	default:
		return ErrInvalidStatus
	}
}

// Ticket representa a entidade de um chamado de suporte ou retenção no sistema de escrita (CRM).
type Ticket struct {
	ID             int64     `json:"id"`
	AtendimentoID  int       `json:"atendimento_id"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	Status         string    `json:"status"`
	AssignedTo     string    `json:"assigned_to"`
	Priority       string    `json:"priority"`
	Type           string    `json:"type"`
	ContractID     string    `json:"contract_id"`
	ContractStatus string    `json:"contract_status"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Appointment representa o agendamento de um técnico associado a um chamado.
type Appointment struct {
	ID                 int64     `json:"id"`
	TicketID           int64     `json:"ticket_id"`
	Technician         string    `json:"technician"`
	ScheduledTime      time.Time `json:"scheduled_time"`
	Status             string    `json:"status"`
	CancellationReason string    `json:"cancellation_reason"`
}

// OutboxEvent representa um evento pendente de publicação no padrão de Transactional Outbox.
type OutboxEvent struct {
	ID            int64     `json:"id"`
	AggregateType string    `json:"aggregate_type"`
	AggregateID   int64     `json:"aggregate_id"`
	EventType     string    `json:"event_type"`
	Payload       string    `json:"payload"`
	CreatedAt     time.Time `json:"created_at"`
	Processed     bool      `json:"processed"`
}

// Event representa um evento de chamado lido a partir das mensagens projetadas (lado de leitura).
type Event struct {
	ID        int             `json:"id"`
	TicketID  int             `json:"ticket_id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

// AppointmentState representa o estado reconstruído de um agendamento de técnico.
type AppointmentState struct {
	Technician         string    `json:"technician"`
	ScheduledTime      time.Time `json:"scheduled_time"`
	Status             string    `json:"status"`
	CancellationReason string    `json:"cancellation_reason"`
}

// TicketState representa o estado consolidado reconstruído de um chamado a partir de seus eventos históricos.
type TicketState struct {
	ID             int               `json:"id"`
	AtendimentoID  int               `json:"atendimento_id"`
	Title          string            `json:"title"`
	Description    string            `json:"description"`
	Status         string            `json:"status"`
	AssignedTo     string            `json:"assigned_to"`
	Priority       string            `json:"priority"`
	Type           string            `json:"type"`            // "SUPPORT" ou "RETENTION"
	ContractID     string            `json:"contract_id"`     // Apenas para RETENTION
	ContractStatus string            `json:"contract_status"` // "ACTIVE" ou "CANCELLED"
	Appointment    *AppointmentState `json:"appointment,omitempty"`
	Errors         []string          `json:"errors,omitempty"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// Reconstruct reconstrói o estado de um chamado a partir de uma sequência ordenada de eventos históricos.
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
