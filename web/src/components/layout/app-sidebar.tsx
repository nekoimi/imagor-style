import { Link, useLocation } from '@tanstack/react-router'
import { Image, Images, Database, Settings } from 'lucide-react'
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  useSidebar,
} from '@/components/ui/sidebar'

export function AppSidebar() {
  const path = useLocation().pathname
  const { setOpenMobile } = useSidebar()
  return (
    <Sidebar collapsible='icon' variant='inset'>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size='lg' asChild>
              <Link to='/' onClick={() => setOpenMobile(false)}>
                <div className='flex size-8 items-center justify-center rounded-md bg-primary text-primary-foreground'>
                  <Images className='size-4' />
                </div>
                <span className='font-semibold'>imagor-style</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  tooltip='图片样式'
                  isActive={path === '/' || path.startsWith('/styles/')}
                >
                  <Link to='/' onClick={() => setOpenMobile(false)}>
                    <Image />
                    <span>图片样式</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  tooltip='网关设置'
                  isActive={path === '/settings'}
                >
                  <Link to='/settings' onClick={() => setOpenMobile(false)}>
                    <Settings />
                    <span>网关设置</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  tooltip='源站设置'
                  isActive={path === '/sources'}
                >
                  <Link to='/sources' onClick={() => setOpenMobile(false)}>
                    <Database />
                    <span>源站设置</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarRail />
    </Sidebar>
  )
}
