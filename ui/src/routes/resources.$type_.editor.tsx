import { createFileRoute, notFound } from '@tanstack/react-router'
import { ResourceEditor } from '../resources/ResourceEditor'
import { Pencil1Icon } from '@radix-ui/react-icons'
import { getEntityType } from '../resources/entityTypes'
import { entityKeySource, entityTypeSource } from '../palette/sources'
import { param, search } from '../palette/steps'

type EditorSearch = {
  key?: string
}

export const Route = createFileRoute('/resources/$type_/editor')({
  validateSearch: (search: Record<string, unknown>): EditorSearch => ({
    key: typeof search.key === 'string' ? search.key : undefined,
  }),
  staticData: {
    palette: {
      label: 'Edit resource',
      group: 'Configs',
      icon: Pencil1Icon,
      keywords: ['components', 'configs', 'editor'],
      steps: [param('type', entityTypeSource), search('key', entityKeySource)],
    },
  },
  component: RouteComponent,
})

function RouteComponent() {
  const { type } = Route.useParams()
  const { key } = Route.useSearch()
  const entityType = getEntityType(type)
  if (!entityType) throw notFound()
  return <ResourceEditor entityType={entityType} entityKey={key} />
}
