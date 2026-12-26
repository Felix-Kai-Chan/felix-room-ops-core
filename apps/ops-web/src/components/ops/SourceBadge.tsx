import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import type { SourceMode } from '@/hooks/use-ops-console'

const META: Record<SourceMode | 'derived' | 'mock-series', { label: string; variant: 'success' | 'warning' | 'info' | 'muted' | 'violet' }> = {
  live: { label: 'LIVE', variant: 'success' },
  mock: { label: 'MOCK', variant: 'warning' },
  fallback: { label: 'RULE FALLBACK', variant: 'violet' },
  spectate: { label: 'SPECTATE', variant: 'info' },
  derived: { label: 'DERIVED', variant: 'info' },
  'mock-series': { label: 'MOCK SERIES', variant: 'warning' },
}

export function SourceBadge({ source, label }: { source: SourceMode | 'derived' | 'mock-series'; label?: string }) {
  const meta = META[source]
  return (
    <Badge variant={meta.variant} className={cn('font-mono text-[9px] tracking-wider', source === 'live' && 'shadow-[0_0_12px_rgba(52,211,153,.08)]')}>
      {label ?? meta.label}
    </Badge>
  )
}
