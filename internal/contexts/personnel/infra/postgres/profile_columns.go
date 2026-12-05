package postgres

import (
	"fmt"

	"github.com/jackc/pgx/v5"
)

func queueIdentity(batch *pgx.Batch, instance string, v *snapshot, version string) {
	batch.Queue(`INSERT INTO personnel.identity_payload(instance_id,person_id,version,name,
		former_name, birth_date, gender, marital_status, nationality, ethnicity, native_place,
		birth_place, household_category, household_nature, political_status, nationality_id,
		nationality_source_version, nationality_record_id, nationality_revision,
		nationality_adoption_date)
		VALUES($1,$2,$3,$4,
		($5::jsonb->>'formerName'), ($5::jsonb->>'birthDate')::date, ($5::jsonb->>'gender'),
		($5::jsonb->>'maritalStatus'), ($5::jsonb->>'nationality'), ($5::jsonb->>'ethnicity'),
		($5::jsonb->>'nativePlace'), ($5::jsonb->>'birthPlace'), ($5::jsonb->>'householdCategory'),
		($5::jsonb->>'householdNature'), ($5::jsonb->>'politicalStatus'),
		($6::jsonb->>'id')::uuid, ($6::jsonb->>'sourceVersion')::uuid, ($6::jsonb->>'recordId')::uuid,
		($6::jsonb->>'revision')::uuid, ($6::jsonb->>'date')::date)`,
		instance, v.ID, version, v.Name, v.Basic, v.Nationality)
}

// The parent row keeps the source identity, revision, order, retention and address-type reference.
const itemInsert = `INSERT INTO personnel.profile_item_payload(instance_id,person_id,version,section,item_id,revision,
	ordinal,ordinary_until,evidence_until,collection_policy,address_type_id,address_type_revision,address_type_day,`
const itemValues = `) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,`

var itemInsertBySection = map[string]string{
	"addresses": itemInsert + `address_type, address_country, province, area, street, postal_code, address_primary` + itemValues + `
		($14::jsonb->>'addressType'), ($14::jsonb->>'addressCountry'), ($14::jsonb->>'province'),
		($14::jsonb->>'area'), ($14::jsonb->>'street'), ($14::jsonb->>'postalCode'),
		(($14::jsonb->>'addressPrimary')='yes'))`,
	"family": itemInsert + `family_name, relationship, family_birth_date, employer, family_job, family_phone, family_email,
		emergency` + itemValues + `
		($14::jsonb->>'familyName'), ($14::jsonb->>'relationship'),
		($14::jsonb->>'familyBirthDate')::date, ($14::jsonb->>'employer'), ($14::jsonb->>'familyJob'),
		($14::jsonb->>'familyPhone'), ($14::jsonb->>'familyEmail'), (($14::jsonb->>'emergency')='yes'))`,
	"education": itemInsert + `education_type, school, major, education_level, degree, study_mode, education_path,
		start_month, end_month, completion, award_date, highest_education, highest_degree` + itemValues + `
		($14::jsonb->>'educationType'), ($14::jsonb->>'school'), ($14::jsonb->>'major'),
		($14::jsonb->>'educationLevel'), ($14::jsonb->>'degree'), ($14::jsonb->>'studyMode'),
		($14::jsonb->>'educationPath'), (($14::jsonb->>'startMonth')||'-01')::date,
		(($14::jsonb->>'endMonth')||'-01')::date, ($14::jsonb->>'completion'),
		($14::jsonb->>'awardDate')::date, (($14::jsonb->>'highestEducation')='yes'),
		(($14::jsonb->>'highestDegree')='yes'))`,
	"credentials": itemInsert + `credential_kind, credential_name, credential_level, specialty, certificate_number,
		awarding_body, issued_on, valid_from, valid_until, indefinite` + itemValues + `
		($14::jsonb->>'credentialKind'), ($14::jsonb->>'credentialName'),
		($14::jsonb->>'credentialLevel'), ($14::jsonb->>'specialty'),
		($14::jsonb->>'certificateNumber'), ($14::jsonb->>'awardingBody'),
		($14::jsonb->>'issuedOn')::date, ($14::jsonb->>'validFrom')::date,
		($14::jsonb->>'validUntil')::date, (($14::jsonb->>'indefinite')='yes'))`,
	"bankAccounts": itemInsert + `bank_name, branch_name, account_holder, account_number, currency, bank_primary` + itemValues + `
		($14::jsonb->>'bankName'), ($14::jsonb->>'branchName'), ($14::jsonb->>'accountHolder'),
		($14::jsonb->>'accountNumber'), ($14::jsonb->>'currency'), (($14::jsonb->>'bankPrimary')='yes'))`,
	"health": itemInsert + `health_summary` + itemValues + `
		($14::jsonb->>'healthSummary'))`,
}

func queueProfileItem(batch *pgx.Batch, instance, person, version string, order int, item profileItem) error {
	statement, ok := itemInsertBySection[item.Section]
	if !ok {
		return fmt.Errorf("unknown profile section %q", item.Section)
	}
	var typeID, typeRevision, typeDay any
	if a := item.AddressType; a != nil {
		typeID, typeRevision, typeDay = a.ID, a.Revision, a.Date
	}
	batch.Queue(statement, instance, person, version, item.Section, item.ItemID, item.Revision, order,
		item.ordinary, item.evidence, item.policy, typeID, typeRevision, typeDay, item.Fields)
	for position, a := range item.Adoptions {
		batch.Queue(`INSERT INTO personnel.address_place_adoption(instance_id,person_id,version,item_id,position,
			place_id,place_source_version,place_record_id,place_revision,adoption_date,has_parent_list)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, instance, person, version, item.ItemID, position,
			a.ID, a.SourceVersion, a.RecordID, a.Revision, a.Date, a.Parents != nil)
		for i, parent := range a.Parents {
			batch.Queue(`INSERT INTO personnel.address_place_parent(instance_id,person_id,version,item_id,position,
				ordinal,parent_id,parent_source) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
				instance, person, version, item.ItemID, position, i+1, parent.ID, parent.SourceVersion)
		}
	}
	return nil
}
