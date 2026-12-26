import type { ReactNode } from 'react'
import { Card } from '@/components/ui/card'

export function Metric({ label, value, detail, icon }: { label: string; value: ReactNode; detail?: ReactNode; icon?: ReactNode }) {
  return (
    <Card className="min-w-0 gap-0 bg-gradient-to-br from-zinc-950 to-zinc-900/40 p-3">
      <div className="flex items-start justify-between gap-2">
        <span className="font-mono text-[9px] uppercase tracking-[.16em] text-zinc-500">{label}</span>
        {icon && <span className="text-zinc-500">{icon}</span>}
      </div>
      <div className="mt-2 truncate font-mono text-xl tracking-tight text-zinc-100">{value}</div>
      {detail && <div className="mt-1 truncate text-[10px] text-zinc-500">{detail}</div>}
    </Card>
  )
}
