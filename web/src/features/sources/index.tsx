import { useState, type FormEvent } from 'react'
import {
  Plus,
  Pencil,
  Pause,
  Play,
  Trash2,
  Loader2,
  Database,
} from 'lucide-react'
import { useCatalog } from '@/context/catalog-provider'
import { useConfirm } from '@/hooks/use-confirm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from '@/components/ui/sheet'
import { CatalogState } from '@/components/catalog-state'
import { Field } from '@/components/field'

type Editing = { name: string }
export function Sources() {
  const { catalog, mutate } = useCatalog()
  const { confirm, confirmation } = useConfirm()
  const [editing, setEditing] = useState<Editing | null>(null)
  const [working, setWorking] = useState('')
  const [error, setError] = useState('')
  if (!catalog) return <CatalogState />
  async function action(name: string, remove = false) {
    if (!catalog) return
    if (
      remove &&
      !(await confirm({
        title: `删除源站「${name}」？`,
        description: '删除后无法恢复，后续使用需要重新添加源站。',
        action: '删除源站',
        destructive: true,
      }))
    )
      return
    setWorking(name)
    setError('')
    try {
      await mutate(
        `/sources/${name}`,
        remove ? 'DELETE' : 'PUT',
        remove
          ? {}
          : {
              ...catalog.sources[name],
              enabled: !catalog.sources[name].enabled,
            }
      )
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作失败')
    } finally {
      setWorking('')
    }
  }
  return (
    <div className='mx-auto w-full max-w-6xl space-y-7'>
      <div className='flex flex-wrap items-center justify-between gap-4'>
        <div>
          <h1 className='text-2xl font-semibold'>源站设置</h1>
          <p className='mt-2 text-sm text-muted-foreground'>
            管理原图目录，供图片样式选择回源地址。
          </p>
        </div>
        <Button onClick={() => setEditing({ name: '' })}>
          <Plus />
          添加源站
        </Button>
      </div>
      {error && (
        <p role='alert' className='text-sm text-destructive'>
          {error}
        </p>
      )}
      {!Object.keys(catalog.sources).length ? (
        <div className='rounded-xl border border-dashed p-16 text-center'>
          <Database className='mx-auto mb-4 size-8 text-muted-foreground' />
          <h2>暂无源站</h2>
          <p className='mt-2 text-sm text-muted-foreground'>
            可以先创建样式；图片路径访问需要配置源站，fetch 则使用完整原图 URL。
          </p>
        </div>
      ) : (
        <div className='overflow-hidden rounded-xl border'>
          {Object.entries(catalog.sources).map(([name, source]) => {
            const references = Object.values(catalog.styles).filter(
              (s) =>
                s.source === name || s.versions.some((v) => v.source === name)
            ).length
            return (
              <div
                key={name}
                className='grid items-center gap-4 border-b p-5 last:border-0 md:grid-cols-[1fr_2fr_90px_120px]'
              >
                <div>
                  <p className='text-sm font-semibold'>
                    {source.label || name}
                  </p>
                  <p className='mt-1 font-mono text-xs text-muted-foreground'>
                    {name}
                    {catalog.default_source === name ? ' · 默认源站' : ''}
                  </p>
                </div>
                <p
                  className='truncate font-mono text-xs text-muted-foreground'
                  title={source.source_url}
                >
                  {source.source_url}
                </p>
                <span
                  className={`w-fit rounded-full px-2 py-1 text-xs ${source.enabled ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400' : 'bg-muted text-muted-foreground'}`}
                >
                  {source.enabled ? '已启用' : '已暂停'}
                </span>
                <div className='flex gap-1'>
                  <Button
                    size='icon'
                    variant='ghost'
                    aria-label={`编辑源站 ${name}`}
                    onClick={() => setEditing({ name })}
                  >
                    <Pencil className='size-4' />
                  </Button>
                  <Button
                    size='icon'
                    variant='ghost'
                    aria-label={`${source.enabled ? '暂停' : '启用'}源站 ${name}`}
                    disabled={working === name}
                    onClick={() => void action(name)}
                  >
                    {source.enabled ? (
                      <Pause className='size-4' />
                    ) : (
                      <Play className='size-4' />
                    )}
                  </Button>
                  <Button
                    size='icon'
                    variant='ghost'
                    aria-label={`删除源站 ${name}`}
                    disabled={
                      working === name ||
                      references > 0 ||
                      catalog.default_source === name
                    }
                    onClick={() => void action(name, true)}
                  >
                    <Trash2 className='size-4' />
                  </Button>
                </div>
              </div>
            )
          })}
        </div>
      )}
      <p className='text-xs leading-6 text-muted-foreground'>
        修改源站目录会影响原图访问和后续发布，已有发布版本保留原地址。暂停源站会停止关联版本的路径回源；fetch
        使用独立白名单。
      </p>
      {confirmation}
      {editing && (
        <SourceEditor
          key={editing.name}
          name={editing.name}
          close={() => setEditing(null)}
        />
      )}
    </div>
  )
}
function SourceEditor({
  name: originalName,
  close,
}: {
  name: string
  close: () => void
}) {
  const { catalog, mutate } = useCatalog()
  const existing = catalog?.sources[originalName]
  const [name, setName] = useState(originalName)
  const [label, setLabel] = useState(existing?.label || '')
  const [url, setURL] = useState(existing?.source_url || '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await mutate(
        existing ? `/sources/${name}` : '/sources',
        existing ? 'PUT' : 'POST',
        {
          name,
          label,
          source_url: url.trim(),
          enabled: existing?.enabled ?? true,
        }
      )
      close()
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setBusy(false)
    }
  }
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !busy) close()
      }}
    >
      <SheetContent className='w-full overflow-y-auto sm:max-w-lg'>
        <SheetHeader>
          <SheetTitle>{existing ? '编辑源站' : '添加源站'}</SheetTitle>
          <SheetDescription>
            图片路径拼接在源站目录地址之后。已发布版本保存自己的回源快照。
          </SheetDescription>
        </SheetHeader>
        <form onSubmit={save} className='space-y-6 p-6'>
          <Field
            label='源站标识'
            hint='1–63 个字符，以小写英文字母开头，只能包含小写英文字母、数字、下划线（_）和连字符（-）。例如 assets、oss-images、cdn_01。创建后不可修改；中文名称请填写在“显示名称”中。'
          >
            {(id) => (
              <Input
                id={id}
                value={name}
                onChange={(e) => {
                  e.target.setCustomValidity('')
                  setName(e.target.value)
                }}
                disabled={!!existing}
                pattern={'[a-z][a-z0-9_\\-]{0,62}'}
                title='以小写英文字母开头，只能包含小写英文字母、数字、下划线和连字符，长度为 1–63 个字符。'
                onInvalid={(e) => {
                  e.currentTarget.setCustomValidity(
                    e.currentTarget.validity.valueMissing
                      ? '请填写源站标识，例如 assets。'
                      : '源站标识需以小写英文字母开头，只能包含小写英文字母、数字、下划线和连字符，长度为 1–63 个字符。'
                  )
                }}
                maxLength={63}
                placeholder='例如 assets、oss-images、cdn_01'
                required
              />
            )}
          </Field>
          <Field label='显示名称'>
            {(id) => (
              <Input
                id={id}
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                maxLength={100}
              />
            )}
          </Field>
          <Field label='源站地址'>
            {(id) => (
              <Input
                id={id}
                type='url'
                value={url}
                onChange={(e) => setURL(e.target.value)}
                placeholder='https://assets.example.com/media/'
                required
              />
            )}
          </Field>
          {error && (
            <p role='alert' className='text-sm text-destructive'>
              {error}
            </p>
          )}
          <div className='flex justify-end gap-3 border-t pt-5'>
            <Button
              type='button'
              variant='outline'
              onClick={close}
              disabled={busy}
            >
              取消
            </Button>
            <Button type='submit' disabled={busy}>
              {busy && <Loader2 className='animate-spin' />}保存源站
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  )
}
