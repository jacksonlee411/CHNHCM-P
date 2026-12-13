-- 00129 renames four functions before declaring their successors.
-- Remove only the stale signatures in sqlc's static catalog.
DROP FUNCTION payroll.trial_earning_line_store(uuid, uuid, integer, integer, jsonb);
DROP FUNCTION payroll.trial_earning_line_value(uuid, uuid, integer);
DROP FUNCTION payroll.trial_original_result(uuid, uuid);
DROP FUNCTION payroll.calendar_original_value(uuid, uuid);
