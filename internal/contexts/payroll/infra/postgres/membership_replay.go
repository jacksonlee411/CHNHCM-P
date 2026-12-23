package postgres

import (
	"bytes"
	"context"
	"math/big"
	"reflect"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	st "chnhcm.local/chnhcm/internal/contexts/staffing/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func replayUnavailable() error {
	return f.Fail(503, "M10_REPLAY_UNAVAILABLE", "暂时无法核实原归组，请保留申请号，稍后再查。")
}

type membershipReplay struct {
	original p.Membership
	term     st.PayAssignment
	deliver  func(p.Membership) bool
	read     pgx.Tx
	rights   a.Guard
	activity a.ReplayActivity
}

func (r *membershipReplay) close() {
	if r.read != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = r.read.Rollback(ctx)
	}
}

// Take overlapping shared protection for the actual assignment, management
// day and employee permissions before the writing transaction can commit.
// The second transaction never asks for the first one's exclusive payroll
// locks. It holds no session-row lock when the first transaction takes it.
func (r *membershipReplay) protect(ctx context.Context, s *Store, u *unit) error {
	recorder, ok := u.guard.(a.ReplayGuard)
	if !ok {
		return replayUnavailable()
	}
	if e := recorder.BindReplayDay(u.today); e != nil {
		return e
	}
	stats := s.Pool.Stat()
	if stats.IdleConns() == 0 && stats.TotalConns() >= stats.MaxConns() {
		return replayUnavailable()
	}
	acquire, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	tx, e := s.Pool.BeginTx(acquire, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		return replayUnavailable()
	}
	r.read = tx
	// A queued exclusive waiter can be behind our first shared lock. Fail
	// without activity instead of waiting for the request to exhaust its budget.
	if _, e = tx.Exec(ctx, "SET LOCAL lock_timeout='350ms'"); e != nil {
		return e
	}
	g, e := s.Guard(ctx, tx, u.cred)
	if e != nil {
		return e
	}
	reader, ok := g.(a.ReplayGuard)
	if !ok {
		return replayUnavailable()
	}
	if e = reader.BindReplayDay(u.today); e != nil {
		return e
	}
	r.rights = g
	if g.Principal().ID != u.subject || g.Principal().SessionID != u.guard.Principal().SessionID || g.PolicyVersion() != u.guard.PolicyVersion() {
		return forbidden()
	}
	qctx := dbtx.With(g.Bind(ctx), tx)
	ent, e := s.Enterprise.StaffingEnterprise(qctx, false)
	if e != nil {
		return e
	}
	if ent.ID != u.enterprise {
		return forbidden()
	}
	d, e := g.Decide(qctx, a.Intent{Action: "payroll.assign", Kind: "payroll-entry", EnterpriseID: ent.ID})
	if e != nil {
		return e
	}
	if !d.Allowed {
		return forbidden()
	}
	q := &unit{guard: g, enterprise: ent.ID}
	allowed, e := q.permits(qctx, "assign", r.original.Assignment, "")
	if e != nil {
		return e
	}
	if !allowed {
		return forbidden()
	}
	term, e := s.Assignments.PayAssignment(qctx, u.enterprise, u.subject, r.original.Assignment, u.today, u.today, false)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(r.term, term) {
		return forbidden()
	}
	var today string
	if e = tx.QueryRow(qctx, "SELECT (clock_timestamp() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&today); e != nil {
		return e
	}
	if today != u.today {
		return forbidden()
	}
	if e = g.ValidateUse(); e != nil {
		return e
	}
	r.activity, e = recorder.RecordReplay(ctx)
	return e
}

func (r *membershipReplay) observeAndDeliver(ctx context.Context, conn *pgxpool.Conn) error {
	// This is reachable only after pgx returned a successful COMMIT. Release
	// the session-row lock by durably merging the observed activity while
	// the other transaction continues to protect the answer.
	if e := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		return r.activity.ObserveCommit(dbtx.With(ctx, tx))
	}); e != nil {
		return e
	}
	if e := r.activity.ConfirmReply(ctx, r.rights); e != nil {
		return e
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	if !r.deliver(r.original) {
		return replayUnavailable()
	}
	return nil
}

// Read one key and three ordered sets, with no per-share or per-payer
// lookups. Missing originals must never turn a replay into a new command.
const membershipReceipt = `SELECT a.operation,a.target::text,a.digest,a.revision::text,
 coalesce(h.assignment_source::text,''),coalesce(o."from"::text,''),coalesce(o.basis,''),coalesce(o.shares_count,0)
 FROM payroll.setup_receipt a
 LEFT JOIN LATERAL (SELECT r.assignment_source,r.effective_date FROM payroll.membership_revision r
  WHERE (r.instance_id,r.revision)=(a.instance_id,a.membership_result) AND a.membership_result=a.revision
  AND r.assignment_id=a.target AND r.purpose='REGULAR' AND r.person_id=$4 LIMIT 1) h ON true
 LEFT JOIN LATERAL (SELECT m."from",m.basis,m.shares_count FROM payroll.membership_original m
  WHERE (m.instance_id,m.revision)=(a.instance_id,a.revision) AND m.assignment_id=a.target
  AND m.assignment_source=h.assignment_source AND m."from"=h.effective_date AND m.record_number=$5 LIMIT 1) o ON true
 WHERE a.instance_id=$1 AND a.subject_id=$2 AND a.request_id=$3`

// Bound both revision joins to the unique key of this share. Even a
// small enterprise may have unrelated groups with the same payer.
const membershipShares = `SELECT s.position1,s.member_count,s.group_id::text,s.group_revision::text,s.employer_id::text,
 s.percent::text,coalesce(s.eligibility,''),s.legal_count
 FROM payroll.membership_share s
 JOIN LATERAL (SELECT g.effective_date FROM payroll.group_revision g
  WHERE (g.instance_id,g.revision)=(s.instance_id,s.group_revision)
  AND g.group_id=s.group_id AND g.employer_id=s.employer_id AND NOT g.deleted AND g.effective_date<=$3 LIMIT 1) adopted ON true
 JOIN LATERAL (SELECT 1 FROM payroll.group_original orig
  WHERE (orig.instance_id,orig.revision)=(s.instance_id,s.group_revision)
  AND orig.id=s.group_id AND orig.employer_id=s.employer_id AND orig."from"=adopted.effective_date AND NOT coalesce(orig."delete",false) LIMIT 1) verified ON true
 WHERE s.instance_id=$1 AND s.revision=$2 ORDER BY s.position1`

const membershipPayers = `SELECT position1,position2,member_count,"from"::text,coalesce("until"::text,''),coalesce(entity_name,''),
 entity_version::text,entity_revision::text,purpose_version::text,declaration::text,bindings_count
 FROM payroll.share_payer_use WHERE instance_id=$1 AND revision=$2 ORDER BY position1,position2`

const membershipBindings = `SELECT position1,position2,position3,member_count,value::text
 FROM payroll.share_use_binding WHERE instance_id=$1 AND revision=$2 ORDER BY position1,position2,position3`

func (s *Store) membershipReply(ctx context.Context, u *unit, key string, digest []byte, term st.PayAssignment, in p.MembershipInput) (v p.Membership, found bool, err error) {
	var op string
	var hash []byte
	var count int
	v.RecordNumber = term.RecordNumber
	err = u.tx.QueryRow(ctx, membershipReceipt, s.Instance, u.subject, key, term.Person, term.RecordNumber).Scan(&op, &v.Assignment, &hash, &v.Revision, &v.Source, &v.From, &v.Basis, &count)
	if err == pgx.ErrNoRows {
		return v, false, nil
	}
	if err != nil {
		return v, false, err
	}
	if op != "membership" || v.Assignment != term.Assignment || !bytes.Equal(hash, digest) {
		return v, true, conflict("该申请号已用于其他办理")
	}
	if !f.ValidID(v.Revision) || !f.ValidID(v.Source) || !f.ValidDate(v.From) || v.From != in.From ||
		!textField(v.Basis, 500) || in.Basis != "" && v.Basis != in.Basis || count != len(in.Shares) {
		return v, true, replayUnavailable()
	}
	if _, err = shareTotal(in.Shares); err != nil {
		return v, true, replayUnavailable()
	}
	rows, err := u.tx.Query(ctx, membershipShares, s.Instance, v.Revision, v.From)
	if err != nil {
		return v, true, err
	}
	defer rows.Close()
	payers := make([]int, count)
	for i, item := range in.Shares {
		var first, total int
		var share p.AssignedShare
		if !rows.Next() {
			return v, true, replayUnavailable()
		}
		err = rows.Scan(&first, &total, &share.Group, &share.GroupRevision, &share.Employer, &share.Percent, &share.Eligibility, &payers[i])
		if err != nil {
			return v, true, err
		}
		if !validOriginalEligibility(share.Eligibility) || first != i+1 || total != count || payers[i] < 1 || share.Group != item.Group || !f.ValidID(share.GroupRevision) || !f.ValidID(share.Employer) ||
			item.Eligibility == "INHERIT" && share.Eligibility != "" ||
			item.Eligibility != "" && item.Eligibility != "INHERIT" && share.Eligibility != item.Eligibility {
			return v, true, replayUnavailable()
		}
		pct, ok := new(big.Rat).SetString(share.Percent)
		want, _ := new(big.Rat).SetString(item.Percent)
		if !ok || pct.Cmp(want) != 0 {
			return v, true, replayUnavailable()
		}
		v.Shares = append(v.Shares, share)
	}
	if rows.Next() || rows.Err() != nil {
		return v, true, replayUnavailable()
	}
	err = s.membershipPayerReply(ctx, u, &v, payers)
	return v, true, err
}

func validOriginalEligibility(choice string) bool {
	switch choice {
	case "", regularEligibility, baseEligibility:
		return true
	default:
		id, ok := strings.CutPrefix(choice, exceptPrefix)
		return ok && f.ValidID(id)
	}
}

func (s *Store) membershipPayerReply(ctx context.Context, u *unit, v *p.Membership, counts []int) error {
	rows, err := u.tx.Query(ctx, membershipPayers, s.Instance, v.Revision)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bindings []int
	for i, count := range counts {
		share := &v.Shares[i]
		for j := 0; j < count; j++ {
			var first, second, total, n int
			var law p.PayerAdoption
			if !rows.Next() {
				return replayUnavailable()
			}
			if err = rows.Scan(&first, &second, &total, &law.From, &law.Until, &law.EntityName, &law.EntityVersion, &law.EntityRevision, &law.PurposeVersion, &law.Declaration, &n); err != nil {
				return err
			}
			if first != i+1 || second != j+1 || total != count || n < -1 || !f.ValidDate(law.From) ||
				j == 0 && law.From != v.From || j > 0 && (share.Legal[j-1].Until == "" || share.Legal[j-1].Until > law.From) ||
				law.Until != "" && (!f.ValidDate(law.Until) || law.Until <= law.From) ||
				!f.ValidID(law.EntityVersion) || !f.ValidID(law.EntityRevision) || !f.ValidID(law.PurposeVersion) || !f.ValidID(law.Declaration) {
				return replayUnavailable()
			}
			if n == 0 {
				law.Bindings = []string{}
			}
			bindings = append(bindings, n)
			share.Legal = append(share.Legal, law)
		}
	}
	if rows.Next() || rows.Err() != nil {
		return replayUnavailable()
	}
	refs, err := u.tx.Query(ctx, membershipBindings, s.Instance, v.Revision)
	if err != nil {
		return err
	}
	defer refs.Close()
	for i, share := range v.Shares {
		for j := range share.Legal {
			n := bindings[0]
			bindings = bindings[1:]
			for k := 0; k < n; k++ {
				var a, b, c, total int
				var id string
				if !refs.Next() {
					return replayUnavailable()
				}
				if err = refs.Scan(&a, &b, &c, &total, &id); err != nil {
					return err
				}
				if a != i+1 || b != j+1 || c != k+1 || total != n || !f.ValidID(id) {
					return replayUnavailable()
				}
				share.Legal[j].Bindings = append(share.Legal[j].Bindings, id)
			}
		}
	}
	if refs.Next() {
		return replayUnavailable()
	}
	return refs.Err()
}
