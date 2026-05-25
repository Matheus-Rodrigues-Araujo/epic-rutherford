package projector

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"crm-investigator/internal/domain"
	"crm-investigator/internal/infrastructure"
)

// ProjectEvent inserts the event into the read-side database.
// It handles unique constraint conflicts on event_id to ensure idempotency.
func ProjectEvent(dbConn *infrastructure.DbConn, event domain.Event) error {
	query := dbConn.Builder.Insert("ticket_events").
		Columns("event_id", "ticket_id", "event_type", "payload", "created_at").
		Values(event.ID, event.TicketID, event.EventType, string(event.Payload), event.CreatedAt)

	var sqlStr string
	var args []interface{}
	var err error

	if dbConn.Type == "postgres" {
		query = query.Suffix("ON CONFLICT (event_id) DO NOTHING")
		sqlStr, args, err = query.ToSql()
	} else {
		// SQLite: Replace "INSERT INTO" with "INSERT OR IGNORE INTO"
		sqlStr, args, err = query.ToSql()
		if err == nil {
			sqlStr = "INSERT OR IGNORE " + sqlStr[6:]
		}
	}

	if err != nil {
		return fmt.Errorf("failed to build SQL for projecting event: %w", err)
	}

	_, err = dbConn.DB.Exec(sqlStr, args...)
	if err != nil {
		return fmt.Errorf("failed to execute projecting query: %w", err)
	}

	return nil
}

// StartConsumer starts consuming events from RabbitMQ and projects them to the read database.
func StartConsumer(ctx context.Context, dbConn *infrastructure.DbConn, rmq *infrastructure.RabbitMQConn) {
	queueName := "ticket_events"

	_, err := rmq.Channel.QueueDeclare(
		queueName,
		true,  // durable
		false, // delete when unused
		false, // exclusive
		false, // no-wait
		nil,
	)
	if err != nil {
		log.Printf("Projector failed to declare queue: %v", err)
		return
	}

	msgs, err := rmq.Channel.Consume(
		queueName,
		"",    // consumer
		true,  // auto-ack (at-least-once; we rely on DB unique constraints for idempotency)
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		log.Printf("Projector failed to start consuming: %v", err)
		return
	}

	log.Println("Projector RabbitMQ consumer loop started successfully.")

	go func() {
		for {
			select {
			case msg, ok := <-msgs:
				if !ok {
					log.Println("RabbitMQ message channel closed.")
					return
				}

				var ev domain.Event
				if err := json.Unmarshal(msg.Body, &ev); err != nil {
					log.Printf("Failed to unmarshal RabbitMQ event payload: %v", err)
					continue
				}

				if err := ProjectEvent(dbConn, ev); err != nil {
					log.Printf("Failed to project event ID %d: %v", ev.ID, err)
				} else {
					log.Printf("Projector (RabbitMQ) successfully persisted event ID %d (Ticket ID %d)", ev.ID, ev.TicketID)
				}

			case <-ctx.Done():
				log.Println("Projector consumer loop stopped.")
				return
			}
		}
	}()
}
