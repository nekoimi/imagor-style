import { useState, type FormEvent } from 'react'
import { Images, Loader2, ArrowRight } from 'lucide-react'
import { useAuth } from '@/context/auth-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/field'
import { ThemeSwitch } from '@/components/theme-switch'

export function Login() {
  const auth = useAuth()
  const [account, setAccount] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await auth.login(account, password)
    } catch (err) {
      setError(err instanceof Error ? err.message : '登录失败')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className='grid min-h-svh lg:grid-cols-2'>
      <aside className='relative hidden flex-col justify-between overflow-hidden bg-slate-950 p-12 text-white lg:flex'>
        <div className='flex items-center gap-3 text-lg font-semibold'>
          <Images className='size-7' />
          imagor-style
        </div>
        <div className='relative z-10 max-w-lg space-y-6'>
          <span className='rounded-full border border-white/20 px-3 py-1 text-xs tracking-widest text-slate-300'>
            IMAGE DELIVERY, SIMPLIFIED
          </span>
          <h2 className='text-5xl leading-tight font-semibold tracking-tight'>
            一个样式，
            <br />
            用在每一张图片上。
          </h2>
          <p className='max-w-sm text-base leading-8 text-slate-400'>
            连接源站，定义图片样式，发布稳定的样式链接。让每一次图片交付都保持一致。
          </p>
          <div className='rounded-xl border border-white/10 bg-white/5 p-5 font-mono text-sm text-emerald-300'>
            /product.jpg?style=thumbnail
          </div>
        </div>
        <p className='text-xs text-slate-500'>
          Powered by imagor · Built for your images
        </p>
        <div className='pointer-events-none absolute -right-32 -bottom-32 size-96 rounded-full bg-emerald-800/15 blur-3xl' />
      </aside>
      <main className='relative flex items-center justify-center px-6 py-16'>
        <div className='absolute top-6 right-6'>
          <ThemeSwitch />
        </div>
        <div className='w-full max-w-sm space-y-8'>
          <div className='space-y-3'>
            <div className='mb-8 flex items-center gap-2 font-semibold lg:hidden'>
              <Images />
              imagor-style
            </div>
            <h1 className='text-3xl font-semibold tracking-tight'>欢迎回来</h1>
            <p className='text-sm leading-6 text-muted-foreground'>
              使用启动时生成的账号和密码登录。已有账号可继续使用。
            </p>
          </div>
          {auth.loading ? (
            <p role='status'>正在连接服务…</p>
          ) : auth.error ? (
            <div className='space-y-4'>
              <p role='alert' className='text-sm text-destructive'>
                {auth.error}
              </p>
              <Button onClick={auth.reload}>重新连接</Button>
            </div>
          ) : (
            <form className='space-y-5' onSubmit={submit}>
              <Field
                label='账号'
                hint='支持用户名或邮箱；首次启动默认账号为 admin。'
              >
                {(id) => (
                  <Input
                    id={id}
                    type='text'
                    autoComplete='username'
                    value={account}
                    onChange={(e) => setAccount(e.target.value)}
                    maxLength={100}
                    required
                    placeholder='admin'
                  />
                )}
              </Field>
              <Field
                label='密码'
                hint='初始密码在首次启动控制台中显示，请妥善保存。'
              >
                {(id) => (
                  <Input
                    id={id}
                    type='password'
                    autoComplete='current-password'
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    minLength={1}
                    maxLength={50}
                    required
                  />
                )}
              </Field>
              {error && (
                <p role='alert' className='text-sm text-destructive'>
                  {error}
                </p>
              )}
              <Button type='submit' className='h-11 w-full' disabled={busy}>
                {busy ? <Loader2 className='animate-spin' /> : null}
                登录
                {!busy && <ArrowRight className='ml-auto size-4' />}
              </Button>
            </form>
          )}
        </div>
      </main>
    </div>
  )
}
