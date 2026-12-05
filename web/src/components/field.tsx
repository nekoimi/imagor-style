import { useId, type ReactElement } from 'react'

export function Field({
  label,
  hint,
  children,
}: {
  label: string
  hint?: string
  children: (id: string) => ReactElement
}) {
  const id = useId()
  return (
    <div className='space-y-2'>
      <label htmlFor={id} className='text-sm font-medium'>
        {label}
      </label>
      {children(id)}
      {hint && (
        <p className='text-xs leading-relaxed text-muted-foreground'>{hint}</p>
      )}
    </div>
  )
}
