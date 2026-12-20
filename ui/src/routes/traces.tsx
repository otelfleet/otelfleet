import { createFileRoute } from '@tanstack/react-router'
import { TextAlignLeftIcon } from '@radix-ui/react-icons'
import { TracesPage } from '../pages/TracesPage'

export const Route = createFileRoute('/traces')({
  staticData: { palette: { label: 'Traces', group: 'Collectors', icon: TextAlignLeftIcon, keywords: ['traceql', 'tempo', 'victoriatraces', 'spans'] } },
  component: TracesPage,
})
