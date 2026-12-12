import { forwardRef, useMemo, type AnchorHTMLAttributes, type MouseEvent, type ReactNode } from 'react';
import { RouterProvider } from '@perses-dev/plugin-system';
import { parseTraceLink, type TraceSelection } from './traceLinks';

interface LinkProps extends AnchorHTMLAttributes<HTMLAnchorElement> {
  to: string;
}

export interface TraceRouterProviderProps {
  onSelect: (selection: TraceSelection) => void;
  children: ReactNode;
}

// Modified clicks fall through to the browser and open the host page without the selection.
export function TraceRouterProvider({ onSelect, children }: TraceRouterProviderProps) {
  const router = useMemo(() => {
    const navigate = (to: string) => {
      const selection = parseTraceLink(to);
      if (selection) onSelect(selection);
    };
    const RouterComponent = forwardRef<HTMLAnchorElement, LinkProps>(function TraceLink({ to, onClick, ...rest }, ref) {
      const handleClick = (event: MouseEvent<HTMLAnchorElement>) => {
        onClick?.(event);
        if (event.defaultPrevented || !isPlainLeftClick(event)) return;
        event.preventDefault();
        navigate(to);
      };
      return <a ref={ref} href={to} onClick={handleClick} {...rest} />;
    });
    return { navigate, RouterComponent };
  }, [onSelect]);

  return (
    <RouterProvider RouterComponent={router.RouterComponent} navigate={router.navigate}>
      {children}
    </RouterProvider>
  );
}

function isPlainLeftClick(event: MouseEvent): boolean {
  return event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey;
}
