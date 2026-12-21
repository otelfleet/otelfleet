import { Paper } from '@mantine/core';
import { CollectorCard } from './CollectorCard';
import type { FleetCollector } from './fleetModel';

export interface CollectorHoverCardProps {
    collector: FleetCollector;
}

export function CollectorHoverCard({ collector }: CollectorHoverCardProps) {
    return (
        <Paper w={280} p={12} style={{ boxShadow: 'var(--fleet-overlay-shadow)' }}>
            <CollectorCard collector={collector} expanded bare />
        </Paper>
    );
}
