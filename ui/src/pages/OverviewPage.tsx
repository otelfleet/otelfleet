import { useCallback, useEffect, useState } from 'react';
import { Stack, Text } from '@mantine/core';
import { CollectorService } from '../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { useClient } from '../api';
import { notifyGRPCError } from '../api/notifications';
import { FleetExplorer } from '../components/fleet/FleetExplorer';
import { toFleetCollector } from '../components/fleet/fleetModel';
import type { FleetCollector } from '../components/fleet/fleetModel';

export const ExplorerPage = () => {
    const collectorClient = useClient(CollectorService);
    const [collectors, setCollectors] = useState<FleetCollector[]>([]);

    const loadCollectors = useCallback(async () => {
        try {
            // FIXME: slow
            const response = await collectorClient.listCollectors({ withStatus: true });
            setCollectors(response.collectors.map(toFleetCollector));
        } catch (error) {
            notifyGRPCError('Failed to list collectors', error);
        }
    }, [collectorClient]);

    useEffect(() => {
        loadCollectors();
    }, [loadCollectors]);

    return (
        <Stack gap="lg" style={{ flex: 1, minHeight: 0 }}>
            {collectors.length == 0 ? (
                // TODO : goto bootstrap collector and differentiate between errors
                <Text> TODO : guide user to bootstrap a collector </Text>
            ) : (

                <FleetExplorer collectors={collectors} />
            )}
        </Stack>
    );
};
