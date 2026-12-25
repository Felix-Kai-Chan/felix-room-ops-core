import { useEffect, useMemo, useState } from 'react'
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

import type { RoomEvent } from '@/lib/types'
import { formatClock } from '@/lib/utils'

const BUCKETS = 12
const BUCKET_MS = 5000

interface ThroughputChartProps {
  events: RoomEvent[]
}

export function ThroughputChart({ events }: ThroughputChartProps) {
  const [now, setNow] = useState(() => Date.now())

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 2000)
    return () => window.clearInterval(timer)
  }, [])

  const data = useMemo(() => {
    const end = Math.ceil(now / BUCKET_MS) * BUCKET_MS
    const start = end - BUCKETS * BUCKET_MS
    const rows = Array.from({ length: BUCKETS }, (_, i) => {
      const bucketStart = start + i * BUCKET_MS
      return { label: formatClock(bucketStart).slice(3), count: 0 }
    })
    for (const ev of events) {
      if (!ev.receivedAt) continue
      const idx = Math.floor((ev.receivedAt - start) / BUCKET_MS)
      if (idx >= 0 && idx < BUCKETS) rows[idx].count += 1
    }
    return rows
  }, [events, now])

  return (
    <div className="h-full w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 4, right: 2, bottom: 2, left: 2 }}>
          <defs>
            <linearGradient id="throughput-fill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="#e4e4e7" stopOpacity={0.28} />
              <stop offset="100%" stopColor="#e4e4e7" stopOpacity={0.02} />
            </linearGradient>
          </defs>
          <CartesianGrid vertical={false} stroke="#27272a" strokeDasharray="3 3" />
          <XAxis dataKey="label" hide />
          <YAxis hide allowDecimals={false} domain={[0, 'auto']} />
          <Tooltip
            cursor={{ stroke: '#3f3f46', strokeWidth: 1 }}
            contentStyle={{
              background: '#0c0c0f',
              border: '1px solid #27272a',
              borderRadius: 6,
              fontSize: 11,
              fontFamily: 'var(--font-mono)',
              padding: '4px 8px',
            }}
            labelStyle={{ color: '#a1a1aa', fontSize: 10 }}
            itemStyle={{ color: '#e4e4e7', fontSize: 11, padding: 0 }}
          />
          <Area
            type="monotone"
            dataKey="count"
            name="events"
            stroke="#e4e4e7"
            strokeWidth={1.5}
            fill="url(#throughput-fill)"
            dot={false}
            activeDot={{ r: 2.5, fill: '#fafafa', stroke: '#09090b' }}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  )
}
