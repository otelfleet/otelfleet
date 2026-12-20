import { createFileRoute } from '@tanstack/react-router'
import { ReaderIcon } from '@radix-ui/react-icons'
import { LogsPage } from '../pages/LogsPage'

export const Route = createFileRoute('/logs')({
  staticData: { palette: { label: 'Logs', group: 'Collectors', icon: ReaderIcon, keywords: ['logsql', 'query', 'victorialogs'] } },
  component: LogsPage,
})
