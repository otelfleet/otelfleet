import { createFileRoute } from '@tanstack/react-router'
import { DashboardIcon } from '@radix-ui/react-icons'
import { ExplorerPage } from '../pages/OverviewPage'

export const Route = createFileRoute('/')({
  staticData: { palette: { label: 'Explorer', group: 'General', icon: DashboardIcon, keywords: ['home'] } },
  component: ExplorerPage,
})
