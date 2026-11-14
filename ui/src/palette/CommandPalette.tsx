import { Fragment, useCallback, useEffect, useMemo, type KeyboardEvent } from 'react';
import { useNavigate, useRouter, type NavigateOptions } from '@tanstack/react-router';
import { Group, Kbd, Loader, Text } from '@mantine/core';
import { Spotlight, useSpotlight } from '@mantine/spotlight';
import { ChevronRightIcon, MagnifyingGlassIcon } from '@radix-ui/react-icons';
import { collectPaletteRoutes, currentStep, type PaletteDestination, type PaletteFrame } from './model';
import { palette, paletteStore } from './store';
import { usePalette, type PaletteItem } from './usePalette';
import type { PaletteRoute } from './types';
import classes from './CommandPalette.module.css';

export interface CommandPaletteProps {
  routes: readonly PaletteRoute[];
  onNavigate: (destination: PaletteDestination) => void;
}

export function CommandPalette({ routes, onNavigate }: CommandPaletteProps) {
  const { opened, selected } = useSpotlight(paletteStore);
  const handleNavigate = useCallback((destination: PaletteDestination) => {
    palette.close();
    onNavigate(destination);
  }, [onNavigate]);
  const { query, setQuery, frame, sections, errors, loading, select, back, reset } = usePalette({
    routes,
    opened,
    onNavigate: handleNavigate,
  });

  const itemKeys = sections.flatMap((section) => section.items.map((item) => item.key)).join('\n');
  useEffect(() => {
    paletteStore.updateState((state) => ({ ...state, selected: -1 }));
  }, [itemKeys]);
  const firstKey = sections[0]?.items[0]?.key;

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Backspace' && query === '' && back()) event.preventDefault();
  };

  const empty = itemKeys.length === 0;

  return (
    <Spotlight.Root
      store={paletteStore}
      query={query}
      onQueryChange={setQuery}
      onSpotlightClose={reset}
      closeOnActionTrigger={false}
      scrollable
      maxHeight={420}
      classNames={{ search: classes.search, action: classes.action, actionDescription: classes.actionDescription, actionSection: classes.actionSection }}
    >
      {frame && <Breadcrumbs frame={frame} />}
      <Spotlight.Search
        placeholder={frame ? `Select ${currentStep(frame).source.label.toLowerCase()}…` : 'Search pages and resources…'}
        leftSection={loading ? <Loader size={14} /> : <MagnifyingGlassIcon />}
        onKeyDown={handleKeyDown}
      />
      <Spotlight.ActionsList>
        {sections.map((section, index) => {
          const actions = section.items.map((item) => (
            <PaletteAction
              key={item.key}
              item={item}
              highlighted={selected <= 0 && item.key === firstKey}
              onSelect={select}
            />
          ));
          if (!section.heading) return <Fragment key={index}>{actions}</Fragment>;
          return <Spotlight.ActionsGroup key={section.heading} label={section.heading}>{actions}</Spotlight.ActionsGroup>;
        })}
        {empty && !loading && (
          <Spotlight.Empty>{errors.length > 0 ? errors.join('\n') : 'Nothing found'}</Spotlight.Empty>
        )}
      </Spotlight.ActionsList>
      <Spotlight.Footer>
        <KeyHints />
      </Spotlight.Footer>
    </Spotlight.Root>
  );
}

export function RouterCommandPalette() {
  const router = useRouter();
  const navigate = useNavigate();
  const routes = useMemo(() => collectPaletteRoutes(Object.values(router.routesById)), [router]);
  const onNavigate = useCallback((destination: PaletteDestination) => {
    void navigate(destination as unknown as NavigateOptions);
  }, [navigate]);
  return <CommandPalette routes={routes} onNavigate={onNavigate} />;
}

interface PaletteActionProps {
  item: PaletteItem;
  // Mirrors Spotlight's DOM-driven selection so Enter works before any arrow key press.
  highlighted: boolean;
  onSelect: (item: PaletteItem) => void;
}

function PaletteAction({ item, highlighted, onSelect }: PaletteActionProps) {
  return (
    <Spotlight.Action
      data-selected={highlighted || undefined}
      label={item.label}
      description={item.description}
      leftSection={item.icon && <item.icon />}
      rightSection={item.next && (
        <Group gap={4} wrap="nowrap">
          <Text size="xs" c="dimmed">{item.next}</Text>
          <ChevronRightIcon />
        </Group>
      )}
      highlightQuery
      onClick={() => onSelect(item)}
    />
  );
}

function Breadcrumbs({ frame }: { frame: PaletteFrame }) {
  return (
    <Group gap={6} px="md" pt="sm" wrap="nowrap">
      {frame.crumbs.map((crumb, index) => (
        <Group key={index} gap={6} wrap="nowrap">
          {index > 0 && <ChevronRightIcon color="var(--mantine-color-dimmed)" />}
          <Text size="xs" fw={500} c="dimmed" truncate>{crumb}</Text>
        </Group>
      ))}
    </Group>
  );
}

function KeyHints() {
  return (
    <Group gap="md">
      <Hint keys={['↑', '↓']} label="navigate" />
      <Hint keys={['↵']} label="select" />
      <Hint keys={['⌫']} label="back" />
      <Hint keys={['esc']} label="close" />
    </Group>
  );
}

function Hint({ keys, label }: { keys: string[]; label: string }) {
  return (
    <Group gap={4} wrap="nowrap">
      {keys.map((key) => <Kbd key={key} size="xs">{key}</Kbd>)}
      <Text size="xs" c="dimmed">{label}</Text>
    </Group>
  );
}
