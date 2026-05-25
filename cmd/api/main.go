package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"path/filepath"
	"strconv"
	"strings"
	"time"

	"crm-investigator/internal/domain"
	"crm-investigator/internal/infrastructure"
	"crm-investigator/internal/projector"

	"github.com/Masterminds/squirrel"
	"github.com/gin-gonic/gin"
)

func main() {
	// Initialize Read DB
	dbConn, err := infrastructure.InitDB("investigator_read", "./investigator_read.db")
	if err != nil {
		log.Fatalf("Failed to initialize read database: %v", err)
	}
	defer dbConn.DB.Close()

	// Migrate Read DB schema
	if err := migrateSchema(dbConn); err != nil {
		log.Fatalf("Failed to migrate read database: %v", err)
	}
	log.Printf("Read database migrated successfully (Type: %s)", dbConn.Type)

	// Try initializing RabbitMQ for consumer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rmq, err := infrastructure.InitRabbitMQ()
	if err != nil {
		log.Printf("RabbitMQ connection failed for API: %v", err)
		log.Printf("API running in HTTP projection mode. Worker will publish directly via POST /api/projector/events")
	} else {
		defer rmq.Close()
		log.Printf("API connected to RabbitMQ. Booting projector consumer...")
		projector.StartConsumer(ctx, dbConn, rmq)
	}

	r := gin.Default()

	// Enable CORS for development
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	// API Routes
	r.GET("/api/chamados", listTicketsHandler(dbConn))
	r.GET("/api/chamados/:id/events", getEventsHandler(dbConn))
	r.GET("/api/chamados/:id/reconstruct", reconstructTicketHandler(dbConn))
	r.POST("/api/projector/events", httpProjectorHandler(dbConn))

	// Serve Angular Static Files
	// If angular is built, its files will go to web/dist/web/browser
	webPath := filepath.Join(".", "web", "dist", "web", "browser")
	if _, err := os.Stat(webPath); err == nil {
		log.Printf("Serving Angular build from %s", webPath)
		r.StaticFS("/static", http.Dir(webPath))

		// Wildcard route to handle Angular single page app routing
		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if strings.HasPrefix(path, "/api") {
				c.JSON(http.StatusNotFound, gin.H{"error": "API route not found"})
				return
			}

			// If file exists under webPath, serve it, otherwise serve index.html
			filePath := filepath.Join(webPath, path)
			if _, err := os.Stat(filePath); err == nil && !strings.HasSuffix(filePath, "/") {
				c.File(filePath)
			} else {
				c.File(filepath.Join(webPath, "index.html"))
			}
		})
	} else {
		log.Println("Angular production build path not found. Backend API running only. Static files will not be served directly by Go.")
		r.GET("/", func(c *gin.Context) {
			c.String(http.StatusOK, "CRM Investigator API is running. Angular UI build not found in web/dist/web/browser. Run 'npm run build' inside 'web' folder to serve it here.")
		})
	}

	port := ":8080"
	log.Printf("Investigator API server running on port %s", port)
	if err := r.Run(port); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func migrateSchema(dbConn *infrastructure.DbConn) error {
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
	}
	return err
}

func httpProjectorHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		var event domain.Event
		if err := c.ShouldBindJSON(&event); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		if err := projector.ProjectEvent(dbConn, event); err != nil {
			log.Printf("HTTP projector failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		log.Printf("Projector (HTTP) successfully persisted event ID %d (Ticket ID %d)", event.ID, event.TicketID)
		c.JSON(http.StatusOK, gin.H{"message": "Event projected successfully"})
	}
}

func listTicketsHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get unique ticket ids
		query, args, err := dbConn.Builder.Select("DISTINCT ticket_id").From("ticket_events").ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		rows, err := dbConn.DB.Query(query, args...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch ticket ids: " + err.Error()})
			return
		}
		defer rows.Close()

		var ticketIDs []int
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err == nil {
				ticketIDs = append(ticketIDs, id)
			}
		}

		// Reconstruct latest state for each ticket
		var tickets []domain.TicketState
		for _, ticketID := range ticketIDs {
			events, err := getTicketEvents(dbConn, ticketID, time.Time{})
			if err != nil {
				log.Printf("Failed to load events for ticket %d: %v", ticketID, err)
				continue
			}
			state := domain.Reconstruct(events)
			tickets = append(tickets, state)
		}

		c.JSON(http.StatusOK, tickets)
	}
}

func getEventsHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.Param("id")
		ticketID, err := strconv.Atoi(idStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
			return
		}

		events, err := getTicketEvents(dbConn, ticketID, time.Time{})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, events)
	}
}

func reconstructTicketHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.Param("id")
		ticketID, err := strconv.Atoi(idStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
			return
		}

		asOfStr := c.Query("as_of")
		var asOfTime time.Time

		if asOfStr != "" {
			var parseErr error
			asOfTime, parseErr = time.Parse(time.RFC3339, asOfStr)
			if parseErr != nil {
				// Fallback to unix timestamp check
				sec, unixErr := strconv.ParseInt(asOfStr, 10, 64)
				if unixErr == nil {
					asOfTime = time.Unix(sec, 0)
				} else {
					// Fallback to simpler format "2006-01-02 15:04:05"
					asOfTime, parseErr = time.Parse("2006-01-02 15:04:05", asOfStr)
					if parseErr != nil {
						c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid as_of format. Use RFC3339 (e.g. 2026-05-24T22:00:00Z) or Unix timestamp"})
						return
					}
				}
			}
		}

		events, err := getTicketEvents(dbConn, ticketID, asOfTime)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		if len(events) == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "No events found for this ticket in the specified time frame"})
			return
		}

		state := domain.Reconstruct(events)
		c.JSON(http.StatusOK, state)
	}
}

func getTicketEvents(dbConn *infrastructure.DbConn, ticketID int, asOf time.Time) ([]domain.Event, error) {
	builder := dbConn.Builder.Select("event_id", "ticket_id", "event_type", "payload", "created_at").
		From("ticket_events").
		Where(squirrel.Eq{"ticket_id": ticketID}).
		OrderBy("created_at ASC", "event_id ASC")

	if !asOf.IsZero() {
		builder = builder.Where(squirrel.LtOrEq{"created_at": asOf})
	}

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := dbConn.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []domain.Event
	for rows.Next() {
		var ev domain.Event
		var payloadStr string
		err := rows.Scan(&ev.ID, &ev.TicketID, &ev.EventType, &payloadStr, &ev.CreatedAt)
		if err != nil {
			return nil, err
		}
		ev.Payload = []byte(payloadStr)
		events = append(events, ev)
	}

	return events, nil
}
