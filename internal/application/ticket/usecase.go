package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"crm-investigator/internal/domain/ticket"
)

// TicketUseCase coordena as operações e regras de negócio para criação e atualização de chamados no CRM Legado.
type TicketUseCase struct {
	db          ticket.DBTransactionManager
	repoFactory ticket.RepositoryFactory
}

// NewTicketUseCase instancia um novo caso de uso para gerenciamento de chamados.
func NewTicketUseCase(db ticket.DBTransactionManager, repoFactory ticket.RepositoryFactory) *TicketUseCase {
	return &TicketUseCase{
		db:          db,
		repoFactory: repoFactory,
	}
}

// CreateTicket coordena a criação transacional de um chamado de suporte ou retenção e registra o evento correspondente no outbox.
func (u *TicketUseCase) CreateTicket(ctx context.Context, atendimentoID int, title, description, priority, ticketType, contractID string) (int64, int, error) {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	if atendimentoID == 0 {
		rand.Seed(time.Now().UnixNano())
		atendimentoID = rand.Intn(9000) + 1000
	}

	status := "OPEN"
	assignedTo := "unassigned"
	if ticketType == "" {
		ticketType = "SUPPORT"
	}
	contractStatus := ""
	if ticketType == "RETENTION" {
		contractStatus = "ACTIVE"
	}

	t := &ticket.Ticket{
		AtendimentoID:  atendimentoID,
		Title:          title,
		Description:    description,
		Status:         status,
		AssignedTo:     assignedTo,
		Priority:       priority,
		Type:           ticketType,
		ContractID:     contractID,
		ContractStatus: contractStatus,
		UpdatedAt:      time.Now(),
	}

	ticketID, err := repo.Create(ctx, t)
	if err != nil {
		return 0, 0, fmt.Errorf("falha ao persistir chamado: %w", err)
	}

	payloadMap := map[string]interface{}{
		"atendimento_id":  atendimentoID,
		"title":           title,
		"description":     description,
		"status":          status,
		"assigned_to":     assignedTo,
		"priority":        priority,
		"type":            ticketType,
		"contract_id":     contractID,
		"contract_status": contractStatus,
	}
	payloadBytes, err := json.Marshal(payloadMap)
	if err != nil {
		return 0, 0, fmt.Errorf("falha ao serializar payload: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "ticket_created",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return 0, 0, fmt.Errorf("falha ao persistir outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("falha ao efetuar commit da transacao: %w", err)
	}

	return ticketID, atendimentoID, nil
}

// AssignTicket atribui um chamado a um agente específico e enfileira o evento transacional correspondente.
func (u *TicketUseCase) AssignTicket(ctx context.Context, ticketID int64, assignedTo string) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	t, err := repo.Get(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("falha ao obter chamado: %w", err)
	}

	t.AssignedTo = assignedTo
	t.UpdatedAt = time.Now()

	if err := repo.Update(ctx, t); err != nil {
		return fmt.Errorf("falha ao atualizar atribuição do chamado: %w", err)
	}

	payloadBytes, err := json.Marshal(map[string]interface{}{"assigned_to": assignedTo})
	if err != nil {
		return fmt.Errorf("falha ao serializar payload: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "ticket_assigned",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao salvar evento no outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// ForwardTicket encaminha um chamado para outro agente, atualizando o chamado antigo como FORWARDED e criando um novo chamado limpo vinculado ao mesmo atendimento.
func (u *TicketUseCase) ForwardTicket(ctx context.Context, ticketID int64, assignedTo string) (int64, int, error) {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	oldTicket, err := repo.Get(ctx, ticketID)
	if err != nil {
		return 0, 0, fmt.Errorf("chamado original nao encontrado: %w", err)
	}

	newForwardedStatus := "FORWARDED"
	oldTicket.Status = newForwardedStatus
	oldTicket.UpdatedAt = time.Now()

	if err := repo.Update(ctx, oldTicket); err != nil {
		return 0, 0, fmt.Errorf("falha ao atualizar status do chamado original: %w", err)
	}

	forwardPayload, err := json.Marshal(map[string]interface{}{"status": newForwardedStatus})
	if err != nil {
		return 0, 0, fmt.Errorf("falha ao serializar payload de encaminhamento: %w", err)
	}

	outboxEv1 := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "ticket_forwarded",
		Payload:       string(forwardPayload),
		CreatedAt:     time.Now(),
		Processed:     false,
	}
	if err := repo.SaveOutboxEvent(ctx, outboxEv1); err != nil {
		return 0, 0, fmt.Errorf("falha ao salvar outbox de encaminhamento: %w", err)
	}

	fwdTitle := oldTicket.Title
	if !strings.HasPrefix(oldTicket.Title, "FWD:") {
		fwdTitle = "FWD: " + oldTicket.Title
	}

	newStatus := "OPEN"
	newTicket := &ticket.Ticket{
		AtendimentoID:  oldTicket.AtendimentoID,
		Title:          fwdTitle,
		Description:    oldTicket.Description,
		Status:         newStatus,
		AssignedTo:     assignedTo,
		Priority:       oldTicket.Priority,
		Type:           oldTicket.Type,
		ContractID:     oldTicket.ContractID,
		ContractStatus: oldTicket.ContractStatus,
		UpdatedAt:      time.Now(),
	}

	newTicketID, err := repo.Create(ctx, newTicket)
	if err != nil {
		return 0, 0, fmt.Errorf("falha ao criar novo chamado encaminhado: %w", err)
	}

	newTicketPayload, err := json.Marshal(map[string]interface{}{
		"atendimento_id":  oldTicket.AtendimentoID,
		"title":           fwdTitle,
		"description":     oldTicket.Description,
		"status":          newStatus,
		"assigned_to":     assignedTo,
		"priority":        oldTicket.Priority,
		"type":            oldTicket.Type,
		"contract_id":     oldTicket.ContractID,
		"contract_status": oldTicket.ContractStatus,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("falha ao serializar payload do novo chamado: %w", err)
	}

	outboxEv2 := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   newTicketID,
		EventType:     "ticket_created",
		Payload:       string(newTicketPayload),
		CreatedAt:     time.Now(),
		Processed:     false,
	}
	if err := repo.SaveOutboxEvent(ctx, outboxEv2); err != nil {
		return 0, 0, fmt.Errorf("falha ao salvar outbox do novo chamado: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return newTicketID, oldTicket.AtendimentoID, nil
}

// ResolveTicket finaliza um chamado com o status de RESOLVED e gera o evento correspondente no outbox transacional.
func (u *TicketUseCase) ResolveTicket(ctx context.Context, ticketID int64) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	t, err := repo.Get(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("chamado nao encontrado: %w", err)
	}

	newStatus := "RESOLVED"
	t.Status = newStatus
	t.UpdatedAt = time.Now()

	if err := repo.Update(ctx, t); err != nil {
		return fmt.Errorf("falha ao atualizar chamado para resolvido: %w", err)
	}

	payloadBytes, err := json.Marshal(map[string]interface{}{"status": newStatus})
	if err != nil {
		return fmt.Errorf("falha ao serializar payload: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "ticket_resolved",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao persistir outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// ScheduleAppointment agenda uma visita técnica para um chamado, cancelando qualquer agendamento técnico anterior associado.
func (u *TicketUseCase) ScheduleAppointment(ctx context.Context, ticketID int64, technician string, scheduledTime time.Time) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	// Remove agendamento antigo se houver
	_ = repo.DeleteAppointmentByTicketID(ctx, ticketID)

	appt := &ticket.Appointment{
		TicketID:           ticketID,
		Technician:         technician,
		ScheduledTime:      scheduledTime,
		Status:             "SCHEDULED",
		CancellationReason: "",
	}

	if err := repo.SaveAppointment(ctx, appt); err != nil {
		return fmt.Errorf("falha ao persistir agendamento: %w", err)
	}

	payloadBytes, err := json.Marshal(map[string]interface{}{
		"technician":     technician,
		"scheduled_time": scheduledTime,
	})
	if err != nil {
		return fmt.Errorf("falha ao serializar payload: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "appointment_scheduled",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao persistir evento no outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// RescheduleAppointment altera a data e hora de um agendamento técnico pendente.
func (u *TicketUseCase) RescheduleAppointment(ctx context.Context, ticketID int64, scheduledTime time.Time) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	appt, err := repo.GetAppointmentByTicketID(ctx, ticketID)
	if err != nil || appt == nil {
		return fmt.Errorf("agendamento tecnico nao encontrado para o chamado %d: %w", ticketID, err)
	}

	appt.ScheduledTime = scheduledTime
	appt.Status = "SCHEDULED" // Reseta o status

	if err := repo.DeleteAppointmentByTicketID(ctx, ticketID); err != nil {
		return fmt.Errorf("falha ao limpar agendamento anterior para reagendamento: %w", err)
	}

	if err := repo.SaveAppointment(ctx, appt); err != nil {
		return fmt.Errorf("falha ao salvar novo agendamento reagendado: %w", err)
	}

	payloadBytes, err := json.Marshal(map[string]interface{}{"scheduled_time": scheduledTime})
	if err != nil {
		return fmt.Errorf("falha ao serializar payload: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "appointment_rescheduled",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao persistir evento no outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// CancelAppointment cancela uma visita técnica agendada registrando a justificativa de cancelamento.
func (u *TicketUseCase) CancelAppointment(ctx context.Context, ticketID int64, reason string) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	appt, err := repo.GetAppointmentByTicketID(ctx, ticketID)
	if err != nil || appt == nil {
		return fmt.Errorf("agendamento tecnico nao encontrado para cancelamento: %w", err)
	}

	appt.Status = "CANCELLED"
	appt.CancellationReason = reason

	if err := repo.DeleteAppointmentByTicketID(ctx, ticketID); err != nil {
		return fmt.Errorf("falha ao limpar agendamento anterior para cancelamento: %w", err)
	}

	if err := repo.SaveAppointment(ctx, appt); err != nil {
		return fmt.Errorf("falha ao salvar agendamento cancelado: %w", err)
	}

	payloadBytes, err := json.Marshal(map[string]interface{}{"reason": reason})
	if err != nil {
		return fmt.Errorf("falha ao serializar payload: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "appointment_cancelled",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao salvar no outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// ChangeAppointmentStatus modifica o status de trânsito/andamento de um agendamento técnico.
func (u *TicketUseCase) ChangeAppointmentStatus(ctx context.Context, ticketID int64, status string) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	appt, err := repo.GetAppointmentByTicketID(ctx, ticketID)
	if err != nil || appt == nil {
		return fmt.Errorf("agendamento tecnico nao encontrado: %w", err)
	}

	appt.Status = status

	if err := repo.DeleteAppointmentByTicketID(ctx, ticketID); err != nil {
		return fmt.Errorf("falha ao limpar agendamento anterior para mudanca de status: %w", err)
	}

	if err := repo.SaveAppointment(ctx, appt); err != nil {
		return fmt.Errorf("falha ao salvar agendamento com novo status: %w", err)
	}

	payloadBytes, err := json.Marshal(map[string]interface{}{"status": status})
	if err != nil {
		return fmt.Errorf("falha ao serializar payload: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "appointment_status_changed",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao salvar outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// CancelContract cancela transacionalmente o contrato de um chamado do tipo retenção (RETENTION).
func (u *TicketUseCase) CancelContract(ctx context.Context, ticketID int64) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	t, err := repo.Get(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("chamado nao encontrado: %w", err)
	}

	if t.Type != "RETENTION" {
		return fmt.Errorf("chamado com ID %d nao eh do tipo RETENTION", ticketID)
	}

	t.ContractStatus = "CANCELLED"
	t.UpdatedAt = time.Now()

	if err := repo.Update(ctx, t); err != nil {
		return fmt.Errorf("falha ao atualizar status do contrato: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "contract_cancelled",
		Payload:       "{}",
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao registrar outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// InjectError registra um evento de erro do sistema (system_error) no log histórico de eventos do chamado.
func (u *TicketUseCase) InjectError(ctx context.Context, ticketID int64, message string) error {
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return fmt.Errorf("falha ao iniciar transacao: %w", err)
	}
	defer tx.Rollback()

	repo := u.repoFactory.New(tx)

	payloadBytes, err := json.Marshal(map[string]interface{}{"message": message})
	if err != nil {
		return fmt.Errorf("falha ao serializar payload de erro: %w", err)
	}

	outboxEv := &ticket.OutboxEvent{
		AggregateType: "ticket",
		AggregateID:   ticketID,
		EventType:     "system_error",
		Payload:       string(payloadBytes),
		CreatedAt:     time.Now(),
		Processed:     false,
	}

	if err := repo.SaveOutboxEvent(ctx, outboxEv); err != nil {
		return fmt.Errorf("falha ao persistir erro no outbox: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transacao: %w", err)
	}

	return nil
}

// GetTicket carrega um chamado pelo seu identificador (operação de leitura direta no CRM).
func (u *TicketUseCase) GetTicket(ctx context.Context, id int64) (*ticket.Ticket, error) {
	repo := u.repoFactory.New(nil)
	return repo.Get(ctx, id)
}

// ListTickets lista todos os chamados cadastrados no CRM legado.
func (u *TicketUseCase) ListTickets(ctx context.Context) ([]*ticket.Ticket, error) {
	repo := u.repoFactory.New(nil)
	return repo.List(ctx)
}

// GetAppointmentByTicketID retorna o agendamento associado ao chamado.
func (u *TicketUseCase) GetAppointmentByTicketID(ctx context.Context, ticketID int64) (*ticket.Appointment, error) {
	repo := u.repoFactory.New(nil)
	return repo.GetAppointmentByTicketID(ctx, ticketID)
}
