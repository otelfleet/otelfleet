import { useMemo } from 'react';
import { Stack } from '@mantine/core';
import { CollectorService } from '../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { useClient } from '../api';
import { FleetExplorer } from '../components/fleet/FleetExplorer';
import { toFleetCollector } from '../components/fleet/fleetModel';
import { useCollectorList } from '../hooks/useCollectorList';
import { CollectorListContent } from '../components/collectors/CollectorListContent';

export const ExplorerPage = () => {
    const collectorClient = useClient(CollectorService);
    const { collectors, status, reload } = useCollectorList(
        collectorClient, 'Failed to list collectors',
    );
    const fleet = useMemo(() => collectors.map(toFleetCollector), [collectors]);

    return (
        <Stack gap="lg" style={{ flex: 1, minHeight: 0 }}>
            <CollectorListContent
                count={collectors.length}
                status={status}
                onRetry={reload}
                fallbackMessage="Connect collectors to see an overview of your fleet"
            >
                <FleetExplorer collectors={fleet} />
            </CollectorListContent>
        </Stack>
    );
};
