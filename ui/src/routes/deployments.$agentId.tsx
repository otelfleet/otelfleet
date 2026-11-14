import { createFileRoute } from '@tanstack/react-router'
import { BackpackIcon } from '@radix-ui/react-icons'
import { AgentDetailPage } from '../pages/AgentDetailPage'
import { collectorSource, collectorTabSource } from '../palette/sources'
import { hash, param } from '../palette/steps'

export const Route = createFileRoute('/deployments/$agentId')({
  staticData: {
    palette: {
      label: 'Collector',
      description: 'Running collector instance',
      group: 'Collectors',
      icon: BackpackIcon,
      keywords: ['deployment', 'instance'],
      steps: [param('agentId', collectorSource), hash(collectorTabSource, { optional: true })],
    },
  },
  component: RouteComponent,
})

function RouteComponent() {
  const { agentId } = Route.useParams()
  return <AgentDetailPage agentId={agentId} />
}
