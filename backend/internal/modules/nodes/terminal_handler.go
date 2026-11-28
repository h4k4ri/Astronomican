package nodes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

func (h *Handler) CreateNodeShellSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if _, err := h.service.GetNode(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	userID := requestUserID(r)
	if userID == "" {
		response.Error(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	// The websocket path stays relative: the browser resolves it against the
	// origin it is already using, so the handshake carries the session cookie.
	session, err := h.service.CreateNodeShellSession(id, userID)
	if err != nil {
		response.Error(w, http.StatusServiceUnavailable, err.Error())
		return
	}

	response.Success(w, session)
}

// requestUserID returns the authenticated user's id, or "" when absent.
func requestUserID(r *http.Request) string {
	claims, err := authctx.GetClaimsFromContext(r.Context())
	if err != nil || claims == nil {
		return ""
	}
	return claims.GetUserID()
}

func (h *Handler) NodeShellWebSocket(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	ticket, err := h.service.wsTickets.consume(wsTicketFromRequest(r), wsTicketNodeShell, requestUserID(r))
	if err != nil {
		http.Error(w, "invalid ticket", http.StatusUnauthorized)
		return
	}

	if ticket.nodeID != id {
		http.Error(w, "invalid ticket scope", http.StatusForbidden)
		return
	}

	sshAccess, err := h.service.getDecryptedSSHAccess(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	client, err := DialSSHClient(r.Context(), sshAccess.access, SSHSecrets{
		Password:   sshAccess.password,
		PrivateKey: sshAccess.privateKey,
		Passphrase: sshAccess.passphrase,
	}, 15*time.Second, h.service.repo)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to connect to ssh host: %v", err), http.StatusBadGateway)
		return
	}
	defer func() {
		_ = client.Close()
	}()

	session, err := client.NewSession()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to create ssh session: %v", err), http.StatusBadGateway)
		return
	}
	defer func() {
		_ = session.Close()
	}()

	stdout, err := session.StdoutPipe()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to open ssh stdout: %v", err), http.StatusBadGateway)
		return
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to open ssh stdin: %v", err), http.StatusBadGateway)
		return
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm-256color", 80, 24, modes); err != nil {
		http.Error(w, fmt.Sprintf("failed to request pty: %v", err), http.StatusBadGateway)
		return
	}

	if err := session.Shell(); err != nil {
		http.Error(w, fmt.Sprintf("failed to start ssh shell: %v", err), http.StatusBadGateway)
		return
	}

	upgrader := websocket.Upgrader{
		CheckOrigin:  h.originAllowed,
		Subprotocols: []string{WSSubprotocol},
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() {
		_ = conn.Close()
	}()

	conn.SetReadLimit(1 << 20)

	// When the shell ends (user typed `exit`, SSH dropped) the output goroutine
	// closes the websocket, which unblocks the read loop below.
	outputDone := make(chan struct{})
	go func() {
		defer close(outputDone)
		defer func() {
			_ = conn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, "session ended"),
				time.Now().Add(2*time.Second),
			)
			_ = conn.Close()
		}()

		buffer := make([]byte, 4096)
		for {
			n, readErr := stdout.Read(buffer)
			if n > 0 {
				payload := append([]byte(nil), buffer[:n]...)
				if err := conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
					return
				}
			}
			if readErr != nil {
				return
			}
		}
	}()

	type resizeMessage struct {
		Type string `json:"type"`
		Cols int    `json:"cols"`
		Rows int    `json:"rows"`
	}

readLoop:
	for {
		messageType, message, err := conn.ReadMessage()
		if err != nil {
			break
		}

		switch messageType {
		case websocket.TextMessage:
			var resize resizeMessage
			if err := json.Unmarshal(message, &resize); err == nil && resize.Type == "resize" && resize.Cols > 0 && resize.Rows > 0 {
				_ = session.WindowChange(resize.Rows, resize.Cols)
				continue
			}

			if _, err := stdin.Write(message); err != nil {
				break readLoop
			}
		case websocket.BinaryMessage:
			if _, err := stdin.Write(message); err != nil {
				break readLoop
			}
		}
	}

	_ = stdin.Close()
	_ = session.Close()
	_ = client.Close()
	<-outputDone
}
