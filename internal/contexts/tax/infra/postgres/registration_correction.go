package postgres

import (
	"context"
	"slices"
	"strings"

	p "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type taxRulePair struct{ registration, identity string }

// Immutable source rows for one locked ledger verification. The old and
// current authority, employment, payments and permissions are still checked
// separately for each entry. Nothing here is retained across transactions.
type filingRevisions map[string]*filingRevision

type filingRevision struct {
	id, rev, next, kind, action, scope, person string
	ordinal                                    int64
	f.Period
	region, number, registration string
	identity                     identityTerms
	purposes                     []p.PrincipalUse
	spans                        []p.SourceSlice
}

type identityTerms struct {
	assignment, source, residence, method, evidence, average, proof string
}

// Each distinct registration or identity is read from the earliest revision
// used in this prefix. Select all later rows of each business number,
// then follow the unique previous references and independently check
// the tail. A revision belongs to one number and has at most one direct
// successor. Thus each key array bounds the respective primary-key or
// successor lookup, never the number of revisions that can intervene.
// A change followed by a restoration
// cannot be detected by comparing only the endpoints. Return the named adoption fields
// in the same order as the original sender. Validate both the path and the
// content even if two damaged revisions happen to match one another.
const filingRevisionsSQL = `WITH RECURSIVE first_use AS (
 SELECT DISTINCT ON (picked.id) picked.* FROM
 (SELECT $2::uuid[] AS ids OFFSET 0) wanted
 CROSS JOIN LATERAL (
   SELECT * FROM tax.source_record r
   WHERE r.instance_id=$1 AND r.revision=ANY(wanted.ids)
   ORDER BY revision LIMIT cardinality(wanted.ids)) picked
 WHERE picked.scope_id=$3 AND picked.kind IN ('registration','identity')
 ORDER BY picked.id,picked.ordinal
), later AS MATERIALIZED (
 SELECT n.* FROM first_use f JOIN tax.source_record n ON n.instance_id=f.instance_id AND n.id=f.id
 WHERE n.ordinal>f.ordinal
), chain AS (
 SELECT f.*,true AS forward,true AS first FROM first_use f
 UNION ALL
 SELECT n.*,n.ordinal>c.ordinal,false FROM chain c
 JOIN later n ON n.id=c.id AND n.previous=c.revision WHERE c.forward
), tails AS (
 SELECT DISTINCT ON (id) instance_id,id,revision FROM chain ORDER BY id,ordinal DESC
), registrations AS MATERIALIZED (
 SELECT body.* FROM (SELECT array_agg(revision) AS ids FROM chain WHERE kind='registration') wanted
 CROSS JOIN LATERAL (
   SELECT * FROM tax.withholding_registration w WHERE w.instance_id=$1 AND w.revision=ANY(wanted.ids)
   ORDER BY revision LIMIT cardinality(wanted.ids)) body
), identities AS MATERIALIZED (
 SELECT body.* FROM (SELECT array_agg(revision) AS ids FROM chain WHERE kind='identity') wanted
 CROSS JOIN LATERAL (
   SELECT * FROM tax.tax_identity i WHERE i.instance_id=$1 AND i.revision=ANY(wanted.ids)
   ORDER BY revision LIMIT cardinality(wanted.ids)) body
), details AS MATERIALIZED (
 SELECT p.revision,NULL::uuid AS assignment_id,NULL::uuid AS source_id,NULL::uuid AS employer_id,
   p.period,p.purpose_version,p.declaration_revision,p.entity_version,p.entity_revision,
   NULL::uuid AS bu_id,NULL::uuid AS location_id,NULL::uuid AS binding_1,NULL::uuid AS binding_2
  FROM tax.source_purpose_use p WHERE p.instance_id=$1 AND p.revision IN (SELECT revision FROM chain WHERE kind='registration')
 UNION ALL
 SELECT a.revision,a.assignment_id,a.source_id,a.employer_id,a.period,a.purpose_version,a.declaration_revision,a.entity_version,a.entity_revision,
   a.bu_id,a.location_id,a.binding_1,a.binding_2
  FROM tax.source_assignment_use a WHERE a.instance_id=$1 AND a.revision IN (SELECT revision FROM chain WHERE kind='identity')
)
SELECT (SELECT count(*) FROM chain),c.id::text,c.revision::text,coalesce(c.previous::text,''),c.kind,c.action,
 c.scope_id::text,coalesce(c.person_id::text,''),c.ordinal,lower(c.period)::text,coalesce(upper(c.period)::text,''),
 coalesce(w.region,''),coalesce(w.registration_no,''),coalesce(i.registration_revision::text,''),
 coalesce(i.assignment_id::text,''),coalesce(i.assignment_source::text,''),coalesce(i.residence,''),
 coalesce(i.expense_method,''),coalesce(i.evidence,''),coalesce(i.housing_average_2024_cents::text,''),coalesce(i.housing_average_2024_proof,''),
 c.forward,c.first,coalesce(u.assignment_id::text,''),coalesce(u.source_id::text,''),coalesce(u.employer_id::text,''),
 coalesce(lower(u.period)::text,''),coalesce(upper(u.period)::text,''),
 coalesce(u.purpose_version::text,''),coalesce(u.declaration_revision::text,''),coalesce(u.entity_version::text,''),coalesce(u.entity_revision::text,''),
 coalesce(u.bu_id::text,''),coalesce(u.location_id::text,''),array_remove(ARRAY[u.binding_1::text,u.binding_2::text],NULL)
 FROM chain c
 LEFT JOIN registrations w ON c.kind='registration' AND (w.instance_id,w.revision)=(c.instance_id,c.revision)
 LEFT JOIN identities i ON c.kind='identity' AND (i.instance_id,i.revision)=(c.instance_id,c.revision)
 LEFT JOIN details u ON u.revision=c.revision
 WHERE NOT EXISTS (
 SELECT FROM (SELECT array_agg(id) AS ids,array_agg(revision) AS revs FROM tails) ends
 CROSS JOIN LATERAL (SELECT id,previous FROM tax.source_record successor
  WHERE successor.instance_id=$1 AND successor.id=ANY(ends.ids) AND successor.previous=ANY(ends.revs)
  ORDER BY id,previous LIMIT cardinality(ends.ids)) matched
 JOIN tails t ON (matched.id,matched.previous)=(t.id,t.revision))
 ORDER BY c.id,c.ordinal,u.assignment_id,u.period`

func loadFilingRevisions(ctx context.Context, tx pgx.Tx, instance string, l accountState) (filingRevisions, error) {
	ids := make([]string, 0, 2*len(l.Confirmed))
	for _, v := range l.Confirmed {
		ids = append(ids, v.rules.registration, v.rules.identity)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	rows, err := tx.Query(ctx, filingRevisionsSQL, instance, ids, l.Withholding)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := filingRevisions{}
	var retained int
	for rows.Next() {
		var row filingRevision
		var prev string
		var forward, first bool
		var span p.SourceSlice
		i := &row.identity
		if e := rows.Scan(&retained, &row.id, &row.rev, &prev, &row.kind, &row.action, &row.scope, &row.person, &row.ordinal, &row.From, &row.Until,
			&row.region, &row.number, &row.registration, &i.assignment, &i.source, &i.residence, &i.method, &i.evidence, &i.average, &i.proof, &forward, &first, &span.Assignment, &span.Source, &span.Employer, &span.From, &span.Until, &span.PurposeVersion, &span.Declaration,
			&span.EntityVersion, &span.EntityRevision, &span.BU, &span.Location, &span.Bindings); e != nil {
			return nil, e
		}
		if !forward || !row.Valid() {
			return nil, pending()
		}
		dest := found[row.rev]
		if dest == nil {
			parent := found[prev]
			if first != (parent == nil) || first && !slices.Contains(ids, row.rev) {
				return nil, pending()
			}
			if parent != nil {
				if parent.next != "" || row.id != parent.id || row.ordinal <= parent.ordinal {
					return nil, pending()
				}
				parent.next = row.rev
			}
			dest = &row
			found[row.rev] = dest
		}
		if row.action == "delete" {
			continue
		}
		switch row.kind {
		case "registration":
			dest.purposes = append(dest.purposes, p.PrincipalUse{Period: span.Period, EntityVersion: span.EntityVersion, EntityRevision: span.EntityRevision, PurposeVersion: span.PurposeVersion, Declaration: span.Declaration})
		case "identity":
			if !span.Valid() || !span.Overlaps(row.Period) || span.Employer != l.Authority || span.Source == "" || span.Assignment == "" || span.EntityVersion == "" || span.EntityRevision == "" || span.Declaration == "" || span.PurposeVersion == "" {
				return nil, pending()
			}
			if n := len(dest.spans); n > 0 && dest.spans[n-1].Assignment == span.Assignment && dest.spans[n-1].Period.Overlaps(span.Period) {
				return nil, pending()
			}
			dest.spans = append(dest.spans, span)
		default:
			return nil, pending()
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if retained == 0 || len(found) != retained {
		return nil, pending()
	}
	for _, id := range ids {
		if found[id] == nil {
			return nil, pending()
		}
	}
	for _, v := range found {
		if v.action == "delete" {
			continue
		}
		switch v.kind {
		case "registration":
			if len(v.purposes) == 0 || validatePrincipal(v.Period, v.purposes[0].PurposeVersion, v.purposes) != nil {
				return nil, pending()
			}
		case "identity":
			linked := false
			for _, span := range v.spans {
				if span.Assignment != v.identity.assignment {
					continue
				}
				if span.Source != v.identity.source {
					return nil, pending()
				}
				linked = true
			}
			if !linked {
				return nil, pending()
			}
		}
	}
	return found, nil
}

// Cross-check the identity against the independently retained postings
// of this assessment. An identity may start after a wage period or extend
// beyond it. Neither side has to split its history on the other's dates.
// spans is ordered by (assignment_id,period) in filingRevisionsSQL.
func (v *filingRevision) coversAssessment(original []p.SourceSlice, adopted bool) bool {
	for _, post := range original {
		if !v.Overlaps(post.Period) {
			continue
		}
		from, until := max(v.From, post.From), post.Until
		if v.Until != "" && (until == "" || v.Until < until) {
			until = v.Until
		}
		if until == "" {
			return false
		}
		start, found := slices.BinarySearchFunc(v.spans, post.Assignment, func(span p.SourceSlice, key string) int {
			return strings.Compare(span.Assignment, key)
		})
		if !found {
			return false
		}
		for _, span := range v.spans[start:] {
			if span.Assignment != post.Assignment || span.From >= until {
				break
			}
			if span.Until != "" && span.Until <= from {
				continue
			}
			// A fully documented successor may report a new source.
			// sameBasis marks that change invalid. Only a disagreement
			// between two originals is incomplete evidence here.
			if !span.Includes(from) || adopted && !samePostEvidence(span, post) {
				return false
			}
			if span.Until == "" || span.Until >= until {
				from = until
				break
			}
			from = span.Until
		}
		if from != until {
			return false
		}
	}
	return true
}

func (v *filingRevision) sameBasis(base *filingRevision) bool {
	return v.id == base.id && v.kind == base.kind && v.scope == base.scope && v.person == base.person && v.Period == base.Period &&
		v.region == base.region && v.identity == base.identity && slices.Equal(v.purposes, base.purposes) && (v.kind != "identity" || sameAssignments(v.spans, base.spans))
}

type filingCheck struct {
	regChanged, identityChanged bool
	original, annual            []p.SourceSlice
}

// A missing segment on a later identity can mean the post actually
// ended. Only M04 can establish this. Recheck the entire adopted interval
// because pay on the 25th can still include wages through month end.
func (c *filingCheck) continuingPosts(ctx context.Context, s *RegularStore, l accountState) ([]p.SourceSlice, error) {
	if s.Posts == nil || len(c.original) == 0 {
		return nil, pending()
	}
	window := c.original[0].Period
	for _, span := range c.original {
		if !span.Valid() || span.Until == "" || span.Employer != l.Authority {
			return nil, pending()
		}
		window.From = min(window.From, span.From)
		window.Until = max(window.Until, span.Until)
	}
	posts, e := s.Posts.StatutoryPeriods(ctx, l.Person, window)
	if e != nil {
		return nil, VerificationFailure(e)
	}
	if len(posts) == 0 {
		return nil, pending()
	}
	// Carry forward every already witnessed in-scope day as well. A
	// shorter census cannot overrule an observed active assignment.
	live := make([]p.SourceSlice, 0, len(c.original))
	include := func(assignment string, period f.Period) {
		for _, prior := range c.original {
			if prior.Assignment == assignment && prior.Overlaps(period) {
				prior.From = max(prior.From, period.From)
				prior.Until = min(prior.Until, period.Until)
				live = append(live, prior)
			}
		}
	}
	for _, post := range posts {
		if post.Person != l.Person || !post.Valid() || post.From < window.From || post.Until == "" || post.Until > window.Until ||
			!f.ValidID(post.Assignment) || !f.ValidID(post.Source) || !f.ValidID(post.Employment) || !f.ValidID(post.Employer) {
			return nil, pending()
		}
		if post.Employer == l.Authority {
			include(post.Assignment, post.Period)
		}
	}
	for _, span := range c.annual {
		include(span.Assignment, span.Period)
	}
	return live, nil
}

// Allow a registration to be corrected more than once before the employee
// is reverified. Each re-verification must refer to a later registration of
// this same authority, and the last one must refer to the present head.
func (rows *filingRevisions) successor(ctx context.Context, tx pgx.Tx, s *RegularStore, l accountState, prior taxRulePair, check filingCheck) (taxRulePair, error) {
	if *rows == nil {
		all, e := loadFilingRevisions(ctx, tx, s.Instance, l)
		if e != nil {
			return taxRulePair{}, e
		}
		*rows = all
	}
	return (*rows).renumbered(ctx, s, l, prior, check)
}

func (rows filingRevisions) renumbered(ctx context.Context, s *RegularStore, l accountState, prior taxRulePair, check filingCheck) (taxRulePair, error) {
	r, i := rows[prior.registration], rows[prior.identity]
	var zero taxRulePair
	if r == nil || i == nil || r.kind != "registration" || i.kind != "identity" || r.scope != l.Withholding || i.scope != l.Withholding || r.person != "" || i.person != l.Person || i.registration != r.rev || i.ordinal <= r.ordinal {
		return zero, pending()
	}
	if (r.next != "") != check.regChanged || (i.next != "") != check.identityChanged {
		return zero, pending()
	}
	valid := r.next == "" || rows[r.next].ordinal > i.ordinal
	last := r
	for v := r; v != nil; v = rows[v.next] {
		if v.action == "delete" {
			// Deletion invalidates the adoption, but does not establish
			// completeness of either chain's earlier evidence.
			valid = false
			continue
		}
		if v.region == "" || strings.TrimSpace(v.number) == "" {
			return zero, pending()
		}
		if v != r && (v.action != "correct" || !v.sameBasis(r) || v.number == last.number) {
			valid = false
		}
		last = v
	}
	var continuing []p.SourceSlice
	end := i
	previous := r
	for v := i; v != nil; v = rows[v.next] {
		if v.action == "delete" {
			// Deletion invalidates the adoption, but does not establish
			// completeness of either chain's earlier evidence.
			valid = false
			continue
		}
		if v.registration == "" || v.identity.evidence == "" {
			return zero, pending()
		}
		if !v.coversAssessment(check.original, v == i) {
			if v == i {
				return zero, pending()
			}
			if continuing == nil {
				var err error
				continuing, err = check.continuingPosts(ctx, s, l)
				if err != nil {
					return zero, err
				}
			}
			if !v.coversAssessment(continuing, false) {
				return zero, pending()
			}
			valid = false
		}
		if v != i {
			target := rows[v.registration]
			if !v.sameBasis(i) || v.action != "correct" || target == nil || target.id != r.id || target.ordinal <= previous.ordinal || target.ordinal >= v.ordinal ||
				target.next != "" && rows[target.next].ordinal <= v.ordinal {
				valid = false
			} else {
				previous = target
			}
		}
		end = v
	}
	if !valid || r == last || i == end || end.registration != last.rev {
		return zero, adoptionChanged()
	}
	return taxRulePair{last.rev, end.rev}, nil
}
