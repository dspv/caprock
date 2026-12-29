/**
 * A force-directed layout for Second Brain's graph (ADR-063), small enough
 * to own: many-body repulsion by Barnes–Hut (a quadtree, so 5,000 nodes cost
 * n·log n a tick, not n²), springs along the edges, and a pull to the
 * centre so islands stay on screen. The model is d3-force's, written out so
 * the dashboard takes no dependency for it. Two optional forces on top: an
 * anchor per node (d3's forceX/forceY towards a point of its own — Second
 * Brain pulls each memory towards its project, so projects read as
 * clusters) and a collision radius per node (d3's forceCollide — room for a
 * hub's label, so labels do not pile up). Per link, a strength and a rest
 * length of its own (d3's link.strength and link.distance); per node, a
 * fixed place (d3's fx/fy), for a node held by the pointer.
 *
 * With no anchors, the many-body force (which falls off as 1/d) against the
 * linear pull to the centre settles into an evenly filled disc whose radius
 * grows with the square root of the node count — the shape of a knowledge
 * graph in Obsidian, which Second Brain draws.
 *
 * Positions survive a new graph: a node already placed keeps its place, a
 * new one starts beside a neighbour, so a memory dropping in does not
 * reshuffle the picture.
 */

export interface SimNode {
  id: number
  x: number
  y: number
  vx: number
  vy: number
  /** Drawn radius; repulsion does not use it. */
  r: number
  /** An anchor this node is pulled towards with strength `pull` (0–1), if any. */
  ax?: number
  ay?: number
  pull?: number
  /** Collision radius: no other node's comes closer. Unset: no collision. */
  cr?: number
  /** A fixed place: while set, the node stays there and the rest move around it. */
  fx?: number
  fy?: number
}

export interface SimLink {
  /** Indexes into nodes. */
  s: number
  t: number
  /** Multiplies the link's strength (default 1): below 1, a looser tie. */
  w?: number
  /** Its own rest length, instead of the simulation's. */
  d?: number
}

export interface SimOptions {
  /** Many-body strength, negative to repel. */
  charge?: number
  /** Rest length of a spring. */
  distance?: number
  /** Pull towards (0, 0). */
  gravity?: number
  /** Barnes–Hut accuracy: larger is faster and coarser. */
  theta?: number
}

/** Below this a layout is settled. */
export const ALPHA_MIN = 0.002
const ALPHA_DECAY = 1 - Math.pow(ALPHA_MIN, 1 / 300)
const VELOCITY_DECAY = 0.4

/**
 * The quadtree, in flat arrays kept from one tick to the next: a tick makes
 * no objects. As an object per quad (two or three per node, three hundred
 * ticks to settle) the layout left the window about 100 MB of garbage every
 * time 2nd Brain opened (measured in WebKit, 2026-12-27). The arithmetic and
 * its order are those of the object tree, so the picture is the same.
 */
class QuadTree {
  /** Quads in use; 0 is the root. */
  private n = 0
  private x0 = new Float64Array(0)
  private y0 = new Float64Array(0)
  size = new Float64Array(0)
  /** Centre of mass and mass (node count). */
  cx = new Float64Array(0)
  cy = new Float64Array(0)
  mass = new Float64Array(0)
  /** A leaf's node index, -1 for an inner quad or an empty one. */
  body = new Int32Array(0)
  /** The first of the more nodes at the same leaf (coincident points), -1 for none; the rest follow in `next`. */
  extra = new Int32Array(0)
  /** Four to a quad, 0 for none (the root is nobody's kid); a leaf's first is -1. */
  kids = new Int32Array(0)
  /** Per node: the one after it in its leaf's list, -1 at the end. */
  next = new Int32Array(0)

  private grow(cap: number): void {
    const f = (a: Float64Array) => { const b = new Float64Array(cap); b.set(a); return b }
    const g = (a: Int32Array, k = 1) => { const b = new Int32Array(cap * k); b.set(a); return b }
    this.x0 = f(this.x0)
    this.y0 = f(this.y0)
    this.size = f(this.size)
    this.cx = f(this.cx)
    this.cy = f(this.cy)
    this.mass = f(this.mass)
    this.body = g(this.body)
    this.extra = g(this.extra)
    this.kids = g(this.kids, 4)
  }

  private quad(x0: number, y0: number, size: number): number {
    if (this.n === this.size.length) this.grow(Math.max(64, this.n * 2))
    const q = this.n++
    this.x0[q] = x0
    this.y0[q] = y0
    this.size[q] = size
    this.cx[q] = 0
    this.cy[q] = 0
    this.mass[q] = 0
    this.body[q] = -1
    this.extra[q] = -1
    this.kids[4 * q] = -1
    return q
  }

  build(nodes: readonly SimNode[], x0: number, y0: number, size: number): void {
    if (this.next.length < nodes.length) this.next = new Int32Array(nodes.length)
    this.n = 0
    this.quad(x0, y0, size)
    for (let i = 0; i < nodes.length; i++) this.insert(0, i, nodes, 0)
  }

  private insert(q: number, i: number, nodes: readonly SimNode[], depth: number): void {
    const n = nodes[i]!
    const leaf = this.kids[4 * q] === -1
    const m = this.mass[q]!
    if (leaf && m === 0) {
      this.body[q] = i
      this.mass[q] = 1
      this.cx[q] = n.x
      this.cy[q] = n.y
      return
    }
    // Update the aggregate on the way down.
    this.cx[q] = (this.cx[q]! * m + n.x) / (m + 1)
    this.cy[q] = (this.cy[q]! * m + n.y) / (m + 1)
    this.mass[q] = m + 1
    if (leaf) {
      // A leaf holding one body: split it, unless the two coincide or the tree
      // is already deep, when the leaf just carries both.
      const old = this.body[q]!
      const b = nodes[old]!
      if (depth > 24 || (Math.abs(b.x - n.x) < 1e-6 && Math.abs(b.y - n.y) < 1e-6)) {
        this.next[i] = -1
        let e = this.extra[q]!
        if (e === -1) this.extra[q] = i
        else {
          while (this.next[e] !== -1) e = this.next[e]!
          this.next[e] = i
        }
        return
      }
      this.body[q] = -1
      this.kids.fill(0, 4 * q, 4 * q + 4)
      this.place(q, old, nodes, depth)
      let e = this.extra[q]!
      this.extra[q] = -1
      while (e !== -1) {
        const after = this.next[e]!
        this.place(q, e, nodes, depth)
        e = after
      }
    }
    this.place(q, i, nodes, depth)
  }

  private place(q: number, i: number, nodes: readonly SimNode[], depth: number): void {
    const h = this.size[q]! / 2
    const n = nodes[i]!
    const right = n.x >= this.x0[q]! + h ? 1 : 0
    const down = n.y >= this.y0[q]! + h ? 1 : 0
    const k = 4 * q + right + 2 * down
    let c = this.kids[k]!
    if (c === 0) {
      c = this.quad(this.x0[q]! + right * h, this.y0[q]! + down * h, h)
      this.kids[k] = c
    }
    this.insert(c, i, nodes, depth + 1)
  }

  /** Whether node i is one of leaf q's. */
  holds(q: number, i: number): boolean {
    if (this.body[q] === i) return true
    for (let e = this.extra[q]!; e !== -1; e = this.next[e]!) if (e === i) return true
    return false
  }
}

export class Simulation {
  readonly nodes: SimNode[]
  readonly links: SimLink[]
  alpha = 1
  private readonly charge: number
  private readonly distance: number
  private readonly gravity: number
  private readonly theta2: number
  private readonly bias: Float64Array
  private readonly strength: Float64Array
  private readonly tree = new QuadTree()
  /** repel's stack of quads still to look at. */
  private readonly stack: number[] = []
  /** collide's grid: the first node of each cell, and per node the next in its cell. */
  private readonly cells = new Map<number, number>()
  private readonly inCell: Int32Array

  constructor(nodes: SimNode[], links: SimLink[], o: SimOptions = {}) {
    this.nodes = nodes
    this.links = links
    this.charge = o.charge ?? -40
    this.distance = o.distance ?? 30
    this.gravity = o.gravity ?? 0.04
    this.theta2 = (o.theta ?? 0.9) ** 2
    const count = new Float64Array(nodes.length)
    for (const l of links) {
      count[l.s] = count[l.s]! + 1
      count[l.t] = count[l.t]! + 1
    }
    this.bias = new Float64Array(links.length)
    this.strength = new Float64Array(links.length)
    this.inCell = new Int32Array(nodes.length)
    links.forEach((l, i) => {
      this.bias[i] = count[l.s]! / (count[l.s]! + count[l.t]!)
      this.strength[i] = (l.w ?? 1) / Math.min(count[l.s]!, count[l.t]!)
    })
  }

  /** Settled enough to stop drawing frames for it. */
  get done(): boolean {
    return this.alpha < ALPHA_MIN
  }

  /** Wake it again, as after new nodes arrive. */
  reheat(alpha = 0.6): void {
    this.alpha = Math.max(this.alpha, alpha)
  }

  tick(): void {
    const { nodes, links, alpha } = this
    if (nodes.length === 0) return
    // Springs.
    for (let i = 0; i < links.length; i++) {
      const s = nodes[links[i]!.s]!
      const t = nodes[links[i]!.t]!
      let dx = t.x + t.vx - s.x - s.vx
      let dy = t.y + t.vy - s.y - s.vy
      if (dx === 0 && dy === 0) {
        dx = 1e-3
        dy = 1e-3
      }
      const len = Math.sqrt(dx * dx + dy * dy)
      const f = ((len - (links[i]!.d ?? this.distance)) / len) * alpha * this.strength[i]!
      dx *= f
      dy *= f
      const b = this.bias[i]!
      t.vx -= dx * b
      t.vy -= dy * b
      s.vx += dx * (1 - b)
      s.vy += dy * (1 - b)
    }
    // Repulsion, by the quadtree.
    let x0 = Infinity
    let y0 = Infinity
    let x1 = -Infinity
    let y1 = -Infinity
    for (const n of nodes) {
      if (n.x < x0) x0 = n.x
      if (n.y < y0) y0 = n.y
      if (n.x > x1) x1 = n.x
      if (n.y > y1) y1 = n.y
    }
    const size = Math.max(x1 - x0, y1 - y0, 1) + 1
    this.tree.build(nodes, x0, y0, size)
    const k = this.charge * alpha
    for (let i = 0; i < nodes.length; i++) this.repel(i, k)
    this.collide()
    // Gravity and anchors, then move.
    const g = this.gravity * alpha
    for (const n of nodes) {
      if (n.pull && n.ax !== undefined && n.ay !== undefined) {
        n.vx += (n.ax - n.x) * n.pull * alpha
        n.vy += (n.ay - n.y) * n.pull * alpha
      } else {
        n.vx -= n.x * g
        n.vy -= n.y * g
      }
      if (n.fx !== undefined && n.fy !== undefined) {
        n.x = n.fx
        n.y = n.fy
        n.vx = 0
        n.vy = 0
        continue
      }
      n.vx *= 1 - VELOCITY_DECAY
      n.vy *= 1 - VELOCITY_DECAY
      n.x += n.vx
      n.y += n.vy
    }
    this.alpha += (0 - this.alpha) * ALPHA_DECAY
  }

  /**
   * Pushes apart nodes whose collision circles overlap, through a grid of
   * cells as wide as the largest circle, so it costs about n a tick.
   */
  private collide(): void {
    const { nodes } = this
    let most = 0
    for (const n of nodes) if (n.cr && n.cr > most) most = n.cr
    if (most <= 0) return
    const cell = most * 2
    // A cell's list runs in node order, so it is filled from the last.
    const { cells, inCell } = this
    cells.clear()
    for (let i = nodes.length - 1; i >= 0; i--) {
      const n = nodes[i]!
      if (!n.cr) continue
      const key = cellKey(Math.floor(n.x / cell), Math.floor(n.y / cell))
      inCell[i] = cells.get(key) ?? -1
      cells.set(key, i)
    }
    for (let i = 0; i < nodes.length; i++) {
      const a = nodes[i]!
      if (!a.cr) continue
      const gx = Math.floor(a.x / cell)
      const gy = Math.floor(a.y / cell)
      for (let ox = -1; ox <= 1; ox++) {
        for (let oy = -1; oy <= 1; oy++) {
          for (let j = cells.get(cellKey(gx + ox, gy + oy)) ?? -1; j !== -1; j = inCell[j]!) {
            if (j <= i) continue
            const b = nodes[j]!
            const min = a.cr + (b.cr ?? 0)
            let dx = b.x + b.vx - a.x - a.vx
            let dy = b.y + b.vy - a.y - a.vy
            let d2 = dx * dx + dy * dy
            if (d2 >= min * min) continue
            if (d2 === 0) {
              dx = ((i % 3) - 1) * 0.1 || 0.1
              dy = ((j % 3) - 1) * 0.1 || 0.1
              d2 = dx * dx + dy * dy
            }
            const d = Math.sqrt(d2)
            const f = ((min - d) / d) * 0.5
            dx *= f
            dy *= f
            // The bigger one moves less.
            const wa = (b.cr ?? 0) ** 2 / ((a.cr ** 2) + (b.cr ?? 0) ** 2 || 1)
            a.vx -= dx * wa
            a.vy -= dy * wa
            b.vx += dx * (1 - wa)
            b.vy += dy * (1 - wa)
          }
        }
      }
    }
  }

  private repel(i: number, k: number): void {
    const n = this.nodes[i]!
    const { stack, tree, theta2 } = this
    const { kids, mass: masses, size, cx, cy } = tree
    stack.push(0)
    while (stack.length) {
      const c = stack.pop()!
      let mass = masses[c]!
      if (mass === 0) continue
      let dx = cx[c]! - n.x
      let dy = cy[c]! - n.y
      let d2 = dx * dx + dy * dy
      const leaf = kids[4 * c] === -1
      if (!leaf && (size[c]! * size[c]!) / Math.max(d2, 1e-9) >= theta2) {
        for (let q = 4 * c; q < 4 * c + 4; q++) if (kids[q] !== 0) stack.push(kids[q]!)
        continue
      }
      if (leaf && tree.holds(c, i)) {
        // The node itself is in this leaf: the rest of the leaf, if any,
        // pushes it from a jittered point so coincident nodes part.
        mass -= 1
        if (mass <= 0) continue
        dx = (i % 7) - 3 || 1
        dy = (i % 5) - 2 || 1
        d2 = dx * dx + dy * dy
      }
      if (d2 < 1) d2 = 1
      const f = (k * mass) / d2
      n.vx += dx * f
      n.vy += dy * f
    }
  }
}

/** One number for a grid cell; cells are a circle wide, so 2^20 each way is far past any layout. */
function cellKey(x: number, y: number): number {
  return (x + 1048576) * 2097152 + (y + 1048576)
}

/** The bounding box of nodes, for fitting a view to them. */
export function bounds(nodes: readonly SimNode[]): { x0: number; y0: number; x1: number; y1: number } {
  let x0 = Infinity
  let y0 = Infinity
  let x1 = -Infinity
  let y1 = -Infinity
  for (const n of nodes) {
    x0 = Math.min(x0, n.x - n.r)
    y0 = Math.min(y0, n.y - n.r)
    x1 = Math.max(x1, n.x + n.r)
    y1 = Math.max(y1, n.y + n.r)
  }
  if (!isFinite(x0)) return { x0: -1, y0: -1, x1: 1, y1: 1 }
  return { x0, y0, x1, y1 }
}

/**
 * Nodes for a graph, keeping the places of the ones already laid out
 * (`prev`), and starting a new one next to a neighbour already placed, else
 * on a phyllotaxis spiral (an even, deterministic spread).
 */
export function seed(
  ids: readonly number[],
  radius: (i: number) => number,
  links: readonly SimLink[],
  prev: ReadonlyMap<number, { x: number; y: number }>,
): SimNode[] {
  const nodes: SimNode[] = ids.map((id, i) => {
    const p = prev.get(id)
    return { id, x: p?.x ?? NaN, y: p?.y ?? NaN, vx: 0, vy: 0, r: radius(i) }
  })
  const nb: number[][] = ids.map(() => [])
  for (const l of links) {
    nb[l.s]!.push(l.t)
    nb[l.t]!.push(l.s)
  }
  const step = Math.PI * (3 - Math.sqrt(5))
  nodes.forEach((n, i) => {
    if (!isNaN(n.x)) return
    const near = nb[i]!.map((j) => nodes[j]!).find((m) => !isNaN(m.x))
    if (near) {
      const a = (i * step) % (2 * Math.PI)
      n.x = near.x + Math.cos(a) * 12
      n.y = near.y + Math.sin(a) * 12
      return
    }
    const r = 10 * Math.sqrt(0.5 + i)
    n.x = r * Math.cos(i * step)
    n.y = r * Math.sin(i * step)
  })
  return nodes
}

/**
 * Turns a layout about its middle so that its longer side lies flat: a
 * layout has no way up of its own, and a wide, low box shows one lying down
 * nearly twice as large. Distances are kept, so it stays settled.
 */
export function layFlat(nodes: readonly SimNode[]): void {
  if (nodes.length < 2) return
  let mx = 0
  let my = 0
  for (const n of nodes) { mx += n.x / nodes.length; my += n.y / nodes.length }
  let xx = 0
  let yy = 0
  let xy = 0
  for (const n of nodes) {
    xx += (n.x - mx) ** 2
    yy += (n.y - my) ** 2
    xy += (n.x - mx) * (n.y - my)
  }
  const a = -0.5 * Math.atan2(2 * xy, xx - yy)
  const c = Math.cos(a)
  const s = Math.sin(a)
  for (const n of nodes) {
    const x = n.x - mx
    const y = n.y - my
    const { vx, vy } = n
    n.x = x * c - y * s
    n.y = x * s + y * c
    n.vx = vx * c - vy * s
    n.vy = vx * s + vy * c
  }
}
