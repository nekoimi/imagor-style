import { useState, type FormEvent } from 'react'
import { Loader2 } from 'lucide-react'
import { useCatalog } from '@/context/catalog-provider'
import { Button } from '@/components/ui/button'
import { CatalogState } from '@/components/catalog-state'
import { Field } from '@/components/field'

export function Settings() {
  const { catalog, mutate } = useCatalog()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  if (!catalog) return <CatalogState />
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await mutate('/settings', 'PUT', {
        default_source: catalog!.default_source,
        fetch_allowed_sources: String(data.get('allowed'))
          .split('\n')
          .map((v) => v.trim())
          .filter(Boolean),
      })
      setNotice('网关设置已保存')
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className='mx-auto w-full max-w-6xl space-y-7'>
      <div>
        <h1 className='text-2xl font-semibold'>网关设置</h1>
        <p className='mt-2 text-sm text-muted-foreground'>
          设置远程图片的允许来源，适用于所有样式。
        </p>
      </div>
      <form
        key={catalog.revision}
        onSubmit={save}
        className='space-y-6 rounded-xl border bg-card p-6'
      >
        <Field
          label='远程来源白名单'
          hint='每行一个完整 HTTP(S) 目录；适用于所有样式的 fetch 请求及每次回源跳转。留空禁用 fetch，修改立即生效。'
        >
          {(id) => (
            <textarea
              id={id}
              name='allowed'
              defaultValue={catalog.fetch_allowed_sources?.join('\n') || ''}
              rows={5}
              className='w-full rounded-md border bg-transparent p-3 font-mono text-xs outline-none focus:ring-2 focus:ring-ring'
              placeholder='https://partner.example.com/images/'
            />
          )}
        </Field>
        {error && (
          <p role='alert' className='text-sm text-destructive'>
            {error}
          </p>
        )}
        {notice && (
          <p role='status' className='text-sm text-emerald-700'>
            {notice}
          </p>
        )}
        <Button type='submit' disabled={busy}>
          {busy && <Loader2 className='animate-spin' />}保存网关设置
        </Button>
      </form>
    </div>
  )
}
