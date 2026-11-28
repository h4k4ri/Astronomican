package pbs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

var ErrNotFound = errors.New("conexão PBS não encontrada")

// ValidationError is returned for bad input (HTTP 400).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// Cipher encrypts token secrets at rest (security.Encryption).
type Cipher interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

type ConnectionRequest struct {
	Name        string `json:"name"`
	APIURL      string `json:"api_url"`
	Fingerprint string `json:"fingerprint,omitempty"`
	TokenID     string `json:"token_id"`
	TokenSecret string `json:"token_secret,omitempty"`
	IsActive    *bool  `json:"is_active,omitempty"`
}

type TestResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
}

type Service struct {
	store   Store
	cipher  Cipher
	timeout time.Duration
	// probe checks credentials against the server and returns its version.
	probe func(ctx context.Context, c Credentials) (string, error)
}

func NewService(store Store, cipher Cipher, timeout time.Duration) *Service {
	s := &Service{store: store, cipher: cipher, timeout: timeout}
	s.probe = s.defaultProbe
	return s
}

func (s *Service) defaultProbe(ctx context.Context, c Credentials) (string, error) {
	client, err := NewReadClient(c, 15*time.Second)
	if err != nil {
		return "", err
	}
	v, err := client.Version(ctx)
	if err != nil {
		return "", err
	}
	version := fmt.Sprint(v["version"])
	if rel, ok := v["release"]; ok && rel != nil {
		version += "." + fmt.Sprint(rel)
	}
	if v["version"] == nil {
		return "", errors.New("o servidor não retornou a versão do PBS")
	}
	return version, nil
}

func validate(req *ConnectionRequest, requireSecret bool) error {
	req.Name = strings.TrimSpace(req.Name)
	req.APIURL = strings.TrimSpace(req.APIURL)
	req.TokenID = strings.TrimSpace(req.TokenID)
	req.Fingerprint = strings.TrimSpace(req.Fingerprint)
	switch {
	case req.Name == "" || len(req.Name) > 120:
		return &ValidationError{"nome é obrigatório (até 120 caracteres)"}
	case !TokenIDPattern.MatchString(req.TokenID):
		return &ValidationError{"token_id deve ter o formato usuario@realm!token"}
	case requireSecret && req.TokenSecret == "":
		return &ValidationError{"token_secret é obrigatório"}
	}
	if _, err := NormalizeURL(req.APIURL); err != nil {
		return &ValidationError{err.Error()}
	}
	if req.Fingerprint != "" {
		if _, ok := security.NormalizeFingerprint(req.Fingerprint); !ok {
			return &ValidationError{"fingerprint deve ser um SHA-256 (AA:BB:...)"}
		}
	}
	return nil
}

func (s *Service) Create(ctx context.Context, req *ConnectionRequest) (*Connection, error) {
	if err := validate(req, true); err != nil {
		return nil, err
	}
	version, err := s.probe(ctx, Credentials{req.APIURL, req.TokenID, req.TokenSecret, req.Fingerprint})
	if err != nil {
		return nil, &ValidationError{"falha ao validar a conexão com o PBS: " + err.Error()}
	}
	enc, err := s.cipher.Encrypt(req.TokenSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token secret: %w", err)
	}
	now := time.Now()
	c := &Connection{
		Name: req.Name, APIURL: req.APIURL, Fingerprint: req.Fingerprint, TokenID: req.TokenID,
		TokenSecretEncrypted: enc, IsActive: true, LastCheckedAt: &now, Version: version,
	}
	if req.IsActive != nil {
		c.IsActive = *req.IsActive
	}
	if err := s.store.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) Get(ctx context.Context, id string) (*Connection, error) {
	c, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrNotFound
	}
	return c, nil
}

func (s *Service) List(ctx context.Context) ([]Connection, error) {
	return s.store.GetAll(ctx)
}

// Update changes a connection. An empty token_secret keeps the stored one.
// The new settings are validated against the server before saving.
func (s *Service) Update(ctx context.Context, id string, req *ConnectionRequest) (*Connection, error) {
	c, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := validate(req, false); err != nil {
		return nil, err
	}
	secret := req.TokenSecret
	if secret == "" {
		if secret, err = s.cipher.Decrypt(c.TokenSecretEncrypted); err != nil {
			return nil, fmt.Errorf("failed to decrypt token secret: %w", err)
		}
	}
	version, err := s.probe(ctx, Credentials{req.APIURL, req.TokenID, secret, req.Fingerprint})
	if err != nil {
		return nil, &ValidationError{"falha ao validar a conexão com o PBS: " + err.Error()}
	}
	if req.TokenSecret != "" {
		if c.TokenSecretEncrypted, err = s.cipher.Encrypt(req.TokenSecret); err != nil {
			return nil, fmt.Errorf("failed to encrypt token secret: %w", err)
		}
	}
	c.Name, c.APIURL, c.Fingerprint, c.TokenID = req.Name, req.APIURL, req.Fingerprint, req.TokenID
	if req.IsActive != nil {
		c.IsActive = *req.IsActive
	}
	if err := s.store.Update(ctx, c); err != nil {
		return nil, err
	}
	_ = s.store.UpdateLastChecked(ctx, c.ID, version, nil)
	c.Version = version
	return c, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	return s.store.Delete(ctx, id)
}

// Test checks a stored connection and records the outcome.
func (s *Service) Test(ctx context.Context, id string) (*TestResult, error) {
	c, creds, err := s.Resolve(ctx, id, true)
	if err != nil {
		return nil, err
	}
	version, err := s.probe(ctx, creds)
	if err != nil {
		msg := err.Error()
		_ = s.store.UpdateLastChecked(ctx, c.ID, "", &msg)
		return &TestResult{Success: false, Message: "Falha ao conectar ao PBS.", Error: msg}, nil
	}
	_ = s.store.UpdateLastChecked(ctx, c.ID, version, nil)
	return &TestResult{Success: true, Message: "Conexão com o PBS realizada com sucesso.", Version: version}, nil
}

// Resolve loads a connection and decrypts its credentials. Unless
// includeInactive is set, inactive connections are reported as not found.
func (s *Service) Resolve(ctx context.Context, id string, includeInactive bool) (*Connection, Credentials, error) {
	c, err := s.Get(ctx, id)
	if err != nil {
		return nil, Credentials{}, err
	}
	if !c.IsActive && !includeInactive {
		return nil, Credentials{}, ErrNotFound
	}
	secret, err := s.cipher.Decrypt(c.TokenSecretEncrypted)
	if err != nil {
		return nil, Credentials{}, fmt.Errorf("failed to decrypt token secret: %w", err)
	}
	return c, Credentials{APIURL: c.APIURL, TokenID: c.TokenID, TokenSecret: secret, Fingerprint: c.Fingerprint}, nil
}

// Timeout is the HTTP timeout for clients built from stored connections.
func (s *Service) Timeout() time.Duration { return s.timeout }
