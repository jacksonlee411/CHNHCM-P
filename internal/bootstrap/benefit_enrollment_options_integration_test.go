//go:build integration

package bootstrap_test

import (
	"context"
	"maps"
	"testing"

	benefits "chnhcm.local/chnhcm/internal/contexts/benefits/infra/postgres"
	"chnhcm.local/chnhcm/internal/contexts/benefits/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

func TestBenefitEnrollmentOptionsUseStartDayAndCurrentParticipation(t *testing.T) {
	const start, futureStart = "2027-06-12", "2027-06-20"
	x := setupDatedAssignment(t, "2027-05-01", "合成另一人的福利对照")
	f, operator := x.h.f, x.h.b
	person := operator.call("POST", "/api/v1/persons", planBody{
		"submissionId": foundation.NewID(), "name": "合成无任职福利参与人",
	}, "", 200)["id"].(string)
	if f.scalar("SELECT count(*) FROM staffing.assignment WHERE person_id=$1", person) != 0 {
		t.Fatal("选项查询需要无任职人员对照")
	}
	store := &benefits.Store{Instance: f.instance}
	within := func(run func(context.Context) error) error {
		return pgx.BeginFunc(f.ctx, f.runtime.Pool, func(tx pgx.Tx) error { return run(dbtx.With(f.ctx, tx)) })
	}
	names := map[string]string{}
	option := func(name, from string, until *string) string {
		id := foundation.NewID()
		f.exec(`INSERT INTO benefits.plan_option(instance_id,id,name,period)
			VALUES($1,$2,$3,daterange($4::text::date,$5::text::date,'[)'))`, f.instance, id, name, from, until)
		names[id] = name
		return id
	}
	covered := option("起日已有参与", "2027-05-01", nil)
	future := option("仅有未来参与", "2027-05-01", nil)
	deleted := option("已删除的参与", "2027-05-01", nil)
	other := option("当日生效且另一人参与", start, nil)
	expiredOn := start
	expired := option("当日已失效", "2027-05-01", &expiredOn)
	actor := func() benefits.CommandActor {
		return benefits.CommandActor{Subject: operator.subject, Name: "合成福利经办", Request: foundation.NewID()}
	}
	apply := func(who benefits.CommandActor, cmd benefits.EnrollmentCommand) (out public.Enrollment, err error) {
		err = within(func(ctx context.Context) error {
			out, err = store.ChangeEnrollment(ctx, who, cmd)
			return err
		})
		return out, err
	}
	assertOptions := func(day string, ids ...string) {
		t.Helper()
		want := make(map[string]string, len(ids))
		for _, id := range ids {
			want[id] = names[id]
		}
		must(t, within(func(ctx context.Context) error {
			rows, err := store.EnrollmentOptions(ctx, person, day)
			if err != nil {
				return err
			}
			got := make(map[string]string, len(rows))
			for _, row := range rows {
				got[row.ID] = row.Name
			}
			if len(rows) != len(want) || !maps.Equal(got, want) {
				t.Fatalf("%s 的选项为 %v，预期 %v", day, got, want)
			}
			return nil
		}))
	}
	assertOptions("2027-06-11", covered, future, deleted, expired)
	assertOptions(start, covered, future, deleted, other)
	for _, cmd := range []benefits.EnrollmentCommand{
		{Person: person, Option: covered, Effective: foundation.Period{From: "2027-06-01"}},
		{Person: person, Option: future, Effective: foundation.Period{From: futureStart}},
		{Person: x.person, Option: other, Effective: foundation.Period{From: start}},
	} {
		_, err := apply(actor(), cmd)
		must(t, err)
	}
	first := benefits.EnrollmentCommand{Person: person, Option: deleted, Effective: foundation.Period{From: start}}
	request := actor()
	original, err := apply(request, first)
	must(t, err)
	assertOptions(start, future, other)
	tombstone, err := apply(actor(), benefits.EnrollmentCommand{
		Person: person, Option: deleted, Enrollment: original.ID, Expected: original.Revision, Delete: true,
	})
	must(t, err)
	assertOptions(start, future, deleted, other)
	assertOptions(futureStart, deleted, other)
	replayed, err := apply(request, first)
	must(t, err)
	if !tombstone.Deleted || replayed.Revision != original.Revision || replayed.Deleted {
		t.Fatal("删除后原请求应查回原成功修订", tombstone, replayed)
	}
	_, err = apply(actor(), benefits.EnrollmentCommand{
		Person: person, Option: future, Effective: foundation.Period{From: start, Until: "2027-06-21"},
	})
	assertBenefitFailure(t, err, "BENEFIT_ENROLLMENT_OVERLAP")
	_, err = apply(actor(), benefits.EnrollmentCommand{
		Person: person, Option: future, Effective: foundation.Period{From: start, Until: futureStart},
	})
	must(t, err)
	assertOptions(start, deleted, other)
}
