package nodes

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

// WebSocket tickets authorize one console/shell websocket handshake.
//
// A ticket is an opaque random id kept only in server memory: it carries no
// data, is bound to the user that requested it and to one kind of session, can
// be redeemed once, and expires quickly. The browser sends it in the
// Sec-WebSocket-Protocol header, never in the URL, so it does not reach access
// logs.
const (
	wsTicketTTL = 60 * time.Second
	// wsTicketMaxPending bounds memory if sessions are requested and never opened.
	wsTicketMaxPending = 1024

	// WSSubprotocol is the subprotocol the server selects on upgrade.
	WSSubprotocol = "astronomican.v1"
	// wsTicketSubprotocolPrefix prefixes the subprotocol entry carrying the ticket.
	wsTicketSubprotocolPrefix = "astronomican.ticket."
)

type wsTicketKind string

const (
	wsTicketNodeShell wsTicketKind = "node-shell"
	wsTicketVMConsole wsTicketKind = "vm-console"
)

var errInvalidWSTicket = errors.New("invalid or expired ticket")

type wsTicket struct {
	kind      wsTicketKind
	userID    string
	nodeID    string
	vmid      int
	expiresAt time.Time

	// VM console only: the Proxmox VNC proxy details for this session.
	vncPort     int
	vncTicket   string
	vncUser     string
	vncPassword string
}

type wsTicketStore struct {
	mu      sync.Mutex
	tickets map[string]wsTicket
	now     func() time.Time
}

func newWSTicketStore() *wsTicketStore {
	return &wsTicketStore{tickets: make(map[string]wsTicket), now: time.Now}
}

// issue stores the ticket and returns its id and expiry.
func (s *wsTicketStore) issue(t wsTicket) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	id := hex.EncodeToString(raw)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for key, existing := range s.tickets {
		if !now.Before(existing.expiresAt) {
			delete(s.tickets, key)
		}
	}
	if len(s.tickets) >= wsTicketMaxPending {
		return "", time.Time{}, errors.New("too many pending console sessions, try again shortly")
	}

	t.expiresAt = now.Add(wsTicketTTL)
	s.tickets[id] = t
	return id, t.expiresAt, nil
}

// consume redeems a ticket. The ticket is removed on any lookup, so a failed
// attempt (wrong kind, wrong user, expired) also burns it.
func (s *wsTicketStore) consume(id string, kind wsTicketKind, userID string) (*wsTicket, error) {
	if id == "" {
		return nil, errInvalidWSTicket
	}

	s.mu.Lock()
	t, ok := s.tickets[id]
	delete(s.tickets, id)
	now := s.now()
	s.mu.Unlock()

	if !ok || t.kind != kind || userID == "" || t.userID != userID || !now.Before(t.expiresAt) {
		return nil, errInvalidWSTicket
	}
	return &t, nil
}

// wsTicketFromRequest extracts the ticket from the Sec-WebSocket-Protocol header.
func wsTicketFromRequest(r *http.Request) string {
	for _, header := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, proto := range strings.Split(header, ",") {
			proto = strings.TrimSpace(proto)
			if strings.HasPrefix(proto, wsTicketSubprotocolPrefix) {
				return strings.TrimPrefix(proto, wsTicketSubprotocolPrefix)
			}
		}
	}
	return ""
}
