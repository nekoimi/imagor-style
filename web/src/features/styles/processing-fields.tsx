import { useState } from 'react'
import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-react'
import type { Parameters } from '@/context/catalog-provider'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Field } from '@/components/field'
import filterCatalog from '../../../../shared/imagor-filters.json'

type Argument = {
  key: string
  label: string
  type: string
  default: string
  required: boolean
  min?: number
  max?: number
  options?: string[]
}
type Definition = {
  name: string
  label: string
  category: string
  args: Argument[]
  hint: string
}
const definitions: Definition[] = filterCatalog
const selectClass = 'h-9 w-full rounded-md border bg-background px-3 text-sm'
const categories = [
  '尺寸裁剪',
  '画面效果',
  '水印合成',
  '编码输出',
  '动图文档',
  '色彩元数据',
  '智能检测',
  '响应控制',
]
const formats = [
  'jpeg',
  'png',
  'webp',
  'avif',
  'gif',
  'heif',
  'jxl',
  'tiff',
  'jp2',
  'svg',
]
const defaultImage: Parameters = {
  width: 0,
  height: 0,
  fit: 'original',
  position: 'center',
  quality: 0,
  format: '',
}

export function ProcessingFields({
  value,
  onChange,
  disabled = false,
  depth = 0,
}: {
  value: Parameters
  onChange: (value: Parameters) => void
  disabled?: boolean
  depth?: number
}) {
  function update<K extends keyof Parameters>(key: K, next: Parameters[K]) {
    onChange({ ...value, [key]: next })
  }
  function numeric(
    key: 'width' | 'height' | 'quality' | 'trim_tolerance',
    label: string,
    max: number
  ) {
    return (
      <Field label={label}>
        {(id) => (
          <Input
            id={id}
            type='number'
            min={0}
            max={max}
            value={value[key] ?? 0}
            disabled={disabled}
            onChange={(e) => update(key, Number(e.target.value))}
          />
        )}
      </Field>
    )
  }
  function select(
    key:
      | 'fit'
      | 'position'
      | 'h_align'
      | 'v_align'
      | 'format'
      | 'trim_by'
      | 'output',
    label: string,
    options: [string, string][]
  ) {
    return (
      <Field label={label}>
        {(id) => (
          <select
            id={id}
            className={selectClass}
            value={value[key] || ''}
            disabled={disabled}
            onChange={(e) => update(key, e.target.value)}
          >
            {options.map(([v, l]) => (
              <option key={v} value={v}>
                {l}
              </option>
            ))}
          </select>
        )}
      </Field>
    )
  }
  function toggle(key: 'h_flip' | 'v_flip' | 'trim', label: string) {
    return (
      <label className='flex items-center gap-2 text-sm'>
        <input
          type='checkbox'
          className='size-4 accent-primary'
          checked={!!value[key]}
          disabled={disabled}
          onChange={(e) => update(key, e.target.checked)}
        />
        {label}
      </label>
    )
  }
  function move(index: number, direction: number) {
    const filters = [...(value.filters || [])]
    const target = index + direction
    if (target < 0 || target >= filters.length) return
    ;[filters[index], filters[target]] = [filters[target], filters[index]]
    update('filters', filters)
  }
  return (
    <Tabs defaultValue={categories[0]}>
      <TabsList
        aria-label={depth ? '叠加图处理参数分类' : '处理参数分类'}
        className='grid w-full grid-cols-2 gap-1 sm:grid-cols-4 xl:grid-cols-8'
      >
        {categories.map((category) => (
          <TabsTrigger key={category} value={category}>
            {category}
          </TabsTrigger>
        ))}
      </TabsList>
      {categories.map((category) => (
        <TabsContent key={category} value={category}>
          <Card>
            <CardHeader>
              <CardTitle>
                <h2>{category}</h2>
              </CardTitle>
              <CardDescription>
                {category === '尺寸裁剪'
                  ? '先去边和裁剪，再缩放、对齐、留白。像素坐标也支持 0–1 比例。'
                  : category === '水印合成'
                    ? '文字和图像叠加；远程图片必须位于全局 fetch 白名单，统一通过网关回源。'
                    : category === '响应控制'
                      ? '稳定链接保持重新校验缓存；max_age 仅控制处理器上游，不能覆盖网关的发布一致性。'
                      : '通过处理步骤添加参数，编号代表整个滤镜流水线的执行顺序。'}
              </CardDescription>
            </CardHeader>
            <CardContent className='space-y-5'>
              {category === '尺寸裁剪' && (
                <>
                  <Field
                    label='纯色画布（可选）'
                    hint='填写 white、none 或 ff8800 等颜色，指定非零宽高后无需读取原图；留空正常回源。'
                  >
                    {(id) => (
                      <Input
                        id={id}
                        value={value.source_color || ''}
                        disabled={disabled}
                        onChange={(e) => update('source_color', e.target.value)}
                        placeholder='例如 none 或 ff8800'
                      />
                    )}
                  </Field>
                  <div className='grid gap-4 sm:grid-cols-2 xl:grid-cols-3'>
                    {select('fit', '适应方式', [
                      ['contain', '等比适应 contain'],
                      ['cover', '裁剪填充 cover'],
                      ['stretch', '拉伸 stretch'],
                      ['full-fit-in', '完整适应 full-fit-in'],
                      ['adaptive-fit-in', '自适应 adaptive-fit-in'],
                      ['adaptive-full-fit-in', '自适应完整适应'],
                      ['original', '保留原尺寸'],
                    ])}
                    {numeric('width', '宽度（px）', 8192)}
                    {numeric('height', '高度（px）', 8192)}
                    {select('position', '裁剪策略', [
                      ['center', '普通裁剪'],
                      ['smart', '智能裁剪'],
                      ['top', '顶部'],
                      ['bottom', '底部'],
                      ['left', '左侧'],
                      ['right', '右侧'],
                    ])}
                    {select('h_align', '水平对齐', [
                      ['', '沿用裁剪策略'],
                      ['left', '左'],
                      ['center', '中'],
                      ['right', '右'],
                    ])}
                    {select('v_align', '垂直对齐', [
                      ['', '沿用裁剪策略'],
                      ['top', '上'],
                      ['middle', '中'],
                      ['bottom', '下'],
                    ])}
                  </div>
                  <p className='text-xs text-muted-foreground'>
                    宽或高为 0 时按比例计算。保留原尺寸时可将宽高均设为 0；SVG
                    透传需同时将质量设为 0。
                  </p>
                  <div className='flex flex-wrap gap-5'>
                    {toggle('h_flip', '水平翻转')}
                    {toggle('v_flip', '垂直翻转')}
                    {toggle('trim', '自动去边')}
                  </div>
                  {value.trim && (
                    <div className='grid gap-4 sm:grid-cols-2'>
                      {select('trim_by', '去边参考角', [
                        ['top-left', '左上角'],
                        ['bottom-right', '右下角'],
                      ])}
                      {numeric('trim_tolerance', '去边容差', 255)}
                    </div>
                  )}
                  <label className='flex items-center gap-2 text-sm'>
                    <input
                      type='checkbox'
                      checked={!!value.crop}
                      disabled={disabled}
                      onChange={(e) =>
                        update(
                          'crop',
                          e.target.checked
                            ? { left: 0, top: 0, right: 1, bottom: 1 }
                            : undefined
                        )
                      }
                    />
                    缩放前手动裁剪
                  </label>
                  {value.crop && (
                    <div className='grid grid-cols-2 gap-4 sm:grid-cols-4'>
                      {(['left', 'top', 'right', 'bottom'] as const).map(
                        (key, i) => (
                          <Field
                            key={key}
                            label={['左坐标', '上坐标', '右坐标', '下坐标'][i]}
                          >
                            {(id) => (
                              <Input
                                id={id}
                                type='number'
                                min={0}
                                max={100000}
                                step='any'
                                value={value.crop![key]}
                                disabled={disabled}
                                onChange={(e) =>
                                  update('crop', {
                                    ...value.crop!,
                                    [key]: Number(e.target.value),
                                  })
                                }
                              />
                            )}
                          </Field>
                        )
                      )}
                    </div>
                  )}
                  <label className='flex items-center gap-2 text-sm'>
                    <input
                      type='checkbox'
                      checked={!!value.padding}
                      disabled={disabled}
                      onChange={(e) =>
                        update(
                          'padding',
                          e.target.checked
                            ? { left: 0, top: 0, right: 0, bottom: 0 }
                            : undefined
                        )
                      }
                    />
                    缩放后四边留白
                  </label>
                  {value.padding && (
                    <div className='grid grid-cols-2 gap-4 sm:grid-cols-4'>
                      {(['left', 'top', 'right', 'bottom'] as const).map(
                        (key, i) => (
                          <Field
                            key={key}
                            label={['左留白', '上留白', '右留白', '下留白'][i]}
                          >
                            {(id) => (
                              <Input
                                id={id}
                                type='number'
                                min={0}
                                max={8192}
                                value={value.padding![key]}
                                disabled={disabled}
                                onChange={(e) =>
                                  update('padding', {
                                    ...value.padding!,
                                    [key]: Number(e.target.value),
                                  })
                                }
                              />
                            )}
                          </Field>
                        )
                      )}
                    </div>
                  )}
                  {!!depth && (
                    <div className='grid gap-4 sm:grid-cols-2'>
                      {(['width_expression', 'height_expression'] as const).map(
                        (key, i) => (
                          <Field
                            key={key}
                            label={i ? '继承父画布高度' : '继承父画布宽度'}
                            hint='可选 full 或 full-20，填写后覆盖对应像素尺寸。'
                          >
                            {(id) => (
                              <Input
                                id={id}
                                value={value[key] || ''}
                                disabled={disabled}
                                placeholder='full-20'
                                onChange={(e) => update(key, e.target.value)}
                              />
                            )}
                          </Field>
                        )
                      )}
                    </div>
                  )}
                </>
              )}
              {category === '编码输出' && (
                <div className='grid gap-4 sm:grid-cols-2'>
                  {select('format', '输出格式', [
                    ['', '由 imagor 决定（原格式 / 自动协商）'],
                    ...formats.map(
                      (v) => [v, v.toUpperCase()] as [string, string]
                    ),
                  ])}
                  {numeric('quality', '图片质量', 100)}
                  {!depth &&
                    select('output', '响应内容', [
                      ['', '处理后的图片'],
                      ['meta', '图片元数据 JSON（支持哈希 / 平均色）'],
                      ['params', '参数 JSON（不调用 imagor）'],
                    ])}
                </div>
              )}
              <div className='space-y-3'>
                {(value.filters || []).map((filter, index) => {
                  const spec = definitions.find((d) => d.name === filter.name)
                  if (!spec || spec.category !== category) return null
                  return (
                    <div
                      key={index}
                      className='space-y-4 rounded-lg border bg-muted/10 p-4'
                    >
                      <div className='flex flex-wrap items-center justify-between gap-2'>
                        <div>
                          <p className='text-sm font-medium'>
                            {index + 1}. {spec.label}{' '}
                            <span className='font-mono text-xs text-muted-foreground'>
                              {filter.name}()
                            </span>
                          </p>
                          {spec.hint && (
                            <p className='mt-1 text-xs leading-5 text-muted-foreground'>
                              {spec.hint}
                            </p>
                          )}
                        </div>
                        <div className='flex gap-1'>
                          <Button
                            type='button'
                            size='icon'
                            variant='ghost'
                            aria-label={`上移步骤 ${index + 1}`}
                            disabled={disabled || index === 0}
                            onClick={() => move(index, -1)}
                          >
                            <ArrowUp />
                          </Button>
                          <Button
                            type='button'
                            size='icon'
                            variant='ghost'
                            aria-label={`下移步骤 ${index + 1}`}
                            disabled={
                              disabled ||
                              index === (value.filters?.length || 0) - 1
                            }
                            onClick={() => move(index, 1)}
                          >
                            <ArrowDown />
                          </Button>
                          <Button
                            type='button'
                            size='icon'
                            variant='ghost'
                            aria-label={`删除步骤 ${index + 1}`}
                            disabled={disabled}
                            onClick={() =>
                              update(
                                'filters',
                                value.filters?.filter((_, i) => i !== index)
                              )
                            }
                          >
                            <Trash2 />
                          </Button>
                        </div>
                      </div>
                      <div className='grid gap-4 sm:grid-cols-2'>
                        {spec.args.map((argument, argIndex) => {
                          const change = (next: string) => {
                            const filters = [...(value.filters || [])]
                            const args = [...filter.args]
                            while (args.length < spec.args.length) args.push('')
                            args[argIndex] = next
                            filters[index] = { ...filter, args }
                            update('filters', filters)
                          }
                          return (
                            <Field
                              key={argument.key}
                              label={argument.label}
                              hint={
                                argument.required
                                  ? undefined
                                  : '留空使用 imagor 默认值。'
                              }
                            >
                              {(id) =>
                                argument.options ? (
                                  <select
                                    id={id}
                                    value={filter.args[argIndex] || ''}
                                    disabled={disabled}
                                    onChange={(e) => change(e.target.value)}
                                    className={selectClass}
                                  >
                                    {!argument.required && (
                                      <option value=''>默认</option>
                                    )}
                                    {argument.options.map((v) => (
                                      <option key={v} value={v}>
                                        {v}
                                      </option>
                                    ))}
                                  </select>
                                ) : argument.key === 'text' ? (
                                  <textarea
                                    id={id}
                                    rows={3}
                                    value={filter.args[argIndex] || ''}
                                    disabled={disabled}
                                    onChange={(e) => change(e.target.value)}
                                    className='w-full rounded-md border bg-background p-3 text-sm'
                                  />
                                ) : (
                                  <Input
                                    id={id}
                                    type={
                                      argument.type === 'number'
                                        ? 'number'
                                        : 'text'
                                    }
                                    min={argument.min}
                                    max={argument.max}
                                    step='any'
                                    value={filter.args[argIndex] || ''}
                                    disabled={disabled}
                                    onChange={(e) => change(e.target.value)}
                                    placeholder={argument.default}
                                    required={argument.required}
                                  />
                                )
                              }
                            </Field>
                          )
                        })}
                      </div>
                      {filter.name === 'image' && depth < 3 && (
                        <details className='rounded-lg border p-3'>
                          <summary className='cursor-pointer text-sm'>
                            叠加图处理参数（可选）
                          </summary>
                          <div className='mt-4'>
                            <ProcessingFields
                              depth={depth + 1}
                              value={filter.image_parameters || defaultImage}
                              disabled={disabled}
                              onChange={(nested) => {
                                const filters = [...(value.filters || [])]
                                filters[index] = {
                                  ...filter,
                                  image_parameters: nested,
                                }
                                update('filters', filters)
                              }}
                            />
                          </div>
                        </details>
                      )}
                    </div>
                  )
                })}
              </div>
              {!disabled && (
                <FilterPicker
                  category={category}
                  onAdd={(name) => {
                    const spec = definitions.find((d) => d.name === name)!
                    update('filters', [
                      ...(value.filters || []),
                      { name, args: spec.args.map((a) => a.default) },
                    ])
                  }}
                />
              )}
            </CardContent>
          </Card>
        </TabsContent>
      ))}
    </Tabs>
  )
}

function FilterPicker({
  category,
  onAdd,
}: {
  category: string
  onAdd: (name: string) => void
}) {
  const [selected, setSelected] = useState('')
  return (
    <div className='flex flex-wrap gap-2'>
      <select
        aria-label={`选择${category}处理步骤`}
        className={`${selectClass} min-w-0 flex-1 sm:max-w-sm`}
        value={selected}
        onChange={(e) => setSelected(e.target.value)}
      >
        <option value=''>选择处理步骤…</option>
        {definitions
          .filter((d) => d.category === category)
          .map((d) => (
            <option key={d.name} value={d.name}>
              {d.label} · {d.name}
            </option>
          ))}
      </select>
      <Button
        type='button'
        variant='outline'
        disabled={!selected}
        onClick={() => {
          onAdd(selected)
          setSelected('')
        }}
      >
        <Plus />
        添加步骤
      </Button>
    </div>
  )
}
