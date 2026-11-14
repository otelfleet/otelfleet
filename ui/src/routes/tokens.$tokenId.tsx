import { createFileRoute } from '@tanstack/react-router'
import { IdCardIcon } from '@radix-ui/react-icons'
import { TokenDetailPage } from '../pages/TokenDetailPage'
import { tokenSource } from '../palette/sources'
import { param } from '../palette/steps'

export const Route = createFileRoute('/tokens/$tokenId')({
  staticData: {
    palette: {
      label: 'API token',
      group: 'Management',
      icon: IdCardIcon,
      keywords: ['bootstrap'],
      steps: [param('tokenId', tokenSource)],
    },
  },
  component: RouteComponent,
})

function RouteComponent() {
  const { tokenId } = Route.useParams()
  return <TokenDetailPage tokenId={tokenId} />
}
