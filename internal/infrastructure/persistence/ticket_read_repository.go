package persistence

import (
	"context"
	"fmt"
	"time"

	"crm-investigator/internal/domain/ticket"
	"crm-investigator/internal/infrastructure/database"

	"github.com/Masterminds/squirrel"
)

// ticketReadRepositoryImpl implementa concretamente a interface ticket.ReadRepository.
type ticketReadRepositoryImpl struct {
	dbConn *database.DbConn
}

// NewTicketReadRepository inicializa uma instância do repositório de leitura do Investigator.
func NewTicketReadRepository(dbConn *database.DbConn) ticket.ReadRepository {
	return &ticketReadRepositoryImpl{
		dbConn: dbConn,
	}
}

// SaveEvent persiste um evento histórico projetado no banco de dados de leitura, lidando com conflitos de ID para garantir idempotência.
func (r *ticketReadRepositoryImpl) SaveEvent(ctx context.Context, event ticket.Event) error {
	query := r.dbConn.Builder.Insert("ticket_events").
		Columns("event_id", "ticket_id", "event_type", "payload", "created_at").
		Values(event.ID, event.TicketID, event.EventType, string(event.Payload), event.CreatedAt)

	var sqlStr string
	var args []interface{}
	var err error

	if r.dbConn.Type == "postgres" {
		query = query.Suffix("ON CONFLICT (event_id) DO NOTHING")
		sqlStr, args, err = query.ToSql()
	} else {
		sqlStr, args, err = query.ToSql()
		if err == nil {
			// SQLite: Substitui o prefixo "INSERT INTO" por "INSERT OR IGNORE INTO"
			sqlStr = "INSERT OR IGNORE " + sqlStr[6:]
		}
	}

	if err != nil {
		return fmt.Errorf("falha ao construir query de projeção de evento: %w", err)
	}

	_, err = r.dbConn.DB.ExecContext(ctx, sqlStr, args...)
	if err != nil {
		return fmt.Errorf("falha ao executar query de persistência do evento: %w", err)
	}

	return nil
}

// ListTicketIDs retorna a lista de IDs distintos de chamados que possuem eventos catalogados no banco de leitura.
func (r *ticketReadRepositoryImpl) ListTicketIDs(ctx context.Context) ([]int, error) {
	query, args, err := r.dbConn.Builder.Select("DISTINCT ticket_id").From("ticket_events").ToSql()
	if err != nil {
		return nil, fmt.Errorf("falha ao construir query distinct ticket IDs: %w", err)
	}

	rows, err := r.dbConn.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("falha ao buscar IDs de chamados distintos: %w", err)
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

// GetEventsByTicketID retorna os eventos históricos associados a um chamado em ordem cronológica.
func (r *ticketReadRepositoryImpl) GetEventsByTicketID(ctx context.Context, ticketID int, asOf time.Time) ([]ticket.Event, error) {
	builder := r.dbConn.Builder.Select("event_id", "ticket_id", "event_type", "payload", "created_at").
		From("ticket_events").
		Where(squirrel.Eq{"ticket_id": ticketID}).
		OrderBy("created_at ASC", "event_id ASC")

	if !asOf.IsZero() {
		builder = builder.Where(squirrel.LtOrEq{"created_at": asOf})
	}

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("falha ao construir query select ticket events: %w", err)
	}

	rows, err := r.dbConn.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("falha ao buscar eventos do ticket: %w", err)
	}
	defer rows.Close()

	var events []ticket.Event
	for rows.Next() {
		var ev ticket.Event
		var payloadStr string
		err := rows.Scan(&ev.ID, &ev.TicketID, &ev.EventType, &payloadStr, &ev.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("falha ao escanear linha de evento: %w", err)
		}
		ev.Payload = []byte(payloadStr)
		events = append(events, ev)
	}

	return events, nil
}
