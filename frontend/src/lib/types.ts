export interface NodeDTO {
  id: number;
  x: number;
  y: number;
  isInitial: boolean;
}

export interface EdgeDTO {
  id: number;
  from: number;
  to: number;
  isInitial: boolean;
  lifeRatio: number;
}

export interface PlayerDTO {
  id: string;
  name: string;
  isBot: boolean;
  color: string;
  edgeId: number;
  t: number;
  dir: number;
  x: number;
  y: number;
  vx: number;
  vy: number;
  hp: number;
  maxHp: number;
  edgeGauge: number;
  invulnLeft: number;
  kills: number;
  deaths: number;
  chainLength: number;
  canCloseLoop: boolean;
  isSlipstreaming: boolean;
  slipstreamTargetId?: string;
  boostRemainingMs: number;
}

export interface EventDTO {
  type: 'kill' | 'hit' | 'warp' | 'edge_create' | 'loop_close';
  killerId?: string;
  victimId?: string;
  reason?: 'backstab' | 'head_on' | 'edge_expired' | string;
  hpDelta?: number;
  loopEdgeIds?: number[];
  x: number;
  y: number;
}

export interface StateMessage {
  type: 'state';
  phase: 'playing' | 'intermission';
  roundTimeLeft: number;
  nodes: NodeDTO[];
  edges: EdgeDTO[];
  players: PlayerDTO[];
  events?: EventDTO[];
}

export interface WelcomeMessage {
  type: 'welcome';
  playerId: string;
  worldWidth: number;
  worldHeight: number;
}

export interface RoundEndRanking {
  rank: number;
  playerName: string;
  isBot: boolean;
  kills: number;
  deaths: number;
  edgesCreated: number;
}

export interface RoundEndMessage {
  type: 'round_end';
  roundId: number;
  winnerName: string;
  rankings: RoundEndRanking[];
}

export interface RoundSummary {
  id: number;
  startedAt: string;
  endedAt: string;
  durationSec: number;
  totalNodes: number;
  totalEdges: number;
  winnerName: string;
}

export interface RoundDetail extends RoundSummary {
  graphSnapshot: {
    width: number;
    height: number;
    nodes: { id: number; x: number; y: number; isInitial: boolean }[];
    edges: { id: number; from: number; to: number; isInitial: boolean }[];
  };
  rankings: RoundEndRanking[];
}
