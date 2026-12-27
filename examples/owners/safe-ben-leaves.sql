BEGIN;

SELECT 1 FROM teams WHERE id = 1 FOR UPDATE;

-- stop if: no rows
SELECT 1 FROM members WHERE team_id = 1 AND role = 'owner' HAVING count(*) > 1;

DELETE FROM members WHERE team_id = 1 AND name = 'Ben';

COMMIT;
