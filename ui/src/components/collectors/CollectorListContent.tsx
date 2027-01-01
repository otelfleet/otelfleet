import type { ReactNode } from 'react'
import { Button, Loader, Paper, Stack, Text } from '@mantine/core'
import type { CollectorListStatus } from '../../hooks/useCollectorList'
import { CollectorOnboardingPrompt } from './CollectorOnboardingPrompt'

interface CollectorListContentProps {
    count: number
    status: CollectorListStatus
    onRetry: () => Promise<unknown>
    fallbackMessage: string
    children: ReactNode
}

export function CollectorListContent({
    count, status, onRetry, fallbackMessage, children,
}: CollectorListContentProps) {
    if (count > 0) {
        return <>{children}</>
    }

    let content: ReactNode
    switch (status) {
        case 'loading':
            content = (
                <Stack role="status" align="center">
                    <Loader aria-label="Loading collectors" />
                </Stack>
            )
            break
        case 'error':
            content = (
                <Stack align="center">
                    <Text ta="center">Could not load collectors.</Text>
                    <Button onClick={() => { void onRetry() }}>Retry</Button>
                </Stack>
            )
            break
        case 'success':
            content = <CollectorOnboardingPrompt fallbackMessage={fallbackMessage} />
            break
    }

    return (
        <Paper flex={1} mih={0} radius="md" withBorder
            p={{ base: 'sm', sm: 'xl' }}
            style={{ display: 'flex', flexDirection: 'column', overflow: 'auto' }}>
            <Stack m="auto" w="100%" maw={480} align="center">
                {content}
            </Stack>
        </Paper>
    )
}
