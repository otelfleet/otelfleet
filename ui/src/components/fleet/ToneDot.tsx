import { Box } from '@mantine/core';
import type { StatusTone } from '../StatusBadge';
import { toneColor } from './fleetModel';

export function ToneDot({ tone }: { tone?: StatusTone }) {
    return (
        <Box
            aria-hidden
            component="span"
            w={6}
            h={6}
            bdrs="50%"
            bg={tone ? toneColor(tone) : 'transparent'}
            style={{ flexShrink: 0 }}
        />
    );
}
