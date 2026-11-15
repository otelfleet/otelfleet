import { useMemo, useState, type ReactNode } from 'react';
import { ThemeProvider, createTheme } from '@mui/material';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ChartsProvider, SnackbarProvider, generateChartsTheme, getTheme } from '@perses-dev/components';
import { FetchProvider, type FetchFn, type GlobalDatasourceResource } from '@perses-dev/client';
import { PluginRegistry, TimeRangeProvider, dynamicImportPluginLoader } from '@perses-dev/plugin-system';
import { DatasourceStoreProvider, VariableProvider } from '@perses-dev/dashboards';
import type { DurationString, TimeRangeValue } from '@perses-dev/spec';
import * as prometheusPlugin from '@perses-dev/prometheus-plugin';
import * as timeseriesPlugin from '@perses-dev/timeseries-chart-plugin';
import * as victoriaLogsPlugin from '@perses-dev/victorialogs-plugin';
import * as logsTablePlugin from '@perses-dev/logs-table-plugin';
import * as tempoPlugin from '@perses-dev/tempo-plugin';
import * as traceTablePlugin from '@perses-dev/trace-table-plugin';
import * as ganttChartPlugin from '@perses-dev/tracing-gantt-chart-plugin';
import * as scatterChartPlugin from '@perses-dev/scatter-chart-plugin';
import type { ColorScheme } from './contract';
import { OtelfleetDatasourceApi } from './datasource';

const pluginLoader = dynamicImportPluginLoader([
  { resource: prometheusPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/prometheus-plugin') },
  { resource: timeseriesPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/timeseries-chart-plugin') },
  { resource: victoriaLogsPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/victorialogs-plugin') },
  { resource: logsTablePlugin.getPluginModule(), importPlugin: () => import('@perses-dev/logs-table-plugin') },
  { resource: tempoPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/tempo-plugin') },
  { resource: traceTablePlugin.getPluginModule(), importPlugin: () => import('@perses-dev/trace-table-plugin') },
  { resource: ganttChartPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/tracing-gantt-chart-plugin') },
  { resource: scatterChartPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/scatter-chart-plugin') },
]);

const wellBackground: Record<ColorScheme, string> = {
  light: '#f5f7fb',
  dark: '#0c0c0c',
};

// getTheme shallow-spreads its options over the Perses palette, so the
// background override is deep-merged afterwards to keep palette.mode.
function newIslandTheme(colorScheme: ColorScheme) {
  const background = { default: wellBackground[colorScheme], paper: wellBackground[colorScheme] };
  return createTheme(getTheme(colorScheme, {}, true), { palette: { background } });
}

const queryClient = new QueryClient({
  defaultOptions: { queries: { refetchOnWindowFocus: false, retry: 0 } },
});

export interface IslandProvidersProps {
  colorScheme: ColorScheme;
  datasources: GlobalDatasourceResource[];
  fetchFn: FetchFn;
  children: ReactNode;
}

export function IslandProviders({ colorScheme, datasources, fetchFn, children }: IslandProvidersProps) {
  const muiTheme = useMemo(() => newIslandTheme(colorScheme), [colorScheme]);
  const chartsTheme = useMemo(() => generateChartsTheme(muiTheme, {}), [muiTheme]);
  const datasourceApi = useMemo(() => new OtelfleetDatasourceApi(datasources), [datasources]);
  const [timeRange, setTimeRange] = useState<TimeRangeValue>({ pastDuration: '1h' });
  const [refreshInterval, setRefreshInterval] = useState<DurationString>('0s');

  return (
    <ThemeProvider theme={muiTheme}>
      <ChartsProvider chartsTheme={chartsTheme}>
        <SnackbarProvider anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}>
          <FetchProvider fetchFn={fetchFn}>
            <PluginRegistry pluginLoader={pluginLoader}>
              <QueryClientProvider client={queryClient}>
                <TimeRangeProvider
                  timeRange={timeRange}
                  setTimeRange={setTimeRange}
                  refreshInterval={refreshInterval}
                  setRefreshInterval={setRefreshInterval}
                >
                  <VariableProvider>
                    <DatasourceStoreProvider datasourceApi={datasourceApi}>
                      {children}
                    </DatasourceStoreProvider>
                  </VariableProvider>
                </TimeRangeProvider>
              </QueryClientProvider>
            </PluginRegistry>
          </FetchProvider>
        </SnackbarProvider>
      </ChartsProvider>
    </ThemeProvider>
  );
}
