package game

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"graph-tag/internal/db"
)

var playerPalette = []string{
	"#38bdf8", // sky
	"#f472b6", // pink
	"#34d399", // emerald
	"#fbbf24", // amber
	"#a78bfa", // violet
	"#fb7185", // rose
	"#2dd4bf", // teal
	"#f97316", // orange
}

var botNames = []string{
	"Bot-Euler",
	"Bot-Dijkstra",
	"Bot-Kruskal",
	"Bot-Prim",
	"Bot-Hamilton",
	"Bot-Tarjan",
	"Bot-Floyd",
}

type Engine struct {
	mu           sync.Mutex
	store        *db.Store
	rng          *rand.Rand
	graph        *Graph
	players      map[string]*Player
	clients      map[string]*Client
	phase        string // "playing" | "intermission"
	roundStart   time.Time
	phaseTimer   float64
	nextPlayerNo int
	nextBotNo    int
	pendingEvents []EventDTO
}

func NewEngine(store *db.Store) *Engine {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	e := &Engine{
		store:      store,
		rng:        rng,
		graph:      NewInitialGraph(rng),
		players:    make(map[string]*Player),
		clients:    make(map[string]*Client),
		phase:      "playing",
		roundStart: time.Now(),
		phaseTimer: RoundDuration,
	}
	e.reconcileBots()
	return e
}

func (e *Engine) Run(ctx context.Context) {
	const tickRate = 30
	dt := 1.0 / float64(tickRate)
	ticker := time.NewTicker(time.Second / tickRate)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.step(dt)
		}
	}
}

func (e *Engine) JoinHuman(name string, client *Client) string {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.nextPlayerNo++
	id := fmt.Sprintf("p_%d", e.nextPlayerNo)
	color := playerPalette[(e.nextPlayerNo-1)%len(playerPalette)]

	p := &Player{
		ID:         id,
		Name:       name,
		IsBot:      false,
		Color:      color,
		HP:         MaxHP,
		MaxHP:      MaxHP,
		InvulnLeft: InvulnDuration,
	}
	e.spawnPlayer(p)
	e.players[id] = p
	e.clients[id] = client
	e.reconcileBots()
	return id
}

func (e *Engine) LeaveHuman(playerID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	delete(e.players, playerID)
	delete(e.clients, playerID)
	e.reconcileBots()
}

func (e *Engine) SetPlayerInput(playerID string, msg ClientInputMessage) {
	e.mu.Lock()
	defer e.mu.Unlock()

	p := e.players[playerID]
	if p == nil || p.IsBot {
		return
	}
	p.InputDX, p.InputDY = Normalize(msg.DX, msg.DY)
	p.HasTarget = msg.HasTarget
	if msg.HasTarget {
		p.TargetX = msg.TargetX
		p.TargetY = msg.TargetY
	}
	if msg.CreateEdge {
		p.WantCreateEdge = true
	}
	if msg.CloseLoop {
		p.WantCloseLoop = true
	}
}

func (e *Engine) reconcileBots() {
	// Remove excess bots if total > MinPlayers
	for len(e.players) > MinPlayers {
		var botToRemove string
		for id, p := range e.players {
			if p.IsBot {
				botToRemove = id
				break
			}
		}
		if botToRemove == "" {
			break
		}
		delete(e.players, botToRemove)
	}

	// Add bots if total < MinPlayers
	for len(e.players) < MinPlayers {
		e.nextBotNo++
		id := fmt.Sprintf("bot_%d", e.nextBotNo)
		name := botNames[(e.nextBotNo-1)%len(botNames)]
		color := playerPalette[(e.nextBotNo+2)%len(playerPalette)]
		bot := &Player{
			ID:         id,
			Name:       name,
			IsBot:      true,
			Color:      color,
			HP:         MaxHP,
			MaxHP:      MaxHP,
			InvulnLeft: InvulnDuration,
		}
		e.spawnPlayer(bot)
		e.players[id] = bot
	}
}

func (e *Engine) spawnPlayer(p *Player) {
	if len(e.graph.Edges) == 0 {
		return
	}
	// Prefer initial edges for safe spawning
	var candidates []*Edge
	for _, edge := range e.graph.Edges {
		if edge.IsInitial {
			candidates = append(candidates, edge)
		}
	}
	if len(candidates) == 0 {
		for _, edge := range e.graph.Edges {
			candidates = append(candidates, edge)
		}
	}
	chosen := candidates[e.rng.Intn(len(candidates))]
	p.EdgeID = chosen.ID
	p.T = 0.25 + e.rng.Float64()*0.5
	if e.rng.Float64() < 0.5 {
		p.Dir = 1
	} else {
		p.Dir = -1
	}
	p.HP = p.MaxHP
	p.InvulnLeft = InvulnDuration
	p.ChainNodeIDs = nil
	p.ChainEdgeIDs = nil
	p.BoostLeft = 0
	p.SlipstreamLeft = 0
	p.SlipstreamTargetID = ""
}

func (e *Engine) step(dt float64) {
	e.mu.Lock()
	now := time.Now()
	events := e.pendingEvents
	e.pendingEvents = nil

	e.phaseTimer -= dt

	if e.phase == "playing" {
		// Update bots, loop closing, & remote edge creation
		for _, p := range e.players {
			if p.BoostLeft > 0 {
				p.BoostLeft = math.Max(0, p.BoostLeft-dt)
			}
			if p.IsBot {
				UpdateBotAI(p, e.graph, e.players, e.rng, now, dt)
			}
			if p.WantCloseLoop {
				p.WantCloseLoop = false
				if ev := e.graph.ClosePlayerLoop(p, now); ev != nil {
					events = append(events, *ev)
				}
			}
			if p.WantCreateEdge {
				p.WantCreateEdge = false
				if p.EdgeGauge >= 1.0 {
					if ev := e.graph.CreateRemoteNodeEdge(p, p.TargetX, p.TargetY, p.HasTarget, p.InputDX, p.InputDY, now, e.players); ev != nil {
						events = append(events, *ev)
					}
				}
			}
		}

		// Update slipstream states before moving
		e.updateSlipstreams(dt)

		// Move all players along their current edges
		for _, p := range e.players {
			if p.InvulnLeft > 0 {
				p.InvulnLeft = math.Max(0, p.InvulnLeft-dt)
			}
			e.movePlayer(p, dt)
		}

		// Resolve collisions & backstabs
		combatEvents := e.resolveCombat()
		events = append(events, combatEvents...)

		// Expire old edges and warp stranded players
		warpEvents := e.graph.CleanupExpiredEdges(now, e.players)
		events = append(events, warpEvents...)

		// Handle deaths from warp damage
		for _, p := range e.players {
			if p.HP <= 0 {
				px, py, _, _ := e.graph.PlayerPosition(p)
				p.Deaths++
				e.spawnPlayer(p)
				events = append(events, EventDTO{
					Type:     "kill",
					VictimID: p.ID,
					Reason:   "edge_expired",
					HPDelta:  -WarpDamage,
					X:        px,
					Y:        py,
				})
			}
		}

		if e.phaseTimer <= 0 {
			e.finishRoundLocked()
		}
	} else {
		// Intermission countdown
		if e.phaseTimer <= 0 {
			e.startNewRoundLocked()
		}
	}

	stateBytes := e.buildStateBytesLocked(now, events)
	clients := make([]*Client, 0, len(e.clients))
	for _, c := range e.clients {
		clients = append(clients, c)
	}
	e.mu.Unlock()

	for _, c := range clients {
		select {
		case c.Send <- stateBytes:
		default:
			// Drop slow client
		}
	}
}

func (e *Engine) updateSlipstreams(dt float64) {
	for _, p := range e.players {
		edge := e.graph.Edges[p.EdgeID]
		bestDist := SlipstreamRange + 1.0
		var targetID string

		if edge != nil {
			for _, other := range e.players {
				if other.ID == p.ID || other.EdgeID != p.EdgeID || other.Dir != p.Dir || other.InvulnLeft > 0 {
					continue
				}
				inFront := (p.Dir > 0 && other.T > p.T) || (p.Dir < 0 && other.T < p.T)
				if !inFront {
					continue
				}
				d := math.Abs(other.T-p.T) * edge.Length
				if d <= SlipstreamRange && d < bestDist {
					bestDist = d
					targetID = other.ID
				}
			}
		}

		if targetID != "" {
			p.SlipstreamLeft = SlipstreamGrace
			p.SlipstreamTargetID = targetID
		} else {
			p.SlipstreamLeft = math.Max(0, p.SlipstreamLeft-dt)
			if p.SlipstreamLeft <= 0 {
				p.SlipstreamTargetID = ""
			}
		}
	}
}

func (e *Engine) movePlayer(p *Player, dt float64) {
	edge := e.graph.Edges[p.EdgeID]
	if edge == nil {
		e.spawnPlayer(p)
		return
	}

	p.EdgeGauge = Clamp(p.EdgeGauge+dt/EdgeCooldown, 0, 1.0)

	mult := 1.0
	if p.SlipstreamLeft > 0 {
		mult = math.Max(mult, SlipstreamMult)
	}
	if p.BoostLeft > 0 {
		mult = math.Max(mult, LoopBoostMult)
	}
	mult = math.Min(mult, MaxSpeedMult)

	distMoved := PlayerSpeed * mult * dt

	deltaT := distMoved / edge.Length
	if p.Dir > 0 {
		p.T += deltaT
	} else {
		p.T -= deltaT
	}

	// Check node arrival
	if p.T >= 1.0 || p.T <= 0.0 {
		var arrivedNodeID int
		if p.T >= 1.0 {
			arrivedNodeID = edge.To
		} else {
			arrivedNodeID = edge.From
		}
		e.transitionAtNode(p, arrivedNodeID, edge.ID)
	}
}

func (e *Engine) transitionAtNode(p *Player, nodeID int, currentEdgeID int) {
	node := e.graph.Nodes[nodeID]
	if node == nil {
		e.spawnPlayer(p)
		return
	}

	adjEdges := e.graph.Adj[nodeID]
	if len(adjEdges) == 0 {
		e.spawnPlayer(p)
		return
	}

	// If dead end (only 1 edge), bounce back
	if len(adjEdges) == 1 {
		p.EdgeID = adjEdges[0]
		edge := e.graph.Edges[p.EdgeID]
		if edge.From == nodeID {
			p.T = 0.01
			p.Dir = 1
		} else {
			p.T = 0.99
			p.Dir = -1
		}
		return
	}

	// Choose best next edge based on input direction (or continue straight-ish if no input)
	hasInput := math.Hypot(p.InputDX, p.InputDY) > 0.1
	prefDX, prefDY := p.InputDX, p.InputDY
	if !hasInput {
		_, _, vx, vy := e.graph.PlayerPosition(p)
		prefDX, prefDY = vx, vy
	}

	bestEdgeID := 0
	bestScore := -999.0

	for _, eid := range adjEdges {
		cand := e.graph.Edges[eid]
		if cand == nil {
			continue
		}
		otherNodeID := cand.To
		if cand.To == nodeID {
			otherNodeID = cand.From
		}
		otherNode := e.graph.Nodes[otherNodeID]
		if otherNode == nil {
			continue
		}
		edx, edy := Normalize(otherNode.X-node.X, otherNode.Y-node.Y)
		score := edx*prefDX + edy*prefDY

		// Penalize immediate U-turn unless player explicitly inputs backward
		if eid == currentEdgeID && (!hasInput || score < 0.5) {
			score -= 2.5
		}

		if score > bestScore {
			bestScore = score
			bestEdgeID = eid
		}
	}

	if bestEdgeID == 0 {
		bestEdgeID = adjEdges[0]
	}

	nextEdge := e.graph.Edges[bestEdgeID]
	p.EdgeID = bestEdgeID
	if nextEdge.From == nodeID {
		p.T = 0.01
		p.Dir = 1
	} else {
		p.T = 0.99
		p.Dir = -1
	}
}

func (e *Engine) resolveCombat() []EventDTO {
	var events []EventDTO
	list := make([]*Player, 0, len(e.players))
	for _, p := range e.players {
		list = append(list, p)
	}

	for i := 0; i < len(list); i++ {
		a := list[i]
		if a.InvulnLeft > 0 {
			continue
		}
		for j := i + 1; j < len(list); j++ {
			b := list[j]
			if b.InvulnLeft > 0 || a.EdgeID != b.EdgeID {
				continue
			}
			edge := e.graph.Edges[a.EdgeID]
			if edge == nil {
				continue
			}
			dist := math.Abs(a.T-b.T) * edge.Length
			if dist > CollisionDist {
				continue
			}

			ax, ay, _, _ := e.graph.PlayerPosition(a)

			if a.Dir == b.Dir {
				// Same direction: backstab! Rear player eliminates front player instantly.
				var killer, victim *Player
				if (a.Dir > 0 && a.T < b.T) || (a.Dir < 0 && a.T > b.T) {
					killer, victim = a, b
				} else {
					killer, victim = b, a
				}
				killer.Kills++
				victim.Deaths++
				e.spawnPlayer(victim)
				events = append(events, EventDTO{
					Type:     "kill",
					KillerID: killer.ID,
					VictimID: victim.ID,
					Reason:   "backstab",
					HPDelta:  -victim.MaxHP,
					X:        ax,
					Y:        ay,
				})
			} else {
				// Opposite directions: head-on collision!
				a.HP -= HeadOnDamage
				b.HP -= HeadOnDamage
				a.Dir *= -1
				b.Dir *= -1
				a.InvulnLeft = InvulnDuration
				b.InvulnLeft = InvulnDuration

				// Separate slightly
				sepT := Clamp(16.0/edge.Length, 0.02, 0.15)
				a.T = Clamp(a.T+float64(a.Dir)*sepT, 0.02, 0.98)
				b.T = Clamp(b.T+float64(b.Dir)*sepT, 0.02, 0.98)

				events = append(events,
					EventDTO{
						Type:     "hit",
						VictimID: a.ID,
						Reason:   "head_on",
						HPDelta:  -HeadOnDamage,
						X:        ax,
						Y:        ay,
					},
					EventDTO{
						Type:     "hit",
						VictimID: b.ID,
						Reason:   "head_on",
						HPDelta:  -HeadOnDamage,
						X:        ax,
						Y:        ay,
					},
				)

				if a.HP <= 0 {
					b.Kills++
					a.Deaths++
					e.spawnPlayer(a)
					events = append(events, EventDTO{
						Type:     "kill",
						KillerID: b.ID,
						VictimID: a.ID,
						Reason:   "head_on",
						HPDelta:  -HeadOnDamage,
						X:        ax,
						Y:        ay,
					})
				}
				if b.HP <= 0 {
					a.Kills++
					b.Deaths++
					e.spawnPlayer(b)
					events = append(events, EventDTO{
						Type:     "kill",
						KillerID: a.ID,
						VictimID: b.ID,
						Reason:   "head_on",
						HPDelta:  -HeadOnDamage,
						X:        ax,
						Y:        ay,
					})
				}
			}
		}
	}
	return events
}

func (e *Engine) finishRoundLocked() {
	e.phase = "intermission"
	e.phaseTimer = IntermissionDuration

	// Build rankings
	ranked := make([]*Player, 0, len(e.players))
	for _, p := range e.players {
		ranked = append(ranked, p)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Kills != ranked[j].Kills {
			return ranked[i].Kills > ranked[j].Kills
		}
		if ranked[i].Deaths != ranked[j].Deaths {
			return ranked[i].Deaths < ranked[j].Deaths
		}
		return ranked[i].EdgesCreated > ranked[j].EdgesCreated
	})

	dbRankings := make([]db.RankingEntry, 0, len(ranked))
	wsRankings := make([]RoundEndRanking, 0, len(ranked))
	winnerName := ""
	for idx, p := range ranked {
		if idx == 0 {
			winnerName = p.Name
		}
		dbRankings = append(dbRankings, db.RankingEntry{
			Rank:         idx + 1,
			PlayerName:   p.Name,
			IsBot:        p.IsBot,
			Kills:        p.Kills,
			Deaths:       p.Deaths,
			EdgesCreated: p.EdgesCreated,
		})
		wsRankings = append(wsRankings, RoundEndRanking{
			Rank:         idx + 1,
			PlayerName:   p.Name,
			IsBot:        p.IsBot,
			Kills:        p.Kills,
			Deaths:       p.Deaths,
			EdgesCreated: p.EdgesCreated,
		})
	}

	// Build graph snapshot
	snap := db.GraphSnapshot{
		Width:  WorldWidth,
		Height: WorldHeight,
		Nodes:  make([]db.GraphSnapshotNode, 0, len(e.graph.Nodes)),
		Edges:  make([]db.GraphSnapshotEdge, 0, len(e.graph.Edges)),
	}
	for _, n := range e.graph.Nodes {
		snap.Nodes = append(snap.Nodes, db.GraphSnapshotNode{
			ID:        n.ID,
			X:         n.X,
			Y:         n.Y,
			IsInitial: n.IsInitial,
		})
	}
	for _, edge := range e.graph.Edges {
		snap.Edges = append(snap.Edges, db.GraphSnapshotEdge{
			ID:        edge.ID,
			From:      edge.From,
			To:        edge.To,
			IsInitial: edge.IsInitial,
		})
	}

	roundStart := e.roundStart
	duration := int(RoundDuration)

	// Broadcast round_end immediately (roundId may be 0 if DB is slow/unavailable, updated in DB async)
	roundID := 0
	if e.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		id, err := e.store.SaveRound(ctx, roundStart, duration, winnerName, snap, dbRankings)
		cancel()
		if err != nil {
			log.Printf("failed to save round: %v", err)
		} else {
			roundID = id
		}
	}

	msg := RoundEndMessage{
		Type:       "round_end",
		RoundID:    roundID,
		WinnerName: winnerName,
		Rankings:   wsRankings,
	}
	if data, err := json.Marshal(msg); err == nil {
		for _, c := range e.clients {
			select {
			case c.Send <- data:
			default:
			}
		}
	}
}

func (e *Engine) startNewRoundLocked() {
	e.graph = NewInitialGraph(e.rng)
	e.phase = "playing"
	e.roundStart = time.Now()
	e.phaseTimer = RoundDuration
	for _, p := range e.players {
		p.Kills = 0
		p.Deaths = 0
		p.EdgesCreated = 0
		p.EdgeGauge = 0
		e.spawnPlayer(p)
	}
}

func (e *Engine) buildStateBytesLocked(now time.Time, events []EventDTO) []byte {
	nodes := make([]NodeDTO, 0, len(e.graph.Nodes))
	for _, n := range e.graph.Nodes {
		nodes = append(nodes, NodeDTO{
			ID:        n.ID,
			X:         n.X,
			Y:         n.Y,
			IsInitial: n.IsInitial,
		})
	}

	edges := make([]EdgeDTO, 0, len(e.graph.Edges))
	for _, edge := range e.graph.Edges {
		lifeRatio := 1.0
		if !edge.IsInitial {
			rem := edge.ExpiresAt.Sub(now).Seconds()
			lifeRatio = Clamp(rem/EdgeLifespan, 0.0, 1.0)
		}
		edges = append(edges, EdgeDTO{
			ID:        edge.ID,
			From:      edge.From,
			To:        edge.To,
			IsInitial: edge.IsInitial,
			LifeRatio: lifeRatio,
		})
	}

	players := make([]PlayerDTO, 0, len(e.players))
	for _, p := range e.players {
		x, y, vx, vy := e.graph.PlayerPosition(p)
		players = append(players, PlayerDTO{
			ID:                 p.ID,
			Name:               p.Name,
			IsBot:              p.IsBot,
			Color:              p.Color,
			EdgeID:             p.EdgeID,
			T:                  p.T,
			Dir:                p.Dir,
			X:                  x,
			Y:                  y,
			VX:                 vx,
			VY:                 vy,
			HP:                 p.HP,
			MaxHP:              p.MaxHP,
			EdgeGauge:          p.EdgeGauge,
			InvulnLeft:         p.InvulnLeft,
			Kills:              p.Kills,
			Deaths:             p.Deaths,
			ChainLength:        len(p.ChainNodeIDs),
			CanCloseLoop:       len(p.ChainNodeIDs) >= 3,
			IsSlipstreaming:    p.SlipstreamLeft > 0,
			SlipstreamTargetID: p.SlipstreamTargetID,
			BoostRemainingMs:   int(math.Round(p.BoostLeft * 1000)),
		})
	}

	state := StateMessage{
		Type:          "state",
		Phase:         e.phase,
		RoundTimeLeft: math.Max(0, e.phaseTimer),
		Nodes:         nodes,
		Edges:         edges,
		Players:       players,
		Events:        events,
	}
	data, _ := json.Marshal(state)
	return data
}
