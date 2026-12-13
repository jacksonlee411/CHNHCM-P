-- name: CanSelectPlanOption :one
SELECT EXISTS (
    SELECT FROM benefits.plan_option
    WHERE instance_id = sqlc.arg(instance_id) AND id = sqlc.arg(option_id) AND period @> sqlc.arg(day)::date
);

-- name: InsertEnrollment :exec
INSERT INTO benefits.enrollment (instance_id, id, person_id, option_id)
VALUES (sqlc.arg(instance_id), sqlc.arg(id), sqlc.arg(person_id), sqlc.arg(option_id));

-- name: InsertEnrollmentRevision :exec
INSERT INTO benefits.enrollment_revision
    (instance_id, revision, enrollment_id, previous_revision, period, deleted, subject_id, operator_name)
VALUES (sqlc.arg(instance_id), sqlc.arg(revision), sqlc.arg(enrollment_id), sqlc.narg(previous_revision),
    daterange(sqlc.arg(from_on)::date, sqlc.narg(until_on)::date, '[)'), sqlc.arg(deleted),
    sqlc.arg(subject_id), sqlc.arg(operator_name));

-- name: EnrollmentEverConfirmedCosts :one
SELECT EXISTS (
    SELECT FROM benefits.cost_revision
    WHERE instance_id = sqlc.arg(instance_id) AND enrollment_id = sqlc.arg(enrollment_id) AND status = 'confirmed'
);

-- name: CurrentEnrollmentCostDates :many
SELECT r.business_at FROM benefits.cost c
JOIN benefits.cost_revision r ON (r.instance_id, r.cost_id) = (c.instance_id, c.id)
WHERE c.instance_id = sqlc.arg(instance_id) AND c.enrollment_id = sqlc.arg(enrollment_id)
    AND r.status = 'confirmed' AND NOT EXISTS (
        SELECT FROM benefits.cost_revision successor
        WHERE (successor.instance_id, successor.cost_id, successor.previous_revision) = (r.instance_id, r.cost_id, r.revision)
    );

-- name: CostByBusinessKey :one
SELECT sqlc.embed(c), sqlc.embed(r) FROM benefits.cost c
JOIN benefits.cost_revision r ON (r.instance_id, r.cost_id) = (c.instance_id, c.id)
WHERE c.instance_id = sqlc.arg(instance_id) AND c.enrollment_id = sqlc.arg(enrollment_id)
    AND c.month = sqlc.arg(month) AND c.purpose = sqlc.arg(purpose)
    AND NOT EXISTS (
        SELECT FROM benefits.cost_revision successor
        WHERE (successor.instance_id, successor.cost_id, successor.previous_revision) = (r.instance_id, r.cost_id, r.revision)
    );

-- name: InsertCost :exec
INSERT INTO benefits.cost (instance_id, id, enrollment_id, month, purpose, assignment_id, currency)
VALUES (sqlc.arg(instance_id), sqlc.arg(id), sqlc.arg(enrollment_id), sqlc.arg(month), sqlc.arg(purpose),
    sqlc.arg(assignment_id), 'CNY');

-- name: InsertConfirmedCostRevision :exec
INSERT INTO benefits.cost_revision (instance_id, revision, cost_id, previous_revision, enrollment_id,
    enrollment_revision, assignment_source, business_at, status, personal_cents, employer_cents, subject_id, operator_name)
VALUES (sqlc.arg(instance_id), sqlc.arg(revision), sqlc.arg(cost_id), sqlc.narg(previous_revision),
    sqlc.arg(enrollment_id), sqlc.arg(enrollment_revision), sqlc.arg(assignment_source), sqlc.arg(business_at), 'confirmed',
    sqlc.arg(personal_cents), sqlc.arg(employer_cents), sqlc.arg(subject_id), sqlc.arg(operator_name));

-- name: CostWithdrawalTarget :one
SELECT sqlc.embed(c), sqlc.embed(r), e.person_id, e.option_id
FROM benefits.cost c
JOIN benefits.enrollment e ON (e.instance_id, e.id) = (c.instance_id, c.enrollment_id)
JOIN benefits.cost_revision r ON (r.instance_id, r.cost_id) = (c.instance_id, c.id)
WHERE c.instance_id = sqlc.arg(instance_id) AND c.id = sqlc.arg(cost_id)
    AND c.purpose = sqlc.arg(purpose)
    AND (r.revision = sqlc.narg(saved_revision)::uuid
        OR (sqlc.narg(saved_revision)::uuid IS NULL AND NOT EXISTS (
            SELECT FROM benefits.cost_revision successor
            WHERE (successor.instance_id, successor.cost_id, successor.previous_revision) = (r.instance_id, r.cost_id, r.revision)
        )));

-- name: InsertWithdrawnCostRevision :exec
INSERT INTO benefits.cost_revision (instance_id, revision, cost_id, previous_revision, enrollment_id,
    enrollment_revision, assignment_source, business_at, status, subject_id, operator_name)
VALUES (sqlc.arg(instance_id), sqlc.arg(revision), sqlc.arg(cost_id), sqlc.arg(previous_revision),
    sqlc.arg(enrollment_id), sqlc.arg(enrollment_revision), sqlc.arg(assignment_source), sqlc.arg(business_at),
    'withdrawn', sqlc.arg(subject_id), sqlc.arg(operator_name));

-- name: FindCommandReceipt :one
SELECT receipt.digest, receipt.enrollment_revision, receipt.cost_revision,
    e.enrollment_id, c.cost_id
FROM benefits.command_receipt receipt
LEFT JOIN benefits.enrollment_revision e ON (e.instance_id, e.revision) = (receipt.instance_id, receipt.enrollment_revision)
LEFT JOIN benefits.cost_revision c ON (c.instance_id, c.revision) = (receipt.instance_id, receipt.cost_revision)
WHERE receipt.instance_id = sqlc.arg(instance_id) AND receipt.subject_id = sqlc.arg(subject_id)
    AND receipt.operation = sqlc.arg(operation) AND receipt.request_id = sqlc.arg(request_id);

-- name: InsertCommandReceipt :exec
INSERT INTO benefits.command_receipt
    (instance_id, subject_id, operation, request_id, digest, enrollment_revision, cost_revision)
VALUES (sqlc.arg(instance_id), sqlc.arg(subject_id), sqlc.arg(operation), sqlc.arg(request_id),
    sqlc.arg(digest), sqlc.narg(enrollment_revision), sqlc.narg(cost_revision));
