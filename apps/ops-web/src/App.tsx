import { useState, type ReactNode } from 'react'
import {
  Activity,
  Bot,
  ChevronRight,
  CircleDot,
  DoorOpen,
  ExternalLink,
  Gauge,
  ListChecks,
  Search,
  ShieldCheck,
  TerminalSquare,
  Wrench,
} from 'lucide-react'
import { Toaster, toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { OverviewView } from '@/components/ops/overview-view'
import { RoomsView } from '@/components/ops/rooms-view'
import { AgentRunsView } from '@/components/ops/agent-runs-view'
import { ApprovalsView } from '@/components/ops/approvals-view'
import { EvalView } from '@/components/ops/eval-view'
import { useOpsConsole } from '@/hooks/use-ops-console'
import { useI18n } from '@/lib/i18n'

type ViewID = 'overview' | 'rooms' | 'runs' | 'approvals' | 'eval'

const NAV: { id: ViewID; en: string; zh: string; icon: ReactNode; hintEn: string; hintZh: string }[] = [
  { id: 'overview', en: 'Overview', zh: '总览', icon: <Gauge className="size-3.5" />, hintEn: 'Global posture', hintZh: '全局态势' },
  { id: 'rooms', en: 'Rooms', zh: '房间', icon: <DoorOpen className="size-3.5" />, hintEn: 'Multi-room control', hintZh: '多房间控制' },
  { id: 'runs', en: 'Agent Runs', zh: 'Agent 运行', icon: <Bot className="size-3.5" />, hintEn: 'Spans and inspector', hintZh: 'Span 与 Inspector' },
  { id: 'approvals', en: 'Approvals', zh: '审批', icon: <ListChecks className="size-3.5" />, hintEn: 'Approvals and audit', hintZh: '审批与审计' },
  { id: 'eval', en: 'Eval & Guardrails', zh: '评测与护栏', icon: <ShieldCheck className="size-3.5" />, hintEn: 'Whitelist and eval', hintZh: '白名单与评估' },
]

export default function App() {
  const ops = useOpsConsole()
  const { lang, toggle, tr } = useI18n()
  const [view, setView] = useState<ViewID>('overview')
  const [query, setQuery] = useState('')

  const openRoom = (roomId: string) => {
    ops.selectRoom(roomId)
    setView('rooms')
  }

  const createDemoRoom = async () => {
    try {
      const room = await ops.createOpsRoom('werewolf', 12)
      openRoom(room.room_id)
    } catch (err) {
      toast.error(tr('Create demo room failed', '创建演示房失败'), {
        description: err instanceof Error ? err.message : String(err),
      })
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-background text-foreground">
      <header className="flex h-12 shrink-0 flex-nowrap items-center gap-2 overflow-hidden whitespace-nowrap border-b border-zinc-800/80 bg-zinc-950/95 px-2.5 backdrop-blur sm:px-3">
        <div className="flex min-w-0 shrink items-center gap-2">
          <div className="grid size-7 shrink-0 place-items-center rounded border border-zinc-700 bg-zinc-900 shadow-inner shadow-black/50">
            <TerminalSquare className="size-3.5 text-zinc-200" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <span className="truncate text-sm font-semibold tracking-tight text-zinc-100">{tr('Ops Control Plane', 'Ops 控制台')}</span>
              <Badge variant="outline" className="hidden h-5 px-1.5 font-mono text-[9px] tracking-wider text-zinc-500 2xl:inline-flex">{tr('M4 · LIVE', 'M4 · 已接通')}</Badge>
            </div>
            <div className="hidden text-[9px] tracking-wide text-zinc-600 2xl:block">{tr('multi-room actor · agent governance · audit', '多房间 actor · Agent 治理 · 审计账本')}</div>
          </div>
        </div>

        <div className="hidden h-5 w-px shrink-0 bg-zinc-800 lg:block" />
        <nav className="hidden min-w-0 flex-1 items-center gap-0.5 overflow-hidden whitespace-nowrap lg:flex">
          {NAV.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => setView(item.id)}
              title={tr(item.hintEn, item.hintZh)}
              className={`inline-flex h-7 shrink-0 items-center gap-1 rounded px-2 font-mono text-[10px] tracking-wide transition-colors ${view === item.id ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-500 hover:bg-zinc-900 hover:text-zinc-300'}`}
            >
              {item.icon}
              {tr(item.en, item.zh)}
            </button>
          ))}
        </nav>

        <div className="ml-auto flex shrink-0 items-center gap-1.5 whitespace-nowrap">
          <button type="button" onClick={toggle} className="inline-flex h-7 items-center gap-1 rounded border border-zinc-700 bg-zinc-900 px-1.5 font-mono text-[10px] text-zinc-300 hover:bg-zinc-800" title={tr('Switch language', '切换语言')} aria-label={tr('Switch language', '切换语言')}>
            <span className={lang === 'zh' ? 'text-zinc-100' : 'text-zinc-600'}>中文</span>
            <span className="text-zinc-700">/</span>
            <span className={lang === 'en' ? 'text-zinc-100' : 'text-zinc-600'}>EN</span>
          </button>
          <div className="hidden items-center gap-1 font-mono text-[10px] text-zinc-500 xl:flex">
            <span className={`size-1.5 rounded-full ${ops.health.ok ? 'bg-emerald-400' : 'bg-red-400'}`} />
            {tr('healthz', '健康')} {ops.health.ok ? 'LIVE' : 'DOWN'}
            <span className="text-zinc-700">·</span>
            <span>{ops.health.latencyMs}ms</span>
          </div>
          <button type="button" onClick={() => setView('approvals')} className="inline-flex h-7 items-center gap-1 rounded border border-amber-500/30 bg-amber-500/10 px-1.5 font-mono text-[10px] text-amber-300 hover:bg-amber-500/15" title={tr('Pending drafts', '待审批 Draft')}>
            <CircleDot className="size-3" />
            {ops.pendingCount} {tr('pending', '待审批')}
          </button>
          <div className="hidden items-center gap-1 rounded border border-zinc-800 bg-zinc-950 px-1.5 2xl:flex">
            <Search className="size-3 text-zinc-600" />
            <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={tr('trace_id / room_id', 'trace_id / 房间 ID')} className="h-7 w-32 border-0 bg-transparent px-1 font-mono text-[10px]" />
          </div>
          <a href="/metrics" target="_blank" rel="noreferrer" className="hidden items-center gap-1 font-mono text-[10px] text-zinc-500 hover:text-zinc-200 2xl:inline-flex" title={tr('Prometheus metrics', 'Prometheus 指标')}>/metrics <ExternalLink className="size-3" /></a>
          <a href="/debug/pprof/" target="_blank" rel="noreferrer" className="hidden items-center gap-1 font-mono text-[10px] text-zinc-500 hover:text-zinc-200 2xl:inline-flex" title={tr('pprof (PPROF_ADDR)', 'pprof 性能分析')}>pprof <ExternalLink className="size-3" /></a>
        </div>
      </header>

      <div className="flex border-b border-zinc-800/80 bg-zinc-950/60 px-3 py-1.5 lg:hidden">
        <nav className="flex w-full gap-1 overflow-x-auto">
          {NAV.map((item) => (
            <button key={item.id} type="button" onClick={() => setView(item.id)} className={`inline-flex shrink-0 items-center gap-1 rounded px-2 py-1 font-mono text-[10px] ${view === item.id ? 'bg-zinc-800 text-zinc-100' : 'text-zinc-500'}`}>{item.icon}{tr(item.en, item.zh)}</button>
          ))}
        </nav>
      </div>

      <main className="min-h-0 flex-1 overflow-y-auto p-3 sm:p-4">
        {view === 'overview' && (
          <OverviewView
            rooms={ops.rooms}
            stats={ops.stats}
            health={ops.health}
            pendingRuns={ops.pendingRuns}
            runs={ops.runs}
            onCreateDemoRoom={createDemoRoom}
            onRefreshRooms={ops.refreshRooms}
            onOpenApprovals={() => setView('approvals')}
            onOpenRuns={() => setView('runs')}
            onOpenRoom={openRoom}
          />
        )}
        {view === 'rooms' && <RoomsView ops={ops} onRunCreated={() => undefined} query={query} />}
        {view === 'runs' && <AgentRunsView ops={ops} query={query} />}
        {view === 'approvals' && <ApprovalsView ops={ops} query={query} />}
        {view === 'eval' && <EvalView tools={ops.tools} prompts={ops.prompts} />}

        <footer className="mt-6 flex flex-wrap items-center justify-center gap-2 border-t border-zinc-800/50 px-1 py-4 font-mono text-[9px] tracking-wide text-zinc-600">
          <span className="flex items-center gap-1"><Activity className="size-3" /> {tr('OPS CONTROL PLANE', 'OPS 控制台')}</span>
          <span className="text-zinc-800">/</span>
          <span className="flex items-center gap-1"><Wrench className="size-3" /> {tr('whitelist tools', '白名单工具')}</span>
          <span className="text-zinc-800">/</span>
          <span className="flex items-center gap-1"><Bot className="size-3" /> {tr('approval-gated agent writes', 'Agent 写操作需审批')}</span>
          <span className="ml-1 flex items-center gap-1"><ChevronRight className="size-3" /> {tr('LIVE · MOCK · RULE FALLBACK are explicit', '明确区分 LIVE · MOCK · RULE FALLBACK')}</span>
        </footer>
      </main>

      <Toaster theme="dark" position="bottom-right" />
    </div>
  )
}
