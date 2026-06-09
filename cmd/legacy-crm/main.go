package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"crm-investigator/internal/application/ticket"
	"crm-investigator/internal/infrastructure/database"
	"crm-investigator/internal/infrastructure/persistence"
	interfaceshttp "crm-investigator/internal/interfaces/http"

	"github.com/gin-gonic/gin"
)

// migrateSchema executa as migrações iniciais para estruturação das tabelas do CRM Legado.
func migrateSchema(dbConn *database.DbConn) error {
	var err error
	if dbConn.Type == "postgres" {
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS tickets (
				id SERIAL PRIMARY KEY,
				atendimento_id INT NOT NULL,
				title VARCHAR(255) NOT NULL,
				description TEXT,
				status VARCHAR(50) NOT NULL,
				assigned_to VARCHAR(100),
				priority VARCHAR(20),
				type VARCHAR(50) DEFAULT 'SUPPORT',
				contract_id VARCHAR(100),
				contract_status VARCHAR(50) DEFAULT '',
				updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
			);
			CREATE TABLE IF NOT EXISTS appointments (
				id SERIAL PRIMARY KEY,
				ticket_id INT NOT NULL,
				technician VARCHAR(100) NOT NULL,
				scheduled_time TIMESTAMP NOT NULL,
				status VARCHAR(50) NOT NULL,
				cancellation_reason TEXT
			);
			CREATE TABLE IF NOT EXISTS outbox_events (
				id SERIAL PRIMARY KEY,
				aggregate_type VARCHAR(50) NOT NULL,
				aggregate_id INT NOT NULL,
				event_type VARCHAR(100) NOT NULL,
				payload JSONB NOT NULL,
				created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
				processed BOOLEAN DEFAULT FALSE
			);
		`)
	} else {
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS tickets (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				atendimento_id INTEGER NOT NULL,
				title TEXT NOT NULL,
				description TEXT,
				status TEXT NOT NULL,
				assigned_to TEXT,
				priority TEXT,
				type TEXT DEFAULT 'SUPPORT',
				contract_id TEXT,
				contract_status TEXT DEFAULT '',
				updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
			);
			CREATE TABLE IF NOT EXISTS appointments (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				ticket_id INTEGER NOT NULL,
				technician TEXT NOT NULL,
				scheduled_time TIMESTAMP NOT NULL,
				status TEXT NOT NULL,
				cancellation_reason TEXT
			);
			CREATE TABLE IF NOT EXISTS outbox_events (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				aggregate_type TEXT NOT NULL,
				aggregate_id INTEGER NOT NULL,
				event_type TEXT NOT NULL,
				payload TEXT NOT NULL,
				created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
				processed BOOLEAN DEFAULT FALSE
			);
		`)
	}
	return err
}

func main() {
	// Inicializa a conexão com o banco de dados de escrita (CRM)
	dbConn, err := database.InitDB("legacy_crm", "./legacy_crm.db")
	if err != nil {
		log.Fatalf("Falha ao inicializar o banco de dados do CRM legado: %v", err)
	}
	defer dbConn.DB.Close()

	// Executa as migrações iniciais das tabelas de escrita
	if err := migrateSchema(dbConn); err != nil {
		log.Fatalf("Falha ao rodar migrações do banco de dados do CRM legado: %v", err)
	}
	log.Printf("Banco de dados do CRM legado migrado com sucesso (Tipo: %s)", dbConn.Type)

	r := gin.Default()

	// Configura CORS para permitir chamadas do front-end Angular
	interfaceshttp.ConfigureCORS(r)

	// Cria instâncias dos componentes conforme a Clean Architecture
	txManager := database.NewTransactionManager(dbConn)
	repoFactory := persistence.NewTicketRepositoryFactory(dbConn)
	useCase := ticket.NewTicketUseCase(txManager, repoFactory)
	handler := interfaceshttp.NewCRMHandler(useCase)

	// Registra as rotas HTTP do CRM legado
	interfaceshttp.RegisterCRMRoutes(r, handler)

	// Configuração do serviço de arquivos estáticos do Angular
	webPath := filepath.Join(".", "web", "dist", "web", "browser")
	if _, err := os.Stat(webPath); err == nil {
		log.Printf("Servindo build do Angular a partir de %s", webPath)
		r.StaticFS("/static", http.Dir(webPath))

		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if strings.HasPrefix(path, "/tickets") || strings.HasPrefix(path, "/api") {
				c.JSON(404, gin.H{"error": "Rota nao encontrada"})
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
		log.Println("Build do Angular não encontrado no CRM legado. Frontend estatico não sera servido.")
	}

	port := ":8081"
	log.Printf("Simulador do CRM Legado rodando na porta %s", port)
	if err := r.Run(port); err != nil {
		log.Fatalf("Falha ao iniciar o servidor HTTP: %v", err)
	}
}
