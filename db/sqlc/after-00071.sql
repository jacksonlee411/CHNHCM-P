-- 00073 renames the permission validator. sqlc retains the old signature.
DROP FUNCTION access.valid_permission(uuid,text,uuid,text,text[],text[]);
