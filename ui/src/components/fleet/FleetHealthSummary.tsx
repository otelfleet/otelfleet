import type { ReactNode } from 'react';
import type { StatusTone } from '../StatusBadge';
import { ToneMeter } from './ToneMeter';
import { fleetRollup } from './fleetModel';
import type { FleetCollector } from './fleetModel';

export interface FleetHealthSummaryProps {
    collectors: FleetCollector[];
    activeTone?: StatusTone;
    onToneClick?: (tone: StatusTone) => void;
    rightSection?: ReactNode;
}

export function FleetHealthSummary({ collectors, activeTone, onToneClick, rightSection }: FleetHealthSummaryProps) {
    return (
        <ToneMeter
            counts={fleetRollup(collectors)}
            activeTone={activeTone}
            onSegmentClick={onToneClick}
            rightSection={rightSection}
        />
    );
}
