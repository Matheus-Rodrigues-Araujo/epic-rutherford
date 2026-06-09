package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"crm-investigator/internal/domain/ticket"
)

// EventPublisher define a interface para envio de eventos de chamados do outbox para o broker ou API.
type EventPublisher interface {
	// Publish envia a representação em bytes do evento para o destino correspondente.
	Publish(ctx context.Context, eventJSON []byte) error
}

// WorkerService coordena o consumo de eventos da tabela de outbox do CRM e seu envio para o sistema de leitura.
type WorkerService struct {
	repo      ticket.Repository
	publisher EventPublisher
}

// NewWorkerService inicializa uma nova instância do serviço do worker de outbox.
func NewWorkerService(repo ticket.Repository, publisher EventPublisher) *WorkerService {
	return &WorkerService{
		repo:      repo,
		publisher: publisher,
	}
}

// ProcessOutbox carrega os eventos pendentes de transmissão do outbox e os encaminha via publicador injetado.
func (s *WorkerService) ProcessOutbox(ctx context.Context) error {
	events, err := s.repo.ListUnprocessedOutboxEvents(ctx, 100)
	if err != nil {
		return fmt.Errorf("falha ao listar eventos pendentes do outbox: %w", err)
	}

	if len(events) == 0 {
		return nil
	}

	log.Printf("Processando %d eventos pendentes no outbox transacional...", len(events))

	for _, ev := range events {
		eventData := map[string]interface{}{
			"id":         ev.ID,
			"ticket_id":  ev.AggregateID,
			"event_type": ev.EventType,
			"payload":    json.RawMessage(ev.Payload),
			"created_at": ev.CreatedAt,
		}

		eventJSON, err := json.Marshal(eventData)
		if err != nil {
			log.Printf("Worker: falha ao converter evento ID %d para JSON: %v", ev.ID, err)
			continue
		}

		if err := s.publisher.Publish(ctx, eventJSON); err != nil {
			log.Printf("Worker: falha ao transmitir evento ID %d: %v. Sera retentado na proxima iteracao.", ev.ID, err)
			continue
		}

		if err := s.repo.MarkOutboxEventAsProcessed(ctx, ev.ID); err != nil {
			log.Printf("Worker: falha ao marcar evento ID %d como processado no banco: %v", ev.ID, err)
		} else {
			log.Printf("Worker: evento ID %d processado e transmitido com sucesso.", ev.ID)
		}
	}

	return nil
}
