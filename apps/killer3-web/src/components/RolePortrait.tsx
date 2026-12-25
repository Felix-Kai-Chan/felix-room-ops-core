import { cn } from '@/lib/utils'

const PORTRAITS: Record<string, string> = {
  killer: '/roles/killer.jpg',
  police: '/roles/police.jpg',
  doctor: '/roles/doctor.jpg',
  sniper: '/roles/sniper.jpg',
  civilian: '/roles/civilian.jpg',
}

export function RolePortrait({ role, className }: { role?: string | null; className?: string }) {
  const src = role ? PORTRAITS[role] ?? '/roles/unknown.svg' : '/card-back.jpg'
  return <img src={src} alt="" draggable={false} loading="lazy" decoding="async" className={cn('h-full w-full object-contain', className)} />
}
