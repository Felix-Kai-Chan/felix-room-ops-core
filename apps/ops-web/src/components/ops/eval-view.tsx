import { useMemo, useState } from 'react'
import { BadgeCheck, Braces, Check, FlaskConical, GitPullRequest, ShieldCheck, SlidersHorizontal, Wrench } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SourceBadge } from '@/components/ops/SourceBadge'
import type { AgentPrompt, AgentToolSpec } from '@/lib/types'
import { cn } from '@/lib/utils'
import { useI18n } from '@/lib/i18n'

interface EvalViewProps {
  tools: AgentToolSpec[]
  prompts: AgentPrompt[]
}

interface ConfigDraft {
  slot: string
  interval: string
  enabled: string
}

function configDiff(draft: ConfigDraft): { kind: 'ctx' | 'del' | 'add'; text: string }[] {
  return [
    { kind: 'ctx', text: 'config/ad-slots.yaml' },
    { kind: 'del', text: `- ${draft.slot}.enabled: false` },
    { kind: 'add', text: `+ ${draft.slot}.enabled: ${draft.enabled}` },
    { kind: 'del', text: `- ${draft.slot}.rotation_interval_sec: 30` },
    { kind: 'add', text: `+ ${draft.slot}.rotation_interval_sec: ${draft.interval}` },
    { kind: 'ctx', text: '# dry-run only · approval required before rollout' },
  ]
}

export function EvalView({ tools, prompts }: EvalViewProps) {
  const { tr } = useI18n()
  const [draft, setDraft] = useState<ConfigDraft>({ slot: 'ad_slot_home', interval: '15', enabled: 'true' })
  const [preview, setPreview] = useState(false)
  const diff = useMemo(() => configDiff(draft), [draft])
  const readonly = tools.filter((tool) => tool.read_only).length
  const writeTools = tools.length - readonly

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex items-center gap-2"><h1 className="text-lg font-semibold tracking-tight text-zinc-100">{tr('Eval & Guardrails', '评测与护栏')}</h1><SourceBadge source="live" /></div>
          <p className="mt-1 text-xs text-zinc-500">{tr('Tool whitelist, offline eval, prompt versions and dry-run config rollout', '工具白名单、离线评估、Prompt 版本与配置 dry-run 下发')}</p>
        </div>
        <div className="flex items-center gap-2 font-mono text-[10px] text-zinc-500">
          <Badge variant="success">18 / 18</Badge>
          {tr('offline eval', '离线评估')}
          <Badge variant="warning">MOCK</Badge>
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <Card className="p-4"><div className="font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">{tr('Whitelist tools', '白名单工具')}</div><div className="mt-2 font-mono text-2xl text-zinc-100">{tools.length}</div><div className="mt-1 text-[10px] text-zinc-500">{readonly} {tr('read-only', '只读')} · {writeTools} {tr('write-gated', '写操作需审批')}</div></Card>
        <Card className="p-4"><div className="font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">{tr('Offline eval', '离线评估')}</div><div className="mt-2 font-mono text-2xl text-emerald-300">18/18</div><div className="mt-1 text-[10px] text-zinc-500">{tr('static baseline', '静态基线')} · <SourceBadge source="mock" /></div></Card>
        <Card className="p-4"><div className="font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">{tr('Prompt versions', 'Prompt 版本')}</div><div className="mt-2 font-mono text-2xl text-zinc-100">{prompts.length}</div><div className="mt-1 text-[10px] text-zinc-500">{tr('scenario templates registry', '场景模板注册表')}</div></Card>
        <Card className="p-4"><div className="font-mono text-[9px] uppercase tracking-[.14em] text-zinc-500">{tr('Write guardrails', '写操作护栏')}</div><div className="mt-2 font-mono text-2xl text-zinc-100">ON</div><div className="mt-1 text-[10px] text-zinc-500">{tr('approval + stale check + audit', '审批 + stale 校验 + 审计')}</div></Card>
      </div>

      <div className="grid gap-3 xl:grid-cols-[1.15fr_.85fr]">
        <Card className="gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3">
            <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><Wrench className="size-3.5 text-zinc-500" /> {tr('Tool whitelist matrix', '工具白名单矩阵')}</div>
            <span className="font-mono text-[9px] text-zinc-600">{tr('schema-validated · read-only execution', 'Schema 校验 · 只读执行')}</span>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] text-left">
              <thead className="border-b border-zinc-800/70 bg-zinc-900/30 font-mono text-[9px] uppercase tracking-[.12em] text-zinc-500"><tr><th className="px-4 py-2">{tr('Tool', '工具')}</th><th className="px-3 py-2">{tr('Category', '分类')}</th><th className="px-3 py-2">{tr('Access', '访问')}</th><th className="px-4 py-2">{tr('Required args', '必填参数')}</th></tr></thead>
              <tbody className="divide-y divide-zinc-800/60">
                {tools.map((tool) => {
                  const required = Array.isArray(tool.input_schema?.required) ? tool.input_schema.required as string[] : []
                  return (
                    <tr key={tool.name}>
                      <td className="px-4 py-2.5 font-mono text-[10px] text-zinc-300">{tool.name}</td>
                      <td className="px-3 py-2.5"><Badge variant="outline" className="font-mono text-[9px]">{tool.category ?? 'misc'}</Badge></td>
                      <td className="px-3 py-2.5"><Badge variant={tool.read_only ? 'success' : 'warning'} className="font-mono text-[9px]">{tool.read_only ? tr('READ ONLY', '只读') : tr('WRITE GATED', '写操作需审批')}</Badge></td>
                      <td className="px-4 py-2.5 font-mono text-[9px] text-zinc-500">{required.join(', ') || '—'}</td>
                    </tr>
                  )
                })}
                {tools.length === 0 && <tr><td colSpan={4} className="px-4 py-10 text-center text-xs text-zinc-500">{tr('Agent catalog is unavailable.', 'Agent 目录暂不可用。')}</td></tr>}
              </tbody>
            </table>
          </div>
        </Card>

        <Card className="gap-0 p-0">
          <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3"><div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><SlidersHorizontal className="size-3.5 text-zinc-500" /> {tr('Ad / carousel config', '广告 / 轮播配置')}</div><SourceBadge source="mock" label="DRY RUN" /></div>
          <div className="flex flex-col gap-3 p-4">
            <label className="flex flex-col gap-1 font-mono text-[9px] uppercase tracking-[.12em] text-zinc-500">{tr('Slot', '广告位')}<Input value={draft.slot} onChange={(e) => setDraft((d) => ({ ...d, slot: e.target.value }))} className="h-7 font-mono text-[11px]" /></label>
            <div className="grid grid-cols-2 gap-2">
              <label className="flex flex-col gap-1 font-mono text-[9px] uppercase tracking-[.12em] text-zinc-500">{tr('Interval sec', '轮播间隔（秒）')}<Input value={draft.interval} onChange={(e) => setDraft((d) => ({ ...d, interval: e.target.value }))} className="h-7 font-mono text-[11px]" /></label>
              <label className="flex flex-col gap-1 font-mono text-[9px] uppercase tracking-[.12em] text-zinc-500">{tr('Enabled', '启用')}<Input value={draft.enabled} onChange={(e) => setDraft((d) => ({ ...d, enabled: e.target.value }))} className="h-7 font-mono text-[11px]" /></label>
            </div>
            <div className="flex items-center gap-2">
              <Button size="sm" variant="outline" onClick={() => setPreview(true)}><FlaskConical /> {tr('Preview diff', '预览 Diff')}</Button>
              <Button size="sm" disabled title={tr('Backend config rollout API is not available yet', '后端尚未提供配置下发 API')}>{tr('Submit approval', '提交审批')}</Button>
              <span className="ml-auto font-mono text-[9px] text-zinc-600">{tr('MOCK / NO LIVE WRITE', 'MOCK / 不执行真实写入')}</span>
            </div>
            {preview && (
              <div className="overflow-hidden rounded border border-zinc-800 bg-zinc-950/70">
                {diff.map((line, index) => (
                  <div key={index} className={cn('whitespace-pre-wrap border-l-2 px-3 py-1 font-mono text-[10px] leading-5', line.kind === 'add' ? 'border-emerald-500/50 bg-emerald-500/5 text-emerald-300' : line.kind === 'del' ? 'border-red-500/50 bg-red-500/5 text-red-300' : 'border-transparent text-zinc-500')}>{line.text}</div>
                ))}
              </div>
            )}
          </div>
        </Card>
      </div>

      <Card className="gap-0 p-0">
        <div className="flex items-center justify-between border-b border-zinc-800/80 px-4 py-3">
          <div className="flex items-center gap-2 text-xs font-medium text-zinc-200"><GitPullRequest className="size-3.5 text-zinc-500" /> {tr('Prompt version registry', 'Prompt 版本列表')}</div>
          <SourceBadge source="live" />
        </div>
        <div className="divide-y divide-zinc-800/60">
          {prompts.map((prompt) => (
            <div key={`${prompt.scenario}-${prompt.version}`} className="flex flex-wrap items-center gap-3 px-4 py-3">
              <Badge variant="outline" className="font-mono text-[9px]">{prompt.scenario}</Badge>
              <span className="font-mono text-[11px] text-zinc-200">v{prompt.version}</span>
              <span className="min-w-0 flex-1 truncate font-mono text-[9px] text-zinc-600">{prompt.variables?.join(' · ') || tr('no declared variables', '未声明变量')}</span>
              <Badge variant="success" className="font-mono text-[9px]">{tr('ACTIVE', '生效中')}</Badge>
            </div>
          ))}
          {prompts.length === 0 && <div className="px-4 py-10 text-center text-xs text-zinc-500">{tr('Prompt registry is unavailable.', 'Prompt 注册表暂不可用。')}</div>}
        </div>
      </Card>

      <div className="flex flex-wrap items-center gap-3 rounded border border-zinc-800 bg-zinc-950/50 px-3 py-2 font-mono text-[9px] text-zinc-600">
        <span className="flex items-center gap-1"><ShieldCheck className="size-3" /> {tr('approval-gated writes', '写操作需审批')}</span>
        <span className="flex items-center gap-1"><BadgeCheck className="size-3" /> {tr('schema validation', 'Schema 校验')}</span>
        <span className="flex items-center gap-1"><Braces className="size-3" /> {tr('stale version guard', 'stale 版本拦截')}</span>
        <span className="ml-auto flex items-center gap-1"><Check className="size-3 text-emerald-400" /> 18/18 {tr('offline eval baseline · MOCK', '离线评估基线 · MOCK')}</span>
      </div>
    </div>
  )
}
