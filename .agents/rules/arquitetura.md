---
trigger: always_on
---

# Architecture Rules

This document specifies the architectural constraints, directory layout, and coding standards for this project. These rules must be strictly followed to ensure maintainability, scalability, and consistency across the codebase.

---

## 1. Directory Structure & Layers

The project follows a layered architecture inspired by Clean Architecture and Hexagonal Architecture. To ensure idiomatic Go design and prevent package name conflicts, **do not create generic packages named `entity`, `data`, or `helper`**. Instead, name packages directly after their specific domain or technology.

```text
internal/
├── domain/                  # Enterprise business rules (Pure Go, no external dependencies)
│   └── car/
│       ├── model.go         # Structs, types, and rich domain behaviors
│       ├── repository.go    # Interface definitions (contracts) for storage
│       └── service.go       # Core business logic, domain validations, and calculations
│
├── infrastructure/          # External technologies, frameworks, and drivers
│   ├── database/
│   │   └── db.go            # Connection setup, pooling, and transaction managers
│   ├── persistence/
│   │   └── car_repository.go# Concrete database implementation of domain interfaces
│   └── rabbitmq/
│       └── client.go        # Message broker connections and configurations
│
├── interfaces/              # Application entrypoints / Delivery mechanisms
│   └── http/
│       ├── car_handler.go   # HTTP Request/Response parsing and validation
│       └── routes.go        # Route registration and middleware binding
│
└── application/             # Application Services / Use Case orchestration
│    └── car_usecase.go      # Manages transactions and coordinates domain/infrastructure
│       └── routes.go        # Route registration and middleware binding
└── cmd/                     # Apps orchestrations 
    └── api/                 
         └── main.go         # Manages api/server
    └── scripts/             # Manages scripts 
         └── script-name
             └── main.go

```

Layer Responsibilities
- Domain: The core of the application. It contains the business entities (model.go) and business rules (service.go). It has zero dependencies on other layers or external libraries.

- Application: Orchestrates the execution of use cases. It fetches data via domain interfaces, executes domain business logic, and manages database transaction life cycles.

- Infrastructure: Implements the interfaces defined in the domain layer. This is where SQL queries, RabbitMQ publishers/consumers, and external API clients live.

- Interfaces: Handles the transport layer. It decodes incoming requests (HTTP/gRPC), performs basic input sanitization, calls the application layer, and formats the output response.

## 2. Coding Standards & Function Declarations

2.1 Documentation Rules
Public Functions & Methods: Every exported (public) function, method, struct, or interface must have a descriptive comment block.

Language Constraint: The documentation text must be in Portuguese (PT-BR), regardless of whether the function name or variables are in English.

Format: The comment must start with the name of the declared identifier.

// CreateCar é responsável por coordenar a criação de um novo veículo...
    func (u *CarUseCase) CreateCar(ctx context.Context, model string) (int64, error) { // ... }
    ```
*   **Private & Helper Functions:** Documentation is optional for non-exported functions. However, if the internal flow of a function or method is highly complex, descriptive comments must be placed inline or at the top of the logic block.

### 2.2 Domain Logic Enrichment
*   Files like `model.go` in the domain layer are encouraged to have methods attached to structs.
*   Use these methods to encapsulate behaviors, enforce structural integrity, and reduce duplicated mapping or calculation actions in the business logic layer.

---

## 3. Transaction Management & Implementation Pattern

The application layer is tasked with managing database transaction scopes. To prevent connection leaks, race conditions, or uncommitted data, all transactional use cases must implement the standard `defer tx.Rollback()` pattern.

### Standard Implementation Template

```go
package application

import (
	"context"
	"fmt"
)

// UseCase orchestrator structure
type CarUseCase struct {
	db            DBTransactionManager
	carRepository CarRepositoryFactory
}

// CreateCar coordena a criação de um novo veículo dentro de uma transação isolada.
func (u *CarUseCase) CreateCar(ctx context.Context, model string) (int64, error) {
	// 1. Inicia a transação com o contexto atual
	tx, err := u.db.NewTransaction(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to start transaction: %w", err)
	}
	
	// 2. Garante o rollback seguro caso ocorra um pânico ou erro antes do commit
	defer tx.Rollback()

	// 3. Inicializa o repositório injetando a transação ativa
	repo := u.carRepository.New(tx)

	// 4. Executa a persistência dos dados através do repositório
	id, err := repo.Create(ctx, model)
	if err != nil {
		return 0, fmt.Errorf("failed to create car in database: %w", err)
	}

	// 5. Finaliza a transação salvando as alterações definitivamente
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return id, nil
}
```

## 4. Architectural Constraints
Dependency Rule: Dependencies must always point inwards. The domain layer cannot import anything from application, infrastructure, or interfaces.

Context Propagation: Every method executing I/O operations (database, message queues, external HTTP requests) must accept a context.Context as its first parameter to correctly propagate cancellation signals and deadlines.

Error Handling: Errors must be wrapped using %w when propagated up the stack, allowing calling layers to inspect the root cause if necessary without losing stack context.