export interface TraceSelection {
  traceId: string;
  spanId?: string;
}

export const traceLink = '?traceId=${traceId}';
export const spanLink = '?traceId=${traceId}&spanId=${spanId}';

export function parseTraceLink(to: string): TraceSelection | undefined {
  const params = new URLSearchParams(to.slice(to.indexOf('?') + 1));
  const traceId = params.get('traceId');
  if (!traceId) return undefined;
  return { traceId, spanId: params.get('spanId') ?? undefined };
}
