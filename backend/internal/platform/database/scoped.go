package database

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DefaultWorkspaceID   = "00000000-0000-4000-8000-000000000001"
	DefaultWorkspaceSlug = "default"
)

type workspaceKey struct{}

// WithWorkspace attaches the tenant boundary used by Pool(ctx). Repositories
// never accept a workspace ID from request bodies; they use this context value
// set only by authenticated middleware/background workspace loops.
func WithWorkspace(ctx context.Context, workspaceID string) context.Context {
	return context.WithValue(ctx, workspaceKey{}, workspaceID)
}

func WorkspaceID(ctx context.Context) string {
	id, _ := ctx.Value(workspaceKey{}).(string)
	return id
}

// PoolScope sets PostgreSQL RLS settings on each acquired connection. It is a
// thin substitute for *pgxpool.Pool exposing the four methods repositories use.
type PoolScope struct {
	db          *DB
	workspaceID string
	bypass      bool
}

// Pool returns a tenant-scoped pool. Missing workspace context intentionally
// maps to the migrated default workspace for startup jobs and legacy internal
// calls; authenticated request paths set WithWorkspace explicitly.
func (d *DB) Pool(ctx context.Context) *PoolScope {
	ws := WorkspaceID(ctx)
	if ws == "" {
		ws = DefaultWorkspaceID
	}
	return &PoolScope{db: d, workspaceID: ws}
}

// System returns an explicitly unscoped pool for workspace discovery, login
// lookup by unique email, public widget/API-key discovery and worker fan-out.
// Never use it for tenant business reads/writes.
func (d *DB) System(ctx context.Context) *PoolScope {
	ws := WorkspaceID(ctx)
	if ws == "" {
		ws = DefaultWorkspaceID
	}
	return &PoolScope{db: d, workspaceID: ws, bypass: true}
}

// WorkspaceIDs lists tenant IDs for background workers that must fan out over
// every workspace. It deliberately uses the system-scoped pool.
func (d *DB) WorkspaceIDs(ctx context.Context) ([]string, error) {
	rows, err := d.System(ctx).Query(ctx, `SELECT id::text FROM workspaces ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0, 4)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (p *PoolScope) acquire(ctx context.Context) (*pgxpool.Conn, error) {
	if _, err := uuid.Parse(p.workspaceID); err != nil {
		return nil, err
	}
	conn, err := p.db.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	// The shipped Postgres owner is a superuser and would bypass RLS even with
	// FORCE ROW LEVEL SECURITY. All application queries run as the NOLOGIN
	// non-superuser role; System scope still uses the bypass GUC policy.
	if _, err := conn.Exec(ctx, `SET ROLE aster_app`); err != nil {
		conn.Release()
		return nil, err
	}
	bypass := "off"
	if p.bypass {
		bypass = "on"
	}
	if _, err := conn.Exec(ctx, `SELECT set_config('app.workspace_id', $1, false), set_config('app.bypass_rls', $2, false)`, p.workspaceID, bypass); err != nil {
		conn.Release()
		return nil, err
	}
	return conn, nil
}

func (p *PoolScope) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	conn, err := p.acquire(ctx)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	defer conn.Release()
	return conn.Exec(ctx, sql, args...)
}

type scopedRows struct {
	pgx.Rows
	conn *pgxpool.Conn
	once sync.Once
}

func (r *scopedRows) Close() {
	r.Rows.Close()
	r.once.Do(r.conn.Release)
}

func (p *PoolScope) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	conn, err := p.acquire(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		conn.Release()
		return nil, err
	}
	return &scopedRows{Rows: rows, conn: conn}, nil
}

type scopedRow struct {
	row  pgx.Row
	conn *pgxpool.Conn
	once sync.Once
}

func (r *scopedRow) Scan(dest ...any) error {
	err := r.row.Scan(dest...)
	r.once.Do(r.conn.Release)
	return err
}

func (p *PoolScope) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	conn, err := p.acquire(ctx)
	if err != nil {
		return pgx.Row(&errorRow{err: err})
	}
	return &scopedRow{row: conn.QueryRow(ctx, sql, args...), conn: conn}
}

type errorRow struct{ err error }

func (r *errorRow) Scan(...any) error { return r.err }

type scopedTx struct {
	pgx.Tx
	conn *pgxpool.Conn
	once sync.Once
}

func (t *scopedTx) release() { t.once.Do(t.conn.Release) }

func (t *scopedTx) Commit(ctx context.Context) error {
	err := t.Tx.Commit(ctx)
	t.release()
	return err
}

func (t *scopedTx) Rollback(ctx context.Context) error {
	err := t.Tx.Rollback(ctx)
	t.release()
	return err
}

func (p *PoolScope) Begin(ctx context.Context) (pgx.Tx, error) {
	conn, err := p.acquire(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		conn.Release()
		return nil, err
	}
	return &scopedTx{Tx: tx, conn: conn}, nil
}
