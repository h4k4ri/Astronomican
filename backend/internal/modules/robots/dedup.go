package robots

import "time"

// RenotifyAfter is how long an alert that is still open stays quiet before it
// is sent again.
const RenotifyAfter = 6 * time.Hour

// AlertState is the persisted dedup state of one alert (robot_alerts row).
type AlertState struct {
	Fingerprint    string
	ConnectionID   string
	ConnectionName string
	Node           string
	Resource       string
	Check          string
	Severity       Severity
	Message        string
	FirstSeenAt    time.Time
	LastSeenAt     time.Time
	LastNotifiedAt *time.Time
	Resolved       bool
}

// DedupResult says what to persist and what to send after a run.
type DedupResult struct {
	// Upserts are the open alerts after this run (one per alert finding).
	Upserts []AlertState
	// Notify are the findings that should be sent now.
	Notify []Finding
	// Resolved are alerts that were open and are gone now.
	Resolved []AlertState
	// ResolvedNotify are the resolved alerts that had been notified, so their
	// resolution is worth a message.
	ResolvedNotify []AlertState
}

// Dedup compares the alert findings of a run with the open alerts.
//
//   - A new alert (or one that reopened) with severity >= minSev is notified.
//   - An open alert is notified again when it escalated to a severity >= minSev
//     not yet notified, or when RenotifyAfter elapsed since the last message.
//   - An open alert that is absent from the run is resolved, unless its
//     connection could not be read this time (failedConns) or the robot said
//     it could not evaluate it (unknown): then we simply do not know, and it
//     stays open.
//   - A finding with NotifyAfter is not announced before it has been open
//     that long; one with NoRenotify is not repeated on a timer.
//
// Every finding must already carry its Fingerprint.
func Dedup(prev map[string]AlertState, findings []Finding, failedConns map[string]bool, unknown []Scope, minSev Severity, now time.Time) DedupResult {
	var res DedupResult
	seen := map[string]bool{}
	for _, f := range findings {
		if !f.Severity.IsAlert() || seen[f.Fingerprint] {
			continue
		}
		seen[f.Fingerprint] = true
		st := AlertState{
			Fingerprint: f.Fingerprint, ConnectionID: f.ConnectionID, ConnectionName: f.ConnectionName,
			Node: f.Node, Resource: f.Resource, Check: f.Check,
			Severity: f.Severity, Message: f.Message, FirstSeenAt: now, LastSeenAt: now,
		}
		old, existed := prev[f.Fingerprint]
		open := existed && !old.Resolved
		if open {
			st.FirstSeenAt = old.FirstSeenAt
			st.LastNotifiedAt = old.LastNotifiedAt
		}
		notify := false
		if f.Severity.Rank() >= minSev.Rank() {
			switch {
			case !open, st.LastNotifiedAt == nil:
				notify = true
			case f.Severity.Rank() > old.Severity.Rank():
				notify = true
			case !f.NoRenotify && now.Sub(*st.LastNotifiedAt) >= RenotifyAfter:
				notify = true
			}
		}
		if notify && f.NotifyAfter > 0 && now.Sub(st.FirstSeenAt) < f.NotifyAfter {
			notify = false
		}
		if notify {
			t := now
			st.LastNotifiedAt = &t
			res.Notify = append(res.Notify, f)
		}
		res.Upserts = append(res.Upserts, st)
	}
	for fp, old := range prev {
		if old.Resolved || seen[fp] {
			continue
		}
		if failedConns[old.ConnectionID] && old.Check != CheckCommunication {
			continue
		}
		if coveredBy(unknown, old) {
			continue
		}
		res.Resolved = append(res.Resolved, old)
		if old.LastNotifiedAt != nil {
			res.ResolvedNotify = append(res.ResolvedNotify, old)
		}
	}
	return res
}

func coveredBy(scopes []Scope, a AlertState) bool {
	for _, s := range scopes {
		if s.covers(a) {
			return true
		}
	}
	return false
}
