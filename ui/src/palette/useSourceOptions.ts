import { useEffect, useState } from 'react';
import { ConnectError } from '@connectrpc/connect';
import type { PaletteOption, PaletteSelection, PaletteSource } from './types';

export interface SourceRequest {
  key: string;
  source: PaletteSource;
  selection: PaletteSelection;
}

export interface SourceResult {
  options: PaletteOption[];
  error?: string;
}

export interface SourceOptions {
  results: Record<string, SourceResult>;
  loading: boolean;
}

const IDLE: SourceOptions = { results: {}, loading: false };

export function useSourceOptions(requests: readonly SourceRequest[]): SourceOptions {
  const [state, setState] = useState<SourceOptions>(IDLE);

  useEffect(() => {
    if (requests.length === 0) {
      setState(IDLE);
      return;
    }
    const controller = new AbortController();
    setState({ results: {}, loading: true });
    void Promise.all(requests.map((request) => loadRequest(request, controller.signal))).then((entries) => {
      if (!controller.signal.aborted) setState({ results: Object.fromEntries(entries), loading: false });
    });
    return () => controller.abort();
  }, [requests]);

  return state;
}

async function loadRequest(request: SourceRequest, signal: AbortSignal): Promise<[string, SourceResult]> {
  try {
    const options = await request.source.load({ selection: request.selection, signal });
    return [request.key, { options }];
  } catch (error) {
    return [request.key, { options: [], error: ConnectError.from(error).message }];
  }
}
