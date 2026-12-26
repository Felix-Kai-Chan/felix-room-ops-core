import { useEffect, useMemo, useState } from 'react'
import { Bot, Braces, Clock3, GitBranch, LoaderCircle, Play, Search, ShieldCheck, Sparkles, TerminalSquare } from 'lucide-react'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { SourceBadge } from '@/components/ops/SourceBadge'
import type { useOpsConsole } from '@/hooks/use-ops-console'
import type { AgentRun } from '@/lib/types'
import { cn, formatClock } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'

type Ops = ReturnType<typeof useOpsConsole>

const SCENARIOS = [
  { id: 'ops_agent', label: 'Ops', labelZh: 'Ops' },
  { id: 'review_coach', label: 'Coach', labelZh: '教练' },
  { id: 'commentary', label: 'Cast', labelZh: '解说' },
  { id: 'delegate', label: 'Delegate', labelZh: '托管' },
]

const STATUS_VARIANT: Record<string, 'success' | 'warning' | 'destructive' | 'muted' | 'info'> = {
  awaiting_approval: 'warning', pending: 'info', approved: 'success', executed: 'success', rejected: 'destructive', failed: 'destructive', expired: 'muted', stale: 'warning',
}

function isFallback(run: AgentRun): boolean {
  return run.degraded || /rule/i.test(run.model ?? '') || (run.usage.attempts === 0 && run.usage.total_tokens === 0)
}

function runSource(run: AgentRun): 'live' | 'fallback' {
  return isFallback(run) ? 'fallback' : 'live'
}

function SpanWaterfall({ run }: { run: AgentRun }) {
  const { tr } = useI18n()
  const calls = run.tool_calls ?? []
  const max = Math.max(1, ...calls.map((call) => call.duration_ms))
  if (!calls.length) return <div className="px-5 py-12 text-center text-xs text-zinc-500">{tr('This Run has no tool-call spans.', '这个 Run 没有工具调用 Span。')}</div>
  return (
    <div className="divide-y divide-zinc-800/60">
      {calls.map((call, index) => (
        <div key={call.id} className="px-4 py-3">
          <div className="flex items-center gap-2">
            <span className="font-mono text-[9px] text-zinc-600">{String(index + 1).padStart(2, '0')}</span>
            <span className="min-w-0 flex-1 truncate font-mono text-[11px] text-zinc-200">{call.name}</span>
            <Badge variant={call.error ? 'destructive' : 'success'} className="font-mono text-[9px]">{call.error ? 'ERROR' : 'OK'}</Badge>
            <span className="w-14 text-right font-mono text-[10px] text-zinc-500">{call.duration_ms}ms</span>
          </div>
          <div className="mt-2 flex items-center gap-2">
            <div className="h-1.5 flex-1 overflow-hidden rounded bg-zinc-800">
              <div className={cn('h-full rounded', call.error ? 'bg-red-400/70' : 'bg-zinc-300/70')} style={{ width: `${Math.max(3, (call.duration_ms / max) * 100)}%` }} />
            </div>
            <span className="font-mono text-[9px] text-zinc-600">span</span>
          </div>
          {call.error && <div className="mt-1 text-[10px] text-red-300">{call.error}</div>}
        </div>
      ))}
    </div>
  )
}

function JsonBlock({ title, value }: { title: string; value: unknown }) {
  return (
    <div>
      <div className="mb-1 flex items-center gap-1.5 font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500"><Braces className="size-3" /> {title}</div>
      <pre className="max-h-56 overflow-auto rounded border border-zinc-800 bg-zinc-950/80 p-3 font-mono text-[10px] leading-5 text-zinc-400">{JSON.stringify(value ?? null, null, 2)}</pre>
    </div>
  )
}

export function AgentRunsView({ ops, query }: { ops: Ops; query: string }) {
  const { tr } = useI18n()
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [roomId, setRoomId] = useState(ops.selectedRoomId ?? ops.rooms[0]?.room_id ?? '')
  const [scenario, setScenario] = useState('ops_agent')
  const [launching, setLaunching] = useState(false)
  const [localQuery, setLocalQuery] = useState('')

  useEffect(() => {
    if (!roomId && ops.rooms[0]) setRoomId(ops.rooms[0].room_id)
  }, [ops.rooms, roomId])

  const filtered = useMemo(() => {
    const q = `${query} ${localQuery}`.trim().toLowerCase()
    return ops.runs.filter((run) => !q || [run.id, run.room_id, run.scenario, run.draft?.summary ?? ''].join(' ').toLowerCase().includes(q))
  }, [localQuery, ops.runs, query])

  const selected = filtered.find((run) => run.id === selectedId) ?? filtered[0] ?? null
  useEffect(() => {
    if (!selectedId && filtered[0]) setSelectedId(filtered[0].id)
  }, [filtered, selectedId])

  async function launch() {
    if (!roomId || launching) return
    setLaunching(true)
    try {
      const run = await ops.createRun(roomId, scenario)
      setSelectedId(run.id)
      toast.success(tr('Agent Run created', 'Agent Run 已创建'), { description: `${scenario} · ${run.status}` })
    } catch (err) {
      toast.error(tr('Agent Run failed', 'Agent Run 失败'), { description: err instanceof Error ? err.message : String(err) })
    } finally {
      setLaunching(false)
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex items-center gap-2"><h1 className="text-lg font-semibold tracking-tight text-zinc-100">{tr('Agent Runs', 'Agent 运行')}</h1><SourceBadge source="live" /></div>
          <p className="mt-1 text-xs text-zinc-500">{tr('Run list · tool-call span waterfall · Inspector / cost / guardrails', 'Run 列表 · 工具调用 Span 瀑布流 · Inspector / 成本 / 护栏')}</p>
        </div>
        <div className="flex items-center gap-1 rounded border border-zinc-800 bg-zinc-950 px-2">
          <Search className="size-3 text-zinc-600" />
          <Input value={localQuery} onChange={(e) => setLocalQuery(e.target.value)} placeholder={tr('trace_id / room_id / summary', 'trace_id / 房间 ID / 摘要')} className="h-7 w-56 border-0 bg-transparent px-1 font-mono text-[11px]" />
        </div>
      </div>

      <Card className="min-w-0 gap-0 p-0">
        <div className="flex flex-wrap items-center gap-2 border-b border-zinc-800/80 px-3 py-2.5">
          <span className="font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">{tr('New run', '新建 Run')}</span>
          <select value={roomId} onChange={(e) => setRoomId(e.target.value)} className="h-7 max-w-56 rounded border border-zinc-800 bg-zinc-950 px-2 font-mono text-[10px] text-zinc-300">
            {ops.rooms.map((room) => <option key={room.room_id} value={room.room_id}>{room.room_id}</option>)}
          </select>
          <select value={scenario} onChange={(e) => setScenario(e.target.value)} className="h-7 rounded border border-zinc-800 bg-zinc-950 px-2 font-mono text-[10px] text-zinc-300">
            {SCENARIOS.map((item) => <option key={item.id} value={item.id}>{tr(item.label, item.labelZh)} · {item.id}</option>)}
          </select>
          <Button size="xs" onClick={() => void launch()} disabled={!roomId || launching}>{launching ? <LoaderCircle className="animate-spin" /> : <Play />} {tr('Launch', '启动')}</Button>
          <span className="ml-auto font-mono text-[9px] text-zinc-600">{tr('approval-gated · writes go through SubmitAction', '需审批 · 写操作统一走 SubmitAction')}</span>
        </div>
      </Card>

      <div className="grid min-h-0 flex-1 gap-3 xl:grid-cols-[300px_minmax(0,1fr)_390px]">
        <Card className="min-h-0 gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-3 py-2.5">
            <span className="font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">{tr('Runs', '运行列表')}</span>
            <span className="font-mono text-[10px] text-zinc-600">{filtered.length}</span>
          </div>
          <ScrollArea className="h-[620px] xl:h-[calc(100vh-238px)]">
            <div className="divide-y divide-zinc-800/60">
              {filtered.map((run) => (
                <button key={run.id} type="button" onClick={() => setSelectedId(run.id)} className={cn('block w-full px-3 py-3 text-left hover:bg-zinc-900/60', selected?.id === run.id && 'bg-zinc-900/80')}>
                  <div className="flex items-center gap-2">
                    <Badge variant={STATUS_VARIANT[run.status] ?? 'muted'} className="font-mono text-[9px]">{run.status}</Badge>
                    <span className="truncate font-mono text-[10px] text-zinc-500">{run.scenario}</span>
                    <span className="ml-auto"><SourceBadge source={runSource(run)} /></span>
                  </div>
                  <div className="mt-2 truncate text-[11px] text-zinc-300">{run.draft?.summary ?? run.id}</div>
                  <div className="mt-1 flex items-center gap-2 font-mono text-[9px] text-zinc-600"><span>{run.room_id.slice(-12)}</span><span>·</span><span>seq {run.room_version.latest_seq}</span><span>·</span><span>{formatClock(run.created_at)}</span></div>
                </button>
              ))}
              {filtered.length === 0 && <div className="px-3 py-10 text-center text-xs text-zinc-500"><Bot className="mx-auto mb-2 size-4" /> {tr('No Runs yet. Launch an Agent or trigger from Room Workbench.', '没有 Run。启动一个 Agent 或在房间工作台触发。')}</div>}
            </div>
          </ScrollArea>
        </Card>

        <Card className="min-h-0 gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-2.5">
            <div className="flex items-center gap-2 font-mono text-[10px] text-zinc-300"><GitBranch className="size-3.5 text-zinc-500" /> {tr('Span waterfall', 'Span 瀑布流')}</div>
            {selected && <span className="font-mono text-[9px] text-zinc-600">{selected.tool_calls?.length ?? 0} {tr('spans', '个 Span')}</span>}
          </div>
          <ScrollArea className="h-[620px] xl:h-[calc(100vh-238px)]">
            {selected ? <SpanWaterfall run={selected} /> : <div className="px-4 py-12 text-center text-xs text-zinc-500">{tr('Select a Run to inspect its tool chain.', '选择一个 Run 查看工具链。')}</div>}
          </ScrollArea>
        </Card>

        <Card className="min-h-0 gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-2.5">
            <div className="flex items-center gap-2 font-mono text-[10px] text-zinc-300"><TerminalSquare className="size-3.5 text-zinc-500" /> {tr('Inspector', '检查器')}</div>
            {selected && <SourceBadge source={runSource(selected)} label={isFallback(selected) ? 'RULE FALLBACK' : 'LIVE LLM'} />}
          </div>
          <ScrollArea className="h-[620px] xl:h-[calc(100vh-238px)]">
            {selected ? (
              <div className="flex flex-col gap-4 p-4">
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge variant={STATUS_VARIANT[selected.status] ?? 'muted'} className="font-mono text-[9px]">{selected.status}</Badge>
                  <Badge variant="outline" className="font-mono text-[9px]">{selected.prompt_version ? `prompt v${selected.prompt_version}` : 'prompt —'}</Badge>
                  {selected.draft?.requires_approval && <Badge variant="warning">{tr('APPROVAL REQUIRED', '需审批')}</Badge>}
                  {selected.draft?.config_changes?.length ? <Badge variant="violet">{tr('DRY RUN', '试运行')}</Badge> : null}
                  {selected.error && <Badge variant="destructive">{tr('ERROR', '错误')}</Badge>}
                </div>
                <div className="grid grid-cols-2 gap-2 font-mono text-[10px]">
                  <div className="rounded border border-zinc-800 bg-zinc-950/60 p-2"><div className="text-zinc-600">{tr('prompt tokens', '输入 Token')}</div><div className="mt-1 text-zinc-200">{selected.usage.prompt_tokens}</div></div>
                  <div className="rounded border border-zinc-800 bg-zinc-950/60 p-2"><div className="text-zinc-600">{tr('completion', '输出 Token')}</div><div className="mt-1 text-zinc-200">{selected.usage.completion_tokens}</div></div>
                  <div className="rounded border border-zinc-800 bg-zinc-950/60 p-2"><div className="text-zinc-600">{tr('total tokens', '总 Token')}</div><div className="mt-1 text-zinc-200">{selected.usage.total_tokens}</div></div>
                  <div className="rounded border border-zinc-800 bg-zinc-950/60 p-2"><div className="text-zinc-600">{tr('cost', '成本')}</div><div className="mt-1 text-zinc-200">${selected.usage.cost_usd.toFixed(4)}</div></div>
                </div>
                <div className="flex items-center justify-between rounded border border-zinc-800 bg-zinc-950/60 px-2.5 py-2 font-mono text-[10px] text-zinc-500"><span className="flex items-center gap-1"><Clock3 className="size-3" /> {formatClock(selected.created_at)}</span><span>{tr('attempts', '尝试次数')} {selected.usage.attempts}</span></div>
                <JsonBlock title={tr('Input / Context', '输入 / 上下文')} value={{ room_id: selected.room_id, room_version: selected.room_version, scenario: selected.scenario, fallback: selected.fallback, prompt_version: selected.prompt_version, model: selected.model }} />
                <JsonBlock title={tr('Draft / Output', '草案 / 输出')} value={selected.draft} />
                <JsonBlock title={tr('Decision', '审批决定')} value={selected.decision} />
                <JsonBlock title={tr('Tool calls', '工具调用')} value={selected.tool_calls ?? []} />
              </div>
            ) : <div className="px-4 py-12 text-center text-xs text-zinc-500">{tr('Inspector is waiting for a selection.', 'Inspector 等待选择。')}</div>}
          </ScrollArea>
        </Card>
      </div>

      <div className="flex flex-wrap items-center gap-2 font-mono text-[9px] text-zinc-600">
        <ShieldCheck className="size-3" /> {tr('whitelist tools · schema validation · write approval · audit ledger', '白名单工具 · schema 校验 · 写操作审批 · 审计账本')}
        <span className="mx-1">·</span>
        <Sparkles className="size-3" /> {tr('LLM failures degrade to RULE FALLBACK', 'LLM 失败会降级到 RULE FALLBACK')}
      </div>
    </div>
  )
}
