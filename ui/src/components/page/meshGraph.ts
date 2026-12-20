const WIDTH = 720;
const GRID = 20;
const ROWS = 12;
const HEIGHT = ROWS * GRID;
const JITTER = 0.5;
const SPAN = 640;
const SPARSE_KEEP = 0.2;
const KEEP_CURVE = 0.7;
const NODE_RADIUS = { sparse: 0.8, dense: 1.3 };
const EDGE_REACH = 600;
const EDGE_CURVE = 1.3;
const EDGE_WIDTH = 0.6;

type MeshNode = { x: number; y: number; density: number; alive: boolean; row: number };

function hash(i: number, j: number, k: number): number {
    const v = Math.sin(i * 127.1 + j * 311.7 + k * 74.7) * 43758.5453;
    return v - Math.floor(v);
}

function densityAt(x: number): number {
    return 1 - Math.min(1, Math.max(0, x / SPAN));
}

function meshNode(col: number, row: number): MeshNode {
    const wrapped = ((row % ROWS) + ROWS) % ROWS;
    const stagger = wrapped & 1 ? GRID / 2 : 0;
    const x = col * GRID + stagger + (hash(col, wrapped, 1) - 0.5) * GRID * JITTER;
    const y = row * GRID + (hash(col, wrapped, 2) - 0.5) * GRID * JITTER;
    const density = densityAt(x);
    const alive = hash(col, wrapped, 3) < keepProbability(density);
    return { x, y, density, alive, row: wrapped };
}

function keepProbability(density: number): number {
    return SPARSE_KEEP + (1 - SPARSE_KEEP) * Math.pow(density, KEEP_CURVE);
}

function neighbours(col: number, row: number, odd: boolean): [number, number][] {
    return [
        [col + 1, row],
        [odd ? col + 1 : col, row + 1],
        [odd ? col : col - 1, row + 1],
    ];
}

function edgeProbability(a: MeshNode, b: MeshNode): number {
    const midX = (a.x + b.x) / 2;
    return Math.pow(Math.max(0, 1 - midX / EDGE_REACH), EDGE_CURVE);
}

function nodeCircle(n: MeshNode): string {
    const r = NODE_RADIUS.sparse + (NODE_RADIUS.dense - NODE_RADIUS.sparse) * n.density;
    return `<circle cx="${n.x.toFixed(2)}" cy="${n.y.toFixed(2)}" r="${r.toFixed(2)}"/>`;
}

function meshSvg(): string {
    const cols = Math.ceil(WIDTH / GRID) + 1;
    const circles: string[] = [];
    const edges: string[] = [];
    for (let row = -1; row <= ROWS; row++) {
        for (let col = 0; col < cols; col++) {
            const n = meshNode(col, row);
            if (!n.alive) continue;
            circles.push(nodeCircle(n));
            neighbours(col, row, (n.row & 1) === 1).forEach(([nc, nr], k) => {
                const m = meshNode(nc, nr);
                if (m.alive && hash(col * 7 + k, n.row, 5) < edgeProbability(n, m)) {
                    edges.push(`M${n.x.toFixed(2)} ${n.y.toFixed(2)}L${m.x.toFixed(2)} ${m.y.toFixed(2)}`);
                }
            });
        }
    }
    return `<svg xmlns="http://www.w3.org/2000/svg" width="${WIDTH}" height="${HEIGHT}" viewBox="0 0 ${WIDTH} ${HEIGHT}"><path d="${edges.join('')}" stroke="black" stroke-width="${EDGE_WIDTH}" fill="none"/>${circles.join('')}</svg>`;
}

export const MESH_MASK = `url("data:image/svg+xml,${encodeURIComponent(meshSvg())}")`;
export const MESH_TILE_SIZE = `${WIDTH}px ${HEIGHT}px`;
