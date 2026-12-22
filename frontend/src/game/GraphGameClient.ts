import { Application, Container, Graphics, Text } from 'pixi.js';
import type {
  EdgeDTO,
  EventDTO,
  NodeDTO,
  PlayerDTO,
  RoundEndMessage,
  StateMessage,
  WelcomeMessage,
} from '../lib/types';

export interface HudRankingItem {
  id: string;
  name: string;
  isBot: boolean;
  kills: number;
  deaths: number;
  isMe: boolean;
}

export interface HudSnapshot {
  phase: 'playing' | 'intermission';
  timeLabel: string;
  rankings: HudRankingItem[];
}

interface Particle {
  x: number;
  y: number;
  vx: number;
  vy: number;
  life: number;
  maxLife: number;
  color: number;
  size: number;
}

interface RingEffect {
  x: number;
  y: number;
  radius: number;
  maxRadius: number;
  life: number;
  maxLife: number;
  color: number;
  width: number;
}

interface FloatingText {
  x: number;
  y: number;
  life: number;
  maxLife: number;
  label: Text;
}

interface SmoothPos {
  x: number;
  y: number;
  vx: number;
  vy: number;
}

interface TrailSample {
  x: number;
  y: number;
  vx: number;
  vy: number;
}

const MAX_REMOTE_RANGE = 240.0;
const DEFAULT_EDGE_LENGTH = 210.0;
const EDGE_MARGIN_X = 45.0;
const EDGE_MARGIN_Y = 45.0;
const SNAP_NODE_DIST = 36.0;

function clamp(v: number, minV: number, maxV: number): number {
  return Math.max(minV, Math.min(maxV, v));
}

function normalize(dx: number, dy: number): [number, number] {
  const l = Math.hypot(dx, dy);
  if (l < 1e-6) return [0, 0];
  return [dx / l, dy / l];
}

function segmentIntersection(
  ax: number,
  ay: number,
  bx: number,
  by: number,
  cx: number,
  cy: number,
  dx: number,
  dy: number
): { ix: number; iy: number; tAB: number; tCD: number } | null {
  const rX = bx - ax;
  const rY = by - ay;
  const sX = dx - cx;
  const sY = dy - cy;

  const denom = rX * sY - rY * sX;
  if (Math.abs(denom) < 1e-7) return null;

  const qpx = cx - ax;
  const qpy = cy - ay;

  const tAB = (qpx * sY - qpy * sX) / denom;
  const tCD = (qpx * rY - qpy * rX) / denom;

  if (tAB >= 0.03 && tAB <= 0.99 && tCD >= 0.02 && tCD <= 0.98) {
    return {
      ix: ax + tAB * rX,
      iy: ay + tAB * rY,
      tAB,
      tCD,
    };
  }
  return null;
}

export class GraphGameClient {
  private container: HTMLElement;
  private wsUrl: string;
  private playerName: string;
  private onStatusChange?: (status: string) => void;
  private onHudUpdate?: (hud: HudSnapshot) => void;

  private app: Application;
  private worldLayer: Container;
  private hudLayer: Container;

  private gridGfx: Graphics;
  private edgeGfx: Graphics;
  private highlightGfx: Graphics;
  private previewGfx: Graphics;
  private nodeGfx: Graphics;
  private effectGfx: Graphics;
  private playerGfx: Graphics;
  private hudGfx: Graphics;

  private gaugeText: Text;
  private overlayText: Text;
  private playerLabels = new Map<string, Text>();
  private floatingTexts: FloatingText[] = [];

  private ws: WebSocket | null = null;
  private myId: string = '';
  private worldWidth = 1400;
  private worldHeight = 900;

  private latestState: StateMessage | null = null;
  private latestRoundEnd: RoundEndMessage | null = null;
  private smoothPositions = new Map<string, SmoothPos>();
  private playerTrails = new Map<string, TrailSample[]>();
  private flashingEdges = new Map<number, number>(); // edgeId -> expiresAtMs
  private particles: Particle[] = [];
  private rings: RingEffect[] = [];

  private keys = new Set<string>();
  private pointerWorldX = 0;
  private pointerWorldY = 0;
  private hasPointer = false;
  private pendingCreateEdge = false;
  private pendingCloseLoop = false;
  private inputTimer: number | null = null;
  private destroyed = false;
  private lastHudKey = '';

  constructor(
    container: HTMLElement,
    wsUrl: string,
    playerName: string,
    onStatusChange?: (status: string) => void,
    onHudUpdate?: (hud: HudSnapshot) => void
  ) {
    this.container = container;
    this.wsUrl = wsUrl;
    this.playerName = playerName;
    this.onStatusChange = onStatusChange;
    this.onHudUpdate = onHudUpdate;

    this.app = new Application();
    this.worldLayer = new Container();
    this.hudLayer = new Container();

    this.gridGfx = new Graphics();
    this.edgeGfx = new Graphics();
    this.highlightGfx = new Graphics();
    this.previewGfx = new Graphics();
    this.nodeGfx = new Graphics();
    this.effectGfx = new Graphics();
    this.playerGfx = new Graphics();
    this.hudGfx = new Graphics();

    this.gaugeText = new Text({
      text: '',
      style: { fontFamily: 'ui-sans-serif, system-ui, sans-serif', fontSize: 12.5, fontWeight: 'bold', fill: '#e2e8f0' },
    });
    this.overlayText = new Text({
      text: '',
      style: {
        fontFamily: 'ui-sans-serif, system-ui, sans-serif',
        fontSize: 24,
        fontWeight: 'bold',
        fill: '#f8fafc',
        align: 'center',
        lineHeight: 34,
      },
    });
  }

  async init(): Promise<void> {
    await this.app.init({
      resizeTo: this.container,
      background: '#070b14',
      antialias: true,
      resolution: Math.min(window.devicePixelRatio || 1, 2),
      autoDensity: true,
    });

    if (this.destroyed) {
      this.app.destroy(true);
      return;
    }

    this.container.appendChild(this.app.canvas);

    this.worldLayer.addChild(
      this.gridGfx,
      this.edgeGfx,
      this.highlightGfx,
      this.previewGfx,
      this.nodeGfx,
      this.effectGfx,
      this.playerGfx
    );
    this.hudLayer.addChild(this.hudGfx, this.gaugeText, this.overlayText);
    this.app.stage.addChild(this.worldLayer, this.hudLayer);

    this.drawGrid();
    this.bindInputs();
    this.connectWS();

    this.app.ticker.add((ticker) => {
      const dt = ticker.deltaMS / 1000;
      this.renderFrame(dt);
    });
  }

  destroy(): void {
    this.destroyed = true;
    if (this.inputTimer !== null) {
      window.clearInterval(this.inputTimer);
    }
    window.removeEventListener('keydown', this.handleKeyDown);
    window.removeEventListener('keyup', this.handleKeyUp);
    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
    this.app.destroy(true);
  }

  private connectWS(): void {
    this.onStatusChange?.('接続中...');
    const url = `${this.wsUrl}?name=${encodeURIComponent(this.playerName)}`;
    const ws = new WebSocket(url);
    this.ws = ws;

    ws.onopen = () => {
      this.onStatusChange?.('オンライン');
    };

    ws.onclose = () => {
      this.onStatusChange?.('切断されました（再接続中...）');
      if (!this.destroyed) {
        window.setTimeout(() => {
          if (!this.destroyed) this.connectWS();
        }, 2000);
      }
    };

    ws.onerror = () => {
      this.onStatusChange?.('接続エラー');
    };

    ws.onmessage = (ev) => {
      try {
        const data = JSON.parse(ev.data);
        if (data.type === 'welcome') {
          const w = data as WelcomeMessage;
          this.myId = w.playerId;
          this.worldWidth = w.worldWidth;
          this.worldHeight = w.worldHeight;
          this.drawGrid();
        } else if (data.type === 'state') {
          const state = data as StateMessage;
          this.latestState = state;
          if (state.phase === 'playing') {
            this.latestRoundEnd = null;
          }
          if (state.events) {
            for (const event of state.events) {
              this.spawnEventEffect(event, state);
            }
          }
        } else if (data.type === 'round_end') {
          this.latestRoundEnd = data as RoundEndMessage;
        }
      } catch {
        // Ignore malformed packets
      }
    };
  }

  private updatePointerWorld(clientX: number, clientY: number): void {
    const rect = this.app.canvas.getBoundingClientRect();
    const sx = clientX - rect.left;
    const sy = clientY - rect.top;
    const scale = this.worldLayer.scale.x || 1;
    this.pointerWorldX = (sx - this.worldLayer.position.x) / scale;
    this.pointerWorldY = (sy - this.worldLayer.position.y) / scale;
    this.hasPointer = true;
  }

  private handleKeyDown = (e: KeyboardEvent) => {
    const code = e.code;
    if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Space'].includes(code)) {
      e.preventDefault();
    }
    this.keys.add(code);
    if (code === 'Space') {
      this.pendingCreateEdge = true;
      this.sendInput();
    } else if (code === 'KeyE') {
      this.pendingCloseLoop = true;
      this.sendInput();
    }
  };

  private handleKeyUp = (e: KeyboardEvent) => {
    this.keys.delete(e.code);
  };

  private bindInputs(): void {
    window.addEventListener('keydown', this.handleKeyDown);
    window.addEventListener('keyup', this.handleKeyUp);

    this.app.canvas.addEventListener('pointermove', (e) => {
      this.updatePointerWorld(e.clientX, e.clientY);
    });

    this.app.canvas.addEventListener('contextmenu', (e) => {
      e.preventDefault();
    });

    this.app.canvas.addEventListener('pointerdown', (e) => {
      this.updatePointerWorld(e.clientX, e.clientY);
      if (e.button === 2) {
        this.pendingCloseLoop = true;
      } else {
        this.pendingCreateEdge = true;
      }
      this.sendInput();
    });

    this.inputTimer = window.setInterval(() => {
      this.sendInput();
    }, 33);
  }

  private getRawInput(): [number, number] {
    let dx = 0;
    let dy = 0;
    if (this.keys.has('KeyW') || this.keys.has('ArrowUp')) dy -= 1;
    if (this.keys.has('KeyS') || this.keys.has('ArrowDown')) dy += 1;
    if (this.keys.has('KeyA') || this.keys.has('ArrowLeft')) dx -= 1;
    if (this.keys.has('KeyD') || this.keys.has('ArrowRight')) dx += 1;
    return [dx, dy];
  }

  private sendInput(): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;

    const [dx, dy] = this.getRawInput();
    const createEdge = this.pendingCreateEdge;
    const closeLoop = this.pendingCloseLoop;
    this.pendingCreateEdge = false;
    this.pendingCloseLoop = false;

    this.ws.send(
      JSON.stringify({
        type: 'input',
        dx,
        dy,
        targetX: this.pointerWorldX,
        targetY: this.pointerWorldY,
        hasTarget: this.hasPointer,
        createEdge,
        closeLoop,
      })
    );
  }

  private drawGrid(): void {
    this.gridGfx.clear();
    this.gridGfx
      .rect(0, 0, this.worldWidth, this.worldHeight)
      .fill({ color: 0x0b1120, alpha: 0.9 })
      .stroke({ width: 2, color: 0x1e293b, alpha: 1 });

    for (let x = 100; x < this.worldWidth; x += 100) {
      this.gridGfx.moveTo(x, 0).lineTo(x, this.worldHeight).stroke({ width: 1, color: 0x1e293b, alpha: 0.35 });
    }
    for (let y = 100; y < this.worldHeight; y += 100) {
      this.gridGfx.moveTo(0, y).lineTo(this.worldWidth, y).stroke({ width: 1, color: 0x1e293b, alpha: 0.35 });
    }
  }

  private addFloatingText(text: string, color: string, x: number, y: number): void {
    const label = new Text({
      text,
      style: {
        fontFamily: 'ui-sans-serif, system-ui, sans-serif',
        fontSize: 15,
        fontWeight: 'bold',
        fill: color,
        stroke: { color: '#020617', width: 3 },
      },
    });
    label.anchor.set(0.5, 1);
    label.position.set(x, y);
    this.worldLayer.addChild(label);
    this.floatingTexts.push({
      x,
      y,
      life: 1.2,
      maxLife: 1.2,
      label,
    });
  }

  private spawnEventEffect(ev: EventDTO, state: StateMessage): void {
    if (ev.type === 'kill') {
      const color = ev.reason === 'backstab' ? 0xf43f5e : 0xf97316;
      this.rings.push({ x: ev.x, y: ev.y, radius: 6, maxRadius: 75, life: 0.55, maxLife: 0.55, color, width: 3 });
      for (let i = 0; i < 22; i++) {
        const ang = (Math.PI * 2 * i) / 22 + Math.random() * 0.2;
        const spd = 80 + Math.random() * 190;
        this.particles.push({
          x: ev.x,
          y: ev.y,
          vx: Math.cos(ang) * spd,
          vy: Math.sin(ang) * spd,
          life: 0.6,
          maxLife: 0.6,
          color,
          size: 3 + Math.random() * 3,
        });
      }
    } else if (ev.type === 'hit') {
      this.rings.push({ x: ev.x, y: ev.y, radius: 4, maxRadius: 46, life: 0.35, maxLife: 0.35, color: 0xfbbf24, width: 3 });
      for (let i = 0; i < 10; i++) {
        const ang = Math.random() * Math.PI * 2;
        const spd = 60 + Math.random() * 120;
        this.particles.push({
          x: ev.x,
          y: ev.y,
          vx: Math.cos(ang) * spd,
          vy: Math.sin(ang) * spd,
          life: 0.35,
          maxLife: 0.35,
          color: 0xfbbf24,
          size: 2.5,
        });
      }
    } else if (ev.type === 'edge_create') {
      this.rings.push({ x: ev.x, y: ev.y, radius: 4, maxRadius: 38, life: 0.32, maxLife: 0.32, color: 0x38bdf8, width: 2.5 });
    } else if (ev.type === 'warp') {
      this.rings.push({ x: ev.x, y: ev.y, radius: 28, maxRadius: 6, life: 0.4, maxLife: 0.4, color: 0xa78bfa, width: 3 });
    } else if (ev.type === 'loop_close') {
      // Speed shockwave ring + 0.3s bright flash on all edges in the completed loop
      this.rings.push({ x: ev.x, y: ev.y, radius: 8, maxRadius: 120, life: 0.45, maxLife: 0.45, color: 0x34d399, width: 4.5 });
      if (ev.loopEdgeIds) {
        const exp = performance.now() + 300;
        for (const eid of ev.loopEdgeIds) {
          this.flashingEdges.set(eid, exp);
        }
      }
    }

    // Floating reason text only for my player
    if (!this.myId) return;
    const me = state.players.find((p) => p.id === this.myId);
    const tx = me ? me.x : ev.x;
    const ty = (me ? me.y : ev.y) - 34;

    if (ev.type === 'hit' && ev.victimId === this.myId) {
      const delta = ev.hpDelta ?? -40;
      this.addFloatingText(`正面衝突 ${delta}`, '#fbbf24', tx, ty);
    } else if (ev.type === 'warp' && ev.victimId === this.myId) {
      const delta = ev.hpDelta ?? -20;
      this.addFloatingText(`道が消滅 ${delta}`, '#c084fc', tx, ty);
    } else if (ev.type === 'kill') {
      if (ev.victimId === this.myId) {
        if (ev.reason === 'backstab') {
          this.addFloatingText('背後から撃破された', '#fb7185', tx, ty);
        } else if (ev.reason === 'head_on') {
          this.addFloatingText('正面衝突で撃破', '#fb7185', tx, ty);
        } else if (ev.reason === 'edge_expired') {
          this.addFloatingText('道が消滅で撃破', '#fb7185', tx, ty);
        }
      } else if (ev.killerId === this.myId && ev.reason === 'backstab') {
        this.addFloatingText('背後から撃破', '#34d399', tx, ty);
      }
    }
  }

  private drawDashedLine(
    gfx: Graphics,
    x1: number,
    y1: number,
    x2: number,
    y2: number,
    color: number,
    alpha: number,
    width = 2.5,
    phaseOffset = 0
  ): void {
    const dx = x2 - x1;
    const dy = y2 - y1;
    const len = Math.hypot(dx, dy);
    if (len < 1) return;
    const ux = dx / len;
    const uy = dy / len;
    const dash = 10;
    const gap = 7;
    const period = dash + gap;

    let d = (phaseOffset % period) - period;
    while (d < len) {
      const start = Math.max(0, d);
      const end = Math.min(len, d + dash);
      if (end > start) {
        gfx
          .moveTo(x1 + ux * start, y1 + uy * start)
          .lineTo(x1 + ux * end, y1 + uy * end)
          .stroke({ width, color, alpha });
      }
      d += period;
    }
  }

  private renderNextEdgeHighlight(
    me: PlayerDTO,
    state: StateMessage,
    nodeMap: Map<number, NodeDTO>,
    edgeMap: Map<number, EdgeDTO>
  ): void {
    this.highlightGfx.clear();
    if (state.phase !== 'playing') return;

    const curEdge = edgeMap.get(me.edgeId);
    if (!curEdge) return;

    const nextNodeId = me.dir > 0 ? curEdge.to : curEdge.from;
    const nextNode = nodeMap.get(nextNodeId);
    if (!nextNode) return;

    const adjEdges: EdgeDTO[] = [];
    for (const edge of state.edges) {
      if (edge.from === nextNodeId || edge.to === nextNodeId) {
        adjEdges.push(edge);
      }
    }
    if (adjEdges.length === 0) return;

    let bestEdge: EdgeDTO | null = null;
    if (adjEdges.length === 1) {
      bestEdge = adjEdges[0];
    } else {
      const [rawDX, rawDY] = this.getRawInput();
      const [inDX, inDY] = normalize(rawDX, rawDY);
      const hasInput = Math.hypot(inDX, inDY) > 0.1;
      const prefDX = hasInput ? inDX : me.vx;
      const prefDY = hasInput ? inDY : me.vy;

      let bestScore = -999.0;
      for (const cand of adjEdges) {
        const otherNodeId = cand.to === nextNodeId ? cand.from : cand.to;
        const otherNode = nodeMap.get(otherNodeId);
        if (!otherNode) continue;

        const [edx, edy] = normalize(otherNode.x - nextNode.x, otherNode.y - nextNode.y);
        let score = edx * prefDX + edy * prefDY;

        if (cand.id === curEdge.id && (!hasInput || score < 0.5)) {
          score -= 2.5;
        }
        if (score > bestScore) {
          bestScore = score;
          bestEdge = cand;
        }
      }
    }

    if (!bestEdge) return;
    const n1 = nodeMap.get(bestEdge.from);
    const n2 = nodeMap.get(bestEdge.to);
    if (!n1 || !n2) return;

    this.highlightGfx.moveTo(n1.x, n1.y).lineTo(n2.x, n2.y).stroke({ width: 10, color: 0x38bdf8, alpha: 0.28 });
    this.highlightGfx.moveTo(n1.x, n1.y).lineTo(n2.x, n2.y).stroke({ width: 4.5, color: 0xe0f2fe, alpha: 0.95 });
    this.highlightGfx.circle(nextNode.x, nextNode.y, 10).stroke({ width: 2, color: 0xe0f2fe, alpha: 0.85 });
  }

  private renderCreateEdgePreview(
    me: PlayerDTO,
    state: StateMessage,
    nodeMap: Map<number, NodeDTO>,
    edgeMap: Map<number, EdgeDTO>
  ): void {
    this.previewGfx.clear();
    if (state.phase !== 'playing' || me.edgeGauge < 1.0) return;

    const curEdge = edgeMap.get(me.edgeId);
    if (!curEdge) return;

    let startNodeId = -1;
    let sx = me.x;
    let sy = me.y;
    if (me.t <= 0.06) {
      const n = nodeMap.get(curEdge.from);
      if (n) {
        startNodeId = n.id;
        sx = n.x;
        sy = n.y;
      }
    } else if (me.t >= 0.94) {
      const n = nodeMap.get(curEdge.to);
      if (n) {
        startNodeId = n.id;
        sx = n.x;
        sy = n.y;
      }
    }

    let ex: number;
    let ey: number;

    if (this.hasPointer) {
      let dx = this.pointerWorldX - sx;
      let dy = this.pointerWorldY - sy;
      const dist = Math.hypot(dx, dy);
      if (dist < 1e-3) {
        dx = me.vx * DEFAULT_EDGE_LENGTH;
        dy = me.vy * DEFAULT_EDGE_LENGTH;
      } else if (dist > MAX_REMOTE_RANGE) {
        dx = (dx / dist) * MAX_REMOTE_RANGE;
        dy = (dy / dist) * MAX_REMOTE_RANGE;
      } else if (dist < 48.0) {
        dx = (dx / dist) * 48.0;
        dy = (dy / dist) * 48.0;
      }
      ex = clamp(sx + dx, EDGE_MARGIN_X, this.worldWidth - EDGE_MARGIN_X);
      ey = clamp(sy + dy, EDGE_MARGIN_Y, this.worldHeight - EDGE_MARGIN_Y);
    } else {
      const [rawDX, rawDY] = this.getRawInput();
      let [dx, dy] = normalize(rawDX, rawDY);
      if (dx === 0 && dy === 0) {
        const angle = Math.atan2(me.vy, me.vx) + 0.45;
        dx = Math.cos(angle);
        dy = Math.sin(angle);
      }
      if (me.t > 0.06 && me.t < 0.94) {
        const dot = Math.abs(dx * me.vx + dy * me.vy);
        if (dot > 0.97) {
          const angle = Math.atan2(dy, dx) + 0.5;
          dx = Math.cos(angle);
          dy = Math.sin(angle);
        }
      }
      ex = clamp(sx + dx * DEFAULT_EDGE_LENGTH, EDGE_MARGIN_X, this.worldWidth - EDGE_MARGIN_X);
      ey = clamp(sy + dy * DEFAULT_EDGE_LENGTH, EDGE_MARGIN_Y, this.worldHeight - EDGE_MARGIN_Y);
    }

    if (Math.hypot(ex - sx, ey - sy) < 40) return;

    let bestTAB = 2.0;
    let bestIX = ex;
    let bestIY = ey;
    let hasIntersection = false;

    for (const other of state.edges) {
      if (startNodeId !== -1 && (other.from === startNodeId || other.to === startNodeId)) {
        continue;
      }
      const nA = nodeMap.get(other.from);
      const nB = nodeMap.get(other.to);
      if (!nA || !nB) continue;
      const hit = segmentIntersection(sx, sy, ex, ey, nA.x, nA.y, nB.x, nB.y);
      if (hit && hit.tAB < bestTAB) {
        bestTAB = hit.tAB;
        bestIX = hit.ix;
        bestIY = hit.iy;
        hasIntersection = true;
      }
    }

    let tx = ex;
    let ty = ey;
    let isSnapped = hasIntersection;

    if (hasIntersection) {
      tx = bestIX;
      ty = bestIY;
    } else {
      let snapNode: NodeDTO | null = null;
      let minD = SNAP_NODE_DIST;
      for (const n of state.nodes) {
        if (n.id === startNodeId) continue;
        const d = Math.hypot(n.x - ex, n.y - ey);
        if (d < minD) {
          minD = d;
          snapNode = n;
        }
      }
      if (snapNode) {
        let alreadyExists = false;
        if (startNodeId !== -1) {
          for (const edge of state.edges) {
            if (
              (edge.from === startNodeId && edge.to === snapNode.id) ||
              (edge.to === startNodeId && edge.from === snapNode.id)
            ) {
              alreadyExists = true;
              break;
            }
          }
        }
        if (!alreadyExists) {
          tx = snapNode.x;
          ty = snapNode.y;
          isSnapped = true;
        }
      }
    }

    const previewColor = isSnapped ? 0x34d399 : 0x38bdf8;
    this.drawDashedLine(this.previewGfx, sx, sy, tx, ty, previewColor, 0.78);
    this.previewGfx.circle(tx, ty, 8).stroke({ width: 2, color: previewColor, alpha: 0.9 });
    if (isSnapped) {
      this.previewGfx.circle(tx, ty, 3.5).fill({ color: previewColor, alpha: 0.95 });
    }
  }

  private drawPlayerTriangle(
    gfx: Graphics,
    x: number,
    y: number,
    vx: number,
    vy: number,
    r: number,
    color: number,
    alpha: number,
    strokeColor = 0x0f172a
  ): void {
    const angle = Math.atan2(vy, vx);
    const tipX = x + Math.cos(angle) * r * 1.25;
    const tipY = y + Math.sin(angle) * r * 1.25;
    const leftX = x + Math.cos(angle + 2.35) * r;
    const leftY = y + Math.sin(angle + 2.35) * r;
    const rightX = x + Math.cos(angle - 2.35) * r;
    const rightY = y + Math.sin(angle - 2.35) * r;

    gfx
      .poly([tipX, tipY, leftX, leftY, rightX, rightY])
      .fill({ color, alpha })
      .stroke({ width: 1.5, color: strokeColor, alpha });
  }

  private renderFrame(dt: number): void {
    const vw = this.app.screen.width;
    const vh = this.app.screen.height;
    const scale = Math.min((vw - 24) / this.worldWidth, (vh - 24) / this.worldHeight);
    this.worldLayer.scale.set(scale);
    this.worldLayer.position.set((vw - this.worldWidth * scale) / 2, (vh - this.worldHeight * scale) / 2);

    const state = this.latestState;
    if (!state) return;

    const nowMs = performance.now();
    const nodeMap = new Map<number, NodeDTO>();
    for (const n of state.nodes) {
      nodeMap.set(n.id, n);
    }
    const edgeMap = new Map<number, EdgeDTO>();
    for (const edge of state.edges) {
      edgeMap.set(edge.id, edge);
    }

    // Cleanup expired loop flash markers
    for (const [eid, exp] of this.flashingEdges.entries()) {
      if (nowMs > exp) {
        this.flashingEdges.delete(eid);
      }
    }

    // 1. Edges (with lifespan decay + 0.3s loop-complete flash)
    this.edgeGfx.clear();
    for (const edge of state.edges) {
      const n1 = nodeMap.get(edge.from);
      const n2 = nodeMap.get(edge.to);
      if (!n1 || !n2) continue;

      const isFlashing = this.flashingEdges.has(edge.id);
      if (isFlashing) {
        this.edgeGfx.moveTo(n1.x, n1.y).lineTo(n2.x, n2.y).stroke({ width: 11, color: 0x34d399, alpha: 0.45 });
        this.edgeGfx.moveTo(n1.x, n1.y).lineTo(n2.x, n2.y).stroke({ width: 5, color: 0xffffff, alpha: 0.98 });
      } else if (edge.isInitial) {
        this.edgeGfx.moveTo(n1.x, n1.y).lineTo(n2.x, n2.y).stroke({ width: 3.5, color: 0x475569, alpha: 0.85 });
      } else {
        const lr = Math.max(0, Math.min(1, edge.lifeRatio));
        const width = 1.5 + lr * 3.5;
        const alpha = 0.18 + lr * 0.78;
        let color = 0x38bdf8;
        if (lr < 0.25) {
          color = 0xf43f5e;
        } else if (lr < 0.55) {
          color = 0xfbbf24;
        }
        this.edgeGfx.moveTo(n1.x, n1.y).lineTo(n2.x, n2.y).stroke({ width, color, alpha });
      }
    }

    // 1.5 Next-edge highlight & remote-node preview for my player
    const me = state.players.find((p) => p.id === this.myId);
    if (me) {
      this.renderNextEdgeHighlight(me, state, nodeMap, edgeMap);
      this.renderCreateEdgePreview(me, state, nodeMap, edgeMap);
    } else {
      this.highlightGfx.clear();
      this.previewGfx.clear();
    }

    // 2. Nodes
    this.nodeGfx.clear();
    for (const n of state.nodes) {
      if (n.isInitial) {
        this.nodeGfx.circle(n.x, n.y, 6).fill({ color: 0x94a3b8, alpha: 0.95 });
        this.nodeGfx.circle(n.x, n.y, 3).fill({ color: 0x0f172a, alpha: 1 });
      } else {
        this.nodeGfx.circle(n.x, n.y, 4).fill({ color: 0x38bdf8, alpha: 0.85 });
      }
    }

    // 3. Effects (rings, particles, floating texts, slipstream tow lines)
    this.effectGfx.clear();
    for (let i = this.rings.length - 1; i >= 0; i--) {
      const r = this.rings[i];
      r.life -= dt;
      if (r.life <= 0) {
        this.rings.splice(i, 1);
        continue;
      }
      const p = 1 - r.life / r.maxLife;
      const curR = r.radius + (r.maxRadius - r.radius) * p;
      this.effectGfx.circle(r.x, r.y, curR).stroke({ width: r.width, color: r.color, alpha: 1 - p });
    }

    for (let i = this.particles.length - 1; i >= 0; i--) {
      const pt = this.particles[i];
      pt.life -= dt;
      if (pt.life <= 0) {
        this.particles.splice(i, 1);
        continue;
      }
      pt.x += pt.vx * dt;
      pt.y += pt.vy * dt;
      pt.vx *= 0.95;
      pt.vy *= 0.95;
      const alpha = pt.life / pt.maxLife;
      this.effectGfx.circle(pt.x, pt.y, pt.size * alpha).fill({ color: pt.color, alpha });
    }

    for (let i = this.floatingTexts.length - 1; i >= 0; i--) {
      const ft = this.floatingTexts[i];
      ft.life -= dt;
      if (ft.life <= 0) {
        this.worldLayer.removeChild(ft.label);
        ft.label.destroy();
        this.floatingTexts.splice(i, 1);
        continue;
      }
      ft.y -= 28 * dt;
      ft.label.position.set(ft.x, ft.y);
      ft.label.alpha = Math.max(0, Math.min(1, ft.life / ft.maxLife));
    }

    // 4. Smooth positions & player trails
    const activeIds = new Set<string>();
    const lerpFactor = Math.min(1, dt * 22);

    for (const p of state.players) {
      activeIds.add(p.id);
      let sp = this.smoothPositions.get(p.id);
      if (!sp) {
        sp = { x: p.x, y: p.y, vx: p.vx, vy: p.vy };
        this.smoothPositions.set(p.id, sp);
      } else {
        if (Math.hypot(p.x - sp.x, p.y - sp.y) > 150) {
          sp.x = p.x;
          sp.y = p.y;
          this.playerTrails.delete(p.id);
        } else {
          sp.x += (p.x - sp.x) * lerpFactor;
          sp.y += (p.y - sp.y) * lerpFactor;
        }
        sp.vx = p.vx;
        sp.vy = p.vy;
      }

      if (p.boostRemainingMs > 0) {
        let trail = this.playerTrails.get(p.id);
        if (!trail) {
          trail = [];
          this.playerTrails.set(p.id, trail);
        }
        trail.push({ x: sp.x, y: sp.y, vx: sp.vx, vy: sp.vy });
        if (trail.length > 8) {
          trail.shift();
        }
      } else {
        this.playerTrails.delete(p.id);
      }
    }

    // Slipstream tow lines (animated dashed line between chaser and front player)
    const slipOffset = (nowMs * 0.12) % 34;
    for (const p of state.players) {
      if (!p.isSlipstreaming || !p.slipstreamTargetId) continue;
      const sp = this.smoothPositions.get(p.id);
      const tp = this.smoothPositions.get(p.slipstreamTargetId);
      if (!sp || !tp) continue;
      this.drawDashedLine(this.effectGfx, sp.x, sp.y, tp.x, tp.y, 0x67e8f9, 0.78, 2.5, slipOffset);
    }

    // 5. Players & Boost Afterimage Trails
    this.playerGfx.clear();

    for (const p of state.players) {
      const sp = this.smoothPositions.get(p.id);
      if (!sp) continue;

      const colorNum = parseInt(p.color.replace('#', ''), 16) || 0x38bdf8;
      const isMe = p.id === this.myId;
      const r = isMe ? 13 : 11;

      // Boost afterimage trail (blinks during last 0.5s)
      if (p.boostRemainingMs > 0) {
        const trail = this.playerTrails.get(p.id);
        const blinkOk = p.boostRemainingMs > 500 || Math.sin(nowMs * 0.04) > 0;
        if (trail && blinkOk) {
          for (let i = 0; i < trail.length - 1; i++) {
            const sample = trail[i];
            const ratio = (i + 1) / trail.length;
            this.drawPlayerTriangle(this.playerGfx, sample.x, sample.y, sample.vx, sample.vy, r * 0.9, colorNum, ratio * 0.35, colorNum);
          }
        }
      }

      const blinkAlpha = p.invulnLeft > 0 ? (Math.sin(nowMs * 0.025) > 0 ? 0.35 : 0.95) : 1.0;

      if (isMe) {
        this.playerGfx.circle(sp.x, sp.y, 18).stroke({
          width: 2,
          color: p.boostRemainingMs > 0 ? 0x34d399 : 0xffffff,
          alpha: 0.78,
        });
      }

      this.drawPlayerTriangle(this.playerGfx, sp.x, sp.y, sp.vx, sp.vy, r, colorNum, blinkAlpha);

      const barW = 34;
      const barH = 4;
      const bx = sp.x - barW / 2;
      const by = sp.y - 24;
      const hpRatio = Math.max(0, Math.min(1, p.hp / p.maxHp));
      this.playerGfx.rect(bx, by, barW, barH).fill({ color: 0x1e293b, alpha: 0.9 });
      this.playerGfx.rect(bx, by, barW * hpRatio, barH).fill({
        color: hpRatio > 0.5 ? 0x22c55e : hpRatio > 0.25 ? 0xfbbf24 : 0xef4444,
        alpha: 0.95,
      });

      let label = this.playerLabels.get(p.id);
      if (!label) {
        label = new Text({
          text: p.name,
          style: {
            fontFamily: 'ui-sans-serif, system-ui, sans-serif',
            fontSize: 11,
            fontWeight: isMe ? 'bold' : 'normal',
            fill: isMe ? '#ffffff' : '#cbd5e1',
          },
        });
        label.anchor.set(0.5, 1);
        this.worldLayer.addChild(label);
        this.playerLabels.set(p.id, label);
      }
      label.text = `${p.name} (${p.kills})`;
      label.position.set(sp.x, sp.y - 27);
    }

    for (const [id, label] of this.playerLabels.entries()) {
      if (!activeIds.has(id)) {
        this.worldLayer.removeChild(label);
        label.destroy();
        this.playerLabels.delete(id);
        this.smoothPositions.delete(id);
        this.playerTrails.delete(id);
      }
    }

    // 6. Update DOM HUD + Canvas Bottom Gauge / Overlay
    this.syncDomHUD(state);
    this.renderCanvasHUD(state, me, vw, vh);
  }

  private syncDomHUD(state: StateMessage): void {
    if (!this.onHudUpdate) return;

    const secs = Math.ceil(state.roundTimeLeft);
    const min = Math.floor(secs / 60);
    const sec = secs % 60;
    const timeLabel =
      state.phase === 'playing'
        ? `TIME ${min.toString().padStart(2, '0')}:${sec.toString().padStart(2, '0')}`
        : `NEXT ${secs.toString().padStart(2, '0')}s`;

    const sorted = [...state.players].sort((a, b) => b.kills - a.kills || a.deaths - b.deaths).slice(0, 6);
    const rankings: HudRankingItem[] = sorted.map((p) => ({
      id: p.id,
      name: p.name,
      isBot: p.isBot,
      kills: p.kills,
      deaths: p.deaths,
      isMe: p.id === this.myId,
    }));

    const key = `${state.phase}|${timeLabel}|${rankings.map((r) => `${r.id}:${r.kills}:${r.deaths}`).join(',')}`;
    if (key !== this.lastHudKey) {
      this.lastHudKey = key;
      this.onHudUpdate({
        phase: state.phase,
        timeLabel,
        rankings,
      });
    }
  }

  private renderCanvasHUD(state: StateMessage, me: PlayerDTO | undefined, vw: number, vh: number): void {
    this.hudGfx.clear();

    if (me) {
      const panelW = 430;
      const panelH = 56;
      const px = (vw - panelW) / 2;
      const py = vh - panelH - 14;
      const borderColor = me.canCloseLoop ? 0x34d399 : me.edgeGauge >= 1 ? 0x38bdf8 : 0x334155;
      this.hudGfx
        .roundRect(px, py, panelW, panelH, 12)
        .fill({ color: 0x0f172a, alpha: 0.88 })
        .stroke({ width: 1.5, color: borderColor, alpha: 0.92 });

      const hpRatio = Math.max(0, Math.min(1, me.hp / me.maxHp));
      this.hudGfx.roundRect(px + 14, py + 12, 120, 10, 4).fill({ color: 0x1e293b });
      this.hudGfx.roundRect(px + 14, py + 12, 120 * hpRatio, 10, 4).fill({ color: 0x22c55e });

      const gRatio = Math.max(0, Math.min(1, me.edgeGauge));
      this.hudGfx.roundRect(px + 148, py + 12, 140, 10, 4).fill({ color: 0x1e293b });
      this.hudGfx
        .roundRect(px + 148, py + 12, 140 * gRatio, 10, 4)
        .fill({ color: gRatio >= 1 ? 0x38bdf8 : 0x6366f1 });

      const loopRatio = Math.max(0, Math.min(1, me.chainLength / 3));
      this.hudGfx.roundRect(px + 302, py + 12, 114, 10, 4).fill({ color: 0x1e293b });
      this.hudGfx
        .roundRect(px + 302, py + 12, 114 * loopRatio, 10, 4)
        .fill({ color: me.canCloseLoop ? 0x34d399 : 0x64748b });

      const nodeStatus = gRatio >= 1 ? 'ノード生成 OK' : `生成 ${Math.floor(gRatio * 100)}%`;
      const loopStatus = me.canCloseLoop
        ? '[右クリック/E] 切断OK!'
        : `チェーン ${me.chainLength}/3`;
      this.gaugeText.text = `HP ${me.hp}   |   ${nodeStatus}   |   ${loopStatus}`;
      this.gaugeText.position.set(px + 14, py + 31);
    }

    const secs = Math.ceil(state.roundTimeLeft);
    if (state.phase === 'intermission' && this.latestRoundEnd) {
      const re = this.latestRoundEnd;
      const top3 = re.rankings
        .slice(0, 3)
        .map((r) => `${r.rank}位 ${r.playerName} (${r.kills}撃破)`)
        .join('\n');
      this.overlayText.text = `ROUND FINISHED!\nWinner: ${re.winnerName}\n\n${top3}\n\n次のラウンドまで ${secs} 秒...`;
      this.overlayText.anchor.set(0.5);
      this.overlayText.position.set(vw / 2, vh / 2);

      this.hudGfx
        .roundRect(vw / 2 - 220, vh / 2 - 140, 440, 280, 16)
        .fill({ color: 0x020617, alpha: 0.88 })
        .stroke({ width: 2, color: 0x38bdf8, alpha: 0.9 });
    } else {
      this.overlayText.text = '';
    }
  }
}
