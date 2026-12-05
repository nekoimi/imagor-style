import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate, useBlocker } from '@tanstack/react-router'
import {
  ArrowUpRight,
  Copy,
  Image,
  Loader2,
  Plus,
  Search,
  SlidersHorizontal,
  Trash2,
  Check,
  Eye,
  Send,
  RefreshCw,
} from 'lucide-react'
import { request } from '@/lib/api'
import {
  useCatalog,
  type Parameters,
  type Style,
} from '@/context/catalog-provider'
import { useConfirm } from '@/hooks/use-confirm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { CatalogState } from '@/components/catalog-state'
import { Field } from '@/components/field'
import { ProcessingFields } from './processing-fields'

const initial: Parameters = {
  width: 300,
  height: 300,
  fit: 'contain',
  position: 'center',
  quality: 80,
  format: 'webp',
}
const selectClass =
  'h-9 w-full rounded-md border bg-background px-3 text-sm outline-none focus:ring-2 focus:ring-ring'

function dimensions(p: Parameters) {
  return `${p.width || '自动'} × ${p.height || '自动'}`
}
function parameters(p: Parameters) {
  return `${dimensions(p)} · ${p.fit === 'cover' ? '裁剪填充' : '等比适应'} · ${(p.format || '原格式').toUpperCase()}`
}

export function Styles() {
  const { catalog, status, refresh } = useCatalog()
  const [filter, setFilter] = useState('')
  const [group, setGroup] = useState('all')
  const navigate = useNavigate()
  if (!catalog) return <CatalogState />
  const styles = Object.entries(catalog.styles)
  const groups = [
    ...new Set(styles.map(([, style]) => style.group).filter(Boolean)),
  ].sort()
  const filtered = styles.filter(
    ([name, style]) =>
      (group === 'all' || style.group === group) &&
      `${name} ${style.label}`.toLowerCase().includes(filter.toLowerCase())
  )
  return (
    <div className='mx-auto w-full max-w-6xl space-y-7'>
      <div className='flex flex-wrap items-center justify-between gap-4'>
        <div>
          <h1 className='text-2xl font-semibold tracking-tight'>图片样式</h1>
          <p className='mt-2 text-sm text-muted-foreground'>
            创建样式，选择源站或使用完整原图 URL，预览后发布生效。
          </p>
        </div>
        <Button onClick={() => void navigate({ to: '/styles/new' })}>
          <Plus className='size-4' />
          新建样式
        </Button>
      </div>
      <div className='grid gap-4 sm:grid-cols-3'>
        {[
          { label: '全部样式', value: styles.length },
          {
            label: '已发布',
            value: styles.filter(([, s]) => s.versions.length > 0).length,
          },
          { label: '分组', value: groups.length },
        ].map((item) => (
          <div key={item.label} className='rounded-xl border bg-card px-5 py-4'>
            <p className='text-xs text-muted-foreground'>{item.label}</p>
            <p className='mt-3 text-3xl font-semibold'>{item.value}</p>
          </div>
        ))}
      </div>
      {status && !status.connected && (
        <div className='flex flex-wrap items-center justify-between gap-3 rounded-lg border border-amber-500/20 bg-amber-500/5 px-4 py-3 text-xs leading-5 text-amber-800 dark:text-amber-300'>
          <p>
            {status.enabled
              ? 'imagor 暂未连接。可以管理和发布配置；连接后即可预览和转换图片。'
              : '图片网关未启用。'}
          </p>
          <Button size='sm' variant='ghost' onClick={() => void refresh()}>
            <RefreshCw className='size-3' />
            重新检查
          </Button>
        </div>
      )}
      <div className='flex flex-wrap justify-between gap-3'>
        <div className='relative w-full sm:max-w-xs'>
          <Search className='absolute top-2.5 left-3 size-4 text-muted-foreground' />
          <Input
            aria-label='搜索样式'
            placeholder='搜索样式名称…'
            className='pl-9'
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
        <select
          aria-label='筛选分组'
          value={group}
          onChange={(e) => setGroup(e.target.value)}
          className={`${selectClass} sm:w-44`}
        >
          <option value='all'>全部分组</option>
          <option value=''>未分组</option>
          {groups.map((g) => (
            <option key={g} value={g}>
              {g}
            </option>
          ))}
        </select>
      </div>
      {!filtered.length ? (
        <div className='rounded-xl border border-dashed py-20 text-center'>
          <SlidersHorizontal className='mx-auto mb-4 size-7 text-muted-foreground' />
          <h2 className='font-medium'>
            {styles.length ? '没有匹配的样式' : '还没有图片样式'}
          </h2>
          <p className='mt-2 text-sm text-muted-foreground'>
            填写尺寸和格式即可保存草稿，分组和源站均为可选。
          </p>
          {!styles.length && (
            <Button
              variant='outline'
              className='mt-5'
              onClick={() => void navigate({ to: '/styles/new' })}
            >
              <Plus />
              新建样式
            </Button>
          )}
        </div>
      ) : (
        <div className='grid gap-4 lg:grid-cols-2 xl:grid-cols-3'>
          {filtered.map(([name, style]) => {
            const latest = style.versions.at(-1)
            return (
              <button
                key={name}
                onClick={() =>
                  void navigate({
                    to: '/styles/$style',
                    params: { style: name },
                  })
                }
                className='group overflow-hidden rounded-xl border bg-card text-left transition hover:border-foreground/25 hover:shadow-sm focus-visible:ring-2 focus-visible:ring-ring'
              >
                <div className='flex h-28 items-center justify-center border-b bg-muted/20'>
                  <Image className='size-8 text-muted-foreground/60' />
                </div>
                <div className='space-y-4 p-5'>
                  <div className='flex items-start justify-between gap-2'>
                    <div>
                      <h2 className='font-semibold'>{style.label || name}</h2>
                      <p className='mt-1 font-mono text-xs text-muted-foreground'>
                        {name}
                      </p>
                    </div>
                    <span
                      className={`shrink-0 rounded-full px-2 py-1 text-xs ${latest && style.enabled ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400' : 'bg-muted text-muted-foreground'}`}
                    >
                      {!style.enabled
                        ? '已暂停'
                        : latest
                          ? `已发布 ${latest.revision}`
                          : '草稿'}
                    </span>
                  </div>
                  <p className='text-xs text-muted-foreground'>
                    {parameters(latest?.parameters || style.draft)}
                  </p>
                  <div className='flex items-center justify-between border-t pt-3 text-xs text-muted-foreground'>
                    <span>{style.group || '未分组'}</span>
                    <span className='flex items-center gap-1'>
                      编辑样式
                      <ArrowUpRight className='size-3' />
                    </span>
                  </div>
                </div>
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}

export function StyleEditorPage({ name }: { name: string }) {
  const { catalog } = useCatalog()
  if (!catalog) return <CatalogState />
  if (name && !catalog.styles[name]) return <p role='alert'>样式不存在</p>
  return <StyleEditor key={name} name={name} />
}
function StyleEditor({ name: originalName }: { name: string }) {
  const navigate = useNavigate()
  const skipBlock = useRef(false)
  function close() {
    skipBlock.current = true
    void navigate({ to: '/' })
  }
  const { catalog, status, mutate } = useCatalog()
  const { confirm, confirmation } = useConfirm()
  const existing = catalog?.styles[originalName]
  const [name, setName] = useState(originalName)
  const [saved, setSaved] = useState(!!existing)
  const [label, setLabel] = useState(existing?.label || '')
  const [group, setGroup] = useState(existing?.group || '')
  const [source, setSource] = useState(existing?.source || '')
  const [historyOpen, setHistoryOpen] = useState(false)
  const [params, setParams] = useState<Parameters>(existing?.draft || initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [view, setView] = useState('draft')
  const [imagePath, setImagePath] = useState('')
  const [imageMode, setImageMode] = useState<'path' | 'fetch'>('path')
  const [preview, setPreview] = useState('')
  const [previewJSON, setPreviewJSON] = useState('')
  const [previewBusy, setPreviewBusy] = useState(false)
  const [previewError, setPreviewError] = useState('')
  const [copied, setCopied] = useState(false)
  useEffect(
    () => () => {
      if (preview) URL.revokeObjectURL(preview)
    },
    [preview]
  )
  const style: Style | undefined = catalog?.styles[name]
  const version = style?.versions.find((item) => item.revision === view)
  const shown = version?.parameters || params
  const readOnly = view !== 'draft'
  const base = `/styles${saved ? `/${name}` : ''}`
  const dirty =
    !saved ||
    JSON.stringify(params) !== JSON.stringify(style?.draft) ||
    label !== style?.label ||
    group !== style?.group ||
    source !== style?.source
  const published = style?.versions || []
  const latest = published.at(-1)
  const gatewayBase = (status?.public_url || window.location.origin).replace(
    /\/$/,
    ''
  )
  const relativeImagePath = imagePath.startsWith('//')
    ? imagePath
    : imagePath.replace(/^\//, '')
  const link = latest
    ? imageMode === 'fetch'
      ? `${gatewayBase}/fetch/${name}?${new URLSearchParams({ url: imagePath || 'https://assets.example.com/image.jpg' })}`
      : `${gatewayBase}/${relativeImagePath.split('/').map(encodeURIComponent).join('/') || 'image.jpg'}?${new URLSearchParams({ style: name })}`
    : ''
  function selectVersion(value: string) {
    setView(value)
    setPreview('')
    setPreviewJSON('')
    setPreviewError('')
    setCopied(false)
    setNotice('')
  }
  async function save(e?: FormEvent) {
    e?.preventDefault()
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const next = await mutate(base, saved ? 'PUT' : 'POST', {
        name,
        label,
        group,
        source,
        parameters: params,
      })
      setParams(next.styles[name].draft)
      setGroup(next.styles[name].group)
      setSaved(true)
      if (!saved) {
        skipBlock.current = true
        void navigate({
          to: '/styles/$style',
          params: { style: name },
          replace: true,
        })
      }
      setNotice('草稿已保存')
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setBusy(false)
    }
  }
  async function publish() {
    if (
      !(await confirm({
        title: `发布 ${latest ? `v${Number(latest.revision.slice(1)) + 1}` : 'v1'}？`,
        description: '发布后立即生效，现有样式链接将自动使用新版本。',
        action: '确认发布',
      }))
    )
      return
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const result = await mutate(`/styles/${name}/publish`, 'POST')
      const revision = result.styles[name].versions.at(-1)!.revision
      setView(revision)
      setNotice(`${revision} 已发布，网关配置已生效`)
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布失败')
    } finally {
      setBusy(false)
    }
  }
  async function remove() {
    if (
      !(await confirm({
        title: '删除草稿？',
        description: '这个样式尚未发布，删除后草稿无法恢复。',
        action: '删除草稿',
        destructive: true,
      }))
    )
      return
    setBusy(true)
    setError('')
    try {
      await mutate(`/styles/${name}`, 'DELETE')
      close()
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    } finally {
      setBusy(false)
    }
  }
  async function loadPreview() {
    setPreviewBusy(true)
    setPreviewJSON('')
    setPreviewError('')
    setPreview('')
    try {
      const response = await request('/management/preview', {
        method: 'POST',
        headers: { Accept: 'application/json, image/*' },
        body: JSON.stringify({
          style: name,
          ...(imageMode === 'fetch'
            ? { source_url: imagePath }
            : { image_path: imagePath }),
          version: view,
        }),
      })
      const isJSON = response.headers
        .get('Content-Type')
        ?.includes('application/json')
      const jsonOutput = shown.output === 'meta' || shown.output === 'params'
      if (
        !response.ok ||
        (!isJSON && !response.headers.get('Content-Type')?.startsWith('image/'))
      ) {
        let message =
          response.status === 502 || response.status === 504
            ? '无法连接图片处理服务或源站，请检查 imagor 连接和原图路径。'
            : `图片预览失败（${response.status}），请检查原图路径与源站状态。`
        if (response.headers.get('Content-Type')?.includes('json')) {
          const data = await response.json()
          message = data.error || data.msg || message
        }
        throw new Error(message)
      }
      if (isJSON && jsonOutput) {
        setPreviewJSON(JSON.stringify(await response.json(), null, 2))
        return
      }
      const blob = await response.blob()
      setPreview(URL.createObjectURL(blob))
    } catch (err) {
      setPreviewError(err instanceof Error ? err.message : '预览失败')
    } finally {
      setPreviewBusy(false)
    }
  }
  async function restore(revision: string) {
    if (
      dirty &&
      !(await confirm({
        title: '覆盖未保存的草稿？',
        description: `恢复 ${revision} 会覆盖当前未保存的修改。线上版本不受影响，发布后才会生效。`,
        action: '恢复到草稿',
        destructive: true,
      }))
    )
      return
    setBusy(true)
    setError('')
    try {
      const next = await mutate(`/styles/${name}/restore/${revision}`, 'POST')
      const restored = next.styles[name]
      setParams(restored.draft)
      setSource(restored.source)
      selectVersion('draft')
      setNotice(`${revision} 已恢复到草稿，发布后才会生效`)
    } catch (err) {
      setError(err instanceof Error ? err.message : '恢复失败')
    } finally {
      setBusy(false)
    }
  }
  async function toggleEnabled() {
    setBusy(true)
    setError('')
    try {
      await mutate(`/styles/${name}/enabled`, 'PUT', {
        enabled: !style?.enabled,
      })
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作失败')
    } finally {
      setBusy(false)
    }
  }
  useBlocker({
    enableBeforeUnload: false,
    shouldBlockFn: async () => {
      if (skipBlock.current) return false
      if (busy || previewBusy) return true
      if (!dirty) return false
      return !(await confirm({
        title: '放弃未保存的修改？',
        description: '草稿有未保存的修改，离开后这些修改将丢失。',
        action: '放弃修改',
        destructive: true,
      }))
    },
  })
  return (
    <div className='mx-auto w-full max-w-6xl space-y-6'>
      <header className='flex flex-wrap items-center justify-between gap-4'>
        <div>
          <h1 className='text-2xl font-semibold'>
            {saved ? style?.label || name : '新建图片样式'}
          </h1>
          <p className='mt-2 text-sm text-muted-foreground'>
            {saved
              ? `${name} · 参数按分类配置，发布后生效`
              : '填写样式标识，按分类配置图片处理规则。'}
          </p>
        </div>
        <Button variant='outline' onClick={() => void navigate({ to: '/' })}>
          返回样式列表
        </Button>
      </header>
      <div className='space-y-6'>
        {saved && (
          <div className='space-y-3'>
            <div className='flex flex-wrap items-center gap-2'>
              <Button
                size='sm'
                variant={view === 'draft' ? 'default' : 'outline'}
                onClick={() => selectVersion('draft')}
              >
                草稿
              </Button>
              {latest && (
                <Button
                  size='sm'
                  variant={view === latest.revision ? 'default' : 'outline'}
                  onClick={() => selectVersion(latest.revision)}
                >
                  当前生效 {latest.revision}
                </Button>
              )}
              <Button
                size='sm'
                variant='ghost'
                onClick={() => setHistoryOpen(!historyOpen)}
              >
                {historyOpen ? '收起历史' : '发布历史'}
              </Button>
              <Button
                size='sm'
                variant='outline'
                disabled={busy}
                onClick={() => void toggleEnabled()}
              >
                {style?.enabled ? '暂停样式' : '启用样式'}
              </Button>
            </div>
            {historyOpen && (
              <div className='max-h-52 space-y-2 overflow-y-auto rounded-lg border p-3'>
                {published.length ? (
                  [...published].reverse().map((item) => (
                    <div
                      key={item.revision}
                      className='flex items-center justify-between gap-2 text-xs'
                    >
                      <Button
                        size='sm'
                        variant={view === item.revision ? 'secondary' : 'ghost'}
                        onClick={() => selectVersion(item.revision)}
                      >
                        {item.revision}
                        {item.revision === latest?.revision
                          ? ' · 当前生效'
                          : ''}
                      </Button>
                      <span className='text-muted-foreground'>
                        {item.published_at
                          ? new Date(item.published_at).toLocaleString('zh-CN')
                          : '导入版本'}
                      </span>
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={busy}
                        onClick={() => void restore(item.revision)}
                      >
                        恢复 {item.revision} 到草稿
                      </Button>
                    </div>
                  ))
                ) : (
                  <p className='text-xs text-muted-foreground'>暂无发布历史</p>
                )}
              </div>
            )}
          </div>
        )}
        <form onSubmit={(e) => void save(e)} className='space-y-5'>
          {!saved && (
            <div className='grid gap-4 sm:grid-cols-2'>
              <Field
                label='样式标识'
                hint='公开标识全局唯一，小写字母开头，例如 avatar、product-thumbnail。'
              >
                {(id) => (
                  <Input
                    id={id}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    pattern='[a-z][a-z0-9_-]{0,62}'
                    maxLength={63}
                    required
                    placeholder='thumbnail'
                  />
                )}
              </Field>
            </div>
          )}
          <Field label='显示名称'>
            {(id) => (
              <Input
                id={id}
                value={label}
                onChange={(e) => {
                  setLabel(e.target.value)
                  setNotice('')
                }}
                disabled={readOnly}
                maxLength={100}
                placeholder='例如 商品缩略图'
              />
            )}
          </Field>
          {readOnly && (
            <p className='rounded-lg bg-muted px-3 py-2 text-xs text-muted-foreground'>
              正在查看已发布的 {view}。需要修改时切换到草稿，再发布新版本。
            </p>
          )}
          {!readOnly && (
            <details className='rounded-lg border p-3'>
              <summary className='cursor-pointer text-sm'>
                可选设置：分组和源站
              </summary>
              <div className='mt-4 space-y-4'>
                <Field
                  label='分组'
                  hint='仅用于后台筛选，不影响图片地址或回源。'
                >
                  {(id) => (
                    <Input
                      id={id}
                      value={group}
                      onChange={(e) => setGroup(e.target.value)}
                      maxLength={100}
                      placeholder='例如 用户、商品、内容'
                    />
                  )}
                </Field>
                <Field
                  label='样式源站'
                  hint={
                    catalog?.default_source
                      ? '留空沿用已有默认源站；回源配置在发布时生效。'
                      : '路径访问需选择源站；留空可仅使用完整原图 URL（fetch）。回源配置在发布时生效。'
                  }
                >
                  {(id) => (
                    <select
                      id={id}
                      className={selectClass}
                      value={source}
                      onChange={(e) => setSource(e.target.value)}
                    >
                      <option value=''>
                        {catalog?.default_source
                          ? '沿用已有默认源站'
                          : '不指定源站（仅使用 fetch）'}
                      </option>
                      {Object.entries(catalog?.sources || {}).map(([id, s]) => (
                        <option key={id} value={id}>
                          {s.label || id}
                          {!s.enabled ? ' · 已暂停' : ''}
                        </option>
                      ))}
                    </select>
                  )}
                </Field>
              </div>
            </details>
          )}
          <ProcessingFields
            value={shown}
            disabled={readOnly}
            onChange={(value) => {
              setParams(value)
              setNotice('')
              setPreview('')
              setPreviewJSON('')
            }}
          />
          {error && (
            <p role='alert' className='text-sm text-destructive'>
              {error}
            </p>
          )}
          {notice && (
            <p
              role='status'
              className='flex items-center gap-2 text-sm text-emerald-700 dark:text-emerald-400'
            >
              <Check className='size-4' />
              {notice}
            </p>
          )}
          {!readOnly && (
            <div className='sticky bottom-0 z-20 flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-background/95 p-4 backdrop-blur'>
              <div>
                {saved && !published.length && (
                  <Button
                    variant='ghost'
                    type='button'
                    onClick={() => void remove()}
                    disabled={busy}
                    aria-label='删除草稿'
                  >
                    <Trash2 className='text-destructive' />
                  </Button>
                )}
              </div>
              <div className='flex gap-2'>
                <Button
                  type='submit'
                  variant='outline'
                  disabled={busy || !dirty}
                >
                  {busy && <Loader2 className='animate-spin' />}保存草稿
                </Button>
                <Button
                  type='button'
                  onClick={() => void publish()}
                  disabled={busy || !saved || dirty || !style?.enabled}
                >
                  <Send className='size-4' />
                  发布新版本
                </Button>
              </div>
            </div>
          )}
        </form>
        {saved && (
          <section className='space-y-4 border-t pt-6'>
            <div className='flex items-center gap-2 text-sm font-semibold'>
              <Eye className='size-4' />
              图片预览
            </div>
            <Field label='图片地址类型'>
              {(id) => (
                <select
                  id={id}
                  className={selectClass}
                  value={imageMode}
                  onChange={(e) => {
                    setImageMode(e.target.value as 'path' | 'fetch')
                    setImagePath('')
                    setPreview('')
                    setPreviewJSON('')
                    setPreviewError('')
                    setCopied(false)
                  }}
                >
                  <option value='path'>源站下的图片路径</option>
                  <option value='fetch'>完整原图 URL（fetch）</option>
                </select>
              )}
            </Field>
            <Field
              label={imageMode === 'fetch' ? '完整原图 URL' : '原图相对路径'}
              hint={
                imageMode === 'fetch'
                  ? '仅接受完整 HTTP(S) URL，需要位于网关设置的远程来源白名单中。'
                  : `相对于 ${(version ? version.source_url : catalog?.sources[source || catalog.default_source]?.source_url) || '未配置源站（可使用 fetch）'}；可填写 uploads/a.jpg 或 /uploads/a.jpg。`
              }
            >
              {(id) => (
                <Input
                  id={id}
                  value={imagePath}
                  onChange={(e) => {
                    setImagePath(e.target.value)
                    setPreview('')
                    setPreviewJSON('')
                    setPreviewError('')
                    setCopied(false)
                  }}
                  placeholder={
                    imageMode === 'fetch'
                      ? 'https://assets.example.com/image.jpg'
                      : 'products/example.jpg'
                  }
                />
              )}
            </Field>
            <Button
              variant='outline'
              onClick={() => void loadPreview()}
              disabled={
                previewBusy || !imagePath || (view === 'draft' && dirty)
              }
            >
              {previewBusy ? <Loader2 className='animate-spin' /> : <Eye />}
              {view === 'draft' ? '预览已保存草稿' : `预览 ${view}`}
            </Button>
            {previewError && (
              <p role='alert' className='text-sm text-destructive'>
                {previewError}
              </p>
            )}
            {previewJSON && (
              <pre
                className='max-h-96 overflow-auto rounded-lg border bg-muted/30 p-4 text-xs whitespace-pre-wrap'
                aria-label='处理结果 JSON'
              >
                {previewJSON}
              </pre>
            )}
            {preview && (
              <div className='flex min-h-48 justify-center rounded-xl border bg-muted/20 p-4'>
                <img
                  src={preview}
                  alt='处理后的图片预览'
                  className='max-h-80 max-w-full object-contain'
                  onLoad={() => URL.revokeObjectURL(preview)}
                />
              </div>
            )}
            {link && (
              <div className='space-y-2'>
                <p className='text-xs font-medium'>样式链接</p>
                <div className='flex min-w-0 items-start gap-2 rounded-lg border bg-muted/30 p-3'>
                  <code className='min-w-0 flex-1 text-xs leading-6 break-all'>
                    {link}
                  </code>
                  <Button
                    size='icon'
                    variant='ghost'
                    aria-label='复制样式链接'
                    onClick={() => {
                      void navigator.clipboard
                        .writeText(link)
                        .then(() => setCopied(true))
                        .catch(() =>
                          setPreviewError('复制失败，请手动复制链接。')
                        )
                    }}
                  >
                    {copied ? <Check className='text-emerald-600' /> : <Copy />}
                  </Button>
                </div>
                <p className='text-xs leading-5 text-muted-foreground'>
                  链接始终使用最新生效版本，重新发布不需要修改业务地址。
                </p>
              </div>
            )}
          </section>
        )}
      </div>
      {confirmation}
    </div>
  )
}
