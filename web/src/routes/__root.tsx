import { Link, Outlet, createRootRoute } from '@tanstack/react-router'
import { getCookie } from '@/lib/cookies'
import { useAuth } from '@/context/auth-provider'
import { CatalogProvider } from '@/context/catalog-provider'
import { Button } from '@/components/ui/button'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { AppSidebar } from '@/components/layout/app-sidebar'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { SkipToMain } from '@/components/skip-to-main'
import { ThemeSwitch } from '@/components/theme-switch'
import { Login } from '@/features/auth/login'

function Layout() {
  const auth = useAuth()
  if (!auth.user) return <Login />
  return (
    <CatalogProvider>
      <SidebarProvider defaultOpen={getCookie('sidebar_state') !== 'false'}>
        <SkipToMain />
        <AppSidebar />
        <SidebarInset className='@container/content'>
          <Header>
            <span className='flex-1 text-sm font-medium'>管理控制台</span>
            <span className='hidden text-xs text-muted-foreground sm:block'>
              {auth.user.username}
            </span>
            <Button variant='ghost' size='sm' onClick={auth.logout}>
              退出登录
            </Button>
            <ThemeSwitch />
          </Header>
          <Main id='content'>
            <Outlet />
          </Main>
        </SidebarInset>
      </SidebarProvider>
    </CatalogProvider>
  )
}

function NotFound() {
  return (
    <div className='space-y-4'>
      <h1 className='text-2xl font-semibold'>页面不存在</h1>
      <Button asChild>
        <Link to='/'>返回首页</Link>
      </Button>
    </div>
  )
}

function ErrorPage() {
  return (
    <div role='alert' className='space-y-4'>
      <h1 className='text-2xl font-semibold'>页面加载失败</h1>
      <Button onClick={() => window.location.reload()}>重新加载</Button>
    </div>
  )
}

export const Route = createRootRoute({
  component: Layout,
  notFoundComponent: NotFound,
  errorComponent: ErrorPage,
})
