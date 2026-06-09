package ticket

import (
	"context"

	"crm-investigator/internal/domain/ticket"
)

// ProjectorUseCase gerencia os casos de uso de projeção e persistência do lado de leitura do Investigator.
type ProjectorUseCase struct {
	readRepo ticket.ReadRepository
}

// NewProjectorUseCase inicializa um novo caso de uso para projeção de eventos.
func NewProjectorUseCase(readRepo ticket.ReadRepository) *ProjectorUseCase {
	return &ProjectorUseCase{
		readRepo: readRepo,
	}
}

// ProjectEvent processa e persiste um evento do ticket na base de leitura de maneira idempotente.
func (u *ProjectorUseCase) ProjectEvent(ctx context.Context, event ticket.Event) error {
	return u.readRepo.SaveEvent(ctx, event)
}
