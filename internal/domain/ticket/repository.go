package ticket

import (
	"context"
	"time"
)

// Transaction representa uma transação de banco de dados ativa no sistema de escrita.
type Transaction interface {
	// Commit confirma as alterações da transação no banco de dados.
	Commit() error
	// Rollback desfaz as alterações da transação caso tenha ocorrido um erro ou pânico.
	Rollback() error
}

// DBTransactionManager define a interface para gerenciamento de transações no banco de dados.
type DBTransactionManager interface {
	// NewTransaction inicia uma nova transação associada ao contexto fornecido.
	NewTransaction(ctx context.Context) (Transaction, error)
}

// Repository define as operações de persistência e consulta no banco de dados de escrita (CRM).
type Repository interface {
	// Create persiste um novo chamado no banco de dados de escrita.
	Create(ctx context.Context, ticket *Ticket) (int64, error)
	// Get busca os dados de um chamado pelo seu ID único.
	Get(ctx context.Context, id int64) (*Ticket, error)
	// Update atualiza os dados cadastrais e de estado de um chamado existente.
	Update(ctx context.Context, ticket *Ticket) error
	// SaveAppointment insere ou atualiza o agendamento de técnico de um chamado.
	SaveAppointment(ctx context.Context, appt *Appointment) error
	// DeleteAppointmentByTicketID remove o agendamento de técnico ativo de um chamado.
	DeleteAppointmentByTicketID(ctx context.Context, ticketID int64) error
	// GetAppointmentByTicketID busca o agendamento técnico atual de um chamado específico.
	GetAppointmentByTicketID(ctx context.Context, ticketID int64) (*Appointment, error)
	// SaveOutboxEvent insere um novo evento na tabela de outbox transacional para envio assíncrono.
	SaveOutboxEvent(ctx context.Context, event *OutboxEvent) error
	// List retorna a listagem completa de chamados cadastrados na base de escrita.
	List(ctx context.Context) ([]*Ticket, error)
	// ListUnprocessedOutboxEvents busca os eventos do outbox que ainda não foram transmitidos.
	ListUnprocessedOutboxEvents(ctx context.Context, limit int) ([]*OutboxEvent, error)
	// MarkOutboxEventAsProcessed marca um evento do outbox como processado/transmitido.
	MarkOutboxEventAsProcessed(ctx context.Context, id int64) error
}

// RepositoryFactory define o contrato para inicialização de repositórios vinculados a transações ativas.
type RepositoryFactory interface {
	// New cria e retorna uma nova instância do repositório utilizando a transação ativa fornecida.
	New(tx Transaction) Repository
}

// ReadRepository define os contratos de persistência e consulta para a projeção e leitura de eventos (Investigator).
type ReadRepository interface {
	// SaveEvent persiste um evento histórico projetado no banco de dados de leitura.
	SaveEvent(ctx context.Context, event Event) error
	// ListTicketIDs retorna a lista de identificadores únicos de todos os chamados com eventos projetados.
	ListTicketIDs(ctx context.Context) ([]int, error)
	// GetEventsByTicketID carrega todos os eventos históricos de um chamado filtrados opcionalmente por limite de tempo.
	GetEventsByTicketID(ctx context.Context, ticketID int, asOf time.Time) ([]Event, error)
}
