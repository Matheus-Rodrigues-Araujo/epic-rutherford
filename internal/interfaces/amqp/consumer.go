package amqp

import (
	"context"
	"encoding/json"
	"log"

	"crm-investigator/internal/application/ticket"
	domain "crm-investigator/internal/domain/ticket"
	"crm-investigator/internal/infrastructure/rabbitmq"
)

// TicketEventConsumer gerencia a escuta de eventos na fila do RabbitMQ e aciona o caso de uso de projeção.
type TicketEventConsumer struct {
	projectorUc *ticket.ProjectorUseCase
	rmqConn     *rabbitmq.RabbitMQConn
}

// NewTicketEventConsumer cria uma nova instância do consumidor de eventos AMQP.
func NewTicketEventConsumer(projectorUc *ticket.ProjectorUseCase, rmqConn *rabbitmq.RabbitMQConn) *TicketEventConsumer {
	return &TicketEventConsumer{
		projectorUc: projectorUc,
		rmqConn:     rmqConn,
	}
}

// Start inicia o consumo de eventos de chamados a partir da fila "ticket_events" de forma assíncrona.
func (c *TicketEventConsumer) Start(ctx context.Context) {
	queueName := "ticket_events"

	_, err := c.rmqConn.Channel.QueueDeclare(
		queueName,
		true,  // durável
		false, // autodelete quando inativo
		false, // exclusivo
		false, // no-wait
		nil,
	)
	if err != nil {
		log.Printf("Consumidor AMQP: falha ao declarar fila %s: %v", queueName, err)
		return
	}

	msgs, err := c.rmqConn.Channel.Consume(
		queueName,
		"",    // identificador do consumidor
		true,  // auto-ack
		false, // exclusivo
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		log.Printf("Consumidor AMQP: falha ao assinar fila %s: %v", queueName, err)
		return
	}

	log.Println("Consumidor AMQP: loop de escuta iniciado com sucesso.")

	go func() {
		for {
			select {
			case msg, ok := <-msgs:
				if !ok {
					log.Println("Consumidor AMQP: canal de mensagens do RabbitMQ foi fechado.")
					return
				}

				var ev domain.Event
				if err := json.Unmarshal(msg.Body, &ev); err != nil {
					log.Printf("Consumidor AMQP: falha ao desserializar payload da mensagem: %v", err)
					continue
				}

				if err := c.projectorUc.ProjectEvent(ctx, ev); err != nil {
					log.Printf("Consumidor AMQP: erro ao projetar evento ID %d: %v", ev.ID, err)
				} else {
					log.Printf("Consumidor AMQP: evento ID %d (Ticket ID %d) projetado com sucesso.", ev.ID, ev.TicketID)
				}

			case <-ctx.Done():
				log.Println("Consumidor AMQP: loop de escuta finalizado via contexto.")
				return
			}
		}
	}()
}
