package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"crm-investigator/internal/infrastructure"

	"github.com/Masterminds/squirrel"
	amqp "github.com/rabbitmq/amqp091-go"
)

type OutboxEvent struct {
	ID            int64
	AggregateType string
	AggregateID   int64
	EventType     string
	Payload       string
	CreatedAt     time.Time
}

func main() {
	// Initialize Legacy DB connection
	dbConn, err := infrastructure.InitDB("legacy_crm", "./legacy_crm.db")
	if err != nil {
		log.Fatalf("Failed to initialize legacy database for worker: %v", err)
	}
	defer dbConn.DB.Close()

	log.Printf("Worker connected to legacy database (Type: %s)", dbConn.Type)

	// Try initializing RabbitMQ
	var rmq *infrastructure.RabbitMQConn
	useHTTPFallback := false

	rmq, err = infrastructure.InitRabbitMQ()
	if err != nil {
		log.Printf("RabbitMQ initialization failed: %v", err)
		log.Printf("Worker will fall back to direct HTTP forwarding to the API server.")
		useHTTPFallback = true
	} else {
		defer rmq.Close()
		log.Printf("Worker connected to RabbitMQ successfully.")
	}

	apiURL := os.Getenv("API_URL")
	if apiURL == "" {
		apiURL = "http://localhost:8080"
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	log.Println("Outbox Worker daemon started. Polling outbox_events every 2s...")

	for range ticker.C {
		processOutbox(dbConn, rmq, useHTTPFallback, apiURL)
	}
}

func processOutbox(dbConn *infrastructure.DbConn, rmq *infrastructure.RabbitMQConn, useHTTPFallback bool, apiURL string) {
	// 1. Fetch unprocessed events
	query, args, err := dbConn.Builder.Select("id", "aggregate_type", "aggregate_id", "event_type", "payload", "created_at").
		From("outbox_events").
		Where(squirrel.Eq{"processed": false}).
		OrderBy("id ASC").
		Limit(100).ToSql()

	if err != nil {
		log.Printf("Failed to build SQL query: %v", err)
		return
	}

	rows, err := dbConn.DB.Query(query, args...)
	if err != nil {
		log.Printf("Failed to query outbox: %v", err)
		return
	}
	defer rows.Close()

	var events []OutboxEvent
	for rows.Next() {
		var ev OutboxEvent
		err := rows.Scan(&ev.ID, &ev.AggregateType, &ev.AggregateID, &ev.EventType, &ev.Payload, &ev.CreatedAt)
		if err != nil {
			log.Printf("Failed to scan row: %v", err)
			continue
		}
		events = append(events, ev)
	}

	if len(events) == 0 {
		return
	}

	log.Printf("Found %d unprocessed outbox events. Processing...", len(events))

	for _, ev := range events {
		// Map event to standard JSON structure
		eventData := map[string]interface{}{
			"id":         ev.ID,
			"ticket_id":  ev.AggregateID,
			"event_type": ev.EventType,
			"payload":    json.RawMessage(ev.Payload),
			"created_at": ev.CreatedAt,
		}

		eventJSON, err := json.Marshal(eventData)
		if err != nil {
			log.Printf("Failed to marshal event ID %d: %v", ev.ID, err)
			continue
		}

		success := false
		if !useHTTPFallback && rmq != nil && rmq.Channel != nil {
			// Publish to RabbitMQ
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			queueName := "ticket_events"
			_, err = rmq.Channel.QueueDeclare(
				queueName,
				true,  // durable
				false, // delete when unused
				false, // exclusive
				false, // no-wait
				nil,
			)
			if err == nil {
				err = rmq.Channel.PublishWithContext(
					ctx,
					"",        // exchange
					queueName, // routing key (queue name)
					false,
					false,
					amqp.Publishing{
						ContentType:  "application/json",
						Body:         eventJSON,
						DeliveryMode: amqp.Persistent,
					},
				)
			}
			cancel()

			if err != nil {
				log.Printf("Failed to publish event ID %d to RabbitMQ: %v. Retrying next loop.", ev.ID, err)
				continue
			}
			success = true
		} else {
			// Publish via HTTP POST to the API Projector route
			url := fmt.Sprintf("%s/api/projector/events", apiURL)
			req, err := http.NewRequest("POST", url, bytes.NewBuffer(eventJSON))
			if err != nil {
				log.Printf("Failed to create HTTP request for event ID %d: %v", ev.ID, err)
				continue
			}
			req.Header.Set("Content-Type", "application/json")

			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Do(req)
			if err != nil {
				log.Printf("HTTP request failed for event ID %d: %v", ev.ID, err)
				continue
			}
			resp.Body.Close()

			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
				log.Printf("API returned error status %d for event ID %d", resp.StatusCode, ev.ID)
				continue
			}
			success = true
		}

		if success {
			// Mark event as processed in the legacy DB
			updateQuery, updateArgs, err := dbConn.Builder.Update("outbox_events").
				Set("processed", true).
				Where(squirrel.Eq{"id": ev.ID}).ToSql()

			if err != nil {
				log.Printf("Failed to build update query: %v", err)
				continue
			}

			_, err = dbConn.DB.Exec(updateQuery, updateArgs...)
			if err != nil {
				log.Printf("Failed to mark event ID %d as processed: %v", ev.ID, err)
			} else {
				log.Printf("Successfully processed and forwarded event ID %d", ev.ID)
			}
		}
	}
}
