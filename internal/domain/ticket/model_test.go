package ticket

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// TestReconstructV2 testa a reconstrução do estado do ticket a partir de eventos mockados.
func TestReconstructV2(t *testing.T) {
	now := time.Now()
	events := []Event{
		{
			ID:        1,
			TicketID:  101,
			EventType: "ticket_created",
			Payload: json.RawMessage(`{
				"atendimento_id": 5001,
				"title": "Cancel contract request",
				"description": "Customer wants to cancel fiber internet due to price",
				"status": "OPEN",
				"assigned_to": "agent@crm.com",
				"priority": "HIGH",
				"type": "RETENTION",
				"contract_id": "CONT-9992"
			}`),
			CreatedAt: now.Add(-60 * time.Minute),
		},
		{
			ID:        2,
			TicketID:  101,
			EventType: "appointment_scheduled",
			Payload: json.RawMessage(`{
				"technician": "John Doe",
				"scheduled_time": "2026-05-25T14:00:00Z"
			}`),
			CreatedAt: now.Add(-50 * time.Minute),
		},
		{
			ID:        3,
			TicketID:  101,
			EventType: "appointment_status_changed",
			Payload:   json.RawMessage(`{"status": "IN_TRANSIT"}`),
			CreatedAt: now.Add(-40 * time.Minute),
		},
		{
			ID:        4,
			TicketID:  101,
			EventType: "appointment_status_changed",
			Payload:   json.RawMessage(`{"status": "RETURNED"}`),
			CreatedAt: now.Add(-30 * time.Minute),
		},
		{
			ID:        5,
			TicketID:  101,
			EventType: "contract_cancelled",
			Payload:   json.RawMessage(`{}`),
			CreatedAt: now.Add(-20 * time.Minute),
		},
		{
			ID:        6,
			TicketID:  101,
			EventType: "system_error",
			Payload:   json.RawMessage(`{"message": "Database query timed out during transaction"}`),
			CreatedAt: now.Add(-10 * time.Minute),
		},
	}

	state := Reconstruct(events)

	if state.ID != 101 {
		t.Errorf("Expected ID 101, got %d", state.ID)
	}
	if state.AtendimentoID != 5001 {
		t.Errorf("Expected AtendimentoID 5001, got %d", state.AtendimentoID)
	}
	if state.Type != "RETENTION" {
		t.Errorf("Expected Type 'RETENTION', got '%s'", state.Type)
	}
	if state.ContractID != "CONT-9992" {
		t.Errorf("Expected ContractID 'CONT-9992', got '%s'", state.ContractID)
	}
	if state.ContractStatus != "CANCELLED" {
		t.Errorf("Expected ContractStatus 'CANCELLED', got '%s'", state.ContractStatus)
	}

	if state.Appointment == nil {
		t.Fatalf("Expected Appointment to be non-nil")
	}
	if state.Appointment.Technician != "John Doe" {
		t.Errorf("Expected Technician 'John Doe', got '%s'", state.Appointment.Technician)
	}
	if state.Appointment.Status != "RETURNED" {
		t.Errorf("Expected Appointment Status 'RETURNED', got '%s'", state.Appointment.Status)
	}

	if len(state.Errors) != 1 {
		t.Errorf("Expected 1 error in log, got %d", len(state.Errors))
	} else if state.Errors[0] != "Database query timed out during transaction" {
		t.Errorf("Expected error message 'Database query timed out...', got '%s'", state.Errors[0])
	}
}

// TestValidateStatus testa quais valores são aceitos como status de um chamado.
func TestValidateStatus(t *testing.T) {
	for _, status := range []string{"OPEN", "FORWARDED", "RESOLVED"} {
		if err := ValidateStatus(status); err != nil {
			t.Errorf("Expected status '%s' to be valid, got %v", status, err)
		}
	}
	for _, status := range []string{"", "open", "XYZ", "OPEN ", "OPEN' OR '1'='1"} {
		if err := ValidateStatus(status); !errors.Is(err, ErrInvalidStatus) {
			t.Errorf("Expected ErrInvalidStatus for '%s', got %v", status, err)
		}
	}
}
