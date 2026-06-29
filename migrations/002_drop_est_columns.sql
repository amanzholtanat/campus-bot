ALTER TABLE sessions
    DROP COLUMN IF EXISTS est_arrive,
    DROP COLUMN IF EXISTS est_leave;