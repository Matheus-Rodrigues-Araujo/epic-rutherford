package infrastructure

import (
	"fmt"
	"os"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQConn wraps the RabbitMQ connection and channel.
type RabbitMQConn struct {
	Conn    *amqp.Connection
	Channel *amqp.Channel
}

// InitRabbitMQ establishes connection to RabbitMQ server.
func InitRabbitMQ() (*RabbitMQConn, error) {
	url := os.Getenv("RABBITMQ_URL")
	if url == "" {
		url = "amqp://guest:guest@localhost:5672/"
	}

	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("failed to dial RabbitMQ at %s: %w", url, err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to open a channel: %w", err)
	}

	return &RabbitMQConn{
		Conn:    conn,
		Channel: ch,
	}, nil
}

// Close closes the RabbitMQ channel and connection.
func (r *RabbitMQConn) Close() {
	if r.Channel != nil {
		_ = r.Channel.Close()
	}
	if r.Conn != nil {
		_ = r.Conn.Close()
	}
}
