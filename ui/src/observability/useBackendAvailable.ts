import { useEffect, useState } from 'react';
import { login } from '../api/auth';

export type BackendStatus = 'checking' | 'available' | 'disabled' | 'error';

export type BackendProbe = (healthUrl: string, signal: AbortSignal) => Promise<BackendStatus>;

export const probeBackend: BackendProbe = async (healthUrl, signal) => {
  const response = await fetch(healthUrl, { credentials: 'include', signal });
  if (response.status === 401) login();
  if (response.status === 404) return 'disabled';
  return response.ok ? 'available' : 'error';
};

export function useBackendAvailable(healthUrl: string, probe: BackendProbe = probeBackend): BackendStatus {
  const [status, setStatus] = useState<BackendStatus>('checking');
  useEffect(() => {
    const controller = new AbortController();
    setStatus('checking');
    probe(healthUrl, controller.signal)
      .then(setStatus)
      .catch(() => {
        if (!controller.signal.aborted) setStatus('error');
      });
    return () => controller.abort();
  }, [healthUrl, probe]);
  return status;
}
