-- Use -v migrated=off for the original ledger, or -v migrated=on after upgrading.
-- The output contains two SHA-256 digests for each original row. No payload or personal identifier is exported.
\set ON_ERROR_STOP on
\if :migrated
  \set history 'personnel.history_selection(q)'
  \set basic 'personnel.basic_fields(p)'
  \set nationality 'personnel.nationality_reference(p)'
  \set fields 'personnel.item_fields(p)'
  \set places 'personnel.item_place_references(p)'
  \set decision 'personnel.renumber_decision(s)'
  \set verification 'personnel.source_verification(s)'
  \set fault 'personnel.rejection_fields(t)'
  \set roster '(SELECT coalesce(jsonb_agg(staffing.appointment_row(m) ORDER BY m.ordinal),jsonb_build_array()) FROM staffing.appointment_member m WHERE (m.instance_id,m.source,m.version)=(p.instance_id,p.source,p.version))'
  \set placement 'staffing.segment_adoption(s)'
  \set grade 'staffing.grade_reference(s)'
  \set place 'staffing.place_reference(s)'
  \set duty 'staffing.duty_evidence(d)'
  \set action 'staffing.action_evidence(r)'
  \set operator 'staffing.operator_evidence(r)'
  \set terms '(SELECT recruiting.published_value(t) FROM recruiting.published_terms t WHERE (t.instance_id,t.offer_id)=(o.instance_id,o.id) AND t.revision IS NULL)'
  \set amendments '(SELECT t.instance_id,t.offer_id,t.revision AS version,recruiting.published_value(t) AS terms FROM recruiting.published_terms t WHERE t.revision IS NOT NULL)'
  \set reservation 'recruiting.reservation_value(s)'
\else
  \set history q.scope
  \set basic p.basic
  \set nationality p.nationality_adoption
  \set fields p.fields
  \set places p.adoptions
  \set decision s.decision
  \set verification s.verification
  \set fault t.fault
  \set roster p.members
  \set placement s.adoption
  \set grade s.grade_ref
  \set place s.location_ref
  \set duty d.fact
  \set action r.adoption
  \set operator r.operator_snapshot
  \set terms o.terms
  \set amendments recruiting.offer_revised_terms
  \set reservation s.adoption
\endif

WITH originals(relation, identity, evidence) AS (
    SELECT 'personnel.history_query', jsonb_build_array(q.instance_id,q.subject_id,q.session_id,q.person_id,q.ref), jsonb_build_array(:history IS NULL,:history)
    FROM personnel.history_query q
    UNION ALL
    SELECT 'personnel.identity_payload', jsonb_build_array(p.instance_id,p.person_id,p.version), jsonb_build_array(:basic IS NULL,:basic,:nationality IS NULL,:nationality)
    FROM personnel.identity_payload p
    UNION ALL
    SELECT 'personnel.profile_item_payload', jsonb_build_array(p.instance_id,p.person_id,p.version,p.section,p.item_id,p.revision), jsonb_build_array(p.ordinal,:fields IS NULL,:fields,:places IS NULL,:places)
    FROM personnel.profile_item_payload p
    UNION ALL
    SELECT 'personnel.source', jsonb_build_array(s.instance_id,s.person_id,s.version), jsonb_build_array(s.previous,:decision IS NULL,:decision,:verification IS NULL,:verification)
    FROM personnel.source s
    UNION ALL
    SELECT 'personnel.terminal', jsonb_build_array(t.instance_id,t.actor,t.submission_id), jsonb_build_array(t.outcome,t.digest,t.person_id,t.version,:fault IS NULL,:fault)
    FROM personnel.terminal t
    UNION ALL
    SELECT 'recruiting.offer', jsonb_build_array(o.instance_id,o.id), jsonb_build_array(o.number,:terms IS NULL,:terms)
    FROM recruiting.offer o
    UNION ALL
    SELECT 'recruiting.offer_revised_terms', jsonb_build_array(t.instance_id,t.offer_id,t.version), jsonb_build_array(t.terms)
    FROM :amendments t
    UNION ALL
    SELECT 'recruiting.offer_segment', jsonb_build_array(s.instance_id,s.offer_id,s.version,s.period), jsonb_build_array(s.effect,s.position_id,:reservation IS NULL,:reservation)
    FROM recruiting.offer_segment s
    UNION ALL
    SELECT 'staffing.appointment_version', jsonb_build_array(p.instance_id,p.source,p.version), jsonb_build_array(:roster IS NULL,:roster)
    FROM staffing.appointment_version p
    UNION ALL
    SELECT 'staffing.assignment_segment', jsonb_build_array(s.instance_id,s.assignment_id,s.version,s.period), jsonb_build_array(:placement IS NULL,:placement,:grade IS NULL,:grade,:place IS NULL,:place)
    FROM staffing.assignment_segment s
    UNION ALL
    SELECT 'staffing.duty_observation_revision', jsonb_build_array(d.instance_id,d.observation_id,d.version), jsonb_build_array(:duty IS NULL,:duty)
    FROM staffing.duty_observation_revision d
    UNION ALL
    SELECT 'staffing.employment_action_revision', jsonb_build_array(r.instance_id,r.assignment_id,r.action_id,r.revision), jsonb_build_array(r.business_date,r.operation,:action IS NULL,:action,:operator IS NULL,:operator)
    FROM staffing.employment_action_revision r
    UNION ALL
    SELECT 'staffing.assignment_member', jsonb_build_array(m.instance_id,m.assignment_id,m.version,m.action_id), jsonb_build_array(m.revision,r.business_date,r.operation,:action IS NULL,:action,:operator IS NULL,:operator)
    FROM staffing.assignment_member m
    JOIN staffing.employment_action_revision r USING(instance_id,assignment_id,action_id,revision)
)
SELECT relation,encode(sha256(convert_to(identity::text,'UTF8')),'hex') AS identity_sha256,
       encode(sha256(convert_to(evidence::text,'UTF8')),'hex') AS evidence_sha256
FROM originals ORDER BY relation COLLATE "C",identity_sha256,evidence_sha256;
