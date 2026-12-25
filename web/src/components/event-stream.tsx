import { useEffect, useRef, useState } from 'react'
import { Inbox, ListTree, LoaderCircle, RefreshCw, TriangleAlert, Unplug } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { channelOfEvent, formatEvent } from '@/lib/format'
import type { ConnState, PlayerView, RoomEvent } from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'

type TabId = 'public' | 'mafia' | 'police'

const TABS: { id: TabId; label: string; dot: string; hint: string }[] = [
  { id: 'public', label: 'Public', dot: 'bg-zinc-400', hint: '公开阶段与投票事件' },
  { id: 'mafia', label: 'Mafia', dot: 'bg-red-400', hint: '狼人 / 夜间私密行动' },
  { id: 'police', label: 'Police', dot: 'bg-sky-400', hint: '警察 / 预言家查验' },
]

const SEQ_TONE: Record<TabId, string> = {
  public: 'border-zinc-700 bg-zinc-900 text-zinc-300',
  mafia: 'border-red-500/30 bg-red-500/10 text-red-300',
  police: 'border-sky-500/30 bg-sky-500/10 text-sky-300',
}

interface EventStreamProps {
  events: RoomEvent[]
  players: PlayerView[]
  conn: ConnState
  cursorSeq: number
  serverSeq: number
  missingSeq: number
  onDisconnect: () => void
  onReconnect: () => void
}

export function EventStream({
  events,
  players,
  conn,
  cursorSeq,
  serverSeq,
  missingSeq,
  onDisconnect,
  onReconnect,
}: EventStreamProps) {
  const [activeTab, setActiveTab] = useState<TabId>('public')
  const viewportRefs = useRef<Record<TabId, HTMLDivElement | null>>({ public: null, mafia: null, police: null })

  const grouped: Record<TabId, RoomEvent[]> = { public: [], mafia: [], police: [] }
  for (const ev of events) grouped[channelOfEvent(ev)].push(ev)

  useEffect(() => {
    const el = viewportRefs.current[activeTab]
    if (!el) return
    const raf = requestAnimationFrame(() => {
      el.scrollTop = el.scrollHeight
    })
    return () => cancelAnimationFrame(raf)
  }, [activeTab, events])

  const pendingConn = conn === 'connecting' || conn === 'reconnecting'
  const showOfflineGap = conn === 'offline' && missingSeq > 0

  return (
    <Card className="flex h-[380px] min-h-0 shrink-0 flex-col gap-0 overflow-hidden xl:h-auto xl:flex-1 xl:shrink">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 pt-3 pb-2">
        <div className="flex items-center gap-2">
          <ListTree className="size-4 text-zinc-500" />
          <span className="text-sm font-medium">事件流</span>
        </div>
        <div className="flex items-center gap-1.5 font-mono text-[10px] text-zinc-500">
          <span>cursor</span>
          <span className="tabular-nums text-zinc-200">#{cursorSeq}</span>
          <span className="text-zinc-700">/</span>
          <span>server</span>
          <span className="tabular-nums text-zinc-400">#{serverSeq}</span>
        </div>

        <div className="ml-auto flex items-center gap-2">
          {conn === 'live' && (
            <Button
              size="xs"
              variant="outline"
              onClick={onDisconnect}
              title="关闭 WS。之后仍可通过 REST 提交动作制造 seq 缺口，再点击重连补发。"
            >
              <Unplug />
              模拟断线
            </Button>
          )}
          {conn === 'offline' && (
            <Button
              size="xs"
              variant={missingSeq > 0 ? 'default' : 'outline'}
              onClick={onReconnect}
              title={`以 after=${cursorSeq} 重新连接 WS 并补发缺失事件`}
            >
              <RefreshCw />
              {missingSeq > 0 ? `重连并补发 ${missingSeq} 条` : '重新连接'}
            </Button>
          )}
          {pendingConn && (
            <Button size="xs" variant="outline" disabled>
              <LoaderCircle className="animate-spin" />
              {conn === 'reconnecting' ? '补发中…' : '连接中…'}
            </Button>
          )}
        </div>
      </div>

      {showOfflineGap && (
        <div className="flex items-center gap-2 border-y border-amber-500/20 bg-amber-500/[0.06] px-4 py-1.5 text-[11px] text-amber-300/90">
          <TriangleAlert className="size-3.5 shrink-0" />
          <span>
            检测到 seq 缺口：cursor <span className="font-mono">#{cursorSeq}</span>，服务端已到{' '}
            <span className="font-mono">#{serverSeq}</span>。重连将携带{' '}
            <span className="font-mono">after={cursorSeq}</span> 补发 {missingSeq} 条事件。
          </span>
        </div>
      )}

      <Tabs
        value={activeTab}
        onValueChange={(v) => setActiveTab(v as TabId)}
        className="flex min-h-0 flex-1 flex-col gap-0"
      >
        <div className="flex items-center justify-between gap-2 px-4 pb-2">
          <TabsList className="max-w-full overflow-x-auto scrollbar-none">
            {TABS.map((tab) => (
              <TabsTrigger key={tab.id} value={tab.id} title={tab.hint}>
                <span className={cn('size-1.5 rounded-full', tab.dot)} />
                <span className="font-mono text-[11px]">{tab.label}</span>
                <span className="font-mono text-[10px] text-zinc-500 tabular-nums">{grouped[tab.id].length}</span>
              </TabsTrigger>
            ))}
          </TabsList>
          <span className="hidden font-mono text-[10px] text-zinc-600 sm:block">按通道筛选 · seq 连续递增</span>
        </div>

        {TABS.map((tab) => {
          const list = grouped[tab.id]
          return (
            <TabsContent
              key={tab.id}
              value={tab.id}
              className="relative mt-0 min-h-0 flex-1 data-[state=inactive]:hidden"
            >
              <ScrollArea
                className="h-full"
                viewportRef={(el) => {
                  viewportRefs.current[tab.id] = el
                }}
              >
                {list.length === 0 ? (
                  <div className="flex min-h-[220px] flex-col items-center justify-center gap-2 px-6 py-10 text-center">
                    <Inbox className="size-5 text-zinc-700" />
                    <div className="text-xs text-zinc-500">
                      {tab.label} 通道暂无事件
                    </div>
                    <div className="max-w-xs text-[11px] leading-relaxed text-zinc-600">{tab.hint}；提交动作或推进阶段后按 seq 追加。</div>
                  </div>
                ) : (
                  <div>
                    {list.map((ev) => (
                      <EventRow key={ev.seq} ev={ev} tab={tab.id} players={players} />
                    ))}
                  </div>
                )}
              </ScrollArea>
            </TabsContent>
          )
        })}
      </Tabs>
    </Card>
  )
}

function EventRow({ ev, tab, players }: { ev: RoomEvent; tab: TabId; players: PlayerView[] }) {
  const f = formatEvent(ev, players)
  return (
    <div
      className={cn(
        'flex items-start gap-2.5 border-b border-zinc-800/50 px-4 py-2 last:border-b-0',
        ev.backfilled ? 'backfill-flash' : 'event-insert',
      )}
    >
      <span
        className={cn(
          'mt-px inline-flex h-5 min-w-10 shrink-0 items-center justify-center rounded border px-1 font-mono text-[10px] tabular-nums',
          SEQ_TONE[tab],
        )}
      >
        #{ev.seq}
      </span>

      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-xs font-medium text-zinc-200">{f.title}</span>
          {f.actionType && (
            <code className="rounded bg-zinc-900 px-1 py-px font-mono text-[10px] text-zinc-500">{f.actionType}</code>
          )}
          {ev.backfilled && (
            <Badge variant="warning" className="h-4 px-1 text-[9px]">
              补发
            </Badge>
          )}
          {ev.finished && (
            <Badge variant="success" className="h-4 px-1 font-mono text-[9px]">
              FINISHED
            </Badge>
          )}
        </div>
        <div className="mt-0.5 flex flex-wrap items-center gap-1.5 font-mono text-[11px] text-zinc-500">
          <span>{f.detail}</span>
        </div>
      </div>

      <div className="shrink-0 pt-0.5 text-right font-mono text-[10px] leading-relaxed text-zinc-600 tabular-nums">
        <div>{ev.receivedAt ? formatClock(ev.receivedAt) : '--:--:--'}</div>
        <div className="text-zinc-700">
          R{ev.round} · {ev.phase}
        </div>
      </div>
    </div>
  )
}
