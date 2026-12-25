import { cn } from '@/lib/utils'

const PORTRAITS: Record<string, string> = {
  wolf: '/roles/wolf.svg',
  seer: '/roles/seer.svg',
  witch: '/roles/witch.svg',
  hunter: '/roles/hunter.svg',
  idiot: '/roles/idiot.svg',
  villager: '/roles/villager.svg',
}

export function RolePortrait({ role, className }: { role?: string | null; className?: string }) {
  const src = (role && PORTRAITS[role]) || '/roles/unknown.svg'
  return <img src={src} alt="" draggable={false} className={cn('h-full w-full object-cover object-top', className)} />
}
