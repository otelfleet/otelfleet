import type { DatasourceApi, GlobalDatasourceResource } from '@perses-dev/client';
import type { DatasourceSelector } from '@perses-dev/spec';
import type { PrometheusDatasourceSpec } from '@perses-dev/prometheus-plugin';
import type { VictoriaLogsDatasourceSpec } from '@perses-dev/victorialogs-plugin';
import type { TempoDatasourceSpec } from '@perses-dev/tempo-plugin';

export const DATASOURCE_NAME = 'otelfleet';
export const PROMETHEUS_DATASOURCE_KIND = 'PrometheusDatasource';
export const VICTORIALOGS_DATASOURCE_KIND = 'VictoriaLogsDatasource';
export const TEMPO_DATASOURCE_KIND = 'TempoDatasource';

export function prometheusDatasource(url: string): GlobalDatasourceResource {
  return globalDatasource(PROMETHEUS_DATASOURCE_KIND, { directUrl: url } satisfies PrometheusDatasourceSpec);
}

// FIXME: victorialogs-plugin@0.5.1 drops the path of an http(s) directUrl; a scheme-relative URL keeps it.
export function victoriaLogsDatasource(url: string): GlobalDatasourceResource {
  return globalDatasource(VICTORIALOGS_DATASOURCE_KIND, { directUrl: schemeRelative(url) } satisfies VictoriaLogsDatasourceSpec);
}

export function tempoDatasource(url: string): GlobalDatasourceResource {
  return globalDatasource(TEMPO_DATASOURCE_KIND, { directUrl: `${url}/select/tempo` } satisfies TempoDatasourceSpec);
}

function schemeRelative(url: string): string {
  const { host, pathname } = new URL(url);
  return `//${host}${pathname}`;
}

function globalDatasource(kind: string, spec: Record<string, unknown>): GlobalDatasourceResource {
  return {
    kind: 'GlobalDatasource',
    metadata: { name: DATASOURCE_NAME },
    spec: { default: true, plugin: { kind, spec } },
  };
}

// One global datasource per kind, resolved by kind regardless of the selector name.
export class OtelfleetDatasourceApi implements DatasourceApi {
  private readonly datasources: GlobalDatasourceResource[];

  constructor(datasources: GlobalDatasourceResource[]) {
    this.datasources = datasources;
  }

  getDatasource = async () => undefined;

  getGlobalDatasource = async (selector: DatasourceSelector) =>
    this.datasources.find((ds) => ds.spec.plugin.kind === selector.kind);

  listDatasources = async () => [];

  listGlobalDatasources = async (kind?: string) =>
    this.datasources.filter((ds) => kind === undefined || ds.spec.plugin.kind === kind);
}
