package robots

import (
	"fmt"
	"strings"
)

// MaxNotifiedFindings is how many findings a single message lists.
const MaxNotifiedFindings = 10

func sevTag(s Severity) string {
	switch s {
	case SeverityCritical:
		return "CRÍTICO"
	case SeverityWarning:
		return "AVISO"
	}
	return "INFO"
}

func where(conn, node, resource string) string {
	parts := []string{}
	for _, p := range []string{conn, node, resource} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " / ")
}

// escapeSlack neutralises Slack mrkdwn control characters coming from PVE
// data (names, error strings) so they cannot form links or mentions.
func escapeSlack(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

// BuildSlackMessage renders one summarised message for a run: counts, the top
// findings and the alerts that cleared. It only contains data read from PVE
// and the robot's own text — never credentials.
func BuildSlackMessage(robotName string, notify []Finding, resolved []AlertState, summary Summary) string {
	var b strings.Builder
	crit, warn := 0, 0
	for _, f := range notify {
		switch f.Severity {
		case SeverityCritical:
			crit++
		case SeverityWarning:
			warn++
		}
	}
	if len(notify) > 0 {
		fmt.Fprintf(&b, "*Astronomican · %s* — %d crítico(s), %d aviso(s) novos ou pendentes", escapeSlack(robotName), crit, warn)
		if summary.Critical+summary.Warning > len(notify) {
			fmt.Fprintf(&b, " (total em aberto nesta execução: %d crítico(s), %d aviso(s))", summary.Critical, summary.Warning)
		}
		b.WriteString("\n")
		sorted := append([]Finding(nil), notify...)
		sortFindings(sorted)
		for i, f := range sorted {
			if i >= MaxNotifiedFindings {
				fmt.Fprintf(&b, "… e mais %d alerta(s). Veja o relatório completo no Astronomican.\n", len(sorted)-MaxNotifiedFindings)
				break
			}
			loc := where(f.ConnectionName, f.Node, "")
			if loc != "" {
				loc = " " + escapeSlack(loc) + " —"
			}
			fmt.Fprintf(&b, "• [%s]%s %s\n", sevTag(f.Severity), loc, escapeSlack(f.Message))
		}
	} else {
		fmt.Fprintf(&b, "*Astronomican · %s*\n", escapeSlack(robotName))
	}
	if len(resolved) > 0 {
		fmt.Fprintf(&b, "Resolvidos (%d):\n", len(resolved))
		for i, r := range resolved {
			if i >= MaxNotifiedFindings {
				fmt.Fprintf(&b, "… e mais %d resolvido(s).\n", len(resolved)-MaxNotifiedFindings)
				break
			}
			loc := where(r.ConnectionName, r.Node, "")
			if loc != "" {
				loc = " " + escapeSlack(loc) + " —"
			}
			fmt.Fprintf(&b, "• [OK]%s %s\n", loc, escapeSlack(r.Message))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// BuildInAppMessage is the short text of the in-app notification.
func BuildInAppMessage(notify []Finding, resolved []AlertState) (string, string) {
	crit, warn := 0, 0
	for _, f := range notify {
		if f.Severity == SeverityCritical {
			crit++
		} else if f.Severity == SeverityWarning {
			warn++
		}
	}
	var parts []string
	if crit > 0 {
		parts = append(parts, fmt.Sprintf("%d crítico(s)", crit))
	}
	if warn > 0 {
		parts = append(parts, fmt.Sprintf("%d aviso(s)", warn))
	}
	if len(resolved) > 0 {
		parts = append(parts, fmt.Sprintf("%d resolvido(s)", len(resolved)))
	}
	msg := strings.Join(parts, ", ")
	if len(notify) > 0 {
		sorted := append([]Finding(nil), notify...)
		sortFindings(sorted)
		msg += ". " + truncate(sorted[0].Message, 200)
	}
	typ := "success"
	if crit > 0 {
		typ = "error"
	} else if warn > 0 {
		typ = "warning"
	}
	return msg, typ
}
