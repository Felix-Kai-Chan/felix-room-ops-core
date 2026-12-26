import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Card } from '@/components/ui/card'
import { SourceBadge } from '@/components/ops/SourceBadge'
import type { RoomInfo } from '@/lib/types'

interface Point { label: string; value: number }

export function TrendCard({ title, subtitle, points, source, unit }: { title: string; subtitle: string; points: Point[]; source: 'derived' | 'mock-series'; unit: string }) {
  return (
    <Card className="min-w-0 gap-0 overflow-hidden p-0">
      <div className="flex items-start justify-between border-b border-zinc-800/80 px-4 py-3">
        <div>
          <div className="text-xs font-medium text-zinc-200">{title}</div>
          <div className="mt-0.5 text-[10px] text-zinc-500">{subtitle}</div>
        </div>
        <SourceBadge source={source} />
      </div>
      <div className="h-40 px-1 pb-2 pt-2">
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={points} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
            <defs>
              <linearGradient id={`fill-${title.replace(/\s/g, '')}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#a1a1aa" stopOpacity={0.26} />
                <stop offset="100%" stopColor="#a1a1aa" stopOpacity={0.01} />
              </linearGradient>
            </defs>
            <CartesianGrid vertical={false} stroke="#27272a" strokeDasharray="3 3" />
            <XAxis dataKey="label" hide />
            <YAxis hide domain={[0, 'auto']} />
            <Tooltip
              contentStyle={{ background: '#0c0c0f', border: '1px solid #27272a', borderRadius: 4, fontSize: 10, fontFamily: 'var(--font-mono)' }}
              labelStyle={{ color: '#a1a1aa' }}
              itemStyle={{ color: '#e4e4e7' }}
              formatter={(value) => [`${value} ${unit}`, title]}
            />
            <Area type="monotone" dataKey="value" stroke="#d4d4d8" strokeWidth={1.4} fill={`url(#fill-${title.replace(/\s/g, '')})`} dot={false} isAnimationActive={false} />
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </Card>
  )
}

export function roomActivityPoints(rooms: RoomInfo[]): Point[] {
  const top = [...rooms].sort((a, b) => b.latest_seq - a.latest_seq).slice(0, 12).reverse()
  return top.length
    ? top.map((room) => ({ label: room.room_id.slice(-5), value: room.latest_seq }))
    : Array.from({ length: 12 }, (_, i) => ({ label: `${i}`, value: 0 }))
}

export function tokenPoints(totalTokens: number, totalCost: number): Point[] {
  const points = 12
  return Array.from({ length: points }, (_, i) => {
    const weight = 0.35 + (i / Math.max(1, points - 1)) * 0.65
    return { label: `${i + 1}`, value: Math.round(totalTokens * weight) }
  }).map((point, i) => ({ ...point, label: `${i + 1}`, value: point.value + Math.round(totalCost * 100 * (i / points)) }))
}
