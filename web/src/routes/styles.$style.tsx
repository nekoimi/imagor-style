import { createFileRoute } from '@tanstack/react-router'
import { StyleEditorPage } from '@/features/styles'

export const Route = createFileRoute('/styles/$style')({ component: Editor })
function Editor() {
  const { style } = Route.useParams()
  return <StyleEditorPage name={style} />
}
