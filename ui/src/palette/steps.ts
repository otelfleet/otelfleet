import type { PaletteSelection, PaletteSource, PaletteStep, PaletteStepTarget } from './types';

type StepOptions = Pick<PaletteStep, 'optional'>;

export function param(name: string, source: PaletteSource, options?: StepOptions): PaletteStep {
  return { target: { kind: 'param', name }, source, ...options };
}

export function search(name: string, source: PaletteSource, options?: StepOptions): PaletteStep {
  return { target: { kind: 'search', name }, source, ...options };
}

export function hash(source: PaletteSource, options?: StepOptions): PaletteStep {
  return { target: { kind: 'hash' }, source, ...options };
}

export const EMPTY_SELECTION: PaletteSelection = { params: {}, search: {} };

export function applySelection(selection: PaletteSelection, target: PaletteStepTarget, value: string): PaletteSelection {
  switch (target.kind) {
    case 'param':
      return { ...selection, params: { ...selection.params, [target.name]: value } };
    case 'search':
      return { ...selection, search: { ...selection.search, [target.name]: value } };
    case 'hash':
      return { ...selection, hash: value };
  }
}
