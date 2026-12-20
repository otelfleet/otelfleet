import { ActionIcon, Chip, Group, Switch, TextInput, Tooltip } from '@mantine/core';
import { MagnifyingGlassIcon, ReloadIcon } from '@radix-ui/react-icons';
import { FINDING_LEVELS, type FindingLevel } from './findings';

export interface FindingsFilter {
    levels: FindingLevel[];
    includeResolved: boolean;
    search: string;
}

export interface FindingsToolbarProps {
    filter: FindingsFilter;
    onFilterChange: (filter: FindingsFilter) => void;
    onRefresh: () => void;
    refreshing?: boolean;
}

export function FindingsToolbar({ filter, onFilterChange, onRefresh, refreshing }: FindingsToolbarProps) {
    return (
        <Group gap="md" justify="space-between">
            <Group gap="md">
                <Chip.Group
                    multiple
                    value={filter.levels}
                    onChange={(levels) => onFilterChange({ ...filter, levels: levels as FindingLevel[] })}
                >
                    <Group gap="xs">
                        {FINDING_LEVELS.map((l) => (
                            <Chip key={l.value} value={l.value} size="sm" variant="outline">{l.label}</Chip>
                        ))}
                    </Group>
                </Chip.Group>
                <Switch
                    label="Show resolved"
                    checked={filter.includeResolved}
                    onChange={(e) => onFilterChange({ ...filter, includeResolved: e.currentTarget.checked })}
                />
            </Group>
            <Group gap="xs">
                <TextInput
                    placeholder="Filter by signal, check, source or message"
                    leftSection={<MagnifyingGlassIcon />}
                    value={filter.search}
                    onChange={(e) => onFilterChange({ ...filter, search: e.currentTarget.value })}
                    w={340}
                />
                <Tooltip label="Refresh">
                    <ActionIcon variant="default" size="lg" onClick={onRefresh} loading={refreshing} aria-label="Refresh">
                        <ReloadIcon />
                    </ActionIcon>
                </Tooltip>
            </Group>
        </Group>
    );
}
