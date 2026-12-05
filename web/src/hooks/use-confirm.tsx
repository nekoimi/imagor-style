import { useEffect, useRef, useState } from 'react'
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogHeader,
  AlertDialogFooter,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogAction,
  AlertDialogCancel,
} from '@/components/ui/alert-dialog'
import { buttonVariants } from '@/components/ui/button'

type Confirmation = {
  title: string
  description: string
  action: string
  destructive?: boolean
}

// Keep the confirmation inside its owning modal's React tree so Radix can
// manage nested focus, Escape handling, and restoration to the original button.
export function useConfirm() {
  const [pending, setPending] = useState<Confirmation | null>(null)
  const resolve = useRef<((accepted: boolean) => void) | null>(null)
  useEffect(
    () => () => {
      resolve.current?.(false)
      resolve.current = null
    },
    []
  )

  function confirm(options: Confirmation): Promise<boolean> {
    if (resolve.current) return Promise.resolve(false)
    setPending(options)
    return new Promise<boolean>((done) => {
      resolve.current = done
    })
  }

  function finish(accepted: boolean) {
    const done = resolve.current
    resolve.current = null
    setPending(null)
    done?.(accepted)
  }

  const confirmation = pending && (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open) finish(false)
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{pending.title}</AlertDialogTitle>
          <AlertDialogDescription>{pending.description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel onClick={() => finish(false)}>
            取消
          </AlertDialogCancel>
          <AlertDialogAction
            className={buttonVariants({
              variant: pending.destructive ? 'destructive' : 'default',
            })}
            onClick={() => finish(true)}
          >
            {pending.action}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )

  return { confirm, confirmation, isConfirming: pending !== null }
}
