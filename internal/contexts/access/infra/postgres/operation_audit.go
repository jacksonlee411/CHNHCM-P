package postgres

import (
	"context"

	"chnhcm.local/chnhcm/internal/foundation"
)

// HTTP supplies the server-issued request ID. Direct service calls get their own correlation.
func operationRequestID(id string) string {
	if id == "" {
		return foundation.NewID()
	}
	return id
}

func (g *guard) RecordExport(ctx context.Context, requestID, action, objectType string, fields []string, rows int) error {
	_, err := g.tx.Exec(ctx, `INSERT INTO access.security_event
 (instance_id,event_id,event_kind,occurred_at,action,decision,reason_code,actor_subject_id,request_id,export_object_type,export_fields,export_rows)
 VALUES ($1,$2,'export',clock_timestamp(),$3,'allow','FILE_GENERATED',$4,$5,$6,$7,$8)`,
		g.p.InstanceID, foundation.NewID(), action, g.p.ID, operationRequestID(requestID), objectType, fields, rows)
	if err == nil {
		g.exportRecorded = true
	}
	return err
}
