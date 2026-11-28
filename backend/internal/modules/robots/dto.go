package robots

import (
	"encoding/json"
	"time"
)

// StoredConfig is a robot_configs row.
type StoredConfig struct {
	RobotID               string
	IsEnabled             bool
	CronExpression        string
	Thresholds            map[string]any
	TargetConnectionIDs   []string
	NotifyIntegrationID   *string
	NotifyIntegrationName string
	NotifyMinSeverity     string
	NotifyInApp           bool
	UpdatedAt             *time.Time
	UpdatedBy             *string
	UpdatedByName         string
}

// ConfigView is the effective configuration returned by the API.
type ConfigView struct {
	IsEnabled             bool       `json:"is_enabled"`
	CronExpression        string     `json:"cron_expression"`
	CronError             string     `json:"cron_error,omitempty"`
	Thresholds            Thresholds `json:"thresholds"`
	TargetConnectionIDs   []string   `json:"target_connection_ids"`
	NotifyIntegrationID   *string    `json:"notify_integration_id"`
	NotifyIntegrationName string     `json:"notify_integration_name,omitempty"`
	NotifyMinSeverity     string     `json:"notify_min_severity"`
	NotifyInApp           bool       `json:"notify_in_app"`
	IsDefault             bool       `json:"is_default"`
	UpdatedAt             *time.Time `json:"updated_at,omitempty"`
	UpdatedBy             *string    `json:"updated_by,omitempty"`
	UpdatedByName         string     `json:"updated_by_name,omitempty"`
}

// Execution is a robot_executions row. Report is only filled when asked for.
type Execution struct {
	ID                 string     `json:"id"`
	RobotID            string     `json:"robot_id"`
	Status             string     `json:"status"`
	Trigger            string     `json:"trigger"`
	TriggeredBy        *string    `json:"triggered_by,omitempty"`
	TriggeredByName    string     `json:"triggered_by_name,omitempty"`
	StartedAt          time.Time  `json:"started_at"`
	FinishedAt         *time.Time `json:"finished_at,omitempty"`
	DurationMS         *int64     `json:"duration_ms,omitempty"`
	InfoCount          int        `json:"info_count"`
	WarningCount       int        `json:"warning_count"`
	CriticalCount      int        `json:"critical_count"`
	ConnectionsChecked int        `json:"connections_checked"`
	ErrorMessage       string     `json:"error_message,omitempty"`
	Report             *Report    `json:"report,omitempty"`

	rawResult json.RawMessage
}

type OpenAlerts struct {
	Warning  int `json:"warning"`
	Critical int `json:"critical"`
}

type RobotStats struct {
	TotalExecutions int        `json:"total_executions"`
	OK              int        `json:"ok"`
	Alert           int        `json:"alert"`
	Failed          int        `json:"failed"`
	Running         int        `json:"running"`
	AlertsGenerated int        `json:"alerts_generated"`
	OpenAlerts      OpenAlerts `json:"open_alerts"`
}

// RobotView is one entry of GET /robots.
type RobotView struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Description     string           `json:"description"`
	Category        string           `json:"category"`
	CategoryLabel   string           `json:"category_label"`
	Aliases         []string         `json:"aliases,omitempty"`
	DefaultCron     string           `json:"default_cron"`
	ThresholdSchema []ThresholdField `json:"threshold_schema"`
	Config          ConfigView       `json:"config"`
	NextRunAt       *time.Time       `json:"next_run_at"`
	Running         bool             `json:"running"`
	LastExecution   *Execution       `json:"last_execution"`
	Stats           RobotStats       `json:"stats"`
}

type CategoryView struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type RobotsResponse struct {
	Robots     []RobotView    `json:"robots"`
	Categories []CategoryView `json:"categories"`
	Total      int            `json:"total"`
	Timezone   string         `json:"timezone"`
}

type ExecutionsResponse struct {
	Executions []Execution `json:"executions"`
	Total      int         `json:"total"`
}

// UpdateConfigRequest is the body of PUT /robots/{id}/config. Absent fields
// keep their current value. notify_integration_id: null or "" clears it.
type UpdateConfigRequest struct {
	IsEnabled           *bool            `json:"is_enabled"`
	CronExpression      *string          `json:"cron_expression"`
	Thresholds          map[string]any   `json:"thresholds"`
	TargetConnectionIDs *[]string        `json:"target_connection_ids"`
	NotifyIntegrationID *json.RawMessage `json:"notify_integration_id"`
	NotifyMinSeverity   *string          `json:"notify_min_severity"`
	NotifyInApp         *bool            `json:"notify_in_app"`
}

// legacyReport is the result format of the retired health-check robot.
type legacyReport struct {
	Alerts []struct {
		Node      string `json:"node"`
		Metric    string `json:"metric"`
		Value     string `json:"value"`
		Threshold string `json:"threshold"`
		Severity  string `json:"severity"`
		Message   string `json:"message"`
	} `json:"alerts"`
	Findings json.RawMessage `json:"findings"`
}

// decodeReport parses a stored result, converting legacy health-check
// reports so old executions still display.
func decodeReport(e *Execution) *Report {
	if len(e.rawResult) == 0 || string(e.rawResult) == "null" {
		return nil
	}
	var probe legacyReport
	if err := json.Unmarshal(e.rawResult, &probe); err == nil && probe.Findings == nil && probe.Alerts != nil {
		r := &Report{RobotID: e.RobotID, Trigger: e.Trigger, StartedAt: e.StartedAt, Legacy: true, Resolved: []ResolvedItem{}, Connections: []ConnectionResult{}}
		if e.FinishedAt != nil {
			r.FinishedAt = *e.FinishedAt
		}
		for _, a := range probe.Alerts {
			sev := SeverityWarning
			if a.Severity == "error" || a.Severity == "critical" {
				sev = SeverityCritical
			}
			msg := a.Message
			if msg == "" {
				msg = a.Metric
			}
			r.Findings = append(r.Findings, Finding{Node: a.Node, Check: a.Metric, Severity: sev, Value: a.Value, Threshold: a.Threshold, Message: msg})
		}
		if r.Findings == nil {
			r.Findings = []Finding{}
		}
		r.Summary = summarize(r.Findings)
		return r
	}
	var r Report
	if err := json.Unmarshal(e.rawResult, &r); err != nil {
		return nil
	}
	if r.Findings == nil {
		r.Findings = []Finding{}
	}
	if r.Resolved == nil {
		r.Resolved = []ResolvedItem{}
	}
	return &r
}
