package ticket

import (
	"context"
	"fmt"
	"log"
	"time"

	"crm-investigator/internal/domain/ticket"
)

// QueryUseCase gerencia as consultas de chamados do lado de leitura do Investigator.
type QueryUseCase struct {
	readRepo ticket.ReadRepository
}

// NewQueryUseCase inicializa um novo caso de uso para consulta de chamados.
func NewQueryUseCase(readRepo ticket.ReadRepository) *QueryUseCase {
	return &QueryUseCase{
		readRepo: readRepo,
	}
}

// ListTickets lista os chamados reconstruídos a partir de seus eventos, filtrando pelo status atual.
// Com status vazio, retorna todos. Um chamado cujos eventos falharem é registrado em log e ignorado.
func (u *QueryUseCase) ListTickets(ctx context.Context, status string) ([]ticket.TicketState, error) {
	if status != "" {
		if err := ticket.ValidateStatus(status); err != nil {
			return nil, fmt.Errorf("falha ao validar o filtro: %w", err)
		}
	}

	ticketIDs, err := u.readRepo.ListTicketIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("falha ao buscar ids dos chamados: %w", err)
	}

	tickets := make([]ticket.TicketState, 0)
	for _, id := range ticketIDs {
		// Interrompe quando o cliente desiste, como ao trocar de filtro rapidamente
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("listagem de chamados interrompida: %w", err)
		}
		events, err := u.readRepo.GetEventsByTicketID(ctx, id, time.Time{})
		if err != nil {
			log.Printf("Falha ao carregar eventos do chamado %d: %v", id, err)
			continue
		}
		state := ticket.Reconstruct(events)
		if status == "" || state.Status == status {
			tickets = append(tickets, state)
		}
	}

	return tickets, nil
}
