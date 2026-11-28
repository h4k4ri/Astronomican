package nodes

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWSTicketIsSingleUse(t *testing.T) {
	store := newWSTicketStore()
	id, _, err := store.issue(wsTicket{kind: wsTicketNodeShell, userID: "u1", nodeID: "n1"})
	require.NoError(t, err)

	ticket, err := store.consume(id, wsTicketNodeShell, "u1")
	require.NoError(t, err)
	assert.Equal(t, "n1", ticket.nodeID)

	_, err = store.consume(id, wsTicketNodeShell, "u1")
	assert.ErrorIs(t, err, errInvalidWSTicket)
}

func TestWSTicketIsBoundToKindAndUser(t *testing.T) {
	store := newWSTicketStore()

	// A VM console ticket must not open a node shell.
	id, _, err := store.issue(wsTicket{kind: wsTicketVMConsole, userID: "u1", nodeID: "n1", vmid: 100})
	require.NoError(t, err)
	_, err = store.consume(id, wsTicketNodeShell, "u1")
	assert.ErrorIs(t, err, errInvalidWSTicket)
	// ...and the failed attempt burned it.
	_, err = store.consume(id, wsTicketVMConsole, "u1")
	assert.ErrorIs(t, err, errInvalidWSTicket)

	id, _, err = store.issue(wsTicket{kind: wsTicketNodeShell, userID: "u1", nodeID: "n1"})
	require.NoError(t, err)
	_, err = store.consume(id, wsTicketNodeShell, "u2")
	assert.ErrorIs(t, err, errInvalidWSTicket)

	_, err = store.consume("", wsTicketNodeShell, "u1")
	assert.ErrorIs(t, err, errInvalidWSTicket)
}

func TestWSTicketExpires(t *testing.T) {
	store := newWSTicketStore()
	now := time.Now()
	store.now = func() time.Time { return now }

	id, expiresAt, err := store.issue(wsTicket{kind: wsTicketNodeShell, userID: "u1", nodeID: "n1"})
	require.NoError(t, err)
	assert.Equal(t, now.Add(wsTicketTTL), expiresAt)

	now = now.Add(wsTicketTTL + time.Second)
	_, err = store.consume(id, wsTicketNodeShell, "u1")
	assert.ErrorIs(t, err, errInvalidWSTicket)
}

func TestWSTicketFromRequest(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/ws", nil)
	assert.Equal(t, "", wsTicketFromRequest(r))

	r.Header.Set("Sec-WebSocket-Protocol", "astronomican.v1, astronomican.ticket.abc123")
	assert.Equal(t, "abc123", wsTicketFromRequest(r))
}
