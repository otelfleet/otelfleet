import { SegmentedControl } from '@mantine/core';
import type { HeatmapDensity } from './HeatmapCell';

const DENSITIES: { label: string; value: HeatmapDensity }[] = [
    { label: 'Dot', value: 'dot' },
    { label: 'Tile', value: 'tile' },
    { label: 'Card', value: 'card' },
];

export interface DensityControlProps {
    value: HeatmapDensity;
    onChange: (density: HeatmapDensity) => void;
}

export function DensityControl({ value, onChange }: DensityControlProps) {
    return (
        <SegmentedControl
            size="xs"
            aria-label="Density"
            data={DENSITIES}
            value={value}
            onChange={(v) => onChange(v as HeatmapDensity)}
        />
    );
}
