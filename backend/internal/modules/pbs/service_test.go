package pbs

import (
	"context"
	"errors"
	"testing"

	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memStore struct{ conns map[string]*Connection }

func (m *memStore) Create(ctx context.Context, c *Connection) error {
	c.ID = "00000000-0000-0000-0000-0000000000aa"
	cp := *c
	m.conns[c.ID] = &cp
	return nil
}
func (m *memStore) GetByID(ctx context.Context, id string) (*Connection, error) {
	if c, ok := m.conns[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, nil
}
func (m *memStore) GetAll(ctx context.Context) ([]Connection, error) { return nil, nil }
func (m *memStore) Update(ctx context.Context, c *Connection) error {
	cp := *c
	m.conns[c.ID] = &cp
	return nil
}
func (m *memStore) Delete(ctx context.Context, id string) error { delete(m.conns, id); return nil }
func (m *memStore) UpdateLastChecked(ctx context.Context, id, version string, lastError *string) error {
	if c, ok := m.conns[id]; ok {
		c.LastError = lastError
		if version != "" {
			c.Version = version
		}
	}
	return nil
}

func newTestService(probeErr error) (*Service, *memStore, *[]Credentials) {
	store := &memStore{conns: map[string]*Connection{}}
	s := NewService(store, security.NewEncryption("test-key-test-key-test-key-12345"), 0)
	var probed []Credentials
	s.probe = func(ctx context.Context, c Credentials) (string, error) {
		probed = append(probed, c)
		return "4.0.14", probeErr
	}
	return s, store, &probed
}

func TestCreateEncryptsSecretAndValidates(t *testing.T) {
	s, store, probed := newTestService(nil)
	c, err := s.Create(context.Background(), &ConnectionRequest{
		Name: "pbs1", APIURL: "https://pbs1.example.com:8007", TokenID: testTokenID, TokenSecret: testSecret,
		Fingerprint: "AB:" + "CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD:CD",
	})
	require.NoError(t, err)
	require.Len(t, *probed, 1)
	stored := store.conns[c.ID]
	assert.NotEqual(t, testSecret, stored.TokenSecretEncrypted)
	assert.NotContains(t, stored.TokenSecretEncrypted, testSecret)
	assert.Equal(t, "4.0.14", stored.Version)

	_, got, err := s.Resolve(context.Background(), c.ID, false)
	require.NoError(t, err)
	assert.Equal(t, testSecret, got.TokenSecret)
}

func TestCreateRejectsBadInputAndUnreachableServer(t *testing.T) {
	s, store, probed := newTestService(nil)
	for _, req := range []ConnectionRequest{
		{Name: "", APIURL: "https://pbs", TokenID: testTokenID, TokenSecret: "x"},
		{Name: "a", APIURL: "http://pbs", TokenID: testTokenID, TokenSecret: "x"},
		{Name: "a", APIURL: "https://pbs", TokenID: "root@pam", TokenSecret: "x"},
		{Name: "a", APIURL: "https://pbs", TokenID: testTokenID, TokenSecret: ""},
		{Name: "a", APIURL: "https://pbs", TokenID: testTokenID, TokenSecret: "x", Fingerprint: "AB:CD"},
	} {
		_, err := s.Create(context.Background(), &req)
		var ve *ValidationError
		assert.ErrorAs(t, err, &ve, "%+v", req)
	}
	assert.Empty(t, *probed, "bad input never reaches the network")

	s, store, _ = newTestService(errors.New("connection refused"))
	_, err := s.Create(context.Background(), &ConnectionRequest{Name: "a", APIURL: "https://pbs", TokenID: testTokenID, TokenSecret: "x"})
	var ve *ValidationError
	assert.ErrorAs(t, err, &ve)
	assert.Empty(t, store.conns)
}

func TestUpdateKeepsSecretWhenEmptyAndTestRecordsErrors(t *testing.T) {
	s, store, probed := newTestService(nil)
	c, err := s.Create(context.Background(), &ConnectionRequest{Name: "a", APIURL: "https://pbs", TokenID: testTokenID, TokenSecret: testSecret})
	require.NoError(t, err)
	before := store.conns[c.ID].TokenSecretEncrypted

	_, err = s.Update(context.Background(), c.ID, &ConnectionRequest{Name: "b", APIURL: "https://pbs", TokenID: testTokenID})
	require.NoError(t, err)
	assert.Equal(t, before, store.conns[c.ID].TokenSecretEncrypted)
	assert.Equal(t, testSecret, (*probed)[1].TokenSecret, "the stored secret is used to validate the update")
	assert.Equal(t, "b", store.conns[c.ID].Name)

	s.probe = func(ctx context.Context, c Credentials) (string, error) { return "", errors.New("401 unauthorized") }
	res, err := s.Test(context.Background(), c.ID)
	require.NoError(t, err)
	assert.False(t, res.Success)
	require.NotNil(t, store.conns[c.ID].LastError)
	assert.Contains(t, *store.conns[c.ID].LastError, "401")

	_, err = s.Test(context.Background(), "00000000-0000-0000-0000-000000000000")
	assert.ErrorIs(t, err, ErrNotFound)
}
