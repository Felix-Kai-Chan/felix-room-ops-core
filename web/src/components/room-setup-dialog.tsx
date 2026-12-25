import { useEffect, useState } from 'react'
import { Check, LoaderCircle, Minus, Moon, Plus, Swords, Users } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import type { CreateRoomParams } from '@/hooks/use-room-session'
import { RULESETS } from '@/lib/format'
import { cn } from '@/lib/utils'

interface RoomSetupDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  creating: boolean
  onCreate: (params: CreateRoomParams) => Promise<void>
}

export function RoomSetupDialog({ open, onOpenChange, creating, onCreate }: RoomSetupDialogProps) {
  const [ruleSetId, setRuleSetId] = useState<string>('killer3')
  const [seats, setSeats] = useState(9)
  const [seedText, setSeedText] = useState('')
  const [error, setError] = useState<string | null>(null)

  const rule = RULESETS.find((r) => r.id === ruleSetId) ?? RULESETS[0]
  const minSeats = rule.minSeats
  const maxSeats = 12
  const quickSeats = rule.id === 'werewolf' ? [6, 8, 9, 12] : [4, 6, 8, 9, 12]

  useEffect(() => {
    if (!open) return
    setRuleSetId('killer3')
    setSeats(9)
    setSeedText('')
    setError(null)
  }, [open])

  function pickRule(id: string) {
    setRuleSetId(id)
    setError(null)
    setSeats(id === 'werewolf' ? 12 : 9)
  }

  function step(delta: number) {
    setSeats((s) => Math.min(maxSeats, Math.max(minSeats, s + delta)))
    setError(null)
  }

  async function handleCreate() {
    if (seats < minSeats || seats > maxSeats) {
      setError(`${rule.name} 需要 ${minSeats}–${maxSeats} 个座位`)
      return
    }
    let seed: number | undefined
    const trimmed = seedText.trim()
    if (trimmed !== '') {
      if (!/^-?\d+$/.test(trimmed)) {
        setError('种子必须是整数（留空则由服务端随机生成）')
        return
      }
      seed = Number(trimmed)
      if (!Number.isSafeInteger(seed)) {
        setError('种子超出安全整数范围')
        return
      }
    }
    setError(null)
    try {
      await onCreate({ ruleSet: rule.id, seats, seed })
      onOpenChange(false)
    } catch {
      // Error toast is emitted by the session hook; keep the dialog open so values survive.
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => (creating ? undefined : onOpenChange(next))}>
      <DialogContent className="sm:max-w-[520px]">
        <DialogHeader>
          <DialogTitle>创建演示房间</DialogTitle>
          <DialogDescription>
            自动申请 <span className="font-mono text-zinc-300">{seats}</span> 个游客身份（每座位一个独立
            token），由 Seat 1 创建房间并连接 WS 事件流。
          </DialogDescription>
        </DialogHeader>

        <div className="grid gap-4">
          <div className="grid gap-2">
            <div className="text-xs font-medium text-zinc-400">规则集</div>
            <div className="grid gap-2 sm:grid-cols-2">
              {RULESETS.map((r) => {
                const active = r.id === ruleSetId
                const Icon = r.id === 'werewolf' ? Moon : Swords
                return (
                  <button
                    key={r.id}
                    type="button"
                    disabled={creating}
                    onClick={() => pickRule(r.id)}
                    className={cn(
                      'group relative flex flex-col gap-1.5 rounded-lg border p-3 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/60 disabled:opacity-60',
                      active
                        ? 'border-zinc-300/80 bg-zinc-900 shadow-[0_0_0_1px_rgba(244,244,245,0.08)]'
                        : 'border-border bg-zinc-950/50 hover:border-zinc-700 hover:bg-zinc-900/40',
                    )}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="flex items-center gap-2 text-sm font-medium text-zinc-100">
                        <Icon className="size-4 text-zinc-400" />
                        {r.name}
                      </span>
                      {active ? (
                        <span className="grid size-4 place-items-center rounded-full bg-zinc-100 text-zinc-950">
                          <Check className="size-3" />
                        </span>
                      ) : (
                        <span className="size-4 rounded-full border border-zinc-700" />
                      )}
                    </div>
                    <div className="text-[11px] text-zinc-500">{r.tagline}</div>
                    <div className="font-mono text-[10px] text-zinc-600">
                      {r.id} · min {r.minSeats} seats
                    </div>
                  </button>
                )
              })}
            </div>
          </div>

          <div className="grid gap-2">
            <div className="flex items-center justify-between">
              <div className="text-xs font-medium text-zinc-400">座位数</div>
              <div className="flex items-center gap-1 text-[10px] text-zinc-600">
                <Users className="size-3" />
                {minSeats}–{maxSeats} 人
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <div className="inline-flex h-9 items-center rounded-md border border-input bg-zinc-900/40">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="rounded-r-none"
                  onClick={() => step(-1)}
                  disabled={creating || seats <= minSeats}
                  aria-label="减少座位"
                >
                  <Minus />
                </Button>
                <span className="w-10 text-center font-mono text-sm tabular-nums text-zinc-100">{seats}</span>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="rounded-l-none"
                  onClick={() => step(1)}
                  disabled={creating || seats >= maxSeats}
                  aria-label="增加座位"
                >
                  <Plus />
                </Button>
              </div>
              <div className="flex flex-wrap gap-1">
                {quickSeats.map((n) => (
                  <button
                    key={n}
                    type="button"
                    disabled={creating}
                    onClick={() => setSeats(n)}
                    className={cn(
                      'h-7 min-w-9 rounded-md border px-2 font-mono text-[11px] transition-colors',
                      n === seats
                        ? 'border-zinc-300/70 bg-zinc-800 text-zinc-50'
                        : 'border-zinc-800 bg-zinc-950 text-zinc-500 hover:border-zinc-700 hover:text-zinc-300',
                    )}
                  >
                    {n}
                  </button>
                ))}
              </div>
            </div>
            {rule.id === 'killer3' && (
              <div className="text-[11px] text-zinc-500">
                {seats === 9 &&
                  '9 人局自动使用 Preset9：2 杀手 / 2 警察 / 1 医生 / 0 狙击手 / 4 平民。'}
                {seats === 12 &&
                  '12 人局自动使用 Preset12：3 杀手 / 3 警察 / 1 医生 / 1 狙击手 / 4 平民。'}
                {seats === 16 &&
                  '16 人局自动使用 Preset16：4 杀手 / 4 警察 / 1 医生 / 1 狙击手 / 6 平民。'}
              </div>
            )}
          </div>

          <div className="grid gap-2">
            <div className="flex items-center justify-between">
              <div className="text-xs font-medium text-zinc-400">发牌种子（可选）</div>
              <Badge variant="outline" className="font-mono text-[9px] text-zinc-500">
                deterministic deal
              </Badge>
            </div>
            <Input
              value={seedText}
              onChange={(e) => setSeedText(e.target.value)}
              placeholder="留空 = 服务端随机生成"
              inputMode="numeric"
              className="font-mono text-xs"
              disabled={creating}
            />
          </div>

          {error && (
            <div className="rounded-md border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-300">{error}</div>
          )}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={creating}>
            取消
          </Button>
          <Button onClick={handleCreate} disabled={creating}>
            {creating ? <LoaderCircle className="animate-spin" /> : null}
            {creating ? '创建中…' : '创建并连接'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
