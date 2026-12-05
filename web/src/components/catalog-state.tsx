import { useCatalog } from '@/context/catalog-provider'
import { Button } from '@/components/ui/button'

export function CatalogState() {
  const { error, refresh } = useCatalog()
  return error ? (
    <div role='alert' className='space-y-4 rounded-xl border p-6'>
      <p className='text-sm text-destructive'>{error}</p>
      <Button onClick={() => void refresh()}>重新加载</Button>
    </div>
  ) : (
    <div role='status' className='p-6 text-sm text-muted-foreground'>
      正在加载配置…
    </div>
  )
}
