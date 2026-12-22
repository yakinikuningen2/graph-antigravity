package game

import (
	"math"
	"math/rand"
	"time"
)

type Graph struct {
	Nodes      map[int]*Node
	Edges      map[int]*Edge
	Adj        map[int][]int
	NextNodeID int
	NextEdgeID int
}

func NewInitialGraph(rng *rand.Rand) *Graph {
	g := &Graph{
		Nodes:      make(map[int]*Node),
		Edges:      make(map[int]*Edge),
		Adj:        make(map[int][]int),
		NextNodeID: 1,
		NextEdgeID: 1,
	}

	now := time.Now()
	cx := WorldWidth / 2.0
	cy := WorldHeight / 2.0
	rx := 130.0
	ry := 115.0

	// Minimal 4-node central diamond loop
	n0 := g.AddNode(cx, cy-ry, true)
	n1 := g.AddNode(cx+rx, cy, true)
	n2 := g.AddNode(cx, cy+ry, true)
	n3 := g.AddNode(cx-rx, cy, true)

	g.AddEdge(n0.ID, n1.ID, true, now, now)
	g.AddEdge(n1.ID, n2.ID, true, now, now)
	g.AddEdge(n2.ID, n3.ID, true, now, now)
	g.AddEdge(n3.ID, n0.ID, true, now, now)

	_ = rng
	return g
}

func (g *Graph) AddNode(x, y float64, isInitial bool) *Node {
	n := &Node{
		ID:        g.NextNodeID,
		X:         x,
		Y:         y,
		IsInitial: isInitial,
	}
	g.NextNodeID++
	g.Nodes[n.ID] = n
	return n
}

func (g *Graph) AddEdge(fromID, toID int, isInitial bool, createdAt, expiresAt time.Time) *Edge {
	nFrom := g.Nodes[fromID]
	nTo := g.Nodes[toID]
	if nFrom == nil || nTo == nil || fromID == toID {
		return nil
	}
	e := &Edge{
		ID:        g.NextEdgeID,
		From:      fromID,
		To:        toID,
		IsInitial: isInitial,
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
		Length:    math.Max(Dist(nFrom.X, nFrom.Y, nTo.X, nTo.Y), 1.0),
	}
	g.NextEdgeID++
	g.Edges[e.ID] = e
	g.Adj[fromID] = append(g.Adj[fromID], e.ID)
	g.Adj[toID] = append(g.Adj[toID], e.ID)
	return e
}

func (g *Graph) FindEdgeBetween(aID, bID int) *Edge {
	for _, eid := range g.Adj[aID] {
		e := g.Edges[eid]
		if e != nil && ((e.From == aID && e.To == bID) || (e.To == aID && e.From == bID)) {
			return e
		}
	}
	return nil
}

func (g *Graph) RemoveEdge(edgeID int) {
	e := g.Edges[edgeID]
	if e == nil {
		return
	}
	removeAdj := func(nodeID int) {
		list := g.Adj[nodeID]
		out := list[:0]
		for _, id := range list {
			if id != edgeID {
				out = append(out, id)
			}
		}
		if len(out) == 0 {
			delete(g.Adj, nodeID)
		} else {
			g.Adj[nodeID] = out
		}
	}
	removeAdj(e.From)
	removeAdj(e.To)
	delete(g.Edges, edgeID)
}

func (g *Graph) PlayerPosition(p *Player) (x, y, vx, vy float64) {
	e := g.Edges[p.EdgeID]
	if e == nil {
		return WorldWidth / 2, WorldHeight / 2, 1, 0
	}
	n1 := g.Nodes[e.From]
	n2 := g.Nodes[e.To]
	if n1 == nil || n2 == nil {
		return WorldWidth / 2, WorldHeight / 2, 1, 0
	}
	x = n1.X + (n2.X-n1.X)*p.T
	y = n1.Y + (n2.Y-n1.Y)*p.T
	dx := n2.X - n1.X
	dy := n2.Y - n1.Y
	nx, ny := Normalize(dx, dy)
	if p.Dir < 0 {
		nx, ny = -nx, -ny
	}
	return x, y, nx, ny
}

func (g *Graph) SplitEdgeAt(edgeID int, t float64, isInitialNode bool, players map[string]*Player) *Node {
	e := g.Edges[edgeID]
	if e == nil {
		return nil
	}
	n1 := g.Nodes[e.From]
	n2 := g.Nodes[e.To]
	if n1 == nil || n2 == nil {
		return nil
	}

	t = Clamp(t, 0.02, 0.98)
	nx := n1.X + (n2.X-n1.X)*t
	ny := n1.Y + (n2.Y-n1.Y)*t
	mid := g.AddNode(nx, ny, isInitialNode)

	e1 := g.AddEdge(e.From, mid.ID, e.IsInitial, e.CreatedAt, e.ExpiresAt)
	e2 := g.AddEdge(mid.ID, e.To, e.IsInitial, e.CreatedAt, e.ExpiresAt)

	for _, pl := range players {
		if pl.EdgeID == edgeID {
			if pl.T <= t {
				pl.EdgeID = e1.ID
				pl.T = Clamp(pl.T/t, 0, 1)
			} else {
				pl.EdgeID = e2.ID
				pl.T = Clamp((pl.T-t)/(1.0-t), 0, 1)
			}
		}
		// Keep chain edge IDs updated if split
		for idx, ceid := range pl.ChainEdgeIDs {
			if ceid == edgeID {
				pl.ChainEdgeIDs[idx] = e1.ID
				pl.ChainEdgeIDs = append(pl.ChainEdgeIDs, e2.ID)
				break
			}
		}
	}

	g.RemoveEdge(edgeID)
	return mid
}

// CreateRemoteNodeEdge creates a new node at a remote target point (or snaps to an existing node/edge)
// and extends a new edge from the player's current position, transitioning the player onto it.
func (g *Graph) CreateRemoteNodeEdge(
	p *Player,
	targetX, targetY float64,
	hasTarget bool,
	dirX, dirY float64,
	now time.Time,
	players map[string]*Player,
) *EventDTO {
	e := g.Edges[p.EdgeID]
	if e == nil {
		return nil
	}

	px, py, vx, vy := g.PlayerPosition(p)

	var startNode *Node
	if p.T <= 0.06 {
		startNode = g.Nodes[e.From]
	} else if p.T >= 0.94 {
		startNode = g.Nodes[e.To]
	} else {
		startNode = g.SplitEdgeAt(e.ID, p.T, false, players)
	}
	if startNode == nil {
		return nil
	}

	sx, sy := startNode.X, startNode.Y
	var ex, ey float64

	if hasTarget {
		dx, dy := targetX-sx, targetY-sy
		dist := math.Hypot(dx, dy)
		if dist < 1e-3 {
			dx, dy = vx, vy
			dist = DefaultEdgeLength
		} else if dist > MaxRemoteRange {
			dx = dx / dist * MaxRemoteRange
			dy = dy / dist * MaxRemoteRange
		} else if dist < 48.0 {
			dx = dx / dist * 48.0
			dy = dy / dist * 48.0
		}
		ex = Clamp(sx+dx, EdgeMarginX, WorldWidth-EdgeMarginX)
		ey = Clamp(sy+dy, EdgeMarginY, WorldHeight-EdgeMarginY)
	} else {
		dx, dy := Normalize(dirX, dirY)
		if dx == 0 && dy == 0 {
			angle := math.Atan2(vy, vx) + 0.45
			dx = math.Cos(angle)
			dy = math.Sin(angle)
		}
		if p.T > 0.06 && p.T < 0.94 {
			dot := math.Abs(dx*vx + dy*vy)
			if dot > 0.97 {
				angle := math.Atan2(dy, dx) + 0.5
				dx = math.Cos(angle)
				dy = math.Sin(angle)
			}
		}
		ex = Clamp(sx+dx*DefaultEdgeLength, EdgeMarginX, WorldWidth-EdgeMarginX)
		ey = Clamp(sy+dy*DefaultEdgeLength, EdgeMarginY, WorldHeight-EdgeMarginY)
	}

	if Dist(sx, sy, ex, ey) < 40 {
		return nil
	}

	// Check intersection with existing edges first (excluding edges adjacent to startNode)
	bestTAB := 2.0
	var bestEdgeID int
	var bestTCD float64
	var bestIX, bestIY float64

	for _, other := range g.Edges {
		if other.From == startNode.ID || other.To == startNode.ID {
			continue
		}
		nA := g.Nodes[other.From]
		nB := g.Nodes[other.To]
		if nA == nil || nB == nil {
			continue
		}
		ix, iy, tAB, tCD, ok := SegmentIntersection(sx, sy, ex, ey, nA.X, nA.Y, nB.X, nB.Y)
		if ok && tAB < bestTAB {
			bestTAB = tAB
			bestEdgeID = other.ID
			bestTCD = tCD
			bestIX = ix
			bestIY = iy
		}
	}

	var endNode *Node
	if bestEdgeID != 0 {
		endNode = g.SplitEdgeAt(bestEdgeID, bestTCD, false, players)
		if endNode != nil {
			endNode.X = bestIX
			endNode.Y = bestIY
		}
	} else {
		// Snap to nearby existing node near target point
		var snapNode *Node
		minD := SnapNodeDist
		for _, n := range g.Nodes {
			if n.ID == startNode.ID {
				continue
			}
			d := Dist(ex, ey, n.X, n.Y)
			if d < minD {
				minD = d
				snapNode = n
			}
		}
		if snapNode != nil {
			if existing := g.FindEdgeBetween(startNode.ID, snapNode.ID); existing == nil {
				endNode = snapNode
			}
		}
		if endNode == nil {
			endNode = g.AddNode(ex, ey, false)
		}
	}

	if endNode == nil || endNode.ID == startNode.ID {
		return nil
	}

	expiresAt := now.Add(time.Duration(EdgeLifespan * float64(time.Second)))
	newEdge := g.AddEdge(startNode.ID, endNode.ID, false, now, expiresAt)
	if newEdge == nil {
		return nil
	}

	// Update player's chain for loop closing
	if len(p.ChainNodeIDs) > 0 && p.ChainNodeIDs[len(p.ChainNodeIDs)-1] == startNode.ID {
		p.ChainNodeIDs = append(p.ChainNodeIDs, endNode.ID)
		p.ChainEdgeIDs = append(p.ChainEdgeIDs, newEdge.ID)
	} else {
		p.ChainNodeIDs = []int{startNode.ID, endNode.ID}
		p.ChainEdgeIDs = []int{newEdge.ID}
	}

	p.EdgeID = newEdge.ID
	p.T = 0.02
	p.Dir = 1
	p.EdgeGauge = 0
	p.EdgesCreated++

	return &EventDTO{
		Type: "edge_create",
		X:    px,
		Y:    py,
	}
}

// ClosePlayerLoop connects the start and end nodes of the player's current chain (>= 3 nodes)
// to form a closed loop and triggers a 3.0s speed boost.
func (g *Graph) ClosePlayerLoop(p *Player, now time.Time) *EventDTO {
	if len(p.ChainNodeIDs) < 3 {
		return nil
	}
	firstID := p.ChainNodeIDs[0]
	lastID := p.ChainNodeIDs[len(p.ChainNodeIDs)-1]
	if firstID == lastID || g.Nodes[firstID] == nil || g.Nodes[lastID] == nil {
		p.ChainNodeIDs = nil
		p.ChainEdgeIDs = nil
		return nil
	}

	closingEdge := g.FindEdgeBetween(lastID, firstID)
	if closingEdge == nil {
		expiresAt := now.Add(time.Duration(EdgeLifespan * float64(time.Second)))
		closingEdge = g.AddEdge(lastID, firstID, false, now, expiresAt)
	}
	if closingEdge == nil {
		return nil
	}

	loopEdgeIDs := make([]int, 0, len(p.ChainEdgeIDs)+1)
	for _, eid := range p.ChainEdgeIDs {
		if g.Edges[eid] != nil {
			loopEdgeIDs = append(loopEdgeIDs, eid)
		}
	}
	loopEdgeIDs = append(loopEdgeIDs, closingEdge.ID)

	p.BoostLeft = LoopBoostSec
	p.ChainNodeIDs = nil
	p.ChainEdgeIDs = nil

	px, py, _, _ := g.PlayerPosition(p)
	return &EventDTO{
		Type:        "loop_close",
		LoopEdgeIDs: loopEdgeIDs,
		X:           px,
		Y:           py,
	}
}

func (g *Graph) FindNearestEdge(px, py float64) (edgeID int, t float64) {
	bestDist := math.MaxFloat64
	for id, e := range g.Edges {
		n1 := g.Nodes[e.From]
		n2 := g.Nodes[e.To]
		if n1 == nil || n2 == nil {
			continue
		}
		d, projT := PointToSegmentDist(px, py, n1.X, n1.Y, n2.X, n2.Y)
		if d < bestDist {
			bestDist = d
			edgeID = id
			t = projT
		}
	}
	return edgeID, t
}

func (g *Graph) CleanupExpiredEdges(now time.Time, players map[string]*Player) []EventDTO {
	var expiredIDs []int
	for id, e := range g.Edges {
		if !e.IsInitial && now.After(e.ExpiresAt) {
			expiredIDs = append(expiredIDs, id)
		}
	}
	if len(expiredIDs) == 0 {
		return nil
	}

	expiredSet := make(map[int]bool, len(expiredIDs))
	for _, id := range expiredIDs {
		expiredSet[id] = true
	}

	type pos struct{ x, y float64 }
	stranded := make(map[string]pos)
	for pid, p := range players {
		if expiredSet[p.EdgeID] {
			x, y, _, _ := g.PlayerPosition(p)
			stranded[pid] = pos{x, y}
		}
	}

	for _, id := range expiredIDs {
		g.RemoveEdge(id)
	}

	for nid, n := range g.Nodes {
		if !n.IsInitial && len(g.Adj[nid]) == 0 {
			delete(g.Nodes, nid)
		}
	}

	var events []EventDTO
	for pid, pPos := range stranded {
		p := players[pid]
		if p == nil {
			continue
		}
		nearestID, nearestT := g.FindNearestEdge(pPos.x, pPos.y)
		if nearestID != 0 {
			p.EdgeID = nearestID
			p.T = nearestT
			p.HP -= WarpDamage
			p.InvulnLeft = 0.8
			p.ChainNodeIDs = nil
			p.ChainEdgeIDs = nil
			wx, wy, _, _ := g.PlayerPosition(p)
			events = append(events, EventDTO{
				Type:     "warp",
				VictimID: p.ID,
				Reason:   "edge_expired",
				HPDelta:  -WarpDamage,
				X:        wx,
				Y:        wy,
			})
		}
	}

	return events
}
