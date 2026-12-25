import { cn } from '@/lib/utils'

const PORTRAITS: Record<string, string> = {
  killer: '/roles/killer.svg',
  police: '/roles/police.svg',
  doctor: '/roles/doctor.svg',
  sniper: '/roles/sniper.svg',
  civilian: '/roles/civilian.svg',
}

export function RolePortrait({ role, className }: { role?: string | null; className?: string }) {
  const src = (role && PORTRAITS[role]) || '/roles/unknown.svg'
  return <img src={src} alt="" draggable={false} className={cn('h-full w-full object-cover object-top', className)} />
}
