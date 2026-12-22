-- +goose Up
-- Do not fill legacy positions. Only a new immutable parent receives a writer.
ALTER TABLE payroll.trial_attribution_segment ADD COLUMN adoption_writer xid8;

-- +goose StatementBegin
CREATE FUNCTION payroll.mark_trial_payer_writer() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.adoption_writer := pg_current_xact_id();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER mark_adoption BEFORE INSERT ON payroll.trial_attribution_segment
    FOR EACH ROW EXECUTE FUNCTION payroll.mark_trial_payer_writer();

-- Only the member windows with no trial line need additional evidence.
CREATE TABLE payroll.trial_payer_adoption (
    instance_id uuid NOT NULL, trial_id uuid NOT NULL, attribution integer NOT NULL,
    position integer NOT NULL, segment_count integer NOT NULL, period daterange NOT NULL,
    membership_revision uuid, share_position integer, share_use integer,
    group_revision uuid, group_use integer,
    entity_version uuid, entity_revision uuid, purpose_version uuid, declaration uuid,
    first_binding uuid, second_binding uuid,
    PRIMARY KEY(instance_id,trial_id,attribution,position),
    FOREIGN KEY(instance_id,trial_id,attribution)
        REFERENCES payroll.trial_attribution_segment(instance_id,trial_id,position1),
    FOREIGN KEY(instance_id,membership_revision,share_position,share_use)
        REFERENCES payroll.share_payer_use(instance_id,revision,position1,position2),
    FOREIGN KEY(instance_id,group_revision,group_use)
        REFERENCES payroll.group_payer_use(instance_id,revision,position1),
    CONSTRAINT adoption_order CHECK(position BETWEEN 1 AND segment_count),
    CONSTRAINT adoption_period CHECK(NOT isempty(period) AND NOT lower_inf(period) AND NOT upper_inf(period)
        AND isfinite(lower(period)) AND isfinite(upper(period))),
    CONSTRAINT adoption_source CHECK(
        num_nonnulls(membership_revision,group_revision,entity_version)=1
        AND (membership_revision IS NULL)=(share_position IS NULL)
        AND (membership_revision IS NULL)=(share_use IS NULL)
        AND (group_revision IS NULL)=(group_use IS NULL)
        AND (entity_version IS NULL)=(entity_revision IS NULL)
        AND (entity_version IS NULL)=(purpose_version IS NULL)
        AND (entity_version IS NULL)=(declaration IS NULL)
        AND (entity_version IS NOT NULL OR first_binding IS NULL)
        AND (first_binding IS NOT NULL OR second_binding IS NULL))
);
CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.trial_payer_adoption
    FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact();
GRANT SELECT,INSERT ON payroll.trial_payer_adoption TO chnhcm_app;

-- +goose StatementBegin
CREATE FUNCTION payroll.complete_trial_payer_adoption() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    parent payroll.trial_attribution_segment%ROWTYPE;
    previous_end date;
BEGIN
    SELECT * INTO STRICT parent FROM payroll.trial_attribution_segment
    WHERE instance_id=NEW.instance_id AND trial_id=NEW.trial_id AND position1=NEW.attribution;
    IF parent.adoption_writer IS DISTINCT FROM pg_current_xact_id() OR parent.bonus_grant_id IS NOT NULL THEN
        RAISE EXCEPTION 'payroll trial payer outside original write';
    END IF;
    -- Recheck from the child too: the parent constraint can be
    -- forced IMMEDIATE before an attempted duplicate detail insert.
    IF EXISTS (
        SELECT FROM payroll.trial_earning_line e
        WHERE e.instance_id=parent.instance_id AND e.trial_id=parent.trial_id AND e.member_present
          AND e.member_membership_revision=parent.membership_revision
          AND e.member_group_revision=parent.group_revision AND e.member_calendar_revision=parent.calendar_revision
          AND e."from"<parent."until" AND coalesce(e."until",'infinity'::date)>parent."from"
    ) THEN
        RAISE EXCEPTION 'duplicate payroll trial payer evidence';
    END IF;
    IF EXISTS (
        SELECT FROM payroll.candidate_trial ct JOIN payroll.candidate_original c USING(instance_id,candidate_id)
        WHERE ct.instance_id=NEW.instance_id AND ct.trial_id=NEW.trial_id AND c.bonus_only
    ) THEN
        RAISE EXCEPTION 'cannot write new evidence on a separate bonus';
    END IF;
    IF NEW.position=1 THEN
        previous_end := parent."from";
    ELSE
        SELECT upper(period) INTO STRICT previous_end FROM payroll.trial_payer_adoption
        WHERE instance_id=NEW.instance_id AND trial_id=NEW.trial_id AND attribution=NEW.attribution
            AND position=NEW.position-1 AND segment_count=NEW.segment_count;
    END IF;
    IF lower(NEW.period) IS DISTINCT FROM previous_end
        OR (NEW.position=NEW.segment_count AND upper(NEW.period) IS DISTINCT FROM parent."until")
        OR (NEW.position<NEW.segment_count AND NOT EXISTS(
            SELECT FROM payroll.trial_payer_adoption
            WHERE instance_id=NEW.instance_id AND trial_id=NEW.trial_id AND attribution=NEW.attribution
                AND position=NEW.position+1 AND segment_count=NEW.segment_count))
        OR (NEW.membership_revision IS NOT NULL AND NOT EXISTS(
            SELECT FROM payroll.membership_share s JOIN payroll.share_payer_use a USING(instance_id,revision,position1)
            WHERE s.instance_id=NEW.instance_id AND s.revision=NEW.membership_revision
                AND s.revision=parent.membership_revision AND s.position1=NEW.share_position
                AND s.group_id=parent.group_id AND s.employer_id=parent.payer_id AND s.percent=parent.percent
                AND a.position2=NEW.share_use AND a."from"<=lower(NEW.period)
                AND (a."until" IS NULL OR a."until">=upper(NEW.period))))
        OR (NEW.group_revision IS NOT NULL AND NOT EXISTS(
            SELECT FROM payroll.group_payer_use a WHERE a.instance_id=NEW.instance_id
                AND a.revision=NEW.group_revision AND a.revision=parent.group_revision
                AND a.position1=NEW.group_use AND a."from"<=lower(NEW.period)
                AND (a."until" IS NULL OR a."until">=upper(NEW.period)))) THEN
        RAISE EXCEPTION 'incomplete payroll trial payer adoption';
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER complete_adoption AFTER INSERT ON payroll.trial_payer_adoption
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION payroll.complete_trial_payer_adoption();

-- +goose StatementBegin
CREATE FUNCTION payroll.require_trial_payer_adoption() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    has_line boolean := false;
    earning payroll.trial_earning_line%ROWTYPE;
    use_row payroll.trial_line_payer_use%ROWTYPE;
    previous_end date;
    evidence_count integer;
    has_detail boolean;
    carried boolean;
BEGIN
    IF NEW.adoption_writer IS DISTINCT FROM pg_current_xact_id() THEN
        RAISE EXCEPTION 'missing payroll trial writer';
    END IF;
    IF NOT EXISTS (
        SELECT FROM payroll.trial_original t
        JOIN payroll.trial h ON h.instance_id=t.instance_id AND h.id=t.trial_id
            AND h.period_id=t.period_id AND h.assignment_id=t.assignment_id
        JOIN payroll.pay_period p ON p.instance_id=t.instance_id AND p.id=t.period_id
        JOIN payroll.membership_revision m ON m.instance_id=t.instance_id AND m.revision=NEW.membership_revision
            AND m.assignment_id=t.assignment_id AND m.person_id=t.person_id AND m.effective_date<=NEW."from"
        JOIN payroll.membership_share s ON s.instance_id=m.instance_id AND s.revision=m.revision
            AND s.group_id=NEW.group_id AND s.percent=NEW.percent AND s.employer_id=NEW.payer_id
        JOIN payroll.group_revision g ON g.instance_id=t.instance_id AND g.revision=NEW.group_revision
            AND g.group_id=NEW.group_id AND g.employer_id=NEW.payer_id AND NOT g.deleted AND g.effective_date<=NEW."from"
        JOIN payroll.group_original o ON o.instance_id=g.instance_id AND o.revision=g.revision
            AND o.id=g.group_id AND o.employer_id=g.employer_id AND o.definition_id=NEW.definition_id
        JOIN payroll.pay_definition d ON d.instance_id=t.instance_id AND d.revision=NEW.definition_revision
            AND d.id=NEW.definition_id AND NOT d.deleted
        JOIN payroll.member_calendar c ON c.instance_id=t.instance_id AND c.group_id=g.group_id AND c.period_id=t.period_id
        JOIN payroll.calendar_revision r ON r.instance_id=c.instance_id AND r.calendar_id=c.id
            AND r.revision=NEW.calendar_revision AND NOT r.deleted
        WHERE t.instance_id=NEW.instance_id AND t.trial_id=NEW.trial_id AND t.month=to_char(p.month,'YYYY-MM')
          AND NEW."from">=p.month AND NEW."until">NEW."from" AND NEW."until"<=(p.month+interval '1 month')::date
          AND greatest(coalesce(t.lines_count,0),0)=(SELECT count(*) FROM payroll.trial_earning_line l
              WHERE l.instance_id=t.instance_id AND l.trial_id=t.trial_id)
          AND NEW.percent>0 AND NEW.percent<=100
    ) THEN
        RAISE EXCEPTION 'unproven payroll trial attribution';
    END IF;
    SELECT EXISTS (
        SELECT FROM payroll.trial_payer_adoption a WHERE a.instance_id=NEW.instance_id
          AND a.trial_id=NEW.trial_id AND a.attribution=NEW.position1 AND a.position=1
    ) INTO has_detail;
    -- A separate bonus can retain a position of an older sealed wage.
    -- Only the prior position itself qualifies, never a new regular use.
    SELECT EXISTS (
        SELECT FROM payroll.candidate_trial link
        JOIN payroll.candidate_original c USING(instance_id,candidate_id)
        JOIN payroll.trial_original now_trial USING(instance_id,trial_id)
        JOIN payroll.sealed_result r ON r.instance_id=c.instance_id AND r.id=c.previous
            AND r.person_id=c.person_id AND r.period_id=c.period_id
        JOIN payroll.candidate_trial original ON original.instance_id=r.instance_id AND original.candidate_id=r.candidate_id
        JOIN payroll.trial_original prior ON prior.instance_id=original.instance_id AND prior.trial_id=original.trial_id
        JOIN payroll.trial_attribution_segment prev ON prev.instance_id=prior.instance_id AND prev.trial_id=prior.trial_id
        WHERE link.instance_id=NEW.instance_id AND link.trial_id=NEW.trial_id AND c.bonus_only
          AND link.xmin=pg_current_xact_id()::xid AND c.xmin=link.xmin AND now_trial.xmin=link.xmin
          AND EXISTS (
              SELECT FROM payroll.candidate_trial addition
              JOIN payroll.trial_earning_line b USING(instance_id,trial_id)
              JOIN payroll.trial_original t ON t.instance_id=addition.instance_id AND t.trial_id=addition.trial_id
                AND t.person_id=c.person_id AND t.period_id=c.period_id AND t.assignment_id=b.bonus_assignment_id
              JOIN payroll.bonus_adoption ba ON ba.instance_id=b.instance_id AND ba.id=b.adoption_id
                AND ba.grant_id=b.bonus_grant_id AND ba.source_revision=b.revision
              JOIN payroll.adopted_bonus src ON src.instance_id=ba.instance_id AND src.adoption_id=ba.id
                AND src.person_id=c.person_id AND src.assignment_id=t.assignment_id AND src.effective_date=b."from"
                AND src.component_id=b.component_id AND src.cycle_id=b.bonus_cycle_id AND src.line_id=b.bonus_line_id
                AND src.amount_cents=b.bonus_amount_cents AND src.revision_id IS NOT DISTINCT FROM b.bonus_revision_id
                AND coalesce(src.withdrawn,false)=coalesce(b.bonus_withdrawn,false)
              WHERE addition.instance_id=c.instance_id AND addition.candidate_id=c.candidate_id
                AND addition.xmin=c.xmin AND b.xmin=c.xmin AND b.bonus_present
                AND b.bonus_grant_id IS NOT NULL AND b.revision IS NOT NULL AND (NOT coalesce(src.withdrawn,false) OR EXISTS (
                    SELECT FROM payroll.bonus_consumption used
                    JOIN payroll.sealed_result paid ON paid.instance_id=used.instance_id AND paid.id=used.original_result
                    JOIN payroll.candidate_trial origin ON origin.instance_id=paid.instance_id AND origin.candidate_id=paid.candidate_id
                    JOIN payroll.trial_earning_line consumed ON consumed.instance_id=origin.instance_id AND consumed.trial_id=origin.trial_id
                    WHERE used.instance_id=ba.instance_id AND used.grant_id=ba.grant_id AND paid.person_id=c.person_id
                      AND paid.period_id=c.period_id AND consumed.bonus_grant_id=used.grant_id AND consumed.bonus_present
                      AND NOT coalesce(consumed.bonus_withdrawn,false)))
                AND NOT EXISTS (
                    SELECT FROM payroll.candidate_trial before_link
                    JOIN payroll.trial_earning_line before_line USING(instance_id,trial_id)
                    WHERE before_link.instance_id=r.instance_id AND before_link.candidate_id=r.candidate_id
                      AND before_line.bonus_grant_id=b.bonus_grant_id AND before_line.revision=b.revision))
          AND now_trial.assignment_id=prior.assignment_id AND now_trial.person_id=c.person_id
          AND prior.person_id=c.person_id AND prior.period_id=c.period_id AND now_trial.period_id=c.period_id
          AND NOT EXISTS (
              (SELECT payroll.trial_earning_line_value(l.instance_id,l.trial_id,l.position1)
                FROM payroll.trial_earning_line l WHERE l.instance_id=prior.instance_id AND l.trial_id=prior.trial_id AND NOT l.bonus_present)
              EXCEPT ALL
              (SELECT payroll.trial_earning_line_value(l.instance_id,l.trial_id,l.position1)
                FROM payroll.trial_earning_line l WHERE l.instance_id=NEW.instance_id AND l.trial_id=NEW.trial_id AND NOT l.bonus_present))
          AND (SELECT count(*) FROM payroll.trial_earning_line l
               WHERE l.instance_id=prior.instance_id AND l.trial_id=prior.trial_id AND NOT l.bonus_present)=
              (SELECT count(*) FROM payroll.trial_earning_line l
               WHERE l.instance_id=NEW.instance_id AND l.trial_id=NEW.trial_id AND NOT l.bonus_present)
          AND prev.position1=NEW.position1 AND prev.bonus_grant_id IS NULL AND NEW.bonus_grant_id IS NULL
          AND (prev."from",prev."until",prev.calendar_revision,prev.payer_id,prev.definition_id,prev.group_id,
               prev.membership_revision,prev.group_revision,prev.definition_revision,prev.percent) IS NOT DISTINCT FROM
              (NEW."from",NEW."until",NEW.calendar_revision,NEW.payer_id,NEW.definition_id,NEW.group_id,
               NEW.membership_revision,NEW.group_revision,NEW.definition_revision,NEW.percent)
    ) INTO carried;
    IF carried THEN
        IF has_detail THEN
            RAISE EXCEPTION 'cannot reassign carried payroll payer';
        END IF;
        RETURN NULL;
    END IF;
    -- Even if a caller forces immediate checks, no line or its proof
    -- can be supplied later to turn a no-line segment into a duplicate.
    FOR earning IN
        SELECT e.* FROM payroll.trial_earning_line e
        WHERE e.instance_id=NEW.instance_id AND e.trial_id=NEW.trial_id AND e.member_present
          AND e.member_membership_revision=NEW.membership_revision
          AND e.member_group_revision=NEW.group_revision AND e.member_calendar_revision=NEW.calendar_revision
          AND e."from"<NEW."until" AND coalesce(e."until",'infinity'::date)>NEW."from"
          AND (NEW.bonus_grant_id IS NULL OR NEW.bonus_grant_id=e.bonus_grant_id)
    LOOP
        has_line := true;
        IF has_detail OR earning.member_percent IS DISTINCT FROM NEW.percent
          OR coalesce(earning.member_processing_revision,(SELECT definition_revision FROM payroll.group_original
              WHERE instance_id=NEW.instance_id AND revision=NEW.group_revision)) IS DISTINCT FROM NEW.definition_revision THEN
            RAISE EXCEPTION 'duplicate or inconsistent payroll trial payer';
        END IF;
        previous_end := NULL;
        evidence_count := 0;
        FOR use_row IN
            SELECT * FROM payroll.trial_line_payer_use u WHERE u.instance_id=NEW.instance_id
              AND u.trial_id=NEW.trial_id AND u.position1=earning.position1 ORDER BY u.position2
        LOOP
            evidence_count := evidence_count+1;
            IF use_row."from" IS NULL OR use_row."until" IS NULL OR use_row."from">=use_row."until"
              OR num_nonnulls(use_row.entity_revision,use_row.entity_version,use_row.purpose_version,use_row.declaration)<>4
              OR (evidence_count=1 AND (use_row."from">NEW."from" OR NEW.bonus_grant_id IS NULL AND use_row."from"<>NEW."from"))
              OR (evidence_count>1 AND previous_end IS DISTINCT FROM use_row."from")
              OR coalesce(use_row.bindings_count,0)>2
              OR greatest(coalesce(use_row.bindings_count,0),0)<>(SELECT count(*) FROM payroll.trial_line_use_binding b
                 WHERE b.instance_id=NEW.instance_id AND b.trial_id=NEW.trial_id
                   AND b.position1=earning.position1 AND b.position2=use_row.position2)
              OR EXISTS (SELECT FROM payroll.trial_line_use_binding b WHERE b.instance_id=NEW.instance_id
                 AND b.trial_id=NEW.trial_id AND b.position1=earning.position1 AND b.position2=use_row.position2 AND b.value IS NULL) THEN
                RAISE EXCEPTION 'incomplete payroll trial line payer';
            END IF;
            previous_end := use_row."until";
        END LOOP;
        IF evidence_count=0 OR evidence_count IS DISTINCT FROM earning.member_legal_count OR previous_end<NEW."until"
          OR (NEW.bonus_grant_id IS NULL AND previous_end<>NEW."until") THEN
            RAISE EXCEPTION 'missing payroll trial line payer';
        END IF;
    END LOOP;
    IF NOT has_line AND NOT has_detail THEN
        RAISE EXCEPTION 'missing payroll trial payer adoption';
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER require_adoption AFTER INSERT ON payroll.trial_attribution_segment
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION payroll.require_trial_payer_adoption();

-- The immediate FK from candidate_trial to candidate_original makes
-- bonus_only known at link insertion. Cover links inserted after either
-- deferred trial check has been forced to run.
-- +goose StatementBegin
CREATE FUNCTION payroll.exclude_bonus_adoption() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT FROM payroll.candidate_original c
        WHERE c.instance_id=NEW.instance_id AND c.candidate_id=NEW.candidate_id AND c.bonus_only
          AND (EXISTS (SELECT FROM payroll.trial_payer_adoption d
                       WHERE d.instance_id=NEW.instance_id AND d.trial_id=NEW.trial_id)
               OR NOT EXISTS (SELECT FROM payroll.trial_original t
                   WHERE t.instance_id=NEW.instance_id AND t.trial_id=NEW.trial_id
                     AND t.person_id=c.person_id AND t.period_id=c.period_id
                     AND t.xmin=NEW.xmin AND c.xmin=NEW.xmin))
    ) THEN
        RAISE EXCEPTION 'cannot attach a new payer adoption to a separate bonus';
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER exclude_bonus_adoption AFTER INSERT ON payroll.candidate_trial
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION payroll.exclude_bonus_adoption();

-- +goose Down
SELECT 1/0;
