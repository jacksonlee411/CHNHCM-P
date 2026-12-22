package postgres

import (
	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"testing"
)

func TestPayJobForInquiry326(t *testing.T) {
	r := d.Record{ID: f.NewID(), Revision: f.NewID(), Date: "2025-02-01", Type: "CREATE", End: "2025-08-01"}
	job := d.Timeline{ID: f.NewID(), Source: f.NewID(), Records: []d.Record{r, {ID: f.NewID(), Revision: f.NewID(), Date: r.End, Type: "DEACTIVATE"}}}
	for _, day := range []string{"2025-01-31", "2025-02-01", "2025-07-31", "2025-08-01"} {
		var post st.PayAssignment
		err := applyPublishedJob(&post, job, day)
		if day < r.Date || day >= r.End {
			if err != st.PayAssignmentUnpublished {
				t.Fatal(day, err)
			}
		} else if err != nil || post.JobRecord != r.ID || post.JobRevision != r.Revision || post.JobSource != job.Source {
			t.Fatal(day, err)
		}
	}
	job.Records[0].Revision = ""
	if err := applyPublishedJob(&st.PayAssignment{}, job, r.Date); err != st.PayAssignmentUnpublished {
		t.Fatal("缺职务修订", err)
	}
}
