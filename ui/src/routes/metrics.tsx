import { createFileRoute } from '@tanstack/react-router'
import { ActivityLogIcon } from '@radix-ui/react-icons'
import { MetricsPage } from '../pages/MetricsPage'

export const Route = createFileRoute('/metrics')({
  staticData: { palette: { label: 'Metrics', group: 'Collectors', icon: ActivityLogIcon, keywords: ['tsdb', 'query'] } },
  component: MetricsPage,
})
