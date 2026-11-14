import { useCallback, useMemo, useState } from 'react';
import {
  chooseOption,
  currentStep,
  enterRoute,
  matchesQuery,
  optionMatches,
  rootFrame,
  routeMatches,
  skipRemainingSteps,
  type PaletteDestination,
  type PaletteFrame,
  type PaletteTransition,
} from './model';
import { EMPTY_SELECTION } from './steps';
import { PALETTE_GROUPS, type PaletteIcon, type PaletteRoute } from './types';
import { useSourceOptions, type SourceOptions, type SourceRequest } from './useSourceOptions';

export interface PaletteItem {
  key: string;
  label: string;
  description?: string;
  icon?: PaletteIcon;
  next?: string;
  transition: PaletteTransition;
}

export interface PaletteSection {
  heading?: string;
  items: PaletteItem[];
}

export interface UsePaletteOptions {
  routes: readonly PaletteRoute[];
  opened: boolean;
  onNavigate: (destination: PaletteDestination) => void;
}

const FRAME_REQUEST_KEY = 'frame';

export function usePalette({ routes, opened, onNavigate }: UsePaletteOptions) {
  const [query, setQuery] = useState('');
  const [frames, setFrames] = useState<PaletteFrame[]>([]);
  const frame = frames.at(-1);

  const requests = useMemo<SourceRequest[]>(() => {
    if (!opened) return [];
    if (frame) return [{ key: FRAME_REQUEST_KEY, source: currentStep(frame).source, selection: frame.selection }];
    return routes.filter(isInlineRoute).map((route) => ({
      key: route.id,
      source: route.palette.steps![0].source,
      selection: EMPTY_SELECTION,
    }));
  }, [opened, frame, routes]);

  const loaded = useSourceOptions(requests);

  const sections = useMemo(
    () => (frame ? frameSections(frame, query, loaded) : rootSections(routes, query, loaded)),
    [frame, query, loaded, routes],
  );

  const errors = useMemo(
    () => Object.values(loaded.results).flatMap((result) => (result.error ? [result.error] : [])),
    [loaded],
  );

  const select = useCallback(({ transition }: PaletteItem) => {
    if (transition.kind === 'navigate') {
      onNavigate(transition.destination);
      return;
    }
    const next = transition.frame;
    setFrames((current) => [...current, next]);
    setQuery('');
  }, [onNavigate]);

  const back = useCallback(() => {
    if (frames.length === 0) return false;
    setFrames(frames.slice(0, -1));
    return true;
  }, [frames]);

  const reset = useCallback(() => {
    setFrames([]);
    setQuery('');
  }, []);

  return { query, setQuery, frame, sections, errors, loading: loaded.loading, select, back, reset };
}

function isInlineRoute(route: PaletteRoute): boolean {
  return Boolean(route.palette.inline && route.palette.steps?.length);
}

function nextStepLabel(frame: PaletteFrame, stepIndex: number): string | undefined {
  return frame.route.palette.steps?.[stepIndex]?.source.label;
}

function rootSections(routes: readonly PaletteRoute[], query: string, loaded: SourceOptions): PaletteSection[] {
  return PALETTE_GROUPS.map((group) => {
    const groupRoutes = routes.filter((route) => route.palette.group === group);
    const routeItems = groupRoutes
      .filter((route) => routeMatches(query, route))
      .sort(byLabelMatch(query))
      .map(routeItem);
    const inlineItems = query ? groupRoutes.filter(isInlineRoute).flatMap((route) => inlineItemsFor(route, query, loaded)) : [];
    return { heading: group, items: [...routeItems, ...inlineItems] };
  }).filter((section) => section.items.length > 0);
}

function byLabelMatch(query: string) {
  const rank = (route: PaletteRoute) => (matchesQuery(query, route.palette.label) ? 0 : 1);
  return (a: PaletteRoute, b: PaletteRoute) => rank(a) - rank(b);
}

function routeItem(route: PaletteRoute): PaletteItem {
  const { label, description, icon } = route.palette;
  return {
    key: route.id,
    label,
    description,
    icon,
    next: nextStepLabel(rootFrame(route), 0),
    transition: enterRoute(route),
  };
}

function inlineItemsFor(route: PaletteRoute, query: string, loaded: SourceOptions): PaletteItem[] {
  const frame = rootFrame(route);
  const options = loaded.results[route.id]?.options ?? [];
  return options.filter((option) => optionMatches(query, option)).map((option) => ({
    key: `${route.id}:${option.value}`,
    label: option.label,
    description: [route.palette.label, option.description].filter(Boolean).join(' · '),
    icon: option.icon ?? route.palette.icon,
    next: nextStepLabel(frame, 1),
    transition: chooseOption(frame, option),
  }));
}

function frameSections(frame: PaletteFrame, query: string, loaded: SourceOptions): PaletteSection[] {
  const step = currentStep(frame);
  const options = loaded.results[FRAME_REQUEST_KEY]?.options ?? [];
  const items = options.filter((option) => optionMatches(query, option)).map((option) => ({
    key: option.value,
    label: option.label,
    description: option.description,
    icon: option.icon,
    next: nextStepLabel(frame, frame.stepIndex + 1),
    transition: chooseOption(frame, option),
  }));
  if (!step.optional) return [{ items }];
  const skip: PaletteItem = {
    key: '__skip__',
    label: `Open ${frame.crumbs.join(' › ')}`,
    icon: frame.route.palette.icon,
    transition: skipRemainingSteps(frame),
  };
  const skipItems = matchesQuery(query, skip.label) ? [skip] : [];
  return [{ items: skipItems }, { heading: step.source.label, items }].filter((section) => section.items.length > 0);
}
