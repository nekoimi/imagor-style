import { createFileRoute } from '@tanstack/react-router'
import { StyleEditorPage } from '@/features/styles'

export const Route = createFileRoute('/styles/new')({
  component: () => <StyleEditorPage name='' />,
})
