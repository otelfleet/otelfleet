import { createFileRoute } from '@tanstack/react-router'
import { Pencil1Icon } from '@radix-ui/react-icons'
import { ConfigAssignmentPage } from '../configassignment/ConfigAssignmentPage'

export const Route = createFileRoute('/configfilter_/editor')({
  staticData: { palette: { label: 'Edit Config Assignment', group: 'Collectors', icon: Pencil1Icon, keywords: ['routes', 'filter'] } },
  component: RouteComponent,
})

function RouteComponent() {
  return <ConfigAssignmentPage />
}
