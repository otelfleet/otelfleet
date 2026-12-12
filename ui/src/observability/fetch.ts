import type { FetchFn } from '@perses-dev/client';

export function newFetchFn(onUnauthenticated: () => void): FetchFn {
  return async (input, init) => {
    const response = await globalThis.fetch(input, { ...init, credentials: 'include' });
    if (response.status === 401) onUnauthenticated();
    return response;
  };
}
