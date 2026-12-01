-- 00070 renames this function before declaring its successor. sqlc 1.31.1
-- retains the old name in its static catalog. PostgreSQL runs the original DDL.
DROP FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]);
