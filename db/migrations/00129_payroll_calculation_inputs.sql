-- +goose Up
CREATE TABLE payroll.calculation_program (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    definition_id uuid NOT NULL,
    PRIMARY KEY (instance_id, id),
    UNIQUE (instance_id, definition_id)
);

CREATE TABLE payroll.calculation_program_revision (
    instance_id uuid NOT NULL,
    program_id uuid NOT NULL,
    revision uuid NOT NULL,
    predecessor uuid,
    effective daterange NOT NULL CHECK (NOT isempty(effective) AND NOT lower_inf(effective) AND upper_inf(effective)),
    ordinal bigint GENERATED ALWAYS AS IDENTITY,
    deleted boolean NOT NULL,
    operator_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id, program_id, revision),
    UNIQUE (instance_id, revision),
    FOREIGN KEY (instance_id, program_id) REFERENCES payroll.calculation_program,
    FOREIGN KEY (instance_id, program_id, predecessor) REFERENCES payroll.calculation_program_revision
);
CREATE INDEX payroll_calculation_program_dates
    ON payroll.calculation_program_revision (instance_id, program_id, lower(effective), ordinal DESC);

CREATE VIEW payroll.calculation_program_period AS
SELECT r.*, daterange(lower(r.effective),
    lead(lower(r.effective)) OVER (PARTITION BY r.instance_id, r.program_id ORDER BY lower(r.effective)), '[)') AS period
FROM (
    SELECT DISTINCT ON (instance_id, program_id, lower(effective)) *
    FROM payroll.calculation_program_revision
    ORDER BY instance_id, program_id, lower(effective), ordinal DESC
) r WHERE NOT r.deleted;

CREATE TABLE payroll.calculation_program_receipt (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    request_id uuid NOT NULL,
    digest bytea NOT NULL CHECK (octet_length(digest) = 32),
    program_id uuid NOT NULL,
    revision uuid NOT NULL,
    PRIMARY KEY (instance_id, subject_id, request_id),
    FOREIGN KEY (instance_id, program_id, revision) REFERENCES payroll.calculation_program_revision
);

CREATE TABLE payroll.calculation_rounding (
    instance_id uuid NOT NULL,
    program_revision uuid NOT NULL,
    id uuid NOT NULL,
    name text NOT NULL CHECK (name <> ''),
    stage text NOT NULL CHECK (stage IN ('FULL_VALUE', 'COVERED_VALUE')),
    direction text NOT NULL CHECK (direction IN ('HALF_UP', 'TOWARD_ZERO', 'AWAY_FROM_ZERO')),
    places smallint NOT NULL CHECK (places BETWEEN 0 AND 8),
    PRIMARY KEY (instance_id, program_revision, id),
    FOREIGN KEY (instance_id, program_revision) REFERENCES payroll.calculation_program_revision (instance_id, revision)
);

CREATE TABLE payroll.calculation_rule (
    instance_id uuid NOT NULL,
    program_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    position integer NOT NULL CHECK (position > 0),
    code text NOT NULL CHECK (code <> ''),
    name text NOT NULL CHECK (name <> ''),
    method text NOT NULL CHECK (method IN ('FIXED', 'PER_UNIT', 'PERCENTAGE', 'BANDED', 'ADOPTED_AMOUNT')),
    source_component_id uuid,
    unit text NOT NULL,
    quantity_kind text CHECK (quantity_kind IN ('attendance', 'absence')),
    proration text NOT NULL CHECK (proration IN ('NONE', 'CALENDAR')),
    amount numeric(20,8) CHECK (amount >= 0),
    rate numeric(20,8) CHECK (rate >= 0),
    percent numeric(20,8) CHECK (percent >= 0),
    minimum numeric(20,8) CHECK (minimum >= 0),
    maximum numeric(20,8) CHECK (maximum >= 0),
    rounding_id uuid,
    PRIMARY KEY (instance_id, program_revision, element_id),
    UNIQUE (instance_id, program_revision, position),
    UNIQUE (instance_id, program_revision, code),
    UNIQUE (instance_id, program_revision, source_component_id),
    FOREIGN KEY (instance_id, program_revision) REFERENCES payroll.calculation_program_revision (instance_id, revision),
    FOREIGN KEY (instance_id, program_revision, rounding_id) REFERENCES payroll.calculation_rounding,
    CHECK (minimum <= maximum),
    CHECK ((method = 'ADOPTED_AMOUNT') = (source_component_id IS NOT NULL)),
    CHECK (CASE method
        WHEN 'FIXED' THEN amount IS NOT NULL AND rate IS NULL AND percent IS NULL AND quantity_kind IS NULL
        WHEN 'PER_UNIT' THEN rate IS NOT NULL AND amount IS NULL AND percent IS NULL AND quantity_kind IS NOT NULL
        WHEN 'PERCENTAGE' THEN percent IS NOT NULL AND rate IS NULL AND amount IS NULL AND quantity_kind IS NULL
        WHEN 'BANDED' THEN amount IS NULL AND rate IS NULL AND percent IS NULL AND quantity_kind IS NOT NULL
        WHEN 'ADOPTED_AMOUNT' THEN amount IS NULL AND rate IS NULL AND percent IS NULL AND quantity_kind IS NULL
    END)
);

CREATE TABLE payroll.calculation_basis_reference (
    instance_id uuid NOT NULL,
    program_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    basis_element uuid NOT NULL,
    scope text NOT NULL CHECK (scope IN ('FULL_PERIOD', 'COVERED')),
    PRIMARY KEY (instance_id, program_revision, element_id, basis_element, scope),
    FOREIGN KEY (instance_id, program_revision, element_id) REFERENCES payroll.calculation_rule,
    FOREIGN KEY (instance_id, program_revision, basis_element) REFERENCES payroll.calculation_rule,
    CHECK (basis_element <> element_id)
);

CREATE TABLE payroll.calculation_band (
    instance_id uuid NOT NULL,
    program_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    lower_unit numeric(20,8) NOT NULL CHECK (lower_unit >= 0),
    upper_unit numeric(20,8) CHECK (upper_unit > lower_unit),
    rate numeric(20,8) NOT NULL CHECK (rate >= 0),
    PRIMARY KEY (instance_id, program_revision, element_id, lower_unit),
    FOREIGN KEY (instance_id, program_revision, element_id) REFERENCES payroll.calculation_rule
);

CREATE TABLE payroll.calculation_month (
    instance_id uuid NOT NULL,
    program_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    month smallint NOT NULL CHECK (month BETWEEN 1 AND 12),
    PRIMARY KEY (instance_id, program_revision, element_id, month),
    FOREIGN KEY (instance_id, program_revision, element_id) REFERENCES payroll.calculation_rule
);

CREATE TABLE payroll.calculation_calendar_exclusion (
    instance_id uuid NOT NULL,
    calendar_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    PRIMARY KEY (instance_id, calendar_revision, element_id),
    FOREIGN KEY (instance_id, calendar_revision) REFERENCES payroll.calendar_revision (instance_id, revision)
);

CREATE TABLE payroll.calculation_payer_option (
    instance_id uuid NOT NULL,
    payer_id uuid NOT NULL,
    revision uuid NOT NULL,
    predecessor uuid,
    effective daterange NOT NULL CHECK (NOT isempty(effective) AND NOT lower_inf(effective) AND upper_inf(effective)),
    eligibility_override boolean NOT NULL,
    deleted boolean NOT NULL,
    operator_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    ordinal bigint GENERATED ALWAYS AS IDENTITY,
    PRIMARY KEY (instance_id, payer_id, revision),
    FOREIGN KEY (instance_id, payer_id, predecessor) REFERENCES payroll.calculation_payer_option
);
CREATE INDEX payroll_calculation_payer_dates
    ON payroll.calculation_payer_option (instance_id, payer_id, lower(effective), ordinal DESC);

CREATE VIEW payroll.calculation_payer_period AS
SELECT r.*, daterange(lower(r.effective),
    lead(lower(r.effective)) OVER (PARTITION BY r.instance_id, r.payer_id ORDER BY lower(r.effective)), '[)') AS period
FROM (
    SELECT DISTINCT ON (instance_id, payer_id, lower(effective)) * FROM payroll.calculation_payer_option
    ORDER BY instance_id, payer_id, lower(effective), ordinal DESC
) r WHERE NOT r.deleted;

CREATE TABLE payroll.calculation_payer_receipt (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    request_id uuid NOT NULL,
    digest bytea NOT NULL CHECK (octet_length(digest) = 32),
    payer_id uuid NOT NULL,
    revision uuid NOT NULL,
    PRIMARY KEY (instance_id, subject_id, request_id),
    FOREIGN KEY (instance_id, payer_id, revision) REFERENCES payroll.calculation_payer_option
);

CREATE TABLE payroll.once_input (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    entry_key uuid NOT NULL,
    submitted_digest bytea NOT NULL CHECK (octet_length(submitted_digest) = 32),
    PRIMARY KEY (instance_id, id),
    UNIQUE (instance_id, entry_key)
);

CREATE TABLE payroll.once_input_revision (
    instance_id uuid NOT NULL,
    input_id uuid NOT NULL,
    revision uuid NOT NULL,
    predecessor uuid,
    ordinal bigint GENERATED ALWAYS AS IDENTITY,
    withdrawn boolean NOT NULL,
    assignment_id uuid NOT NULL,
    period_id uuid NOT NULL,
    calendar_id uuid NOT NULL,
    calendar_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    business_at date NOT NULL,
    applies daterange NOT NULL CHECK (NOT isempty(applies) AND NOT lower_inf(applies) AND NOT upper_inf(applies)),
    stop_until date CHECK (stop_until > business_at),
    directive text NOT NULL CHECK (directive IN ('ADD', 'OVERRIDE', 'ZERO', 'STOP')),
    override_target text CHECK (override_target <> ''),
    amount numeric(20,8) CHECK (amount >= 0),
    rate numeric(20,8) CHECK (rate >= 0),
    units numeric(20,8) CHECK (units >= 0),
    unit text CHECK (unit <> ''),
    unit_program_revision uuid,
    operator_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (instance_id, input_id, revision),
    UNIQUE (instance_id, revision),
    FOREIGN KEY (instance_id, input_id) REFERENCES payroll.once_input,
    FOREIGN KEY (instance_id, input_id, predecessor) REFERENCES payroll.once_input_revision,
    FOREIGN KEY (instance_id, period_id) REFERENCES payroll.pay_period,
    FOREIGN KEY (instance_id, calendar_id) REFERENCES payroll.member_calendar,
    FOREIGN KEY (instance_id, calendar_revision) REFERENCES payroll.calendar_revision (instance_id, revision),
    FOREIGN KEY (instance_id, unit_program_revision, element_id)
        REFERENCES payroll.calculation_rule (instance_id, program_revision, element_id),
    CHECK (unit_program_revision IS NULL OR unit IS NOT NULL),
    CHECK ((directive = 'OVERRIDE') = (override_target IS NOT NULL)),
    CHECK (stop_until IS NULL OR directive = 'STOP'),
    CHECK (CASE WHEN directive IN ('ADD', 'OVERRIDE') THEN
        (amount IS NOT NULL AND rate IS NULL AND units IS NULL AND unit IS NULL)
        OR (amount IS NULL AND rate IS NOT NULL AND units IS NOT NULL AND unit IS NOT NULL)
        ELSE amount IS NULL AND rate IS NULL AND units IS NULL AND unit IS NULL END)
);
CREATE INDEX payroll_once_input_history ON payroll.once_input_revision (instance_id, input_id, ordinal DESC);
CREATE INDEX payroll_once_input_period ON payroll.once_input_revision (instance_id, period_id, assignment_id, calendar_id, element_id);

CREATE VIEW payroll.once_input_current AS
SELECT DISTINCT ON (instance_id, input_id) * FROM payroll.once_input_revision
ORDER BY instance_id, input_id, ordinal DESC;

CREATE TABLE payroll.once_input_attribution (
    instance_id uuid NOT NULL,
    input_revision uuid NOT NULL,
    position integer NOT NULL CHECK (position > 0),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period) AND NOT upper_inf(period)),
    payer_id uuid NOT NULL,
    definition_id uuid NOT NULL,
    group_id uuid NOT NULL,
    prior_effect_calendar_revision uuid,
    PRIMARY KEY (instance_id, input_revision, position),
    FOREIGN KEY (instance_id, prior_effect_calendar_revision) REFERENCES payroll.calendar_revision (instance_id, revision),
    FOREIGN KEY (instance_id, input_revision) REFERENCES payroll.once_input_revision (instance_id, revision)
);

CREATE TABLE payroll.once_input_receipt (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    operation text NOT NULL CHECK (operation IN ('submit', 'correct', 'withdraw')),
    request_id uuid NOT NULL,
    digest bytea NOT NULL CHECK (octet_length(digest) = 32),
    input_id uuid NOT NULL,
    revision uuid NOT NULL,
    PRIMARY KEY (instance_id, subject_id, operation, request_id),
    FOREIGN KEY (instance_id, input_id, revision) REFERENCES payroll.once_input_revision
);

CREATE TABLE payroll.once_input_batch (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    request_id uuid NOT NULL,
    digest bytea NOT NULL CHECK (octet_length(digest) = 32),
    PRIMARY KEY (instance_id, subject_id, request_id)
);

CREATE TABLE payroll.once_input_batch_item (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    batch_id uuid NOT NULL,
    position integer NOT NULL CHECK (position > 0),
    request_id uuid NOT NULL,
    digest bytea NOT NULL CHECK (octet_length(digest) = 32),
    PRIMARY KEY (instance_id, subject_id, batch_id, position),
    UNIQUE (instance_id, subject_id, batch_id, request_id),
    FOREIGN KEY (instance_id, subject_id, batch_id) REFERENCES payroll.once_input_batch
);

CREATE TABLE payroll.once_input_batch_outcome (
    instance_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    batch_id uuid NOT NULL,
    request_id uuid NOT NULL,
    fault_code text,
    input_id uuid,
    revision uuid,
    PRIMARY KEY (instance_id, subject_id, batch_id, request_id),
    FOREIGN KEY (instance_id, subject_id, batch_id, request_id) REFERENCES payroll.once_input_batch_item (instance_id, subject_id, batch_id, request_id),
    FOREIGN KEY (instance_id, input_id, revision) REFERENCES payroll.once_input_revision,
    CHECK ((fault_code IS NULL AND input_id IS NOT NULL AND revision IS NOT NULL)
        OR (fault_code IS NOT NULL AND input_id IS NULL AND revision IS NULL))
);

CREATE TABLE payroll.trial_calculation (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position integer NOT NULL,
    program_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    business_instance text NOT NULL CHECK (business_instance <> ''),
    input_revision uuid,
    result_name text NOT NULL CHECK (result_name <> ''),
    PRIMARY KEY (instance_id, trial_id, position),
    FOREIGN KEY (instance_id, trial_id, position) REFERENCES payroll.trial_earning_line,
    FOREIGN KEY (instance_id, program_revision, element_id) REFERENCES payroll.calculation_rule,
    FOREIGN KEY (instance_id, input_revision) REFERENCES payroll.once_input_revision (instance_id, revision)
);

CREATE TABLE payroll.trial_calculation_value (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position integer NOT NULL,
    role text NOT NULL CHECK (role IN ('fullQuantity', 'quantity', 'fullBasis', 'partBasis', 'coverage', 'unrounded')),
    numerator numeric NOT NULL,
    denominator numeric CHECK (denominator > 0),
    PRIMARY KEY (instance_id, trial_id, position, role),
    FOREIGN KEY (instance_id, trial_id, position) REFERENCES payroll.trial_calculation
);

CREATE TABLE payroll.trial_calculation_basis_line (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position integer NOT NULL,
    basis_position integer NOT NULL CHECK (basis_position > 0 AND basis_position < position),
    PRIMARY KEY (instance_id, trial_id, position, basis_position),
    FOREIGN KEY (instance_id, trial_id, position) REFERENCES payroll.trial_calculation,
    FOREIGN KEY (instance_id, trial_id, basis_position) REFERENCES payroll.trial_calculation
        DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE payroll.trial_configuration (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    digest text NOT NULL CHECK (length(digest) = 64),
    PRIMARY KEY (instance_id, trial_id),
    FOREIGN KEY (instance_id, trial_id) REFERENCES payroll.trial_original
);

CREATE TABLE payroll.trial_calculation_decision (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position integer NOT NULL CHECK (position > 0),
    period daterange NOT NULL CHECK (NOT isempty(period) AND NOT lower_inf(period) AND NOT upper_inf(period)),
    program_revision uuid NOT NULL,
    element_id uuid NOT NULL,
    group_revision uuid NOT NULL,
    calendar_revision uuid NOT NULL,
    input_revision uuid,
    outcome text NOT NULL CHECK (outcome IN ('CALENDAR_EXCLUDED','INELIGIBLE','GENERATION_EXCLUDED','STOPPED','OVERRIDDEN','ZERO')),
    adopted_amount_affected boolean NOT NULL,
    PRIMARY KEY (instance_id, trial_id, position),
    FOREIGN KEY (instance_id, trial_id) REFERENCES payroll.trial_configuration,
    FOREIGN KEY (instance_id, program_revision, element_id) REFERENCES payroll.calculation_rule,
    FOREIGN KEY (instance_id, group_revision) REFERENCES payroll.group_revision (instance_id, revision),
    FOREIGN KEY (instance_id, calendar_revision) REFERENCES payroll.calendar_revision (instance_id, revision),
    FOREIGN KEY (instance_id, input_revision) REFERENCES payroll.once_input_revision (instance_id, revision),
    CHECK ((outcome IN ('STOPPED','OVERRIDDEN','ZERO')) = (input_revision IS NOT NULL)),
    CHECK (NOT adopted_amount_affected OR input_revision IS NULL)
);

CREATE TABLE payroll.benefit_deduction_receipt (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    cost_id uuid NOT NULL,
    month date NOT NULL CHECK (extract(day FROM month) = 1),
    purpose text NOT NULL CHECK (purpose = 'personal-deduction'),
    source_revision uuid NOT NULL,
    enrollment_id uuid NOT NULL,
    enrollment_revision uuid NOT NULL,
    assignment_id uuid NOT NULL,
    assignment_source uuid NOT NULL,
    person_id uuid NOT NULL,
    business_at date NOT NULL CHECK (business_at >= month AND business_at < (month + interval '1 month')::date),
    personal_cents bigint NOT NULL CHECK (personal_cents > 0),
    PRIMARY KEY (instance_id, id),
    UNIQUE (instance_id, cost_id, month, purpose, source_revision)
);

CREATE TABLE payroll.benefit_deduction_adoption (
    instance_id uuid NOT NULL,
    id uuid NOT NULL,
    receipt_id uuid NOT NULL,
    period_id uuid NOT NULL,
    membership_revision uuid NOT NULL,
    group_revision uuid NOT NULL,
    calendar_revision uuid NOT NULL,
    PRIMARY KEY (instance_id, id),
    UNIQUE (instance_id, receipt_id, period_id, membership_revision, group_revision, calendar_revision),
    FOREIGN KEY (instance_id, receipt_id) REFERENCES payroll.benefit_deduction_receipt,
    FOREIGN KEY (instance_id, period_id) REFERENCES payroll.pay_period,
    FOREIGN KEY (instance_id, membership_revision) REFERENCES payroll.membership_revision (instance_id, revision),
    FOREIGN KEY (instance_id, group_revision) REFERENCES payroll.group_revision (instance_id, revision),
    FOREIGN KEY (instance_id, calendar_revision) REFERENCES payroll.calendar_revision (instance_id, revision)
);

CREATE TABLE payroll.trial_benefit_deduction (
    instance_id uuid NOT NULL,
    trial_id uuid NOT NULL,
    position integer NOT NULL,
    adopted_id uuid NOT NULL,
    PRIMARY KEY (instance_id, trial_id, position),
    UNIQUE (instance_id, trial_id, adopted_id),
    FOREIGN KEY (instance_id, trial_id, position) REFERENCES payroll.trial_earning_line,
    FOREIGN KEY (instance_id, adopted_id) REFERENCES payroll.benefit_deduction_adoption
);

ALTER FUNCTION payroll.trial_earning_line_store(uuid, uuid, integer, integer, jsonb) RENAME TO trial_base_earning_line_store;
ALTER FUNCTION payroll.trial_earning_line_value(uuid, uuid, integer) RENAME TO trial_base_earning_line_value;
ALTER FUNCTION payroll.trial_original_result(uuid, uuid) RENAME TO trial_base_original_result;
ALTER FUNCTION payroll.calendar_original_value(uuid, uuid) RENAME TO calendar_base_original_value;

-- +goose StatementBegin
CREATE FUNCTION payroll.calendar_original_value(inst uuid, rev uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT payroll.calendar_base_original_value(inst,rev) || coalesce((
    SELECT jsonb_build_object('excludedElements', elements) FROM (
        SELECT jsonb_agg(element_id ORDER BY element_id) AS elements FROM payroll.calculation_calendar_exclusion
        WHERE instance_id=inst AND calendar_revision=rev
    ) available WHERE elements IS NOT NULL
),'{}'::jsonb)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION payroll.trial_earning_line_store(inst uuid, trial uuid, slot integer, members integer, line jsonb) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    original jsonb := line->'calculation';
BEGIN
    IF line ? 'benefit' THEN
        PERFORM payroll.trial_base_earning_line_store(inst, trial, slot, members,
            (line - 'mapping') || jsonb_build_object('appliedSteps','[]'::jsonb));
        INSERT INTO payroll.trial_benefit_deduction (instance_id,trial_id,position,adopted_id)
        VALUES (inst,trial,slot,(line->'benefit'->>'adoptionId')::uuid);
        RETURN;
    END IF;
    IF original IS NULL THEN
        PERFORM payroll.trial_base_earning_line_store(inst, trial, slot, members, line);
        RETURN;
    END IF;
    IF coalesce(line->>'adoptionId','')='' THEN
        line := (line - 'mapping') || jsonb_build_object('appliedSteps','[]'::jsonb);
    END IF;
    PERFORM payroll.trial_base_earning_line_store(inst, trial, slot, members, line);
    INSERT INTO payroll.trial_calculation
        (instance_id, trial_id, position, program_revision, element_id, business_instance, input_revision, result_name)
    VALUES (inst, trial, slot, (original->>'programRevision')::uuid, (original->>'elementId')::uuid,
        original->>'instanceId', (original->>'inputRevision')::uuid, line->>'resultItemName');
    INSERT INTO payroll.trial_calculation_value (instance_id, trial_id, position, role, numerator, denominator)
    SELECT inst, trial, slot, role, split_part(raw, '/', 1)::numeric, nullif(split_part(raw, '/', 2), '')::numeric
    FROM jsonb_each_text(original) item(role, raw)
    WHERE role IN ('fullQuantity', 'quantity', 'fullBasis', 'partBasis', 'coverage', 'unrounded');
    INSERT INTO payroll.trial_calculation_basis_line (instance_id, trial_id, position, basis_position)
    SELECT inst, trial, slot, source.line::integer
    FROM jsonb_array_elements_text(coalesce(original->'basisOriginalLines','[]'::jsonb)) source(line);
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION payroll.trial_earning_line_value(inst uuid, trial uuid, slot integer) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT payroll.trial_base_earning_line_value(inst,trial,slot) || coalesce((
    SELECT jsonb_build_object('resultItemName', t.result_name, 'calculation',
        jsonb_strip_nulls(jsonb_build_object('programRevision', t.program_revision, 'elementId', t.element_id,
            'instanceId', t.business_instance, 'inputRevision', t.input_revision,
            -- Match the actual covered entitlement even when no ordinary
            -- amount survived. Do not join to the current input or quote.
            'overriddenAllowance', (SELECT DISTINCT e.award_revision
                FROM payroll.once_input_revision i
                JOIN payroll.trial_original o ON (o.instance_id,o.trial_id,o.assignment_id)=(i.instance_id,t.trial_id,i.assignment_id)
                JOIN payroll.trial_earning_line l ON (l.instance_id,l.trial_id,l.position1)=(o.instance_id,o.trial_id,t.position)
                JOIN payroll.calculation_rule r ON (r.instance_id,r.program_revision,r.element_id)=(i.instance_id,t.program_revision,i.element_id)
                JOIN payroll.trial_element_eligibility e ON (e.instance_id,e.trial_id,e.component_id)=(l.instance_id,l.trial_id,r.source_component_id)
                    AND (e.membership_revision,e.group_revision,e.calendar_revision)=(l.member_membership_revision,l.member_group_revision,l.member_calendar_revision)
                WHERE (i.instance_id,i.revision)=(t.instance_id,t.input_revision)
                    AND i.input_id::text=t.business_instance AND i.element_id=t.element_id AND i.period_id=o.period_id
                    AND i.override_target='award/'||e.award_id::text AND i.business_at=l."from" AND i.business_at <@ e.period),
            'basisOriginalLines', (SELECT jsonb_agg(b.basis_position ORDER BY b.basis_position)
                FROM payroll.trial_calculation_basis_line b WHERE (b.instance_id,b.trial_id,b.position)=(t.instance_id,t.trial_id,t.position)))) || coalesce((
        SELECT jsonb_object_agg(v.role, v.numerator::text || coalesce('/' || v.denominator::text,''))
        FROM payroll.trial_calculation_value v WHERE (v.instance_id,v.trial_id,v.position)=(t.instance_id,t.trial_id,t.position)
    ),'{}'::jsonb)) FROM payroll.trial_calculation t WHERE (t.instance_id,t.trial_id,t.position)=(inst,trial,slot)
),'{}'::jsonb) || coalesce((
    SELECT jsonb_build_object('resultItemName','福利个人扣费','benefit',jsonb_build_object('costId',r.cost_id,'sourceRevision',r.source_revision,
        'enrollmentId',r.enrollment_id,'enrollmentRevision',r.enrollment_revision,'assignmentId',r.assignment_id,
        'assignmentSource',r.assignment_source,'personId',r.person_id,'month',to_char(r.month,'YYYY-MM'),
        'purpose',r.purpose,'businessAt',r.business_at,'personalCents',r.personal_cents,'sourceReceiptId',r.id,'adoptionId',a.id))
    FROM payroll.trial_benefit_deduction b JOIN payroll.benefit_deduction_adoption a ON (a.instance_id,a.id)=(b.instance_id,b.adopted_id)
    JOIN payroll.benefit_deduction_receipt r ON (r.instance_id,r.id)=(a.instance_id,a.receipt_id)
    WHERE (b.instance_id,b.trial_id,b.position)=(inst,trial,slot)
),'{}'::jsonb)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION payroll.trial_original_result(inst uuid, trial uuid) RETURNS jsonb
LANGUAGE sql STABLE AS $$
SELECT payroll.trial_base_original_result(inst,trial) || coalesce((
    SELECT jsonb_build_object('calculationDigest', digest) FROM payroll.trial_configuration
    WHERE instance_id=inst AND trial_id=trial
),'{}'::jsonb) || coalesce((
    SELECT jsonb_build_object('calculationDecisions', jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'from',lower(d.period),'until',upper(d.period),'programRevision',d.program_revision,'elementId',d.element_id,
        'resultItem',r.code,'resultItemName',r.name,'calendarId',c.calendar_id,'calendarRevision',d.calendar_revision,
        'groupId',g.group_id,'payerId',g.employer_id,'definitionId',p.id,'inputId',i.input_id,'inputRevision',d.input_revision,
        'outcome',d.outcome,'adoptedAmountAffected',d.adopted_amount_affected)) ORDER BY d.position))
    FROM payroll.trial_calculation_decision d
    JOIN payroll.calculation_rule r USING (instance_id,program_revision,element_id)
    JOIN payroll.group_revision g ON (g.instance_id,g.revision)=(d.instance_id,d.group_revision)
    JOIN payroll.pay_definition p ON (p.instance_id,p.revision)=(g.instance_id,g.definition_revision)
    JOIN payroll.calendar_revision c ON (c.instance_id,c.revision)=(d.instance_id,d.calendar_revision)
    LEFT JOIN payroll.once_input_revision i ON (i.instance_id,i.revision)=(d.instance_id,d.input_revision)
    WHERE d.instance_id=inst AND d.trial_id=trial HAVING count(*)>0
),'{}'::jsonb)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE table_name text;
BEGIN
    FOREACH table_name IN ARRAY ARRAY[
        'calculation_program', 'calculation_program_revision', 'calculation_program_receipt', 'calculation_rounding', 'calculation_rule',
        'calculation_basis_reference', 'calculation_band', 'calculation_month', 'calculation_calendar_exclusion',
        'calculation_payer_option', 'calculation_payer_receipt', 'once_input', 'once_input_revision', 'once_input_attribution', 'once_input_receipt',
        'once_input_batch', 'once_input_batch_item', 'once_input_batch_outcome',
        'trial_calculation', 'trial_calculation_value', 'trial_calculation_basis_line', 'trial_configuration', 'trial_calculation_decision',
        'benefit_deduction_receipt', 'benefit_deduction_adoption', 'trial_benefit_deduction'
    ] LOOP
        EXECUTE format('CREATE TRIGGER immutable_fact BEFORE UPDATE OR DELETE ON payroll.%I FOR EACH ROW EXECUTE FUNCTION payroll.immutable_fact()', table_name);
        EXECUTE format('GRANT SELECT, INSERT ON payroll.%I TO chnhcm_app', table_name);
    END LOOP;
END $$;
-- +goose StatementEnd

GRANT SELECT ON payroll.calculation_program_period, payroll.calculation_payer_period, payroll.once_input_current TO chnhcm_app;
GRANT USAGE ON SEQUENCE payroll.calculation_program_revision_ordinal_seq,
    payroll.calculation_payer_option_ordinal_seq, payroll.once_input_revision_ordinal_seq TO chnhcm_app;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'payroll calculation and input originals cannot be discarded by downgrade'; END $$;
-- +goose StatementEnd
