import { Box, CloseButton, Divider, Group, Paper, Stack, Text } from '@mantine/core';
import { useHotkeys } from '@mantine/hooks';
import { useState } from 'react';
import type { ReactNode } from 'react';
import type { StatusTone } from '../StatusBadge';
import { CapabilityGroups } from './CapabilityGroups';
import { CollectorCard } from './CollectorCard';
import { ComponentHealthList } from './ComponentHealthList';
import { ComponentInspector } from './ComponentInspector';
import { DensityControl } from './DensityControl';
import { FleetHealthSummary } from './FleetHealthSummary';
import { FleetHeatmap } from './FleetHeatmap';
import type { HeatmapDensity } from './HeatmapCell';
import { SignalHealthStrip } from './SignalHealthStrip';
import type { FleetCollector } from './fleetModel';

export interface FleetExplorerProps {
    collectors: FleetCollector[];
    groupBy?: string;
}

function Section({ title, children }: { title: string; children: ReactNode }) {
    return (
        <Box component="section" p={12}>
            <Text component="h3" size="xs" fw={500} c="dimmed" m={0} mb={8}>
                {title}
            </Text>
            {children}
        </Box>
    );
}

function CollectorPane({ collector, onClose }: { collector: FleetCollector; onClose: () => void }) {
    const [componentId, setComponentId] = useState<string>();
    useHotkeys([['Escape', onClose]]);
    const component = collector.components.find((c) => c.id === componentId);

    return (
        <Paper component="aside" aria-label="Collector" w={400} style={{ flexShrink: 0, overflow: 'auto' }}>
            <Group p={12} gap={8} align="flex-start" wrap="nowrap">
                <Box flex={1} miw={0}>
                    <CollectorCard collector={collector} bare />
                </Box>
                <CloseButton size="sm" aria-label="Close collector" onClick={onClose} />
            </Group>
            <Divider />
            <Section title="Signals">
                <SignalHealthStrip collector={collector} />
            </Section>
            <Divider />
            <Section title="Components">
                <ComponentHealthList
                    components={collector.components}
                    selectedId={componentId}
                    onSelect={(c) => setComponentId(c.id === componentId ? undefined : c.id)}
                />
                {component && (
                    <>
                        <Divider my={12} />
                        <ComponentInspector component={component} />
                    </>
                )}
            </Section>
            <Divider />
            <Section title="Capabilities">
                <CapabilityGroups capabilities={collector.capabilities} />
            </Section>
        </Paper>
    );
}

function selectDefaultExplorerDensity(collectorCount : number)  : HeatmapDensity{
    if (collectorCount < 10) {
        return 'card'
    } else if (collectorCount < 100) {
        return 'tile'
    } else {
        return 'dot'
    }
}

export function FleetExplorer({ collectors, groupBy }: FleetExplorerProps) {
    const [activeTone, setActiveTone] = useState<StatusTone>();
    const [selectedId, setSelectedId] = useState<string>();
    const [density, setDensity] = useState<HeatmapDensity>(selectDefaultExplorerDensity(collectors.length));
    const selected = collectors.find((c) => c.id === selectedId);

    return (
        <Stack gap={12} flex={1} mih={0} style={{ overflow: 'hidden' }}>
            <FleetHealthSummary
                collectors={collectors}
                activeTone={activeTone}
                onToneClick={(tone) => setActiveTone(activeTone === tone ? undefined : tone)}
                rightSection={<DensityControl value={density} onChange={setDensity} />}
            />
            <Group gap={12} align="stretch" wrap="nowrap" flex={1} mih={0}>
                <Paper p={12} flex={1} miw={0} style={{ overflow: 'auto' }}>
                    <FleetHeatmap
                        collectors={collectors}
                        density={density}
                        groupBy={groupBy}
                        filterTone={activeTone}
                        selectedId={selectedId}
                        onSelect={setSelectedId}
                    />
                </Paper>
                {selected && <CollectorPane key={selected.id} collector={selected} onClose={() => setSelectedId(undefined)} />}
            </Group>
        </Stack>
    );
}
