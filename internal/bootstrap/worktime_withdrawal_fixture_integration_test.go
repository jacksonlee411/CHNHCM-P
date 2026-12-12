//go:build integration

package bootstrap_test

import (
	"crypto/sha256"
	"time"

	"chnhcm.local/chnhcm/internal/foundation"
)

// Stage 00128 exposes source reads before the withdrawal command is enabled.
// Seed only the successor in this disposable database. Both source revisions,
// attendance re-confirmation and payroll consumption use the installed stores.
func seedWithdrawnAbsence128(f *fixture, previous string) string {
	f.t.Helper()
	now := time.Now().UTC()
	digest := sha256.Sum256([]byte("fixture/withdrawn-absence/" + previous))
	var revision string
	err := f.admin.QueryRow(f.ctx, `INSERT INTO worktime.publication
		(instance_id,revision,assignment_id,month,kind,version,subject_id,request_id,digest,
		 previous_revision,assignment_source,person_id,unit,operator_name,published_second,published_nanosecond,status)
		SELECT instance_id,$3,assignment_id,month,kind,version+1,subject_id,$4,$5,
		       revision,assignment_source,person_id,unit,'合成缺勤撤回后继',$6,$7,'withdrawn'
		FROM worktime.publication
		WHERE instance_id=$1 AND revision=$2 AND kind='absence' AND status='confirmed'
		RETURNING revision`, f.instance, previous, foundation.NewID(), foundation.NewID(), digest[:],
		now.Truncate(time.Second), now.Nanosecond()).Scan(&revision)
	must(f.t, err)
	return revision
}
