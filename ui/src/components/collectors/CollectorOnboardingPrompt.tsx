import { useEffect, useRef, useState } from 'react'
import { Anchor, Button, Stack, Text, Title } from '@mantine/core'
import { Link } from '@tanstack/react-router'

interface CollectorOnboardingPromptProps {
    fallbackMessage: string
}

export function CollectorOnboardingPrompt({
    fallbackMessage,
}: CollectorOnboardingPromptProps) {
    const [skipped, setSkipped] = useState(false)
    const fallbackLink = useRef<HTMLAnchorElement>(null)

    useEffect(() => {
        if (skipped) fallbackLink.current?.focus()
    }, [skipped])

    if (skipped) {
        return (
            <Stack align="center" gap="xs" w="100%">
                <Text c="dimmed" ta="center">{fallbackMessage}</Text>
                <Anchor ref={fallbackLink} component={Link} to="/onboarding" size="sm">
                    Connect a collector
                </Anchor>
            </Stack>
        )
    }

    return (
        <Stack align="center" gap="lg" w="100%">
            <Title order={2} ta="center">Connect your first collector</Title>
            <Text c="dimmed" ta="center">
                Connect an OpenTelemetry Collector to your control plane.
            </Text>
            <Stack w="100%" maw={320} gap="xs">
                <Button component={Link} to="/onboarding"
                    variant="filled" size="xl" autoContrast fullWidth>
                    Connect a collector
                </Button>
                <Button type="button" variant="subtle" color="gray"
                    size="md" fullWidth onClick={() => setSkipped(true)}>
                    Skip for now
                </Button>
            </Stack>
        </Stack>
    )
}
