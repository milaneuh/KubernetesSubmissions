package todo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nats-io/nats.go"

	"todo_backend/internal/db"
)

const maxTodoLength = 140

var (
	ErrInvalidTodo  = errors.New("todo must be between 1 and 140 characters")
	ErrTodoNotFound = errors.New("todo not found")
)

type Todo struct {
	ID      int64  `json:"id"`
	Content string `json:"content"`
	Done    bool   `json:"done"`
}

type Module struct {
	queries       *db.Queries
	nc            *nats.Conn
	subjectPrefix string
}

func New(queries *db.Queries, nc *nats.Conn, subjectPrefix string) *Module {
	return &Module{queries: queries, nc: nc, subjectPrefix: subjectPrefix}
}

func (m *Module) CreateTodo(ctx context.Context, todo string) error {
	if todo == "" || len(todo) > maxTodoLength {
		return ErrInvalidTodo
	}

	err := m.queries.CreateTodo(ctx, todo)
	if err != nil {
		return err
	}

	return m.publish(m.subjectPrefix+"todo.create", fmt.Sprintf("todo %q was created.", todo))
}

func (m *Module) ListTodos(ctx context.Context) ([]Todo, error) {
	rows, err := m.queries.ListTodos(ctx)
	if err != nil {
		return nil, err
	}

	todos := make([]Todo, 0, len(rows))
	for _, row := range rows {
		todos = append(todos, Todo{ID: row.ID, Content: row.Content, Done: row.Done})
	}
	return todos, nil
}

func (m *Module) MarkTodoDone(ctx context.Context, id int64) error {
	n, err := m.queries.MarkTodoDone(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTodoNotFound
	}

	return m.publish(m.subjectPrefix+"todo.update", fmt.Sprintf("todo %d was marked as done.", id))
}

type message struct {
	Text string `json:"text"`
}

func (m *Module) publish(subject, text string) error {
	payload, err := json.Marshal(message{Text: text})
	if err != nil {
		return fmt.Errorf("marshal message for %s: %w", subject, err)
	}

	if err := m.nc.Publish(subject, payload); err != nil {
		return fmt.Errorf("publish to %s: %w", subject, err)
	}
	return nil
}
