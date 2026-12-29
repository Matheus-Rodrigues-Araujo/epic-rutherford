package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"crm-investigator/internal/domain/ticket"
)

// fakeReadRepository simula o banco de leitura e conta as consultas recebidas.
type fakeReadRepository struct {
	ids     []int
	events  map[int][]ticket.Event
	failIDs error
	failID  int
	calls   int
}

func (r *fakeReadRepository) SaveEvent(ctx context.Context, event ticket.Event) error {
	return nil
}

func (r *fakeReadRepository) ListTicketIDs(ctx context.Context) ([]int, error) {
	r.calls++
	return r.ids, r.failIDs
}

func (r *fakeReadRepository) GetEventsByTicketID(ctx context.Context, ticketID int, asOf time.Time) ([]ticket.Event, error) {
	r.calls++
	if ticketID == r.failID {
		return nil, errors.New("falha simulada")
	}
	return r.events[ticketID], nil
}

func event(ticketID int, eventType, payload string) ticket.Event {
	return ticket.Event{TicketID: ticketID, EventType: eventType, Payload: json.RawMessage(payload)}
}

// newFakeRepository cria um chamado aberto (1), um encaminhado (2) e outro aberto (3).
func newFakeRepository() *fakeReadRepository {
	return &fakeReadRepository{
		ids: []int{1, 2, 3},
		events: map[int][]ticket.Event{
			1: {event(1, "ticket_created", `{"status": "OPEN"}`)},
			2: {event(2, "ticket_created", `{"status": "OPEN"}`), event(2, "ticket_forwarded", `{"status": "FORWARDED"}`)},
			3: {event(3, "ticket_created", `{"status": "OPEN"}`)},
		},
	}
}

func idsOf(tickets []ticket.TicketState) []int {
	ids := []int{}
	for _, t := range tickets {
		ids = append(ids, t.ID)
	}
	return ids
}

// TestListTickets testa o filtro pelo status atual, a listagem completa e a lista vazia.
func TestListTickets(t *testing.T) {
	cases := []struct {
		name     string
		status   string
		expected []int
	}{
		{"filtra pelo status atual, não pelo de criação", "OPEN", []int{1, 3}},
		{"filtra encaminhados", "FORWARDED", []int{2}},
		{"sem status retorna todos", "", []int{1, 2, 3}},
		{"status sem chamados retorna lista vazia", "RESOLVED", []int{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tickets, err := NewQueryUseCase(newFakeRepository()).ListTickets(context.Background(), tc.status)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			if tickets == nil {
				t.Fatal("Expected a non-nil list, so the API returns [] instead of null")
			}
			if got := idsOf(tickets); !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("Expected tickets %v, got %v", tc.expected, got)
			}
		})
	}
}

// TestListTicketsInvalidStatus testa que um status inválido é recusado sem consultar o banco.
func TestListTicketsInvalidStatus(t *testing.T) {
	repo := newFakeRepository()
	_, err := NewQueryUseCase(repo).ListTickets(context.Background(), "XYZ")
	if !errors.Is(err, ticket.ErrInvalidStatus) {
		t.Errorf("Expected ErrInvalidStatus, got %v", err)
	}
	if repo.calls != 0 {
		t.Errorf("Expected no database calls, got %d", repo.calls)
	}
}

// TestListTicketsRepositoryFailures testa a falha ao buscar ids e a falha isolada de um chamado.
func TestListTicketsRepositoryFailures(t *testing.T) {
	repo := newFakeRepository()
	repo.failIDs = errors.New("banco fora do ar")
	if _, err := NewQueryUseCase(repo).ListTickets(context.Background(), ""); !errors.Is(err, repo.failIDs) {
		t.Errorf("Expected wrapped repository error, got %v", err)
	}

	repo = newFakeRepository()
	repo.failID = 1
	tickets, err := NewQueryUseCase(repo).ListTickets(context.Background(), "OPEN")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if got := idsOf(tickets); !reflect.DeepEqual(got, []int{3}) {
		t.Errorf("Expected only ticket 3, got %v", got)
	}
}

// TestListTicketsCanceled testa que a listagem para quando a requisição é cancelada.
func TestListTicketsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo := newFakeRepository()
	if _, err := NewQueryUseCase(repo).ListTickets(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled, got %v", err)
	}
	if repo.calls != 1 {
		t.Errorf("Expected only the id query, got %d calls", repo.calls)
	}
}
