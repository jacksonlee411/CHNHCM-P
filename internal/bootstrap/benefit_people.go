package bootstrap

import (
	"net/http"
	"strings"
	"unicode/utf8"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func (api *API) benefitPeople(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	creating := r.Method == http.MethodPost
	keys := []string{"ref", "page"}
	if creating {
		keys = nil
	}
	q, err := queryValues(r, keys...)
	if err != nil {
		writeError(w, err)
		return
	}
	page, err := number(q.Get("page"), 1)
	if err != nil {
		writeError(w, err)
		return
	}
	var in struct {
		Keyword string `json:"keyword"`
	}
	if creating {
		if _, err = decode(r, &in); err != nil {
			writeError(w, err)
			return
		}
		in.Keyword = f.NFC(strings.TrimSpace(in.Keyword))
		if in.Keyword == "" || utf8.RuneCountInString(in.Keyword) > 200 {
			writeError(w, f.Fail(422, "BENEFIT_QUERY_KEYWORD", "请输入不超过 200 个字符的姓名或人员编号"))
			return
		}
	}
	ref := q.Get("ref")
	if q.Has("ref") && !f.ValidID(ref) {
		writeError(w, benefitInvalid())
		return
	}
	ctx := r.Context()
	cred := credentials(r)
	svc := api.Runtime.benefits
	var keyword string
	if creating || ref != "" {
		// The benefits directory has its own grants. Never substitute M01 directory access.
		if creating {
			allowed, e := svc.directory(ctx, cred, "", 1)
			if e != nil {
				writeError(w, e)
				return
			}
			if allowed.Total == 0 {
				writeError(w, benefitDenied())
				return
			}
		}
		err = pgx.BeginFunc(ctx, api.Runtime.Pool, func(tx pgx.Tx) error {
			g, e := api.Runtime.settlement.guard(ctx, tx, cred)
			if e != nil {
				return e
			}
			owner := g.Principal()
			ctx := dbtx.With(g.Bind(ctx), tx)
			keyword, e = svc.store.PeopleQuery(ctx, owner.ID, owner.SessionID, ref, in.Keyword)
			if e != nil {
				return e
			}
			return g.RecordSessionActivity(ctx)
		})
		if err != nil {
			writeError(w, err)
			return
		}
		if creating {
			respond(w, 200, map[string]string{"ref": keyword}, nil)
			return
		}
	}
	rows, err := svc.directory(ctx, cred, keyword, page)
	if err == nil && rows.Total == 0 {
		allowed, e := svc.directory(ctx, cred, "", 1)
		if e != nil {
			err = e
		} else if allowed.Total == 0 {
			err = benefitDenied()
		}
	}
	respond(w, 200, struct {
		a.BenefitEnrollmentPeoplePage
		Keyword string `json:"keyword"`
	}{rows, keyword}, err)
}
