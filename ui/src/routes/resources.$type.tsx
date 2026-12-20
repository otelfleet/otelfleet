import { createFileRoute, notFound } from '@tanstack/react-router'
import { ResourceListPage } from '../resources/ResourceListPage'
import { LayersIcon } from '@radix-ui/react-icons'
import { getEntityType } from '../resources/entityTypes'
import { entityTypeSource } from '../palette/sources'
import { param } from '../palette/steps'

export const Route = createFileRoute('/resources/$type')({
  staticData: {
    palette: {
      label: 'Resources',
      group: 'Configs',
      icon: LayersIcon,
      keywords: ['components', 'configs'],
      steps: [param('type', entityTypeSource)],
      inline: true,
    },
  },
  component: RouteComponent,
})

function RouteComponent() {
  const { type } = Route.useParams()
  const entityType = getEntityType(type)
  if (!entityType) throw notFound()
  return <ResourceListPage entityType={entityType} />
}
