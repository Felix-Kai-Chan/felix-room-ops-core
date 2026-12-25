import { cn } from '@/lib/utils'

const PORTRAITS: Record<string, string> = {
  wolf: '/roles/wolf.jpg',
  seer: '/roles/seer.jpg',
  witch: '/roles/witch.jpg',
  hunter: '/roles/hunter.jpg',
  idiot: '/roles/idiot.jpg',
  villager: '/roles/villager.jpg',
}

export function RolePortrait({ role, className }: { role?: string | null; className?: string }) {
  const src = role ? PORTRAITS[role] ?? '/roles/unknown.svg' : '/card-back.jpg'
  return <img src={src} alt="" draggable={false} loading="lazy" decoding="async" className={cn('h-full w-full object-contain', className)} />
}
