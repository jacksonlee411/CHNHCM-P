-- 00124 renames the existing roster function before declaring its successor.
-- Remove the stale signature from the sqlc static catalog.
DROP FUNCTION compensation.bonus_roster_basis(compensation.bonus_roster);
