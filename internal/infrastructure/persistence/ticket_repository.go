package persistence

import (
	"context"
	"database/sql"
	"fmt"

	"crm-investigator/internal/domain/ticket"
	"crm-investigator/internal/infrastructure/database"

	"github.com/Masterminds/squirrel"
)

// ticketRepositoryImpl implementa concreteamente a interface ticket.Repository.
type ticketRepositoryImpl struct {
	dbConn *database.DbConn
	tx     *sql.Tx
}

// ticketRepositoryFactoryImpl implementa concreteamente a interface ticket.RepositoryFactory.
type ticketRepositoryFactoryImpl struct {
	dbConn *database.DbConn
}

// NewTicketRepositoryFactory cria uma nova fábrica para instanciar repositórios de chamados de escrita.
func NewTicketRepositoryFactory(dbConn *database.DbConn) ticket.RepositoryFactory {
	return &ticketRepositoryFactoryImpl{
		dbConn: dbConn,
	}
}

// New inicializa uma instância do repositório vinculada ou não a uma transação de banco de dados ativa.
func (f *ticketRepositoryFactoryImpl) New(tx ticket.Transaction) ticket.Repository {
	var sqlTx *sql.Tx
	if tx != nil {
		if concreteTx, ok := tx.(*database.SqlTxTransaction); ok {
			sqlTx = concreteTx.Tx
		}
	}
	return &ticketRepositoryImpl{
		dbConn: f.dbConn,
		tx:     sqlTx,
	}
}

// sqlContextExecutor define a interface comum para execução de queries com suporte a contexto.
type sqlContextExecutor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// getExecutor retorna o executor de banco adequado (transação ativa ou pool geral).
func (r *ticketRepositoryImpl) getExecutor() sqlContextExecutor {
	if r.tx != nil {
		return r.tx
	}
	return r.dbConn.DB
}

// Create insere um novo chamado de suporte na base do CRM legado.
func (r *ticketRepositoryImpl) Create(ctx context.Context, t *ticket.Ticket) (int64, error) {
	query := r.dbConn.Builder.Insert("tickets").
		Columns("atendimento_id", "title", "description", "status", "assigned_to", "priority", "type", "contract_id", "contract_status", "updated_at").
		Values(t.AtendimentoID, t.Title, t.Description, t.Status, t.AssignedTo, t.Priority, t.Type, t.ContractID, t.ContractStatus, t.UpdatedAt)

	var lastID int64
	var err error

	if r.dbConn.Type == "postgres" {
		query = query.Suffix("RETURNING id")
		sqlStr, args, errToSql := query.ToSql()
		if errToSql != nil {
			return 0, fmt.Errorf("falha ao construir query de inserção para postgres: %w", errToSql)
		}
		err = r.getExecutor().QueryRowContext(ctx, sqlStr, args...).Scan(&lastID)
	} else {
		sqlStr, args, errToSql := query.ToSql()
		if errToSql != nil {
			return 0, fmt.Errorf("falha ao construir query de inserção para sqlite: %w", errToSql)
		}
		res, execErr := r.getExecutor().ExecContext(ctx, sqlStr, args...)
		if execErr != nil {
			return 0, execErr
		}
		lastID, err = res.LastInsertId()
	}

	if err != nil {
		return 0, fmt.Errorf("falha ao executar inserção do ticket: %w", err)
	}

	return lastID, nil
}

// Get busca as informações de um chamado pelo seu ID.
func (r *ticketRepositoryImpl) Get(ctx context.Context, id int64) (*ticket.Ticket, error) {
	query, args, err := r.dbConn.Builder.Select("id", "atendimento_id", "title", "description", "status", "assigned_to", "priority", "type", "contract_id", "contract_status", "updated_at").
		From("tickets").
		Where(squirrel.Eq{"id": id}).ToSql()

	if err != nil {
		return nil, fmt.Errorf("falha ao construir query select ticket: %w", err)
	}

	var t ticket.Ticket
	row := r.getExecutor().QueryRowContext(ctx, query, args...)
	err = row.Scan(&t.ID, &t.AtendimentoID, &t.Title, &t.Description, &t.Status, &t.AssignedTo, &t.Priority, &t.Type, &t.ContractID, &t.ContractStatus, &t.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("ticket nao encontrado: %w", err)
	} else if err != nil {
		return nil, fmt.Errorf("erro ao carregar ticket: %w", err)
	}

	return &t, nil
}

// Update salva modificações efetuadas nos campos do chamado na base do CRM legado.
func (r *ticketRepositoryImpl) Update(ctx context.Context, t *ticket.Ticket) error {
	query, args, err := r.dbConn.Builder.Update("tickets").
		Set("status", t.Status).
		Set("assigned_to", t.AssignedTo).
		Set("contract_status", t.ContractStatus).
		Set("updated_at", t.UpdatedAt).
		Where(squirrel.Eq{"id": t.ID}).ToSql()

	if err != nil {
		return fmt.Errorf("falha ao construir query update ticket: %w", err)
	}

	res, err := r.getExecutor().ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("falha ao atualizar ticket: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("falha ao carregar linhas afetadas no update do ticket: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("nenhum ticket atualizado, id nao encontrado: %d", t.ID)
	}

	return nil
}

// SaveAppointment insere ou atualiza o agendamento de técnico do chamado.
func (r *ticketRepositoryImpl) SaveAppointment(ctx context.Context, appt *ticket.Appointment) error {
	query, args, err := r.dbConn.Builder.Insert("appointments").
		Columns("ticket_id", "technician", "scheduled_time", "status", "cancellation_reason").
		Values(appt.TicketID, appt.Technician, appt.ScheduledTime, appt.Status, appt.CancellationReason).ToSql()

	if err != nil {
		return fmt.Errorf("falha ao construir query de insert appointment: %w", err)
	}

	_, err = r.getExecutor().ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("falha ao persistir agendamento técnico: %w", err)
	}

	return nil
}

// DeleteAppointmentByTicketID remove todos os agendamentos técnicos ativos de um chamado específico.
func (r *ticketRepositoryImpl) DeleteAppointmentByTicketID(ctx context.Context, ticketID int64) error {
	query, args, err := r.dbConn.Builder.Delete("appointments").
		Where(squirrel.Eq{"ticket_id": ticketID}).ToSql()

	if err != nil {
		return fmt.Errorf("falha ao construir query de delete appointment: %w", err)
	}

	_, err = r.getExecutor().ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("falha ao remover agendamento técnico: %w", err)
	}

	return nil
}

// GetAppointmentByTicketID busca o agendamento ativo de técnico para um chamado.
func (r *ticketRepositoryImpl) GetAppointmentByTicketID(ctx context.Context, ticketID int64) (*ticket.Appointment, error) {
	query, args, err := r.dbConn.Builder.Select("technician", "scheduled_time", "status", "cancellation_reason").
		From("appointments").
		Where(squirrel.Eq{"ticket_id": ticketID}).ToSql()

	if err != nil {
		return nil, fmt.Errorf("falha ao construir query select appointment: %w", err)
	}

	var appt ticket.Appointment
	appt.TicketID = ticketID
	var cancellationReason sql.NullString

	err = r.getExecutor().QueryRowContext(ctx, query, args...).Scan(&appt.Technician, &appt.ScheduledTime, &appt.Status, &cancellationReason)
	if err == sql.ErrNoRows {
		return nil, nil // Sem agendamentos ativos
	} else if err != nil {
		return nil, fmt.Errorf("falha ao buscar agendamento: %w", err)
	}

	appt.CancellationReason = cancellationReason.String
	return &appt, nil
}

// SaveOutboxEvent persiste um evento de domínio no outbox transacional na mesma transação.
func (r *ticketRepositoryImpl) SaveOutboxEvent(ctx context.Context, event *ticket.OutboxEvent) error {
	query, args, err := r.dbConn.Builder.Insert("outbox_events").
		Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
		Values(event.AggregateType, event.AggregateID, event.EventType, event.Payload, event.CreatedAt, event.Processed).ToSql()

	if err != nil {
		return fmt.Errorf("falha ao construir query de insert outbox: %w", err)
	}

	_, err = r.getExecutor().ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("falha ao persistir evento no outbox transacional: %w", err)
	}

	return nil
}

// List retorna a listagem completa de chamados do CRM legado.
func (r *ticketRepositoryImpl) List(ctx context.Context) ([]*ticket.Ticket, error) {
	query, args, err := r.dbConn.Builder.Select("id", "atendimento_id", "title", "description", "status", "assigned_to", "priority", "type", "contract_id", "contract_status", "updated_at").
		From("tickets").
		OrderBy("id DESC").ToSql()

	if err != nil {
		return nil, fmt.Errorf("falha ao construir query select list tickets: %w", err)
	}

	rows, err := r.getExecutor().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar lista de chamados: %w", err)
	}
	defer rows.Close()

	var list []*ticket.Ticket
	for rows.Next() {
		var t ticket.Ticket
		err := rows.Scan(&t.ID, &t.AtendimentoID, &t.Title, &t.Description, &t.Status, &t.AssignedTo, &t.Priority, &t.Type, &t.ContractID, &t.ContractStatus, &t.UpdatedAt)
		if err != nil {
			continue
		}
		list = append(list, &t)
	}

	return list, nil
}

// ListUnprocessedOutboxEvents busca os eventos do outbox ainda não processados pela fila de transmissão.
func (r *ticketRepositoryImpl) ListUnprocessedOutboxEvents(ctx context.Context, limit int) ([]*ticket.OutboxEvent, error) {
	query, args, err := r.dbConn.Builder.Select("id", "aggregate_type", "aggregate_id", "event_type", "payload", "created_at").
		From("outbox_events").
		Where(squirrel.Eq{"processed": false}).
		OrderBy("id ASC").
		Limit(uint64(limit)).ToSql()

	if err != nil {
		return nil, fmt.Errorf("falha ao construir query select list unprocessed outbox: %w", err)
	}

	rows, err := r.getExecutor().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar lista de outbox não processados: %w", err)
	}
	defer rows.Close()

	var list []*ticket.OutboxEvent
	for rows.Next() {
		var ev ticket.OutboxEvent
		err := rows.Scan(&ev.ID, &ev.AggregateType, &ev.AggregateID, &ev.EventType, &ev.Payload, &ev.CreatedAt)
		if err != nil {
			continue
		}
		list = append(list, &ev)
	}

	return list, nil
}

// MarkOutboxEventAsProcessed define um evento do outbox transacional como enviado/processado.
func (r *ticketRepositoryImpl) MarkOutboxEventAsProcessed(ctx context.Context, id int64) error {
	query, args, err := r.dbConn.Builder.Update("outbox_events").
		Set("processed", true).
		Where(squirrel.Eq{"id": id}).ToSql()

	if err != nil {
		return fmt.Errorf("falha ao construir query update outbox processed: %w", err)
	}

	res, err := r.getExecutor().ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("falha ao atualizar status do outbox: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("falha ao ler linhas afetadas no update do outbox: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("nenhum evento do outbox atualizado, id nao encontrado: %d", id)
	}

	return nil
}
