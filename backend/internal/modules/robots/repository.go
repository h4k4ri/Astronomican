package robots

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// ------------------------------------------------------------------ configs

const configSelect = `
	SELECT c.robot_id, c.is_enabled, c.cron_expression, c.thresholds, COALESCE(c.target_connection_ids::text[], '{}'),
	       c.notify_integration_id::text, COALESCE(i.name, ''), c.notify_min_severity, c.notify_in_app,
	       c.updated_at, c.updated_by::text, COALESCE(u.name, '')
	FROM robot_configs c
	LEFT JOIN integrations i ON i.id = c.notify_integration_id
	LEFT JOIN users u ON u.id = c.updated_by`

func scanConfig(row pgx.Row) (*StoredConfig, error) {
	var c StoredConfig
	var th []byte
	var updatedAt time.Time
	if err := row.Scan(&c.RobotID, &c.IsEnabled, &c.CronExpression, &th, &c.TargetConnectionIDs,
		&c.NotifyIntegrationID, &c.NotifyIntegrationName, &c.NotifyMinSeverity, &c.NotifyInApp,
		&updatedAt, &c.UpdatedBy, &c.UpdatedByName); err != nil {
		return nil, err
	}
	c.UpdatedAt = &updatedAt
	c.Thresholds = map[string]any{}
	if len(th) > 0 {
		_ = json.Unmarshal(th, &c.Thresholds)
	}
	return &c, nil
}

func (r *Repository) GetConfigs(ctx context.Context) (map[string]*StoredConfig, error) {
	rows, err := r.pool.Query(ctx, configSelect)
	if err != nil {
		return nil, fmt.Errorf("listar configurações dos robôs: %w", err)
	}
	defer rows.Close()
	out := map[string]*StoredConfig{}
	for rows.Next() {
		c, err := scanConfig(rows)
		if err != nil {
			return nil, err
		}
		out[c.RobotID] = c
	}
	return out, rows.Err()
}

func (r *Repository) GetConfig(ctx context.Context, robotID string) (*StoredConfig, error) {
	c, err := scanConfig(r.pool.QueryRow(ctx, configSelect+` WHERE c.robot_id = $1`, robotID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func (r *Repository) UpsertConfig(ctx context.Context, c *StoredConfig) error {
	th, err := json.Marshal(c.Thresholds)
	if err != nil {
		return err
	}
	targets := c.TargetConnectionIDs
	if targets == nil {
		targets = []string{}
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO robot_configs (robot_id, is_enabled, cron_expression, thresholds, target_connection_ids,
		                           notify_integration_id, notify_min_severity, notify_in_app, updated_at, updated_by)
		VALUES ($1, $2, $3, $4, $5::uuid[], NULLIF($6, '')::uuid, $7, $8, NOW(), NULLIF($9, '')::uuid)
		ON CONFLICT (robot_id) DO UPDATE SET
			is_enabled = EXCLUDED.is_enabled,
			cron_expression = EXCLUDED.cron_expression,
			thresholds = EXCLUDED.thresholds,
			target_connection_ids = EXCLUDED.target_connection_ids,
			notify_integration_id = EXCLUDED.notify_integration_id,
			notify_min_severity = EXCLUDED.notify_min_severity,
			notify_in_app = EXCLUDED.notify_in_app,
			updated_at = NOW(),
			updated_by = EXCLUDED.updated_by`,
		c.RobotID, c.IsEnabled, c.CronExpression, th, targets,
		deref(c.NotifyIntegrationID), c.NotifyMinSeverity, c.NotifyInApp, deref(c.UpdatedBy))
	if err != nil {
		return fmt.Errorf("salvar configuração do robô: %w", err)
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// MissingConnections returns the ids that are not existing connections.
func (r *Repository) MissingConnections(ctx context.Context, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT x FROM unnest($1::text[]) AS x
		WHERE NOT EXISTS (SELECT 1 FROM proxmox_connections p WHERE p.id::text = x)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var missing []string
	for rows.Next() {
		var x string
		if err := rows.Scan(&x); err != nil {
			return nil, err
		}
		missing = append(missing, x)
	}
	return missing, rows.Err()
}

// IntegrationType returns the type of an integration ("" if it does not exist).
func (r *Repository) IntegrationType(ctx context.Context, id string) (string, error) {
	var typ string
	err := r.pool.QueryRow(ctx, `SELECT type FROM integrations WHERE id::text = $1`, id).Scan(&typ)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return typ, err
}

// UsersWithPermission lists active users that hold a permission.
func (r *Repository) UsersWithPermission(ctx context.Context, perm string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT u.id::text FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN role_permissions rp ON rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE u.is_active AND p.name = $1`, perm)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// --------------------------------------------------------------- executions

func (r *Repository) CreateExecution(ctx context.Context, robotID, trigger, userID string) (*Execution, error) {
	e := &Execution{RobotID: robotID, Status: StatusRunning, Trigger: trigger}
	if userID != "" {
		e.TriggeredBy = &userID
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO robot_executions (robot_id, status, trigger, triggered_by, started_at)
		VALUES ($1, 'running', $2, NULLIF($3, '')::uuid, NOW())
		RETURNING id::text, started_at`, robotID, trigger, userID).Scan(&e.ID, &e.StartedAt)
	if err != nil {
		return nil, fmt.Errorf("registrar execução: %w", err)
	}
	return e, nil
}

func (r *Repository) FinishExecution(ctx context.Context, e *Execution, result []byte) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE robot_executions SET status = $2, finished_at = $3, duration_ms = $4, result = $5,
		       error_message = NULLIF($6, ''), info_count = $7, warning_count = $8, critical_count = $9,
		       connections_checked = $10
		WHERE id = $1::uuid`,
		e.ID, e.Status, e.FinishedAt, e.DurationMS, result, e.ErrorMessage,
		e.InfoCount, e.WarningCount, e.CriticalCount, e.ConnectionsChecked)
	if err != nil {
		return fmt.Errorf("finalizar execução: %w", err)
	}
	return nil
}

const execColumns = `
	e.id::text, e.robot_id, e.status, e.trigger, e.triggered_by::text, COALESCE(u.name, ''),
	e.started_at, e.finished_at, e.duration_ms, e.info_count, e.warning_count, e.critical_count,
	e.connections_checked, COALESCE(e.error_message, '')`

func scanExecution(row pgx.Row, withResult bool) (*Execution, error) {
	var e Execution
	var dur *int32
	dest := []any{&e.ID, &e.RobotID, &e.Status, &e.Trigger, &e.TriggeredBy, &e.TriggeredByName,
		&e.StartedAt, &e.FinishedAt, &dur, &e.InfoCount, &e.WarningCount, &e.CriticalCount,
		&e.ConnectionsChecked, &e.ErrorMessage}
	if withResult {
		dest = append(dest, &e.rawResult)
	}
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	if dur != nil {
		d := int64(*dur)
		e.DurationMS = &d
	}
	if aliasID, ok := aliases[e.RobotID]; ok {
		e.RobotID = aliasID
	}
	return &e, nil
}

func (r *Repository) GetExecution(ctx context.Context, id string) (*Execution, error) {
	e, err := scanExecution(r.pool.QueryRow(ctx, `SELECT `+execColumns+`, e.result
		FROM robot_executions e LEFT JOIN users u ON u.id = e.triggered_by
		WHERE e.id::text = $1`, id), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ler execução: %w", err)
	}
	e.Report = decodeReport(e)
	return e, nil
}

// ListExecutions lists the executions of a robot (and its aliases).
func (r *Repository) ListExecutions(ctx context.Context, ids []string, limit, offset int, withReport bool) ([]Execution, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM robot_executions WHERE robot_id = ANY($1)`, ids).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contar execuções: %w", err)
	}
	cols := execColumns
	if withReport {
		cols += ", e.result"
	}
	rows, err := r.pool.Query(ctx, `SELECT `+cols+`
		FROM robot_executions e LEFT JOIN users u ON u.id = e.triggered_by
		WHERE e.robot_id = ANY($1)
		ORDER BY e.started_at DESC LIMIT $2 OFFSET $3`, ids, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("listar execuções: %w", err)
	}
	defer rows.Close()
	out := []Execution{}
	for rows.Next() {
		e, err := scanExecution(rows, withReport)
		if err != nil {
			return nil, 0, err
		}
		if withReport {
			e.Report = decodeReport(e)
		}
		out = append(out, *e)
	}
	return out, total, rows.Err()
}

// LastExecutions returns the newest execution of every robot id.
func (r *Repository) LastExecutions(ctx context.Context) (map[string]*Execution, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT ON (e.robot_id) `+execColumns+`
		FROM robot_executions e LEFT JOIN users u ON u.id = e.triggered_by
		ORDER BY e.robot_id, e.started_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("últimas execuções: %w", err)
	}
	defer rows.Close()
	out := map[string]*Execution{}
	for rows.Next() {
		e, err := scanExecution(rows, false)
		if err != nil {
			return nil, err
		}
		// scanExecution already mapped aliases; keep the newest.
		if cur, ok := out[e.RobotID]; !ok || e.StartedAt.After(cur.StartedAt) {
			out[e.RobotID] = e
		}
	}
	return out, rows.Err()
}

// Stats aggregates executions and open alerts per robot.
func (r *Repository) Stats(ctx context.Context) (map[string]*RobotStats, error) {
	out := map[string]*RobotStats{}
	get := func(id string) *RobotStats {
		if a, ok := aliases[id]; ok {
			id = a
		}
		if out[id] == nil {
			out[id] = &RobotStats{}
		}
		return out[id]
	}
	rows, err := r.pool.Query(ctx, `
		SELECT robot_id, count(*),
		       count(*) FILTER (WHERE status = 'ok'),
		       count(*) FILTER (WHERE status = 'alert'),
		       count(*) FILTER (WHERE status = 'failed'),
		       count(*) FILTER (WHERE status = 'running'),
		       COALESCE(sum(warning_count + critical_count), 0)
		FROM robot_executions GROUP BY robot_id`)
	if err != nil {
		return nil, fmt.Errorf("estatísticas: %w", err)
	}
	for rows.Next() {
		var id string
		var t, ok, al, fa, ru, gen int
		if err := rows.Scan(&id, &t, &ok, &al, &fa, &ru, &gen); err != nil {
			rows.Close()
			return nil, err
		}
		s := get(id)
		s.TotalExecutions += t
		s.OK += ok
		s.Alert += al
		s.Failed += fa
		s.Running += ru
		s.AlertsGenerated += gen
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = r.pool.Query(ctx, `
		SELECT robot_id, count(*) FILTER (WHERE severity = 'warning'), count(*) FILTER (WHERE severity = 'critical')
		FROM robot_alerts WHERE NOT resolved GROUP BY robot_id`)
	if err != nil {
		return nil, fmt.Errorf("alertas abertos: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var w, c int
		if err := rows.Scan(&id, &w, &c); err != nil {
			return nil, err
		}
		s := get(id)
		s.OpenAlerts.Warning += w
		s.OpenAlerts.Critical += c
	}
	return out, rows.Err()
}

// HasScheduledRunSince reports whether a scheduled run of the robot started at
// or after t (another replica already handled this slot).
func (r *Repository) HasScheduledRunSince(ctx context.Context, robotID string, t time.Time) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM robot_executions
		WHERE robot_id = $1 AND trigger = 'schedule' AND started_at >= $2)`, robotID, t).Scan(&ok)
	return ok, err
}

// FailStaleRunning closes executions left "running" by a crashed process.
func (r *Repository) FailStaleRunning(ctx context.Context, olderThan time.Duration) (int64, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE robot_executions
		SET status = 'failed', finished_at = NOW(), error_message = 'execução interrompida (processo reiniciado ou tempo esgotado)'
		WHERE status = 'running' AND started_at < $1`, time.Now().Add(-olderThan))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ------------------------------------------------------------------- alerts

func (r *Repository) LoadAlerts(ctx context.Context, robotID string) (map[string]AlertState, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT fingerprint, COALESCE(connection_id::text, ''), COALESCE(connection_name, ''), COALESCE(node, ''),
		       COALESCE(resource, ''), check_name, severity, message, first_seen_at, last_seen_at, last_notified_at, resolved
		FROM robot_alerts WHERE robot_id = $1`, robotID)
	if err != nil {
		return nil, fmt.Errorf("ler alertas: %w", err)
	}
	defer rows.Close()
	out := map[string]AlertState{}
	for rows.Next() {
		var a AlertState
		var sev string
		if err := rows.Scan(&a.Fingerprint, &a.ConnectionID, &a.ConnectionName, &a.Node, &a.Resource, &a.Check,
			&sev, &a.Message, &a.FirstSeenAt, &a.LastSeenAt, &a.LastNotifiedAt, &a.Resolved); err != nil {
			return nil, err
		}
		a.Severity = Severity(sev)
		out[a.Fingerprint] = a
	}
	return out, rows.Err()
}

// SaveAlerts applies a dedup result in one transaction.
func (r *Repository) SaveAlerts(ctx context.Context, robotID string, d DedupResult, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, a := range d.Upserts {
		_, err := tx.Exec(ctx, `
			INSERT INTO robot_alerts (robot_id, fingerprint, connection_id, connection_name, node, resource, check_name,
			                          severity, message, first_seen_at, last_seen_at, last_notified_at, resolved, resolved_at)
			VALUES ($1, $2, (SELECT id FROM proxmox_connections WHERE id::text = $3), NULLIF($4, ''), NULLIF($5, ''),
			        NULLIF($6, ''), $7, $8, $9, $10, $11, $12, FALSE, NULL)
			ON CONFLICT (robot_id, fingerprint) DO UPDATE SET
				connection_name = EXCLUDED.connection_name, node = EXCLUDED.node, resource = EXCLUDED.resource,
				check_name = EXCLUDED.check_name, severity = EXCLUDED.severity, message = EXCLUDED.message,
				first_seen_at = EXCLUDED.first_seen_at, last_seen_at = EXCLUDED.last_seen_at,
				last_notified_at = EXCLUDED.last_notified_at, resolved = FALSE, resolved_at = NULL`,
			robotID, a.Fingerprint, a.ConnectionID, truncate(a.ConnectionName, 120), truncate(a.Node, 120), a.Resource,
			truncate(a.Check, 64), string(a.Severity), a.Message, a.FirstSeenAt, now, a.LastNotifiedAt)
		if err != nil {
			return fmt.Errorf("gravar alerta: %w", err)
		}
	}
	for _, a := range d.Resolved {
		if _, err := tx.Exec(ctx, `UPDATE robot_alerts SET resolved = TRUE, resolved_at = $3
			WHERE robot_id = $1 AND fingerprint = $2`, robotID, a.Fingerprint, now); err != nil {
			return fmt.Errorf("resolver alerta: %w", err)
		}
	}
	// Keep the table small: forget alerts resolved long ago.
	if _, err := tx.Exec(ctx, `DELETE FROM robot_alerts WHERE robot_id = $1 AND resolved AND resolved_at < $2`,
		robotID, now.Add(-30*24*time.Hour)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ------------------------------------------------------------------ locking

func lockKey(robotID string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte("astronomican:robot:" + robotID))
	return int64(h.Sum64())
}

// advisoryLocker holds robot locks on one dedicated session, so any number of
// robots can be locked without pinning pool connections. Session-level
// advisory locks are released by Postgres if this process dies.
type advisoryLocker struct {
	mu   sync.Mutex
	pool *pgxpool.Pool
	conn *pgx.Conn
}

func (l *advisoryLocker) session(ctx context.Context) (*pgx.Conn, error) {
	if l.conn != nil && !l.conn.IsClosed() {
		return l.conn, nil
	}
	c, err := pgx.ConnectConfig(ctx, l.pool.Config().ConnConfig.Copy())
	if err != nil {
		return nil, err
	}
	l.conn = c
	return c, nil
}

// TryLock takes the robot's advisory lock; false means another process (API
// replica) is running it.
func (l *advisoryLocker) TryLock(ctx context.Context, robotID string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, err := l.session(ctx)
	if err != nil {
		return false, err
	}
	var ok bool
	if err := c.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey(robotID)).Scan(&ok); err != nil {
		_ = c.Close(context.Background())
		l.conn = nil
		return false, err
	}
	return ok, nil
}

func (l *advisoryLocker) Unlock(robotID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn == nil || l.conn.IsClosed() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := l.conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, lockKey(robotID)); err != nil {
		_ = l.conn.Close(context.Background())
		l.conn = nil
	}
}

func (l *advisoryLocker) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn != nil {
		_ = l.conn.Close(context.Background())
		l.conn = nil
	}
}
