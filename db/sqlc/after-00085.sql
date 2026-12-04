-- 00086 renames the existing permission validator before creating its successor.
-- Drop the stale signature from sqlc's static catalog.
DROP FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]);
