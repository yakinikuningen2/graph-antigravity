-- グラフ鬼ごっこ（仮） PostgreSQL スキーマ

CREATE TABLE IF NOT EXISTS rounds (
    id SERIAL PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    duration_sec INT NOT NULL,
    total_nodes INT NOT NULL,
    total_edges INT NOT NULL,
    winner_name VARCHAR(64) NOT NULL DEFAULT '',
    graph_snapshot JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS round_rankings (
    id SERIAL PRIMARY KEY,
    round_id INT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    rank INT NOT NULL,
    player_name VARCHAR(64) NOT NULL,
    is_bot BOOLEAN NOT NULL DEFAULT FALSE,
    kills INT NOT NULL DEFAULT 0,
    deaths INT NOT NULL DEFAULT 0,
    edges_created INT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_rounds_ended_at ON rounds(ended_at DESC);
CREATE INDEX IF NOT EXISTS idx_round_rankings_round_id ON round_rankings(round_id, rank ASC);
