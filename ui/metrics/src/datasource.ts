import type { DatasourceApi, GlobalDatasourceResource } from '@perses-dev/client';
import type { PrometheusDatasourceSpec } from '@perses-dev/prometheus-plugin';

export const DATASOURCE_NAME = 'otelfleet';
export const DATASOURCE_KIND = 'PrometheusDatasource';

export class OtelfleetDatasourceApi implements DatasourceApi {
  private readonly datasource: GlobalDatasourceResource;
  private readonly prometheusUrl: string;

  constructor(prometheusUrl: string) {
    this.prometheusUrl = prometheusUrl;
    this.datasource = {
      kind: 'GlobalDatasource',
      metadata: { name: DATASOURCE_NAME },
      spec: { default: true, plugin: { kind: DATASOURCE_KIND, spec: { directUrl: prometheusUrl } satisfies PrometheusDatasourceSpec } },
    };
  }

  buildProxyUrl = () => this.prometheusUrl;

  getDatasource = async () => undefined;

  getGlobalDatasource = async () => this.datasource;

  listDatasources = async () => [];

  listGlobalDatasources = async () => [this.datasource];
}
