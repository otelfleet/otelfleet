import { createFileRoute } from '@tanstack/react-router'
import { MixerHorizontalIcon } from '@radix-ui/react-icons'
import { RouterGraphPage } from '../configassignment/RouterGraphPage'

export const Route = createFileRoute('/configfilter')({
  staticData: { palette: { label: 'Config Assignment', group: 'Collectors', icon: MixerHorizontalIcon, keywords: ['routes', 'filter'] } },
  component: RouteComponent,
})

function RouteComponent() {
  return <RouterGraphPage />
}
