package handlers

import (
	"context"
	"reflect"

	"tectonic-api/actor"
	"tectonic-api/changefeed"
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
		var actionID int64
		err = tx.QueryRow(ctx, `SELECT begin_action($1, $2, $3, $4, $5, $6, $7)`,
			kind, nullable(guildIDOf(input)), a.ID, a.Name, a.Client, nullable(a.Reason), nullable(logging.RequestID(ctx))).Scan(&actionID)
		if ei := database.ClassifyError(err); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}

		out, err := h(context.WithValue(ctx, txKey{}, tx), input)
		if err != nil {
			return nil, err
		}

		// Read what changed before committing (records deleted here can still
		// be joined), and publish only once the commit has succeeded. A failure
		// to read them loses the notifications, not the write.
		changes, err := actionChanges(ctx, tx, actionID)
		if err != nil {
			logging.From(ctx).Error("Reading the action's changes for the change feed", "action_id", actionID, "error", err)
		}
		if ei := database.ClassifyError(tx.Commit(ctx)); ei != nil {
			return nil, s.dbError(ctx, *ei)
		}
		s.changes.Publish(changefeed.Derive(actionID, changes))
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

// currentAction returns the ID of the request's action. Only inside WithAction.
func (s *Server) currentAction(ctx context.Context) (int64, error) {
	var id int64
	err := s.tx(ctx).QueryRow(ctx, `SELECT current_setting('tectonic.action_id')::bigint`).Scan(&id)
	return id, err
}

// setActionReason replaces the reason the request's action got from X-Reason,
// for writes whose body carries one. Only inside WithAction, before commit.
func (s *Server) setActionReason(ctx context.Context, reason string) error {
	_, err := s.tx(ctx).Exec(ctx, `UPDATE "action" SET "reason" = $1 WHERE "action_id" = current_setting('tectonic.action_id')::bigint`, reason)
	return err
}

// tx returns the request's transaction; it panics outside WithAction, where
// calling it is a programming error.
func (s *Server) tx(ctx context.Context) pgx.Tx {
	return ctx.Value(txKey{}).(pgx.Tx)
}

// actionChanges reads the changes to records, teams, users and member requests made under one
// action, in the shape changefeed.Derive takes. A team row's boss comes from its
// record, when the record still exists; when it was deleted too, the record's
// own change carries the boss.
func actionChanges(ctx context.Context, tx pgx.Tx, actionID int64) ([]changefeed.Change, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.table_name, c.op,
		       coalesce(c.after ->> 'guild_id', c.before ->> 'guild_id'),
		       coalesce(c.after ->> 'boss_name', c.before ->> 'boss_name', r.boss_name),
		       coalesce(c.after ->> 'user_id', c.before ->> 'user_id'),
		       (c.before ->> 'points')::int,
		       (c.after ->> 'points')::int,
		       c.before ->> 'boss_name',
		       coalesce((c.row_key ->> 'request_id')::bigint, 0),
		       coalesce(c.before ->> 'status', ''),
		       coalesce(c.after ->> 'status', '')
		FROM "change" c
		LEFT JOIN records r ON c.table_name = 'teams'
		     AND r.record_id = (coalesce(c.after, c.before) ->> 'record_id')::int
		WHERE c.action_id = $1 AND c.table_name IN ('records', 'teams', 'users', 'member_request')
		ORDER BY c.change_id`, actionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []changefeed.Change
	for rows.Next() {
		var c changefeed.Change
		var guild, boss, user, bossBefore *string
		if err := rows.Scan(&c.Table, &c.Op, &guild, &boss, &user, &c.PointsBefore, &c.PointsAfter, &bossBefore, &c.RequestID, &c.StatusBefore, &c.StatusAfter); err != nil {
			return nil, err
		}
		c.GuildID, c.BossName, c.UserID = deref(guild), deref(boss), deref(user)
		out = append(out, c)
		// A record edited onto another boss changes both boards.
		if old := deref(bossBefore); c.Table == "records" && old != "" && old != c.BossName {
			moved := c
			moved.BossName = old
			out = append(out, moved)
		}
	}
	return out, rows.Err()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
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
