import { createFileRoute } from '@tanstack/react-router'
import { PlusIcon } from '@radix-ui/react-icons'
import { CreateTokenPage } from '../tokens/CreateTokenPage'

export const Route = createFileRoute('/tokens_/create')({
  staticData: { palette: { label: 'Create API token', group: 'Management', icon: PlusIcon, keywords: ['bootstrap', 'new'] } },
  component: RouteComponent,
})

function RouteComponent() {
  return <CreateTokenPage />
}
