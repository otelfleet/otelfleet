import type { Decorator } from '@storybook/tanstack-react';
import { prometheusDatasource, tempoDatasource, victoriaLogsDatasource } from './datasource';
import { ObservabilityProvider } from './ObservabilityProvider';

export const storyPrometheusUrl = 'http://localhost:8080/prometheus';

const storyDatasources = [
  prometheusDatasource(storyPrometheusUrl),
  victoriaLogsDatasource('http://localhost:8080/victorialogs'),
  tempoDatasource('http://localhost:8080/victoriatraces'),
];

export const withObservability: Decorator = (Story) => (
  <ObservabilityProvider datasources={storyDatasources}>
    <div style={{ display: 'flex', flexDirection: 'column', height: '80vh', padding: 24 }}>
      <Story />
    </div>
  </ObservabilityProvider>
);
