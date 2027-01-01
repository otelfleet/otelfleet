import { CollectorService } from '../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type { CollectorView } from '../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { useClient } from '../api';
import { useState, useCallback, useMemo } from 'react';
import { notifyGRPCError } from '../api/notifications';
import { Text, Button, Group, Modal, Stack } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { CheckCircledIcon } from '@radix-ui/react-icons';
import { Table } from '../components/Table'
import { PageHeader } from '../components/page/PageHeader'
import { buildAgentColumns } from '../components/agents/agentColumns'
import { useQueryClient } from '@tanstack/react-query'
import { collectorListQueryKey, useCollectorList } from '../hooks/useCollectorList'
import { CollectorListContent } from '../components/collectors/CollectorListContent'

export const AgentPage = () => {
    const agentClient = useClient(CollectorService);

    const { collectors: agentsState, status, reload } = useCollectorList(
        agentClient, 'Failed to list agents',
    );
    const queryClient = useQueryClient();
    const [deleteModalOpened, { open: openDeleteModal, close: closeDeleteModal }] = useDisclosure(false);
    const [agentToDelete, setAgentToDelete] = useState<{ id: string; name: string } | null>(null);
    const [deleting, setDeleting] = useState(false);

    const handleDeleteAgent = useCallback(async () => {
        if (!agentToDelete) return;
        setDeleting(true);
        try {
            await agentClient.deleteCollector({ collectorId: agentToDelete.id });
            notifications.show({
                title: 'Agent Deleted',
                message: `Agent "${agentToDelete.name}" has been deleted`,
                color: 'green',
                icon: <CheckCircledIcon />,
            });
            void queryClient.invalidateQueries(
                { queryKey: collectorListQueryKey, exact: true, refetchType: 'active' },
                { cancelRefetch: true },
            );
        } catch (error) {
            notifyGRPCError("Failed to delete agent", error);
        } finally {
            setDeleting(false);
            closeDeleteModal();
            setAgentToDelete(null);
        }
    }, [agentClient, agentToDelete, queryClient, closeDeleteModal]);

    const confirmDelete = useCallback((agentId: string, agentName: string) => {
        setAgentToDelete({ id: agentId, name: agentName });
        openDeleteModal();
    }, [openDeleteModal]);

    const agentColumns = useMemo(
        () => buildAgentColumns({ onDelete: confirmDelete }),
        [confirmDelete]
    );

    return (
        <>
            <PageHeader title="Deployments" />
            <CollectorListContent
                count={agentsState.length}
                status={status}
                onRetry={reload}
                fallbackMessage="Connect collectors to see your deployments"
            >
                <Table<CollectorView>
                    data={agentsState}
                    columns={agentColumns}
                    rowKey={(row) => row.desc?.id ?? ''}
                    expandedContent={(row) => {
                        const error = row.status?.health?.lastError;
                        if (!error) return null;
                        return (
                            <Text size="sm" c="red">
                                {error}
                            </Text>
                        );
                    }}
                />
            </CollectorListContent>

            {/* Delete Agent Confirmation Modal */}
            <Modal opened={deleteModalOpened} onClose={closeDeleteModal} title="Delete Agent" centered>
                <Stack gap="md">
                    <Text size="sm">
                        Are you sure you want to delete agent <Text span fw={700}>{agentToDelete?.name}</Text>?
                    </Text>
                    <Text size="sm" c="dimmed">
                        This will permanently remove the agent and all its associated data including
                        health status, configuration state, and connection history. This action cannot be undone.
                    </Text>
                    <Group justify="flex-end" mt="md">
                        <Button variant="default" onClick={closeDeleteModal}>Cancel</Button>
                        <Button variant="filled" color="red" onClick={handleDeleteAgent} loading={deleting}>
                            Delete Agent
                        </Button>
                    </Group>
                </Stack>
            </Modal>
        </>
    );
}