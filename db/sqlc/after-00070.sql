-- 00071 also renames the preceding permission function. Remove the stale
-- signature from the sqlc catalog before it reads the new definition.
DROP FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]);
