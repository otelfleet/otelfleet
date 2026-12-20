import { createFileRoute } from '@tanstack/react-router'
import { CheckboxIcon } from '@radix-ui/react-icons'
import { ValidationPage } from '../validation/ValidationPage'

export const Route = createFileRoute('/validation')({
  staticData: { palette: { label: 'Validation', group: 'Collectors', icon: CheckboxIcon, keywords: ['weaver', 'semconv', 'findings', 'registry'] } },
  component: ValidationPage,
})
