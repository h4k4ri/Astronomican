package robots

import (
	"errors"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// MinCronInterval is the shortest allowed gap between two runs.
const MinCronInterval = 5 * time.Minute

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// ParseCron accepts only standard 5-field expressions (minute hour dom month
// dow) and rejects schedules that would run more often than MinCronInterval.
func ParseCron(expr string) (cron.Schedule, error) {
	expr = strings.TrimSpace(expr)
	if len(strings.Fields(expr)) != 5 {
		return nil, errors.New("a expressão cron deve ter 5 campos: minuto hora dia-do-mês mês dia-da-semana")
	}
	sched, err := cronParser.Parse(expr)
	if err != nil {
		return nil, errors.New("expressão cron inválida: " + err.Error())
	}
	// Probe a span of consecutive runs from a fixed instant to catch things
	// like "0,1 * * * *" that are frequent only in parts of the hour.
	t := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	prev := sched.Next(t)
	if prev.IsZero() {
		return nil, errors.New("a expressão cron nunca dispara")
	}
	for i := 0; i < 300; i++ {
		next := sched.Next(prev)
		if next.IsZero() {
			break
		}
		if next.Sub(prev) < MinCronInterval {
			return nil, errors.New("o intervalo mínimo entre execuções é de 5 minutos")
		}
		prev = next
	}
	return sched, nil
}

// ValidateCron reports whether expr is acceptable.
func ValidateCron(expr string) error {
	_, err := ParseCron(expr)
	return err
}

// NextRun is the next fire time strictly after from, or nil if invalid.
func NextRun(expr string, from time.Time) *time.Time {
	sched, err := ParseCron(expr)
	if err != nil {
		return nil
	}
	n := sched.Next(from)
	if n.IsZero() {
		return nil
	}
	return &n
}

// dueAt reports whether a schedule fires exactly at the given minute.
func dueAt(sched cron.Schedule, minute time.Time) bool {
	return sched.Next(minute.Add(-time.Second)).Equal(minute)
}
