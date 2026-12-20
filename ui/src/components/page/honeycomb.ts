const RADIUS_REM = 1.125;
const RADIUS = 18;
const CELL_WIDTH = Math.sqrt(3) * RADIUS;
const ROW_HEIGHT = 1.5 * RADIUS;
const TILE_WIDTH = CELL_WIDTH;
const TILE_HEIGHT = 2 * ROW_HEIGHT;
const ORIGIN_X = CELL_WIDTH / 4;
const ORIGIN_Y = RADIUS / 4;
const STROKE_WIDTH = 0.7;
const NODE_RADIUS = 1.1;
const SIDES = [0, 1, 2, 3, 4, 5];

type Point = [number, number];

function vertex(cx: number, cy: number, i: number): Point {
    const angle = (Math.PI / 180) * (60 * i - 90);
    return [cx + RADIUS * Math.cos(angle), cy + RADIUS * Math.sin(angle)];
}

function cellCentres(): Point[] {
    const centres: Point[] = [];
    for (let row = -1; row <= 2; row++) {
        const stagger = row & 1 ? CELL_WIDTH / 2 : 0;
        for (let col = -1; col <= 1; col++) {
            centres.push([ORIGIN_X + col * CELL_WIDTH + stagger, ORIGIN_Y + row * ROW_HEIGHT]);
        }
    }
    return centres;
}

function hexOutline([cx, cy]: Point): string {
    const points = SIDES.map((i) => vertex(cx, cy, i).map((v) => v.toFixed(2)).join(' '));
    return `M${points.join('L')}Z`;
}

function topNode([cx, cy]: Point): string {
    const [x, y] = vertex(cx, cy, 0);
    return `<circle cx="${x.toFixed(2)}" cy="${y.toFixed(2)}" r="${NODE_RADIUS}"/>`;
}

function honeycombTileSvg(): string {
    const centres = cellCentres();
    const outlines = centres.map(hexOutline).join('');
    const nodes = centres.map(topNode).join('');
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${TILE_WIDTH.toFixed(3)} ${TILE_HEIGHT}"><path d="${outlines}" stroke="black" stroke-width="${STROKE_WIDTH}" stroke-linejoin="round" fill="none"/>${nodes}</svg>`;
}

export const HONEYCOMB_MASK = `url("data:image/svg+xml,${encodeURIComponent(honeycombTileSvg())}")`;
export const HONEYCOMB_TILE_SIZE = `${((TILE_WIDTH / RADIUS) * RADIUS_REM).toFixed(4)}rem ${(TILE_HEIGHT / RADIUS) * RADIUS_REM}rem`;
