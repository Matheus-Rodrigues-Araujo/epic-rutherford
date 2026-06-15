package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"crm-investigator/internal/application"
	"crm-investigator/internal/application/ticket"
	"crm-investigator/internal/domain/user"
	"crm-investigator/internal/infrastructure/database"
	"crm-investigator/internal/infrastructure/persistence"
	"crm-investigator/internal/infrastructure/rabbitmq"
	"crm-investigator/internal/interfaces/amqp"
	interfaceshttp "crm-investigator/internal/interfaces/http"

	"github.com/gin-gonic/gin"
)

// migrateSchema inicializa a tabela de eventos no banco de dados de leitura (Investigator).
func migrateSchema(dbConn *database.DbConn) error {
	var err error
	if dbConn.Type == "postgres" {
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS ticket_events (
				id SERIAL PRIMARY KEY,
				event_id INT UNIQUE NOT NULL,
				ticket_id INT NOT NULL,
				event_type VARCHAR(100) NOT NULL,
				payload JSONB NOT NULL,
				created_at TIMESTAMP NOT NULL
			);
		`)
		if err != nil {
			return err
		}
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS users (
				id SERIAL PRIMARY KEY,
				username VARCHAR(100) UNIQUE NOT NULL,
				email VARCHAR(150) UNIQUE NOT NULL,
				birthdate VARCHAR(50) NOT NULL,
				role VARCHAR(100) NOT NULL,
				password VARCHAR(255) NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			);
		`)
	} else {
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS ticket_events (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				event_id INTEGER UNIQUE NOT NULL,
				ticket_id INTEGER NOT NULL,
				event_type TEXT NOT NULL,
				payload TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL
			);
		`)
		if err != nil {
			return err
		}
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS users (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				username TEXT UNIQUE NOT NULL,
				email TEXT UNIQUE NOT NULL,
				birthdate TEXT NOT NULL,
				role TEXT NOT NULL,
				password TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			);
		`)
	}
	return err
}

func main() {
	// Inicializa banco de leitura (Investigator)
	dbConn, err := database.InitDB("investigator_read", "./investigator_read.db")
	if err != nil {
		log.Fatalf("Falha ao inicializar o banco de dados de leitura: %v", err)
	}
	defer dbConn.DB.Close()

	// Migra o esquema do banco de leitura
	if err := migrateSchema(dbConn); err != nil {
		log.Fatalf("Falha ao migrar esquema de leitura: %v", err)
	}
	log.Printf("Banco de dados do Investigator migrado (Tipo: %s)", dbConn.Type)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Configuração do repositório, caso de uso de projeção e handlers
	readRepo := persistence.NewTicketReadRepository(dbConn)
	projectorUc := ticket.NewProjectorUseCase(readRepo)

	// Inicialização de autenticação e usuários
	userRepo := persistence.NewUserRepository(dbConn)
	userService := user.NewService()
	registerUc := application.NewRegisterUseCase(userRepo, userService)
	loginUc := application.NewLoginUseCase(userRepo)

	handler := interfaceshttp.NewAPIHandler(projectorUc, readRepo, registerUc, loginUc)

	// Inicializa RabbitMQ para o consumidor de eventos
	rmq, err := rabbitmq.InitRabbitMQ()
	if err != nil {
		log.Printf("Conexao com RabbitMQ falhou para a API: %v", err)
		log.Printf("API executando em modo de projecao HTTP. O Worker devera enviar eventos via POST /api/projector/events")
	} else {
		defer rmq.Close()
		log.Printf("API conectada ao RabbitMQ. Iniciando o consumidor de eventos...")
		consumer := amqp.NewTicketEventConsumer(projectorUc, rmq)
		consumer.Start(ctx)
	}

	r := gin.Default()

	// Aplica CORS middleware
	interfaceshttp.ConfigureCORS(r)

	// Registra rotas da API
	interfaceshttp.RegisterAPIRoutes(r, handler)

	// Configuração do serviço de arquivos estáticos do Angular
	webPath := filepath.Join(".", "web", "dist", "web", "browser")
	if _, err := os.Stat(webPath); err == nil {
		log.Printf("Servindo build do Angular a partir de %s", webPath)
		r.StaticFS("/static", http.Dir(webPath))

		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if strings.HasPrefix(path, "/api") {
				c.JSON(http.StatusNotFound, gin.H{"error": "Rota da API nao encontrada"})
				return
			}

			filePath := filepath.Join(webPath, path)
			if _, err := os.Stat(filePath); err == nil && !strings.HasSuffix(filePath, "/") {
				c.File(filePath)
			} else {
				c.File(filepath.Join(webPath, "index.html"))
			}
		})
	} else {
		log.Println("Build do Angular nao encontrado. Backend rodando somente em modo API.")
		r.GET("/", func(c *gin.Context) {
			c.String(http.StatusOK, "API do Investigator esta em execucao. O build do Angular em web/dist/web/browser nao foi encontrado.")
		})
	}

	port := ":8080"
	log.Printf("API do Investigator rodando na porta %s", port)
	if err := r.Run(port); err != nil {
		log.Fatalf("Falha ao iniciar o servidor HTTP: %v", err)
	}
}
