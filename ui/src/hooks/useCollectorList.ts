import { useQuery } from '@tanstack/react-query'
import type { Client } from '@connectrpc/connect'
import type { CollectorView, CollectorService } from '../gen/api/pkg/api/deployment/v1alpha1/deployment_pb'
import { notifyGRPCError } from '../api/notifications'

export const collectorListQueryKey = ['collectors', 'list', { withStatus: true }] as const

export type CollectorListStatus = 'loading' | 'success' | 'error'

interface CollectorListResult {
    status: CollectorListStatus
    collectors: CollectorView[]
    reload: () => Promise<unknown>
}

const emptyCollectors: CollectorView[] = []

export function useCollectorList(
    client: Pick<Client<typeof CollectorService>, 'listCollectors'>,
    errorTitle: string,
): CollectorListResult {
    const query = useQuery({
        queryKey: collectorListQueryKey,
        queryFn: async ({ signal }) => {
            const response = await client.listCollectors({ withStatus: true }, { signal })
            return response.collectors
        },
        staleTime: 0,
        cacheTime: 30 * 1000,
        refetchOnMount: 'always',
        refetchOnReconnect: false,
        networkMode: 'always',
        onError: (error) => notifyGRPCError(errorTitle, error),
    })

    return {
        status: query.isFetching ? 'loading' : query.status,
        collectors: query.data ?? emptyCollectors,
        reload: query.refetch,
    }
}
