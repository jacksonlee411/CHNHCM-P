package postgres

import (
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	"github.com/jackc/pgx/v5"
)

// Go decides effective dates. The rebuild and the primary write publish the same interval.
func queueRead(batch *pgx.Batch, k d.Kind, instance string, t d.Timeline, r d.Record, end, family any) {
	if isClassification(k) {
		batch.Queue("INSERT INTO "+table(k)+"_read(instance_id,enterprise_id,object_id,record_id,source_id,start_date,end_date,active) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", instance, t.Enterprise, t.ID, r.ID, t.Source, r.Date, end, r.Active())
		return
	}
	queueCatalogRead(batch, instance, t, r, end, family)
}
