import { Box, Popover, Stack, Text } from '@mantine/core';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { FocusEvent, KeyboardEvent, MouseEvent } from 'react';
import type { StatusTone } from '../StatusBadge';
import { CollectorHoverCard } from './CollectorHoverCard';
import { HeatmapCell } from './HeatmapCell';
import type { HeatmapDensity } from './HeatmapCell';
import { collectorTone, sortExceptionsFirst } from './fleetModel';
import type { FleetCollector } from './fleetModel';

export interface FleetHeatmapProps {
    collectors: FleetCollector[];
    density: HeatmapDensity;
    groupBy?: string;
    filterTone?: StatusTone;
    selectedId?: string;
    onSelect: (id: string) => void;
}

interface Anchor {
    id: string;
    left: number;
    top: number;
    width: number;
    height: number;
}

const GRID: Record<HeatmapDensity, { columns: string; gap: number }> = {
    dot: { columns: 'repeat(auto-fill, 10px)', gap: 3 },
    tile: { columns: 'repeat(auto-fill, 56px)', gap: 6 },
    card: { columns: 'repeat(auto-fill, minmax(260px, 1fr))', gap: 12 },
};

const CELL_SELECTOR = 'button[data-collector-id]';

function measure(cell: HTMLElement): Anchor {
    return {
        id: cell.dataset.collectorId!,
        left: cell.offsetLeft,
        top: cell.offsetTop,
        width: cell.offsetWidth,
        height: cell.offsetHeight,
    };
}

function sameAnchor(a: Anchor | undefined, b: Anchor): boolean {
    return !!a && a.id === b.id && a.left === b.left && a.top === b.top && a.width === b.width && a.height === b.height;
}
const UNLABELLED = 'Unlabelled';

function groupCollectors(collectors: FleetCollector[], groupBy?: string): { title?: string; items: FleetCollector[] }[] {
    if (!groupBy) return [{ items: collectors }];
    const groups = new Map<string, FleetCollector[]>();
    for (const c of collectors) {
        const key = c.labels[groupBy] ?? UNLABELLED;
        groups.set(key, [...(groups.get(key) ?? []), c]);
    }
    return [...groups.entries()]
        .sort(([a], [b]) => (a === UNLABELLED ? 1 : b === UNLABELLED ? -1 : a.localeCompare(b)))
        .map(([title, items]) => ({ title, items }));
}

function cellOf(target: EventTarget): HTMLButtonElement | null {
    return target instanceof Element ? target.closest<HTMLButtonElement>(CELL_SELECTOR) : null;
}

function neighbour(cells: HTMLElement[], current: HTMLElement, key: string): HTMLElement | undefined {
    const index = cells.indexOf(current);
    if (key === 'ArrowRight') return cells[index + 1];
    if (key === 'ArrowLeft') return cells[index - 1];
    const from = current.getBoundingClientRect();
    const down = key === 'ArrowDown';
    const candidates = cells
        .map((el) => ({ el, rect: el.getBoundingClientRect() }))
        .filter(({ rect }) => (down ? rect.top > from.top + 1 : rect.top < from.top - 1));
    if (candidates.length === 0) return undefined;
    const rowTop = down
        ? Math.min(...candidates.map(({ rect }) => rect.top))
        : Math.max(...candidates.map(({ rect }) => rect.top));
    return candidates
        .filter(({ rect }) => rect.top === rowTop)
        .reduce((best, c) => (Math.abs(c.rect.left - from.left) < Math.abs(best.rect.left - from.left) ? c : best)).el;
}

export function FleetHeatmap({ collectors, density, groupBy, filterTone, selectedId, onSelect }: FleetHeatmapProps) {
    const [focusId, setFocusId] = useState<string>();
    const [anchor, setAnchor] = useState<Anchor>();

    const visible = useMemo(
        () => sortExceptionsFirst(collectors).filter((c) => !filterTone || collectorTone(c) === filterTone),
        [collectors, filterTone],
    );
    const groups = useMemo(() => groupCollectors(visible, groupBy), [visible, groupBy]);
    const byId = useMemo(() => new Map(visible.map((c) => [c.id, c])), [visible]);
    const tabbableId = visible.some((c) => c.id === focusId) ? focusId : visible[0]?.id;
    const hovered = anchor && density !== 'card' ? byId.get(anchor.id) : undefined;

    const rootRef = useRef<HTMLDivElement>(null);
    const empty = visible.length === 0;

    const showAnchor = (cell: HTMLElement | null) => {
        if (!cell) return;
        const next = measure(cell);
        setAnchor((prev) => (sameAnchor(prev, next) ? prev : next));
    };

    // The grid reflows without a new mouseover when its container resizes (e.g. the collector pane opens).
    useEffect(() => {
        const root = rootRef.current;
        if (!root) return;
        const observer = new ResizeObserver(() => {
            setAnchor((prev) => {
                if (!prev) return prev;
                const cell = root.querySelector<HTMLElement>(`${CELL_SELECTOR}[data-collector-id="${CSS.escape(prev.id)}"]`);
                if (!cell) return undefined;
                const next = measure(cell);
                return sameAnchor(prev, next) ? prev : next;
            });
        });
        observer.observe(root);
        return () => observer.disconnect();
    }, [empty]);

    const handleClick = (e: MouseEvent<HTMLElement>) => {
        const cell = cellOf(e.target);
        if (cell) onSelect(cell.dataset.collectorId!);
    };

    const handleFocus = (e: FocusEvent<HTMLElement>) => {
        const cell = cellOf(e.target);
        if (!cell) return;
        setFocusId(cell.dataset.collectorId);
        showAnchor(cell);
    };

    const handleKeyDown = (e: KeyboardEvent<HTMLElement>) => {
        const cell = cellOf(e.target);
        if (!cell || !e.key.startsWith('Arrow')) return;
        const cells = [...e.currentTarget.querySelectorAll<HTMLElement>(CELL_SELECTOR)];
        const next = neighbour(cells, cell, e.key);
        if (next) {
            e.preventDefault();
            next.focus();
        }
    };

    if (empty) {
        return (
            <Text span size="sm" c="dimmed">
                No collectors
            </Text>
        );
    }

    return (
        <Box
            ref={rootRef}
            pos="relative"
            onClick={handleClick}
            onFocus={handleFocus}
            onBlur={() => setAnchor(undefined)}
            onKeyDown={handleKeyDown}
            onMouseOver={(e) => showAnchor(cellOf(e.target))}
            onMouseLeave={() => setAnchor(undefined)}
        >
            <Popover opened={!!hovered} position="right-start" offset={8} withinPortal keepMounted={false}>
                <Popover.Target>
                    <Box
                        component="span"
                        pos="absolute"
                        left={anchor?.left}
                        top={anchor?.top}
                        w={anchor?.width}
                        h={anchor?.height}
                        style={{ pointerEvents: 'none' }}
                    />
                </Popover.Target>
                <Popover.Dropdown p={0} bd={0} bg="transparent" style={{ boxShadow: 'none', pointerEvents: 'none' }}>
                    {hovered && <CollectorHoverCard collector={hovered} />}
                </Popover.Dropdown>
            </Popover>
            <Stack gap={groupBy ? 16 : 0}>
                {groups.map(({ title, items }) => (
                    <section key={title ?? ''} aria-label={title}>
                        {title !== undefined && (
                            <Text component="h3" fz={13} fw={600} m={0} mb={8} style={{ fontVariantNumeric: 'tabular-nums' }}>
                                {title}
                                <Text span ml={8} size="xs" fw={400} c="dimmed">
                                    {items.length}
                                </Text>
                            </Text>
                        )}
                        <Box
                            display="grid"
                            data-density={density}
                            style={{ gridTemplateColumns: GRID[density].columns, gap: GRID[density].gap }}
                        >
                            {items.map((c) => (
                                <HeatmapCell
                                    key={c.id}
                                    collector={c}
                                    density={density}
                                    selected={c.id === selectedId}
                                    tabIndex={c.id === tabbableId ? 0 : -1}
                                />
                            ))}
                        </Box>
                    </section>
                ))}
            </Stack>
        </Box>
    );
}
