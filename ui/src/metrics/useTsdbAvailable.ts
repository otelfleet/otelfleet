import { useEffect, useState } from 'react';
import { login } from '../api/auth';

export type TsdbStatus = 'checking' | 'available' | 'disabled' | 'error';

export type TsdbProbe = (prometheusUrl: string, signal: AbortSignal) => Promise<TsdbStatus>;

export const probeTsdb: TsdbProbe = async (prometheusUrl, signal) => {
  const response = await fetch(`${prometheusUrl}/-/healthy`, { credentials: 'include', signal });
  if (response.status === 401) login();
  if (response.status === 404) return 'disabled';
  return response.ok ? 'available' : 'error';
};

export function useTsdbAvailable(prometheusUrl: string, probe: TsdbProbe = probeTsdb): TsdbStatus {
  const [status, setStatus] = useState<TsdbStatus>('checking');
  useEffect(() => {
    const controller = new AbortController();
    setStatus('checking');
    probe(prometheusUrl, controller.signal)
      .then(setStatus)
      .catch(() => {
        if (!controller.signal.aborted) setStatus('error');
      });
    return () => controller.abort();
  }, [prometheusUrl, probe]);
  return status;
}
