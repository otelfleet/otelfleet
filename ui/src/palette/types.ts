import type { ComponentType } from 'react';

export const PALETTE_GROUPS = ['General', 'Management', 'Configs', 'Collectors'] as const;

export type PaletteGroup = (typeof PALETTE_GROUPS)[number];

export type PaletteIcon = ComponentType;

export interface PaletteOption {
  value: string;
  label: string;
  description?: string;
  icon?: PaletteIcon;
  keywords?: string[];
}

export interface PaletteSelection {
  params: Record<string, string>;
  search: Record<string, string>;
  hash?: string;
}

export interface PaletteSourceContext {
  selection: PaletteSelection;
  signal: AbortSignal;
}

export interface PaletteSource {
  label: string;
  load: (ctx: PaletteSourceContext) => PaletteOption[] | Promise<PaletteOption[]>;
}

export type PaletteStepTarget =
  | { kind: 'param'; name: string }
  | { kind: 'search'; name: string }
  | { kind: 'hash' };

export interface PaletteStep {
  target: PaletteStepTarget;
  source: PaletteSource;
  // Offers navigating without choosing a value for this or any later step.
  optional?: boolean;
}

export interface RoutePalette {
  label: string;
  group: PaletteGroup;
  description?: string;
  icon?: PaletteIcon;
  keywords?: string[];
  steps?: PaletteStep[];
  // Lists the first step's options in the root view while searching.
  inline?: boolean;
}

export interface PaletteRoute {
  id: string;
  fullPath: string;
  palette: RoutePalette;
}

declare module '@tanstack/react-router' {
  interface StaticDataRouteOption {
    palette?: RoutePalette;
  }
}
