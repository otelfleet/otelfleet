import type { AnyRoute } from '@tanstack/react-router';
import { applySelection, EMPTY_SELECTION } from './steps';
import type { PaletteOption, PaletteRoute, PaletteSelection, PaletteStep } from './types';

export interface PaletteFrame {
  route: PaletteRoute;
  stepIndex: number;
  selection: PaletteSelection;
  crumbs: string[];
}

export interface PaletteDestination extends PaletteSelection {
  to: string;
}

export type PaletteTransition =
  | { kind: 'navigate'; destination: PaletteDestination }
  | { kind: 'push'; frame: PaletteFrame };

export function collectPaletteRoutes(routes: readonly AnyRoute[]): PaletteRoute[] {
  return routes
    .flatMap((route) => {
      const palette = route.options.staticData?.palette;
      return palette ? [{ id: route.id, fullPath: route.fullPath, palette }] : [];
    })
    .sort((a, b) => a.fullPath.localeCompare(b.fullPath));
}

export function rootFrame(route: PaletteRoute): PaletteFrame {
  return { route, stepIndex: 0, selection: EMPTY_SELECTION, crumbs: [route.palette.label] };
}

export function currentStep(frame: PaletteFrame): PaletteStep {
  return frame.route.palette.steps![frame.stepIndex];
}

export function enterRoute(route: PaletteRoute): PaletteTransition {
  return advance(rootFrame(route));
}

export function chooseOption(frame: PaletteFrame, option: PaletteOption): PaletteTransition {
  return advance({
    route: frame.route,
    stepIndex: frame.stepIndex + 1,
    selection: applySelection(frame.selection, currentStep(frame).target, option.value),
    crumbs: [...frame.crumbs, option.label],
  });
}

export function skipRemainingSteps(frame: PaletteFrame): PaletteTransition {
  return { kind: 'navigate', destination: { to: frame.route.fullPath, ...frame.selection } };
}

function advance(frame: PaletteFrame): PaletteTransition {
  if (frame.stepIndex >= (frame.route.palette.steps?.length ?? 0)) return skipRemainingSteps(frame);
  return { kind: 'push', frame };
}

export function matchesQuery(query: string, ...fields: (string | string[] | undefined)[]): boolean {
  const terms = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (terms.length === 0) return true;
  const haystack = fields.flat().filter(Boolean).join(' ').toLowerCase();
  return terms.every((term) => haystack.includes(term));
}

export function optionMatches(query: string, option: PaletteOption): boolean {
  return matchesQuery(query, option.label, option.description, option.value, option.keywords);
}

export function routeMatches(query: string, route: PaletteRoute): boolean {
  const { label, description, group, keywords } = route.palette;
  return matchesQuery(query, label, description, group, keywords);
}
