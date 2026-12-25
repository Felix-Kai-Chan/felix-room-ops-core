CREATE TABLE IF NOT EXISTS room_owners (
    room_id          text PRIMARY KEY REFERENCES rooms(room_id) ON DELETE CASCADE,
    instance_id      text NOT NULL,
    endpoint         text NOT NULL DEFAULT '',
    fencing_token    bigint NOT NULL,
    lease_expires_at timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS room_owners_instance_idx ON room_owners (instance_id);

CREATE TABLE IF NOT EXISTS action_keys (
    room_id       text NOT NULL REFERENCES rooms(room_id) ON DELETE CASCADE,
    player_id     text NOT NULL,
    client_msg_id text NOT NULL,
    seq           bigint NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, player_id, client_msg_id)
);

CREATE TABLE IF NOT EXISTS rate_limit_buckets (
    player_id  text PRIMARY KEY,
    tokens     double precision NOT NULL,
    updated_at timestamptz NOT NULL
);
