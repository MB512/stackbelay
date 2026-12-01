-- Per-stack intent (issue #51): what the admin expects of a stack, so the
-- "needs attention" list and the stack monitor leave intended states out.
--
-- backup_intent: 'required' (default) or 'not_needed' (no repository,
-- schedule or recent backup expected).
-- run_intent: 'always' (default), 'on_demand' (stopped is normal) or
-- 'standby' (here but not live yet, e.g. the target of a move).
-- standby_note: a short admin note shown while the stack is in standby.
ALTER TABLE stacks ADD COLUMN backup_intent TEXT NOT NULL DEFAULT 'required'
  CHECK (backup_intent IN ('required', 'not_needed'));
ALTER TABLE stacks ADD COLUMN run_intent TEXT NOT NULL DEFAULT 'always'
  CHECK (run_intent IN ('always', 'on_demand', 'standby'));
ALTER TABLE stacks ADD COLUMN standby_note TEXT NOT NULL DEFAULT '';
