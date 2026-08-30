package observability

import "log"

type Logger struct{}

func (Logger) RunEvent(event, runID, tenantID string, fields map[string]any) {
	log.Printf("event=%s run_id=%s tenant_id=%s fields=%v", event, runID, tenantID, fields)
}
