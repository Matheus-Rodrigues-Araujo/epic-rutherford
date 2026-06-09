package rabbitmq

import (
	"fmt"
	"os"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQConn encapsula a conexão amqp ativa e o canal de comunicação aberto com o RabbitMQ.
type RabbitMQConn struct {
	Conn    *amqp.Connection
	Channel *amqp.Channel
}

// InitRabbitMQ estabelece a conexão e cria um canal de comunicação com o broker de mensagens RabbitMQ.
// Caso a variável de ambiente RABBITMQ_URL não esteja preenchida, assume o endereço padrão de localhost.
func InitRabbitMQ() (*RabbitMQConn, error) {
	url := os.Getenv("RABBITMQ_URL")
	if url == "" {
		url = "amqp://guest:guest@localhost:5672/"
	}

	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("falha ao conectar no RabbitMQ em %s: %w", url, err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("falha ao abrir canal de comunicacao no RabbitMQ: %w", err)
	}

	return &RabbitMQConn{
		Conn:    conn,
		Channel: ch,
	}, nil
}

// Close fecha o canal de comunicação e encerra a conexão de rede com o RabbitMQ de forma segura.
func (r *RabbitMQConn) Close() {
	if r.Channel != nil {
		_ = r.Channel.Close()
	}
	if r.Conn != nil {
		_ = r.Conn.Close()
	}
}
