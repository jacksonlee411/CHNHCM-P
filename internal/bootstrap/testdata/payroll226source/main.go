package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	db "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	ac "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type permission struct {
	Action, Scope string
	Read, Write   []string
}

func sourcePermissions() []permission {
	legal := strings.Fields("code name countryRegionId subjectType registrationType registrationNumber establishingOrganization effectiveDate operationType operationReason")
	rate := strings.Fields("gradeId currency frequency unit precision form amount minimum guidance maximum effectiveDate")
	reference := strings.Fields("name effectiveDate")
	return []permission{
		{"legalentity.read", "enterprise", append(append([]string{}, legal...), "status"), nil},
		{"legalentity.create", "enterprise", append(append([]string{}, legal...), "status"), legal},
		{"legalpurpose.read", "enterprise", []string{"rule"}, nil},
		{"legalpurpose.maintain", "enterprise", []string{"rule"}, []string{"rule"}},
		{"compplan.read", "enterprise", strings.Fields("name scope components amount rates percentage effectiveDate code"), nil},
		{"graderate.read", "enterprise", rate, nil},
		{"graderate.reference", "enterprise", []string{"gradeId"}, nil},
		{"grade.read", "enterprise", reference, nil},
		{"jobfamily.read", "enterprise", reference, nil},
		{"country.read", "instance", strings.Fields("code name nameEn phoneCode state effectiveDate operationType operationReason"), nil},
	}
}

const login = "prep226-c"

func main() {
	ctx := context.Background()
	dsn := "host=/var/run/postgresql user=postgres dbname=chnhcm sslmode=disable"

	pool, e := pgxpool.New(ctx, dsn)
	must(e)
	defer pool.Close()
	var instance, enterprise, actor string
	must(pool.QueryRow(ctx, "SELECT e.instance_id,e.enterprise_id,p.principal_id FROM organization.enterprise e JOIN access.principal p USING(instance_id) WHERE p.login='admin'").Scan(&instance, &enterprise, &actor))
	if len(os.Args) > 1 && os.Args[1] == "disable" {
		must(db.Change(ctx, pool, instance, login, "disable", "", ""))
		fmt.Println("临时资料准备账号及会话已停用")
		return
	}
	var in struct{ Password string }
	must(json.NewDecoder(os.Stdin).Decode(&in))
	var who string
	must(pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		who, _, err = db.Initialize(ctx, tx, instance, enterprise, login, in.Password, false, false)
		if err != nil {
			return err
		}

		// This fixture operator can adjust just the named synthetic secondary
		// appointment. Source metadata is read-only. All grants expire.
		const assignment = "1f757a42-9fd7-4dbe-8e7a-a0d8aec4721d"
		const plan = "b03dd195-c621-4eb5-a61f-64932063be29"
		for _, op := range []string{"employment.read", "employment.directory", "basepay.read", "basepay.adjust", "basepay.use"} {
			fields := []string{"amount"}
			if strings.HasPrefix(op, "employment.") {
				fields = []string{"arrangement", "basis"}
			}
			var boundedPlan *string
			planID := plan
			if op == "basepay.use" {
				boundedPlan = &planID
			}
			_, err := tx.Exec(ctx, `SELECT access.import_query_grant($1,$2,gen_random_uuid(),'development',$3,$4::text[],NULL,NULL,NULL,$5,$6,false,NULL,NULL,clock_timestamp()+interval '1 hour') WHERE NOT EXISTS (SELECT FROM access.query_permission WHERE instance_id=$1 AND principal_id=$2 AND action=$3 AND assignment_id=$5 AND (valid_until IS NULL OR valid_until>clock_timestamp()))`, instance, who, op, fields, assignment, boundedPlan)
			if err != nil {
				return err
			}
		}

		for _, p := range sourcePermissions() {
			var exists bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM access.bound_permission WHERE instance_id=$1 AND principal_id=$2 AND action=$3 AND (valid_until IS NULL OR valid_until>clock_timestamp()))", instance, who, p.Action).Scan(&exists); err != nil {
				return err
			}
			if exists {
				continue
			}
			role, scope, fields := foundation.NewID(), foundation.NewID(), foundation.NewID()
			scopeID := enterprise
			if p.Scope == "instance" {
				scopeID = instance
			}
			for _, def := range []ac.PolicyVersion{{ID: role, Kind: "role", Actions: []string{p.Action}}, {ID: scope, Kind: "scope", ScopeID: scopeID, ScopeKind: p.Scope}, {ID: fields, Kind: "fields", ReadFields: p.Read, WriteFields: append([]string{}, p.Write...)}} {
				def.DefinitionID = def.ID
				def.Number = 1
				if err := db.PublishVersion(ctx, tx, instance, actor, foundation.NewID(), def); err != nil {
					return err
				}
			}
			since := time.Now().Add(-time.Minute)
			end := since.Add(time.Hour)
			_, err = db.ChangeAssignment(ctx, tx, instance, ac.AssignmentChange{ID: foundation.NewID(), RequestID: foundation.NewID(), Operation: "issue", Actor: actor, Subject: who, Source: "duty", Purpose: strings.Split(p.Action, ".")[0], Binding: ac.VersionBinding{Role: role, Scope: scope, Fields: fields}, ValidFrom: &since, ValidUntil: &end})
			if err != nil {
				return err
			}
		}
		return nil
	}))
	fmt.Println("合成付款主体资料准备账号已就绪")
}
func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
