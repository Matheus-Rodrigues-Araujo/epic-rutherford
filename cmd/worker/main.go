package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"crm-investigator/internal/application/ticket"
	"crm-investigator/internal/infrastructure/database"
	"crm-investigator/internal/infrastructure/persistence"
	"crm-investigator/internal/infrastructure/rabbitmq"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQPublisher implementa o ticket.EventPublisher enviando mensagens para a fila do RabbitMQ.
type RabbitMQPublisher struct {
	rmqConn *rabbitmq.RabbitMQConn
}

// Publish declara a fila caso necessário e publica a mensagem JSON de forma persistente.
func (p *RabbitMQPublisher) Publish(ctx context.Context, eventJSON []byte) error {
	queueName := "ticket_events"
	_, err := p.rmqConn.Channel.QueueDeclare(
		queueName,
		true,  // durável
		false, // delete when unused
		false, // exclusivo
		false, // no-wait
		nil,
	)
	if err != nil {
		return fmt.Errorf("falha ao declarar fila no publisher: %w", err)
	}

	err = p.rmqConn.Channel.PublishWithContext(
		ctx,
		"",        // exchange
		queueName, // routing key (nome da fila)
		false,
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			Body:         eventJSON,
			DeliveryMode: amqp.Persistent,
		},
	)
	if err != nil {
		return fmt.Errorf("falha ao publicar mensagem no amqp: %w", err)
	}

	return nil
}

// HTTPPublisher implementa o ticket.EventPublisher enviando requisições POST HTTP diretas para a API.
type HTTPPublisher struct {
	apiURL string
	client *http.Client
}

// Publish realiza uma requisição POST enviando o payload do evento para o endpoint de projeção da API.
func (p *HTTPPublisher) Publish(ctx context.Context, eventJSON []byte) error {
	url := fmt.Sprintf("%s/api/projector/events", p.apiURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(eventJSON))
	if err != nil {
		return fmt.Errorf("falha ao criar requisicao post: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("falha na requisicao http post para o projector: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("projector retornou codigo de status invalido: %d", resp.StatusCode)
	}

	return nil
}

func main() {
	// Inicializa banco de escrita (CRM)
	dbConn, err := database.InitDB("legacy_crm", "./legacy_crm.db")
	if err != nil {
		log.Fatalf("Worker: falha ao inicializar o banco de dados: %v", err)
	}
	defer dbConn.DB.Close()

	log.Printf("Worker conectado ao banco do CRM legado (Tipo: %s)", dbConn.Type)

	var pub ticket.EventPublisher

	// Inicializa conexão com RabbitMQ
	rmq, err := rabbitmq.InitRabbitMQ()
	if err != nil {
		log.Printf("Worker: conexao com RabbitMQ falhou: %v", err)
		log.Printf("Worker: entrando em modo fallback de transmissao via HTTP POST direta.")

		apiURL := os.Getenv("API_URL")
		if apiURL == "" {
			apiURL = "http://localhost:8080"
		}
		pub = &HTTPPublisher{
			apiURL: apiURL,
			client: &http.Client{Timeout: 5 * time.Second},
		}
	} else {
		defer rmq.Close()
		log.Printf("Worker conectado ao RabbitMQ com sucesso.")
		pub = &RabbitMQPublisher{rmqConn: rmq}
	}

	// Inicializa o repositório de escrita e o WorkerService
	repoFactory := persistence.NewTicketRepositoryFactory(dbConn)
	repo := repoFactory.New(nil) // Operação sem transação de escopo longo ativa no início
	workerService := ticket.NewWorkerService(repo, pub)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	log.Println("Worker de Outbox em execucao. Escaneando outbox_events a cada 2s...")

	ctx := context.Background()
	for range ticker.C {
		if err := workerService.ProcessOutbox(ctx); err != nil {
			log.Printf("Worker: falha ao processar outbox: %v", err)
		}
	}
}
