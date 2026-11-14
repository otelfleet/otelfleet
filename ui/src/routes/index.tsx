import { createFileRoute } from '@tanstack/react-router'
import { DashboardIcon } from '@radix-ui/react-icons'
import { OverviewPage } from '../pages/OverviewPage'

export const Route = createFileRoute('/')({
  staticData: { palette: { label: 'Overview', group: 'General', icon: DashboardIcon, keywords: ['home'] } },
  component: OverviewPage,
})
