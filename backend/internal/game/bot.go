package game

import (
	"math"
	"math/rand"
	"time"
)

func UpdateBotAI(bot *Player, g *Graph, players map[string]*Player, rng *rand.Rand, now time.Time, dt float64) {
	bot.BotDecisionT -= dt
	if bot.BotDecisionT > 0 {
		return
	}
	bot.BotDecisionT = 0.18 + rng.Float64()*0.08 // 180-260ms

	bot.WantCreateEdge = false
	bot.WantCloseLoop = false
	bot.HasTarget = false

	e := g.Edges[bot.EdgeID]
	if e == nil {
		return
	}

	bx, by, bvx, bvy := g.PlayerPosition(bot)
	heading := math.Atan2(bvy, bvx)

	// Helper to aim remote node at angle + distance
	aimRemote := func(angle float64, dist float64) {
		bot.TargetX = Clamp(bx+math.Cos(angle)*dist, EdgeMarginX, WorldWidth-EdgeMarginX)
		bot.TargetY = Clamp(by+math.Sin(angle)*dist, EdgeMarginY, WorldHeight-EdgeMarginY)
		bot.HasTarget = true
		bot.InputDX = math.Cos(angle)
		bot.InputDY = math.Sin(angle)
		bot.WantCreateEdge = true
	}

	// 1. Emergency evasion:
	//    - current edge remaining life <= 3.0s
	//    - someone is slipstreaming behind us (75% chance to react)
	//    - imminent head-on collision
	edgeExpiring := !e.IsInitial && e.ExpiresAt.Sub(now).Seconds() <= 3.0
	beingChased := false
	headOnThreat := false
	frontPrey := false

	for _, other := range players {
		if other.ID == bot.ID {
			continue
		}
		if other.SlipstreamLeft > 0 && other.SlipstreamTargetID == bot.ID {
			beingChased = true
		}
		if other.EdgeID == bot.EdgeID && other.InvulnLeft <= 0 {
			dist := math.Abs(other.T-bot.T) * e.Length
			if other.Dir != bot.Dir {
				approaching := (bot.Dir > 0 && other.T > bot.T) || (bot.Dir < 0 && other.T < bot.T)
				if approaching && dist < 145.0 {
					headOnThreat = true
				}
			} else {
				inFront := (bot.Dir > 0 && other.T > bot.T) || (bot.Dir < 0 && other.T < bot.T)
				if inFront && dist < 240.0 {
					frontPrey = true
				}
			}
		}
	}

	if edgeExpiring || headOnThreat || (beingChased && rng.Float64() < 0.75) {
		side := 1.0
		if rng.Float64() < 0.5 {
			side = -1.0
		}
		// 60-90 degrees off current heading
		escapeAngle := heading + side*(math.Pi/3.0+rng.Float64()*(math.Pi/6.0))
		if bot.EdgeGauge >= 1.0 {
			aimRemote(escapeAngle, 180.0+rng.Float64()*50.0)
		} else {
			bot.InputDX = math.Cos(escapeAngle)
			bot.InputDY = math.Sin(escapeAngle)
		}
		return
	}

	// 2. Backstab pursuit: keep straight if enemy is ahead on the same edge
	if frontPrey {
		bot.InputDX = bvx
		bot.InputDY = bvy
		return
	}

	// 3. Loop closing: >= 3 chain nodes & enemy nearby, or >= 5 chain nodes
	if len(bot.ChainNodeIDs) >= 3 {
		enemyNear := false
		for _, other := range players {
			if other.ID == bot.ID || other.InvulnLeft > 0 {
				continue
			}
			ox, oy, _, _ := g.PlayerPosition(other)
			if Dist(bx, by, ox, oy) < 360.0 {
				enemyNear = true
				break
			}
		}
		if enemyNear || len(bot.ChainNodeIDs) >= 5 {
			bot.WantCloseLoop = true
			return
		}
	}

	// 4. Normal expansion: create remote node at +-45..75 deg, biased toward world center if far
	cx := WorldWidth / 2.0
	cy := WorldHeight / 2.0
	distFromCenter := Dist(bx, by, cx, cy)

	var desiredAngle float64
	if distFromCenter > 360.0 {
		toCenter := math.Atan2(cy-by, cx-bx)
		desiredAngle = toCenter + (rng.Float64()*2-1)*0.45
	} else {
		side := 1.0
		if rng.Float64() < 0.5 {
			side = -1.0
		}
		// 45-75 degrees
		offset := (45.0 + rng.Float64()*30.0) * math.Pi / 180.0
		desiredAngle = heading + side*offset
	}

	bot.InputDX = math.Cos(desiredAngle)
	bot.InputDY = math.Sin(desiredAngle)

	if bot.EdgeGauge >= 1.0 {
		aimRemote(desiredAngle, 165.0+rng.Float64()*65.0)
	}
}
