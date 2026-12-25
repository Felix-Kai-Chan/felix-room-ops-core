import { useState } from 'react'
import { ArrowRight, Bot, LoaderCircle, Plus, Radio, ShieldCheck } from 'lucide-react'
import { Toaster } from 'sonner'

import { ActionDialog } from '@/components/action-dialog'
import { EventStream } from '@/components/event-stream'
import { OpsAgentPanel } from '@/components/ops-agent-panel'
import { RoomSetupDialog } from '@/components/room-setup-dialog'
import { SeatBoard } from '@/components/seat-board'
import { TopBar } from '@/components/top-bar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { useRoomSession } from '@/hooks/use-room-session'
import type { ViewerActionSpec } from '@/lib/format'

export default function App() {
  const session = useRoomSession()
  const [setupOpen, setSetupOpen] = useState(false)
  const [pendingAction, setPendingAction] = useState<ViewerActionSpec | null>(null)

  const openSetup = () => setSetupOpen(true)

  return (
    <div className="flex h-full min-h-0 flex-col bg-background text-foreground">
      <TopBar
        roomId={session.roomId}
        view={session.view}
        conn={session.conn}
        cursorSeq={session.cursorSeq}
        missingSeq={session.missingSeq}
        lastEventAt={session.lastEventAt}
        onNewRoom={openSetup}
      />

      {session.booting ? (
        <BootScreen />
      ) : !session.meta ? (
        <Landing onStart={openSetup} />
      ) : (
        <main className="grid min-h-0 flex-1 grid-cols-1 gap-3 overflow-y-auto p-3 xl:grid-cols-[minmax(0,1fr)_460px] xl:grid-rows-[minmax(0,1fr)] xl:overflow-hidden">
          <section className="flex min-h-0 min-w-0 flex-col gap-3">
            {session.view ? (
              <SeatBoard
                view={session.view}
                activeSeat={session.activeSeat}
                busy={session.busy}
                onSelectSeat={(seat) => {
                  void session.switchViewer(seat)
                }}
                onAction={(spec) => setPendingAction(spec)}
                onAdvance={() => {
                  void session.advancePhase().catch(() => undefined)
                }}
              />
            ) : (
              <Card className="flex h-[280px] shrink-0 flex-col items-center justify-center gap-2 text-xs text-zinc-500">
                <LoaderCircle className="size-4 animate-spin" />
                正在加载房间视角…
              </Card>
            )}

            <EventStream
              events={session.events}
              players={session.view?.players ?? []}
              conn={session.conn}
              cursorSeq={session.cursorSeq}
              serverSeq={session.serverSeq}
              missingSeq={session.missingSeq}
              onDisconnect={session.disconnect}
              onReconnect={session.reconnect}
            />
          </section>

          {session.roomId && (
            <OpsAgentPanel
              key={session.roomId}
              roomId={session.roomId}
              token={session.identities[session.activeSeat]?.token ?? ''}
              viewerId={session.identities[session.activeSeat]?.playerId ?? ''}
              view={session.view}
              events={session.events}
              cursorSeq={session.cursorSeq}
              missingSeq={session.missingSeq}
              conn={session.conn}
            />
          )}
        </main>
      )}

      <RoomSetupDialog
        open={setupOpen}
        onOpenChange={setSetupOpen}
        creating={session.creating}
        onCreate={session.createRoom}
      />

      <ActionDialog
        open={pendingAction !== null && session.view !== null}
        spec={pendingAction}
        view={session.view}
        activeSeat={session.activeSeat}
        onOpenChange={(open) => {
          if (!open) setPendingAction(null)
        }}
        onSubmit={async (type, targetId) => {
          try {
            await session.submitAction(type, targetId)
            return true
          } catch {
            return false
          }
        }}
      />

      <Toaster theme="dark" position="bottom-right" />
    </div>
  )
}

function BootScreen() {
  return (
    <div className="flex flex-1 items-center justify-center gap-2.5 text-xs text-zinc-500">
      <LoaderCircle className="size-4 animate-spin" />
      正在恢复本地会话…
    </div>
  )
}

const FEATURES = [
  {
    icon: ShieldCheck,
    title: '视角隔离',
    body: '每个座位独立游客 token；切换视角即重新鉴权，身份只按服务端投影下发。',
  },
  {
    icon: Radio,
    title: '事件流补发',
    body: '连续 seq + WS after 游标；断线后动作照常落库，重连一次补齐缺失事件。',
  },
  {
    icon: Bot,
    title: 'Ops Agent 闭环',
    body: '只读工具调用链、dry-run diff 与 Approve / Reject 审批（M4 预览）。',
  },
]

function Landing({ onStart }: { onStart: () => void }) {
  return (
    <div className="relative flex min-h-0 flex-1 flex-col overflow-y-auto">
      <div className="pointer-events-none absolute inset-0 bg-dot-grid [mask-image:radial-gradient(ellipse_at_top,black,transparent_72%)]" />
      <div className="relative mx-auto flex w-full max-w-5xl flex-1 flex-col justify-center px-6 py-10">
        <Badge variant="outline" className="w-fit gap-1.5 font-mono text-[10px] tracking-wide text-zinc-400">
          <span className="size-1.5 rounded-full bg-emerald-400" />
          gateway :10000 · memory / postgres
        </Badge>
        <h1 className="mt-4 max-w-2xl text-3xl font-semibold tracking-tight text-zinc-50 sm:text-4xl">
          Room Ops Console
        </h1>
        <p className="mt-3 max-w-2xl text-sm leading-relaxed text-muted-foreground">
          单写者房间 actor 的暗黑控制台：左侧切视角核对身份投影与连续事件流，右侧演示 Ops Agent
          工具链与人工审批闭环。一键申请多个游客身份并建房，无需手写 token。
        </p>

        <div className="mt-6 flex flex-wrap items-center gap-3">
          <Button size="lg" onClick={onStart}>
            <Plus />
            创建演示房间
            <ArrowRight />
          </Button>
          <span className="font-mono text-[11px] text-zinc-600">:5175 → 代理 /api + WS → :10000</span>
        </div>

        <div className="mt-10 grid gap-3 sm:grid-cols-3">
          {FEATURES.map(({ icon: Icon, title, body }) => (
            <div key={title} className="rounded-lg border border-border/80 bg-card/70 p-4 backdrop-blur-sm">
              <div className="flex items-center gap-2 text-sm font-medium text-zinc-100">
                <Icon className="size-4 text-zinc-400" />
                {title}
              </div>
              <p className="mt-2 text-xs leading-relaxed text-zinc-500">{body}</p>
            </div>
          ))}
        </div>

        <div className="mt-8 rounded-lg border border-border/80 bg-card/70 p-3 font-mono text-[11px] leading-relaxed text-zinc-500 backdrop-blur-sm">
          <div>
            <span className="text-zinc-300">$</span> go run ./cmd/server{' '}
            <span className="text-zinc-700"># 后端 :10000</span>
          </div>
          <div className="mt-1">
            <span className="text-zinc-300">$</span> cd web && npm install && npm run dev{' '}
            <span className="text-zinc-700"># 控制台 :5175</span>
          </div>
        </div>
      </div>
    </div>
  )
}
