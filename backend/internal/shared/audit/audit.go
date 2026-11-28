// Package audit records who changed what through the API.
package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Entry struct {
	ID           int64     `json:"id"`
	UserID       string    `json:"user_id,omitempty"`
	UserEmail    string    `json:"user_email,omitempty"`
	Kind         string    `json:"kind"`   // "action" (Proxmox) or "http"
	Action       string    `json:"action"` // action key, or "METHOD /route/pattern"
	ConnectionID string    `json:"connection_id,omitempty"`
	Target       string    `json:"target,omitempty"` // resolved PVE path or request path
	Params       any       `json:"params,omitempty"`
	Success      bool      `json:"success"`
	Status       int       `json:"status,omitempty"`
	Error        string    `json:"error,omitempty"`
	UPID         string    `json:"upid,omitempty"`
	DurationMS   int       `json:"duration_ms"`
	ClientIP     string    `json:"client_ip,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type Recorder interface {
	Record(ctx context.Context, e Entry) error
}

type Store struct {
	pool *pgxpool.Pool
	log  *logger.Logger
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, log: logger.New()}
}

func (s *Store) Record(ctx context.Context, e Entry) error {
	var params []byte
	if e.Params != nil {
		params, _ = json.Marshal(e.Params)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO api_audit_log (user_id, kind, action, connection_id, target, params, success, status, error, upid, duration_ms, client_ip)
		VALUES (NULLIF($1,'')::uuid, $2, $3, NULLIF($4,'')::uuid, NULLIF($5,''), $6, $7, NULLIF($8,0), NULLIF($9,''), NULLIF($10,''), $11, NULLIF($12,''))`,
		e.UserID, e.Kind, e.Action, e.ConnectionID, e.Target, params, e.Success, e.Status, e.Error, e.UPID, e.DurationMS, e.ClientIP)
	if err != nil && s.log != nil {
		s.log.Error("audit write failed: %v", err)
	}
	return err
}

type Filter struct {
	Kind   string
	Action string
	UserID string
	Limit  int
	Offset int
}

func (s *Store) List(ctx context.Context, f Filter) ([]Entry, int, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	where := `WHERE ($1 = '' OR a.kind = $1) AND ($2 = '' OR a.action ILIKE '%' || $2 || '%') AND ($3 = '' OR a.user_id::text = $3)`
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM api_audit_log a `+where, f.Kind, f.Action, f.UserID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, COALESCE(a.user_id::text,''), COALESCE(u.email,''), a.kind, a.action, COALESCE(a.connection_id::text,''),
		       COALESCE(a.target,''), a.params, a.success, COALESCE(a.status,0), COALESCE(a.error,''), COALESCE(a.upid,''),
		       a.duration_ms, COALESCE(a.client_ip,''), a.created_at
		FROM api_audit_log a LEFT JOIN users u ON u.id = a.user_id `+where+`
		ORDER BY a.id DESC LIMIT $4 OFFSET $5`, f.Kind, f.Action, f.UserID, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var params []byte
		if err := rows.Scan(&e.ID, &e.UserID, &e.UserEmail, &e.Kind, &e.Action, &e.ConnectionID, &e.Target, &params,
			&e.Success, &e.Status, &e.Error, &e.UPID, &e.DurationMS, &e.ClientIP, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		if len(params) > 0 {
			_ = json.Unmarshal(params, &e.Params)
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

type userHolderKey struct{}

// SetUser records the authenticated user for the audit middleware. Call it
// from the authentication middleware; it is a no-op outside audited requests.
func SetUser(ctx context.Context, userID string) {
	if h, ok := ctx.Value(userHolderKey{}).(*string); ok {
		*h = userID
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Middleware records every unsafe request (route pattern, user, status). It
// never stores bodies, which may carry passwords. Requests whose route
// pattern contains one of skipPatterns are audited elsewhere in more detail.
func Middleware(rec Recorder, skipPatterns ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			sw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			userID := new(string)
			r = r.WithContext(context.WithValue(r.Context(), userHolderKey{}, userID))
			next.ServeHTTP(sw, r)

			pattern := r.URL.Path
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				pattern = rc.RoutePattern()
			}
			for _, skip := range skipPatterns {
				if strings.Contains(pattern, skip) {
					return
				}
			}
			e := Entry{
				Kind:       "http",
				Action:     r.Method + " " + pattern,
				Target:     r.URL.Path,
				Success:    sw.status < 400,
				Status:     sw.status,
				DurationMS: int(time.Since(start).Milliseconds()),
				ClientIP:   security.ClientIP(r),
			}
			e.UserID = *userID
			if c, err := authctx.GetClaimsFromContext(r.Context()); err == nil && e.UserID == "" {
				e.UserID = c.GetUserID()
			}
			_ = rec.Record(context.WithoutCancel(r.Context()), e)
		})
	}
}
