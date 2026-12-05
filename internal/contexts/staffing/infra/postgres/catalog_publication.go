package postgres

import (
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	"github.com/jackc/pgx/v5"
)

func hasPublicationMembers(k d.Kind) bool {
	return k == d.Job || k == d.Position
}

// The list of canonical heads is also used for reverse qualification after
// the rebuildable read rows have been lost.
func headQuery(k d.Kind) string {
	if hasPublicationMembers(k) {
		return "SELECT publication FROM " + table(k) + "_published_head"
	}
	return "SELECT head FROM " + headRelation(k)
}

func queueCatalogRead(batch *pgx.Batch, instance string, t d.Timeline, r d.Record, end, family any) {
	args := []any{instance, t.Enterprise, t.ID, r.ID, t.Source, r.Date, end, r.Active(), r.Revision}
	columns := "instance_id,enterprise_id,object_id,record_id,source_id,start_date,end_date,active,revision"
	values := "$1,$2,$3,$4,$5,$6,$7,$8,$9"
	if t.Kind == d.Job {
		var source, record, revision any
		if r.Function.FunctionID == "" && r.Function.Source != "" {
			source, record, revision = r.Function.Source, r.Function.RecordID, r.Function.Revision
		}
		args = append(args, family, source, record, revision)
		columns += ",family_id,legacy_function_source,legacy_function_record,legacy_function_revision"
		values += ",$10,$11,$12,$13"
	}
	batch.Queue("INSERT INTO "+table(t.Kind)+"_read("+columns+") VALUES("+values+")", args...)
}
