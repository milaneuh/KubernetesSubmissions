package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"todo_backend/internal/db"
	"todo_backend/internal/modules/todo"
)

type Todos interface {
	CreateTodo(ctx context.Context, todo string) error
	ListTodos(ctx context.Context) ([]todo.Todo, error)
	MarkTodoDone(ctx context.Context, id int64) error
}

type application struct {
	logger *slog.Logger
	todos  Todos
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		log.Fatal("missing required environment variable PORT")
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("could not start the server", "err", err.Error())
		panic(err.Error())
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, db.Schema); err != nil {
		slog.Error("could not create the schema", "err", err.Error())
		panic(err.Error())
	}

	nc, err := nats.Connect(os.Getenv("NATS_URL"))
	if err != nil {
		slog.Error("could not connect to nats", "err", err.Error())
		panic(err.Error())
	}
	defer nc.Drain()

	app := &application{
		logger: logger,
		todos:  todo.New(db.New(pool), nc, os.Getenv("NATS_SUBJECT_PREFIX")),
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/healthz", app.healthz)
	mux.HandleFunc("GET /api/todos", app.listTodos)
	mux.HandleFunc("POST /api/todos", app.newTodo)
	mux.HandleFunc("PUT /api/todos/{id}", app.markTodoDone)

	slog.Info("server started", "port", port)
	err = http.ListenAndServe(":"+port, mux)
	if err != nil {
		slog.Error("could not start the server", "err", err.Error())
		log.Fatal("Could not start the server\n", err)
	}

}
