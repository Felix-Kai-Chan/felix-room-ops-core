CREATE TABLE IF NOT EXISTS rooms (
    room_id    text PRIMARY KEY,
    rule_set   text NOT NULL,
    config     jsonb NOT NULL,
    create_key text UNIQUE,
    closed     boolean NOT NULL DEFAULT false,
    phase      text NOT NULL DEFAULT '',
    round      integer NOT NULL DEFAULT 0,
    finished   boolean NOT NULL DEFAULT false,
    winner     text NOT NULL DEFAULT '',
    deadline   timestamptz,
    latest_seq bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS room_events (
    room_id    text NOT NULL REFERENCES rooms(room_id) ON DELETE CASCADE,
    seq        bigint NOT NULL,
    type       text NOT NULL,
    payload    jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, seq)
);

CREATE TABLE IF NOT EXISTS room_checkpoints (
    room_id    text NOT NULL REFERENCES rooms(room_id) ON DELETE CASCADE,
    seq        bigint NOT NULL,
    snapshot   bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, seq)
);
