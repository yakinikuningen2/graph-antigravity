package game

import "time"

const (
	WorldWidth           = 1400.0
	WorldHeight          = 900.0
	RoundDuration        = 120.0 // 2 minutes per round
	IntermissionDuration = 5.0   // 5 seconds between rounds
	MinPlayers           = 5
	PlayerSpeed          = 250.0 // px/sec (base 1.0x)
	EdgeLifespan         = 30.0  // seconds for player-created edges
	MaxRemoteRange       = 240.0 // max remote node placement distance
	DefaultEdgeLength    = 210.0 // fallback length for keyboard-only creation
	EdgeCooldown         = 1.6   // seconds to recharge remote node placement
	EdgeMarginX          = 45.0
	EdgeMarginY          = 45.0
	SnapNodeDist         = 36.0
	CollisionDist        = 26.0 // px
	MaxHP                = 100
	HeadOnDamage         = 40
	WarpDamage           = 20
	InvulnDuration       = 1.5 // seconds

	SlipstreamRange  = 190.0
	SlipstreamGrace  = 0.5
	SlipstreamMult   = 1.3
	LoopBoostSec     = 3.0
	LoopBoostMult    = 1.5
	MaxSpeedMult     = 1.75
)

type Node struct {
	ID        int     `json:"id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	IsInitial bool    `json:"isInitial"`
}

type Edge struct {
	ID        int       `json:"id"`
	From      int       `json:"from"`
	To        int       `json:"to"`
	IsInitial bool      `json:"isInitial"`
	CreatedAt time.Time `json:"-"`
	ExpiresAt time.Time `json:"-"`
	Length    float64   `json:"-"`
}

type Player struct {
	ID                 string
	Name               string
	IsBot              bool
	Color              string
	EdgeID             int
	T                  float64 // [0.0, 1.0]
	Dir                int     // +1 (From -> To) or -1 (To -> From)
	HP                 int
	MaxHP              int
	EdgeGauge          float64 // [0.0, 1.0]
	InvulnLeft         float64
	Kills              int
	Deaths             int
	EdgesCreated       int
	InputDX            float64
	InputDY            float64
	TargetX            float64
	TargetY            float64
	HasTarget          bool
	WantCreateEdge     bool
	WantCloseLoop      bool
	BotDecisionT       float64
	ChainNodeIDs       []int
	ChainEdgeIDs       []int
	SlipstreamLeft     float64
	SlipstreamTargetID string
	BoostLeft          float64
}

type NodeDTO struct {
	ID        int     `json:"id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	IsInitial bool    `json:"isInitial"`
}

type EdgeDTO struct {
	ID        int     `json:"id"`
	From      int     `json:"from"`
	To        int     `json:"to"`
	IsInitial bool    `json:"isInitial"`
	LifeRatio float64 `json:"lifeRatio"`
}

type PlayerDTO struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	IsBot              bool    `json:"isBot"`
	Color              string  `json:"color"`
	EdgeID             int     `json:"edgeId"`
	T                  float64 `json:"t"`
	Dir                int     `json:"dir"`
	X                  float64 `json:"x"`
	Y                  float64 `json:"y"`
	VX                 float64 `json:"vx"`
	VY                 float64 `json:"vy"`
	HP                 int     `json:"hp"`
	MaxHP              int     `json:"maxHp"`
	EdgeGauge          float64 `json:"edgeGauge"`
	InvulnLeft         float64 `json:"invulnLeft"`
	Kills              int     `json:"kills"`
	Deaths             int     `json:"deaths"`
	ChainLength        int     `json:"chainLength"`
	CanCloseLoop       bool    `json:"canCloseLoop"`
	IsSlipstreaming    bool    `json:"isSlipstreaming"`
	SlipstreamTargetID string  `json:"slipstreamTargetId,omitempty"`
	BoostRemainingMs   int     `json:"boostRemainingMs"`
}

type EventDTO struct {
	Type        string  `json:"type"` // "kill" | "hit" | "warp" | "edge_create" | "loop_close"
	KillerID    string  `json:"killerId,omitempty"`
	VictimID    string  `json:"victimId,omitempty"`
	Reason      string  `json:"reason,omitempty"`  // "backstab" | "head_on" | "edge_expired"
	HPDelta     int     `json:"hpDelta,omitempty"` // e.g. -40, -20, -100
	LoopEdgeIDs []int   `json:"loopEdgeIds,omitempty"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
}

type WelcomeMessage struct {
	Type        string  `json:"type"`
	PlayerID    string  `json:"playerId"`
	WorldWidth  float64 `json:"worldWidth"`
	WorldHeight float64 `json:"worldHeight"`
}

type StateMessage struct {
	Type          string      `json:"type"`
	Phase         string      `json:"phase"` // "playing" | "intermission"
	RoundTimeLeft float64     `json:"roundTimeLeft"`
	Nodes         []NodeDTO   `json:"nodes"`
	Edges         []EdgeDTO   `json:"edges"`
	Players       []PlayerDTO `json:"players"`
	Events        []EventDTO  `json:"events,omitempty"`
}

type RoundEndRanking struct {
	Rank         int    `json:"rank"`
	PlayerName   string `json:"playerName"`
	IsBot        bool   `json:"isBot"`
	Kills        int    `json:"kills"`
	Deaths       int    `json:"deaths"`
	EdgesCreated int    `json:"edgesCreated"`
}

type RoundEndMessage struct {
	Type       string            `json:"type"`
	RoundID    int               `json:"roundId"`
	WinnerName string            `json:"winnerName"`
	Rankings   []RoundEndRanking `json:"rankings"`
}

type ClientInputMessage struct {
	Type       string  `json:"type"`
	DX         float64 `json:"dx"`
	DY         float64 `json:"dy"`
	TargetX    float64 `json:"targetX"`
	TargetY    float64 `json:"targetY"`
	HasTarget  bool    `json:"hasTarget"`
	CreateEdge bool    `json:"createEdge"`
	CloseLoop  bool    `json:"closeLoop"`
}
