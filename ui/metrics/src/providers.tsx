import { useMemo, useState, type ReactNode } from 'react';
import { ThemeProvider } from '@mui/material';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ChartsProvider, SnackbarProvider, generateChartsTheme, getTheme } from '@perses-dev/components';
import { FetchProvider, type FetchFn } from '@perses-dev/client';
import { PluginRegistry, TimeRangeProvider, dynamicImportPluginLoader } from '@perses-dev/plugin-system';
import { DatasourceStoreProvider, VariableProvider } from '@perses-dev/dashboards';
import type { DurationString, TimeRangeValue } from '@perses-dev/spec';
import * as prometheusPlugin from '@perses-dev/prometheus-plugin';
import * as timeseriesPlugin from '@perses-dev/timeseries-chart-plugin';
import type { ColorScheme } from './contract';
import { OtelfleetDatasourceApi } from './datasource';

const pluginLoader = dynamicImportPluginLoader([
  { resource: prometheusPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/prometheus-plugin') },
  { resource: timeseriesPlugin.getPluginModule(), importPlugin: () => import('@perses-dev/timeseries-chart-plugin') },
]);

const wellBackground: Record<ColorScheme, string> = {
  light: '#f5f7fb',
  dark: '#0c0c0c',
};

const queryClient = new QueryClient({
  defaultOptions: { queries: { refetchOnWindowFocus: false, retry: 0 } },
});

export interface IslandProvidersProps {
  colorScheme: ColorScheme;
  prometheusUrl: string;
  fetchFn: FetchFn;
  children: ReactNode;
}

export function IslandProviders({ colorScheme, prometheusUrl, fetchFn, children }: IslandProvidersProps) {
  const muiTheme = useMemo(() => {
    const background = { default: wellBackground[colorScheme], paper: wellBackground[colorScheme] };
    return getTheme(colorScheme, { palette: { background } }, true);
  }, [colorScheme]);
  const chartsTheme = useMemo(() => generateChartsTheme(muiTheme, {}), [muiTheme]);
  const datasourceApi = useMemo(() => new OtelfleetDatasourceApi(prometheusUrl), [prometheusUrl]);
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
