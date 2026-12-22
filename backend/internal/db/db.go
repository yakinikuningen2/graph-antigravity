package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

type GraphSnapshotNode struct {
	ID        int     `json:"id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	IsInitial bool    `json:"isInitial"`
}

type GraphSnapshotEdge struct {
	ID        int  `json:"id"`
	From      int  `json:"from"`
	To        int  `json:"to"`
	IsInitial bool `json:"isInitial"`
}

type GraphSnapshot struct {
	Width  float64             `json:"width"`
	Height float64             `json:"height"`
	Nodes  []GraphSnapshotNode `json:"nodes"`
	Edges  []GraphSnapshotEdge `json:"edges"`
}

type RankingEntry struct {
	Rank         int    `json:"rank"`
	PlayerName   string `json:"playerName"`
	IsBot        bool   `json:"isBot"`
	Kills        int    `json:"kills"`
	Deaths       int    `json:"deaths"`
	EdgesCreated int    `json:"edgesCreated"`
}

type RoundSummary struct {
	ID         int       `json:"id"`
	StartedAt  time.Time `json:"startedAt"`
	EndedAt    time.Time `json:"endedAt"`
	Duration   int       `json:"durationSec"`
	TotalNodes int       `json:"totalNodes"`
	TotalEdges int       `json:"totalEdges"`
	WinnerName string    `json:"winnerName"`
}

type RoundDetail struct {
	RoundSummary
	Snapshot GraphSnapshot  `json:"graphSnapshot"`
	Rankings []RankingEntry `json:"rankings"`
}

func Connect(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	store := &Store{pool: pool}
	if err := store.Migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return store, nil
}

func (s *Store) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *Store) Migrate(ctx context.Context) error {
	const schema = `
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
`
	_, err := s.pool.Exec(ctx, schema)
	return err
}

func (s *Store) SaveRound(
	ctx context.Context,
	startedAt time.Time,
	durationSec int,
	winnerName string,
	snapshot GraphSnapshot,
	rankings []RankingEntry,
) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	snapBytes, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}

	var roundID int
	err = tx.QueryRow(ctx, `
		INSERT INTO rounds (started_at, ended_at, duration_sec, total_nodes, total_edges, winner_name, graph_snapshot)
		VALUES ($1, NOW(), $2, $3, $4, $5, $6)
		RETURNING id
	`, startedAt, durationSec, len(snapshot.Nodes), len(snapshot.Edges), winnerName, snapBytes).Scan(&roundID)
	if err != nil {
		return 0, err
	}

	for _, r := range rankings {
		_, err := tx.Exec(ctx, `
			INSERT INTO round_rankings (round_id, rank, player_name, is_bot, kills, deaths, edges_created)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, roundID, r.Rank, r.PlayerName, r.IsBot, r.Kills, r.Deaths, r.EdgesCreated)
		if err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return roundID, nil
}

func (s *Store) ListRounds(ctx context.Context, limit int) ([]RoundSummary, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, started_at, ended_at, duration_sec, total_nodes, total_edges, winner_name
		FROM rounds
		ORDER BY ended_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []RoundSummary
	for rows.Next() {
		var r RoundSummary
		if err := rows.Scan(&r.ID, &r.StartedAt, &r.EndedAt, &r.Duration, &r.TotalNodes, &r.TotalEdges, &r.WinnerName); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	if result == nil {
		result = []RoundSummary{}
	}
	return result, rows.Err()
}

func (s *Store) GetRoundDetail(ctx context.Context, id int) (*RoundDetail, error) {
	var detail RoundDetail
	var snapBytes []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, started_at, ended_at, duration_sec, total_nodes, total_edges, winner_name, graph_snapshot
		FROM rounds
		WHERE id = $1
	`, id).Scan(
		&detail.ID,
		&detail.StartedAt,
		&detail.EndedAt,
		&detail.Duration,
		&detail.TotalNodes,
		&detail.TotalEdges,
		&detail.WinnerName,
		&snapBytes,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(snapBytes, &detail.Snapshot); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT rank, player_name, is_bot, kills, deaths, edges_created
		FROM round_rankings
		WHERE round_id = $1
		ORDER BY rank ASC
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	detail.Rankings = []RankingEntry{}
	for rows.Next() {
		var r RankingEntry
		if err := rows.Scan(&r.Rank, &r.PlayerName, &r.IsBot, &r.Kills, &r.Deaths, &r.EdgesCreated); err != nil {
			return nil, err
		}
		detail.Rankings = append(detail.Rankings, r)
	}
	return &detail, rows.Err()
}
