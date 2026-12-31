package handlers

import (
	"context"
	"reflect"

	"tectonic-api/actor"
	"tectonic-api/database"
	"tectonic-api/logging"

	"github.com/jackc/pgx/v5"
)

// Every write request runs in one transaction that starts by recording an
// action (ADR 0001): the database triggers attach each changed row to it.
// WithAction wraps a write handler to do that; routes register every non-GET
// operation through it, with the operation ID as the action's kind.

type txKey struct{}

// WithAction runs h in a transaction holding a new action of the given kind.
// The transaction commits only if h succeeds, and a failed commit is an error.
func WithAction[I, O any](s *Server, kind string, h func(context.Context, *I) (*O, error)) func(context.Context, *I) (*O, error) {
	return func(ctx context.Context, input *I) (*O, error) {
		tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
		defer tx.Rollback(ctx)

		a := actor.From(ctx)
		if !a.Known() {
			logging.From(ctx).Warn("Write without actor headers", "kind", kind, "actor_id", a.ID, "client", a.Client)
		}
		_, err = tx.Exec(ctx, `SELECT begin_action($1, $2, $3, $4, $5, $6, $7)`,
			kind, nullable(guildIDOf(input)), a.ID, a.Name, a.Client, nullable(a.Reason), nullable(logging.RequestID(ctx)))
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}

		out, err := h(context.WithValue(ctx, txKey{}, tx), input)
		if err != nil {
			return nil, err
		}
		if ei := database.ClassifyError(tx.Commit(ctx)); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
		return out, nil
	}
}

// q returns queries bound to the request's transaction, or to the pool outside
// a write request.
func (s *Server) q(ctx context.Context) *database.Queries {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return s.queries.WithTx(tx)
	}
	return s.queries
}

// beginTx starts a nested transaction (a savepoint) inside the request's
// transaction, so a handler can roll back part of its work. Outside a write
// request it starts a real transaction.
func (s *Server) beginTx(ctx context.Context) (pgx.Tx, error) {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx.Begin(ctx)
	}
	return s.pool.BeginTx(ctx, pgx.TxOptions{})
}

// guildIDOf returns the input's GuildID field, if it has one.
func guildIDOf(input any) string {
	v := reflect.ValueOf(input)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return ""
	}
	f := v.FieldByName("GuildID")
	if !f.IsValid() || f.Kind() != reflect.String {
		return ""
	}
	return f.String()
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
