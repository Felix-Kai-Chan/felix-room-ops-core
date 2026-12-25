-- M5.1: durable agent runs, audit trail and delegation policies.

CREATE TABLE IF NOT EXISTS agent_runs (
    run_id      text PRIMARY KEY,
    room_id     text NOT NULL,
    player_id   text NOT NULL,
    viewer_id   text NOT NULL DEFAULT '',
    scenario    text NOT NULL,
    status      text NOT NULL,
    payload     jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz
);

CREATE INDEX IF NOT EXISTS agent_runs_room_created_idx
    ON agent_runs (room_id, created_at DESC);
CREATE INDEX IF NOT EXISTS agent_runs_room_status_idx
    ON agent_runs (room_id, status, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_audit (
    audit_id    text PRIMARY KEY,
    room_id     text NOT NULL,
    run_id      text NOT NULL DEFAULT '',
    actor_id    text NOT NULL,
    viewer_id   text NOT NULL DEFAULT '',
    scenario    text NOT NULL DEFAULT '',
    action      text NOT NULL,
    payload     jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS agent_audit_room_created_idx
    ON agent_audit (room_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_policies (
    room_id     text NOT NULL,
    player_id   text NOT NULL,
    payload     jsonb NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, player_id)
);
