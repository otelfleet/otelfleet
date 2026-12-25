import { createFileRoute } from '@tanstack/react-router'
import { LayersIcon } from '@radix-ui/react-icons'
import { DefaultConfigPage } from '../config/DefaultConfigPage'

export const Route = createFileRoute('/config')({
  staticData: { palette: { label: 'Config', group: 'Collectors', icon: LayersIcon, keywords: ['default', 'collector', 'yaml', 'editor'] } },
  component: DefaultConfigPage,
})
