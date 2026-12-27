#!/usr/bin/env node
// 并发创建并完整跑完一批狼人杀 / 杀手 3.0 演示房，方便在 Ops 房间列表与实时监控中观察。
//
// 默认：16 人 37 局 + 12 人 34 局，共 71 局；两种玩法交替分配且全部房间并发进行。
// 如果希望每个玩法各自都跑 37/34 局，加 --each（共 142 局）。

import { randomUUID } from 'node:crypto'
import { writeFileSync } from 'node:fs'

const argv = process.argv.slice(2)

function argValue(name, fallback) {
  const eq = argv.find((a) => a.startsWith(`--${name}=`))
  if (eq) return eq.slice(name.length + 3)
  const idx = argv.indexOf(`--${name}`)
  if (idx >= 0 && idx + 1 < argv.length && !argv[idx + 1].startsWith('--')) return argv[idx + 1]
  return fallback
}

function hasFlag(name) {
  return argv.includes(`--${name}`)
}

function parseMs(value, fallback) {
  const raw = String(value ?? '').trim()
  if (!raw) return fallback
  if (/^\d+(\.\d+)?ms$/i.test(raw)) return Number(raw.slice(0, -2))
  if (/^\d+(\.\d+)?s$/i.test(raw)) return Number(raw.slice(0, -1)) * 1000
  const n = Number(raw)
  return Number.isFinite(n) && n >= 0 ? n : fallback
}

function positiveInt(value, fallback) {
  const n = Number(value)
  return Number.isFinite(n) && n >= 0 ? Math.floor(n) : fallback
}

const config = {
  base: String(argValue('base', process.env.FELIX_BASE_URL ?? 'http://127.0.0.1:10000')).replace(/\/$/, ''),
  rooms16: positiveInt(argValue('rooms16', process.env.ROOMS16 ?? 37), 37),
  rooms12: positiveInt(argValue('rooms12', process.env.ROOMS12 ?? 34), 34),
  each: hasFlag('each'),
  phaseDelayMs: parseMs(argValue('phase-delay', process.env.PHASE_DELAY ?? '750ms'), 750),
  createConcurrency: Math.max(1, positiveInt(argValue('create-concurrency', process.env.CREATE_CONCURRENCY ?? 8), 8)),
  seed: argValue('seed', '') === '' ? null : Number(argValue('seed', '')),
  out: argValue('out', process.env.OUT ?? '/tmp/felix-concurrent-demo-rooms.txt'),
  adminToken: argValue('admin-token', process.env.ADMIN_TOKEN ?? ''),
  clean: hasFlag('clean') || hasFlag('close-existing'),
  cleanOnly: hasFlag('clean-only') || hasFlag('close-all'),
  closeAfter: hasFlag('close-after'),
}

if (hasFlag('help') || hasFlag('h')) {
  console.log(`用法: node scripts/concurrent-demo.mjs [选项]

默认: 16人37局 + 12人34局，共71局；狼人杀与杀手3.0交替分配，同时并发执行。

选项:
  --base <url>                后端地址，默认 http://127.0.0.1:10000
  --rooms16 <n>               16人总局数，默认 37
  --rooms12 <n>               12人总局数，默认 34
  --each                      每个游戏各自执行 rooms16/rooms12 局（默认两者合计）
  --phase-delay <ms|s>        每阶段间隔，默认 750ms（可写 1.5s）
  --create-concurrency <n>    并发建房数，默认 8
  --seed <n>                  可选随机种子；不填则由服务端随机
  --clean                     测试前强制关闭现有全部旧房间
  --clean-only                只强制关闭现有全部房间，不创建新房间
  --close-after               本批房间跑完后自动关闭（默认保留在 Ops 中）
  --admin-token <token>       管理令牌（也可用环境变量 ADMIN_TOKEN；本地为空即可）
  --out <file>                房间结果清单输出位置
`)
  process.exit(0)
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

async function request(method, path, { token, body, idempotencyKey, headers: extraHeaders, timeoutMs = 30000 } = {}) {
  const headers = { ...(extraHeaders ?? {}) }
  if (token) headers.Authorization = `Bearer ${token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (idempotencyKey) headers['Idempotency-Key'] = idempotencyKey
  const res = await fetch(`${config.base}${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(timeoutMs),
  })
  const text = await res.text()
  let payload = null
  try {
    payload = text ? JSON.parse(text) : null
  } catch {
    payload = null
  }
  if (!res.ok) {
    const err = new Error(`${payload?.error?.code ?? res.status}: ${payload?.error?.message ?? text.slice(0, 200)}`)
    err.status = res.status
    err.code = payload?.error?.code
    throw err
  }
  return payload
}

async function withRetry(fn, attempts = 3, delayMs = 150) {
  let lastErr
  for (let i = 0; i < attempts; i++) {
    try {
      return await fn()
    } catch (err) {
      lastErr = err
      if (i + 1 < attempts) await sleep(delayMs)
    }
  }
  throw lastErr
}

function adminHeaders() {
  if (!config.adminToken) return {}
  return {
    Authorization: `Bearer ${config.adminToken}`,
    'X-Admin-Token': config.adminToken,
  }
}

async function listAdminRooms() {
  return request('GET', '/api/v1/admin/rooms', { headers: adminHeaders() })
}

async function forceCloseAdminRoom(roomId) {
  return request('DELETE', `/api/v1/admin/rooms/${encodeURIComponent(roomId)}`, {
    headers: adminHeaders(),
  })
}

async function closeRooms(roomIds, concurrency = 8) {
  let next = 0
  let closed = 0
  const failed = []
  const workers = Array.from({ length: Math.min(concurrency, roomIds.length) }, async () => {
    while (true) {
      const index = next++
      if (index >= roomIds.length) return
      const roomId = roomIds[index]
      try {
        await withRetry(() => forceCloseAdminRoom(roomId), 2, 120)
        closed++
      } catch (err) {
        failed.push({ roomId, error: err.message })
      }
    }
  })
  await Promise.all(workers)
  return { closed, failed }
}

async function closeAllExistingRooms() {
  let rooms
  try {
    rooms = await listAdminRooms()
  } catch (err) {
    throw new Error(`读取旧房间列表失败（请检查后端/ADMIN_TOKEN）: ${err.message}`)
  }
  const ids = Array.isArray(rooms) ? rooms.map((room) => room.room_id).filter(Boolean) : []
  if (ids.length === 0) {
    console.log('[clean] 没有需要关闭的旧房间')
    return { closed: 0, failed: [] }
  }
  const result = await closeRooms(ids)
  console.log(`[clean] 已强制关闭 ${result.closed}/${ids.length} 个旧房间`)
  for (const item of result.failed) {
    console.error(`[clean-fail] ${item.roomId}: ${item.error}`)
  }
  return result
}

const getView = (roomId, token) =>
  request('GET', `/api/v1/rooms/${encodeURIComponent(roomId)}/view`, { token })

function roleLabel(role) {
  return role || '未知'
}

function sortedAlive(view) {
  return view.players.filter((p) => p.alive).slice().sort((a, b) => a.seat - b.seat)
}

function sortedPlayers(view) {
  return view.players.slice().sort((a, b) => a.seat - b.seat)
}

async function createRoom(spec, index) {
  const guests = await Promise.all(
    Array.from({ length: spec.seats }, () => request('POST', '/api/v1/auth/guest')),
  )
  const identities = guests.map((g) => ({ playerId: g.player_id, token: g.token }))
  const body = {
    rule_set: spec.ruleSet,
    players: identities.map((i) => i.playerId),
  }
  if (config.seed !== null && Number.isFinite(config.seed)) body.seed = Math.floor(config.seed) + index

  const info = await request('POST', '/api/v1/rooms', {
    token: identities[0].token,
    body,
    idempotencyKey: randomUUID(),
  })

  const room = {
    idx: index,
    ruleSet: spec.ruleSet,
    seats: spec.seats,
    roomId: info.room_id,
    identities,
    hostToken: identities[0].token,
    tokenById: new Map(identities.map((i) => [i.playerId, i.token])),
    roles: new Map(),
    steps: 0,
    actionErrors: 0,
    winner: '',
    error: '',
  }

  // 每个玩家视角里只公开自己的身份；并发读取全部视角即可得到本局完整身份表（仅用于驱动演示动作）。
  const views = await Promise.all(
    identities.map((identity) => withRetry(() => getView(room.roomId, identity.token), 3, 150).catch(() => null)),
  )
  views.forEach((view, i) => {
    const role = view?.viewer?.role
    if (role) room.roles.set(identities[i].playerId, role)
  })
  if (room.roles.size < spec.seats) {
    throw new Error(`身份读取不完整 (${room.roles.size}/${spec.seats})`)
  }
  return room
}

async function submitAction(room, playerId, type, targetId) {
  const token = room.tokenById.get(playerId)
  if (!token) return
  try {
    await request('POST', `/api/v1/rooms/${encodeURIComponent(room.roomId)}/actions`, {
      token,
      body: targetId ? { type, target_id: targetId } : { type },
      idempotencyKey: randomUUID(),
    })
  } catch (err) {
    room.actionErrors++
    // 4xx 通常是并发时序下角色/目标已失效，忽略后由下一次视图纠偏；网络/5xx 需要中断房间。
    if (!err.status || err.status >= 500) throw err
  }
}

function advanceToken(room, view) {
  const alive = view.players.find((p) => p.alive && room.tokenById.has(p.id))
  return (alive && room.tokenById.get(alive.id)) || room.hostToken
}

async function playWerewolf(room, view) {
  const phase = view.phase
  const alive = sortedAlive(view)
  const roleOf = (id) => room.roles.get(id) || ''

  if (phase === 'night') {
    const wolves = alive.filter((p) => roleOf(p.id) === 'wolf')
    const nonWolves = alive.filter((p) => roleOf(p.id) !== 'wolf')
    const killTarget = nonWolves[0]?.id
    if (killTarget) {
      for (const wolf of wolves) await submitAction(room, wolf.id, 'wolf_kill', killTarget)
    }

    const seer = alive.find((p) => roleOf(p.id) === 'seer')
    if (seer) {
      const sv = await withRetry(() => getView(room.roomId, room.tokenById.get(seer.id)), 2, 100).catch(() => null)
      const checks = sv?.private?.checks && typeof sv.private.checks === 'object' ? sv.private.checks : {}
      const targets = alive.filter((p) => p.id !== seer.id)
      const target = targets.find((p) => !(p.id in checks)) ?? targets[0]
      if (target) await submitAction(room, seer.id, 'seer_check', target.id)
    }

    const witch = alive.find((p) => roleOf(p.id) === 'witch')
    if (witch) {
      const wv = await withRetry(() => getView(room.roomId, room.tokenById.get(witch.id)), 2, 100).catch(() => null)
      const priv = wv?.private ?? {}
      const wolfTarget = typeof priv.wolf_target === 'string' ? priv.wolf_target : ''
      if (priv.antidote_left !== false && wolfTarget) {
        await submitAction(room, witch.id, 'witch_save', wolfTarget)
      } else if (priv.poison_left !== false) {
        const targets = alive.filter((p) => p.id !== witch.id && p.id !== killTarget)
        const target = targets[0] ?? alive.find((p) => p.id !== witch.id)
        if (target) await submitAction(room, witch.id, 'witch_poison', target.id)
      }
    }
    return
  }

  if (phase === 'hunter_shoot') {
    const hunter = room.identities.find((i) => roleOf(i.playerId) === 'hunter')
    if (hunter) {
      const hv = await withRetry(() => getView(room.roomId, hunter.token), 2, 100).catch(() => null)
      if (hv?.private?.can_shoot === true) {
        const target = alive.find((p) => p.id !== hunter.playerId)
        if (target) await submitAction(room, hunter.playerId, 'hunter_shoot', target.id)
      }
    }
    return
  }

  if (phase === 'vote' || phase === 'vote_pk') {
    await castVotes(room, view, alive, phase)
  }
}

async function playKiller3(room, view) {
  const phase = view.phase
  const alive = sortedAlive(view)
  const roleOf = (id) => room.roles.get(id) || ''

  if (phase === 'night') {
    const killers = alive.filter((p) => roleOf(p.id) === 'killer')
    const killerIds = new Set(killers.map((p) => p.id))
    const nonKillers = alive.filter((p) => !killerIds.has(p.id))
    const killTarget = nonKillers[0]?.id
    if (killTarget) {
      for (const killer of killers) await submitAction(room, killer.id, 'night_kill', killTarget)
    }

    for (const police of alive.filter((p) => roleOf(p.id) === 'police')) {
      const pv = await withRetry(() => getView(room.roomId, room.tokenById.get(police.id)), 2, 100).catch(() => null)
      const checks = pv?.private?.checks && typeof pv.private.checks === 'object' ? pv.private.checks : {}
      const targets = alive.filter((p) => p.id !== police.id)
      const target = targets.find((p) => !(p.id in checks)) ?? targets[0]
      if (target) await submitAction(room, police.id, 'police_check', target.id)
    }

    const doctor = alive.find((p) => roleOf(p.id) === 'doctor')
    if (doctor) {
      // 医生优先自保；若医生恰好是刀口则形成一次成功救治。
      await submitAction(room, doctor.id, 'doctor_heal', doctor.id)
    }

    const sniper = alive.find((p) => roleOf(p.id) === 'sniper')
    if (sniper) {
      const sv = await withRetry(() => getView(room.roomId, room.tokenById.get(sniper.id)), 2, 100).catch(() => null)
      const bullets = Number(sv?.private?.bullets_left ?? 0)
      if (Number.isFinite(bullets) && bullets !== 0) {
        const target = alive.find((p) => p.id !== sniper.id)
        if (target) await submitAction(room, sniper.id, 'sniper_shoot', target.id)
      }
    }
    return
  }

  if (phase === 'vote' || phase === 'vote_pk') {
    await castVotes(room, view, alive, phase)
  }
}

async function castVotes(room, view, alive, phase) {
  if (alive.length < 2) return
  let candidates = []
  if (phase === 'vote_pk') {
    const ids = Array.isArray(view.info?.pk_candidates) ? view.info.pk_candidates : []
    candidates = alive.filter((p) => ids.includes(p.id))
    if (candidates.length === 0) candidates = alive.slice(0, 2)
  }
  for (const voter of alive) {
    let target
    if (phase === 'vote_pk') {
      target = candidates.find((p) => p.id !== voter.id) ?? candidates[0]
    } else {
      target = alive.find((p) => p.id !== voter.id)
    }
    if (target && target.id !== voter.id) {
      await submitAction(room, voter.id, 'vote', target.id)
    }
  }
}

async function playRoom(room) {
  let lastPhaseKey = ''
  let stuck = 0
  const maxSteps = 240

  for (let step = 0; step < maxSteps; step++) {
    const view = await withRetry(() => getView(room.roomId, room.hostToken), 3, 150)
    room.steps = step
    if (view.finished) {
      room.winner = view.winner || '结束'
      return room
    }

    const phaseKey = `${view.phase}:${view.round}:${view.players.filter((p) => p.alive).length}`
    if (phaseKey === lastPhaseKey) stuck++
    else {
      lastPhaseKey = phaseKey
      stuck = 0
    }
    if (stuck > 6) {
      throw new Error(`房间停留在 ${view.phase} / R${view.round} 过久`)
    }

    if (room.ruleSet === 'werewolf') await playWerewolf(room, view)
    else await playKiller3(room, view)

    try {
      await request('POST', `/api/v1/rooms/${encodeURIComponent(room.roomId)}/advance`, {
        token: advanceToken(room, view),
      })
    } catch (err) {
      room.actionErrors++
      if (!err.status || err.status >= 500) throw err
    }

    if (config.phaseDelayMs > 0) await sleep(config.phaseDelayMs)
  }

  throw new Error(`超过最大步数 ${maxSteps} 仍未结束`)
}

function buildSpecs() {
  const specs = []
  const rules = ['werewolf', 'killer3']
  if (config.each) {
    for (const rule of rules) {
      for (let i = 0; i < config.rooms16; i++) specs.push({ ruleSet: rule, seats: 16 })
      for (let i = 0; i < config.rooms12; i++) specs.push({ ruleSet: rule, seats: 12 })
    }
  } else {
    for (let i = 0; i < config.rooms16; i++) specs.push({ ruleSet: rules[i % 2], seats: 16 })
    for (let i = 0; i < config.rooms12; i++) specs.push({ ruleSet: rules[i % 2], seats: 12 })
  }
  return specs
}

async function main() {
  if (config.clean || config.cleanOnly) {
    const cleaned = await closeAllExistingRooms()
    if (config.cleanOnly) {
      if (cleaned.failed.length > 0) process.exitCode = 1
      return
    }
  }

  const specs = buildSpecs()
  console.log(
    `[config] base=${config.base} 共 ${specs.length} 局 ` +
      `(16人=${config.rooms16}${config.each ? '×2' : ''}, 12人=${config.rooms12}${config.each ? '×2' : ''}), ` +
      `每阶段 ${config.phaseDelayMs}ms`,
  )
  if (specs.length === 0) {
    console.log('没有需要执行的房间。')
    return
  }

  const rooms = []
  const failures = []
  let nextIndex = 0
  let created = 0
  const createWorkers = Array.from({ length: Math.min(config.createConcurrency, specs.length) }, async () => {
    while (true) {
      const index = nextIndex++
      if (index >= specs.length) return
      const spec = specs[index]
      try {
        const room = await createRoom(spec, index)
        rooms.push(room)
      } catch (err) {
        failures.push({ spec, error: err })
        console.error(`[create-fail] #${index + 1} ${spec.ruleSet} ${spec.seats}人: ${err.message}`)
      }
      created++
      if (created === 1 || created === specs.length || created % Math.max(1, Math.ceil(specs.length / 10)) === 0) {
        console.log(`[create] ${created}/${specs.length} 已处理，成功 ${rooms.length}`)
      }
    }
  })
  await Promise.all(createWorkers)

  if (rooms.length === 0) {
    console.error('没有任何房间创建成功，请检查后端是否启动以及 --base 是否正确。')
    process.exit(1)
  }

  const startedAt = Date.now()
  let finished = 0
  console.log(`[play] ${rooms.length} 个房间已全部创建，开始并发执行…`)
  await Promise.all(
    rooms.map(async (room) => {
      try {
        await playRoom(room)
      } catch (err) {
        room.error = err.message
        failures.push({ room, error: err })
        console.error(`[play-fail] ${room.ruleSet} ${room.seats}人 ${room.roomId}: ${err.message}`)
      }
      finished++
      if (finished === 1 || finished === rooms.length || finished % Math.max(1, Math.ceil(rooms.length / 10)) === 0) {
        console.log(`[play] ${finished}/${rooms.length} 已结束，用时 ${((Date.now() - startedAt) / 1000).toFixed(1)}s`)
      }
    }),
  )

  const summary = {}
  for (const room of rooms) {
    const key = `${room.ruleSet}-${room.seats}p`
    summary[key] ??= { total: 0, finished: 0, winners: {} }
    summary[key].total++
    if (!room.error) {
      summary[key].finished++
      summary[key].winners[room.winner] = (summary[key].winners[room.winner] || 0) + 1
    }
  }

  const lines = rooms.map((room) => {
    const state = room.error ? `ERROR: ${room.error}` : room.winner || 'UNKNOWN'
    return `${room.roomId}\t${room.ruleSet}\t${room.seats}人\t${state}\tsteps=${room.steps}\tactionErrors=${room.actionErrors}`
  })
  writeFileSync(config.out, `${lines.join('\n')}\n`)

  console.log('\n[summary]')
  for (const [key, value] of Object.entries(summary)) {
    console.log(`  ${key}: 完成 ${value.finished}/${value.total}  胜方 ${JSON.stringify(value.winners)}`)
  }
  console.log(`  明细: ${config.out}`)
  if (config.closeAfter) {
    const cleaned = await closeRooms(rooms.map((room) => room.roomId))
    console.log(`[clean-after] 已关闭本批房间 ${cleaned.closed}/${rooms.length}`)
    for (const item of cleaned.failed) {
      console.error(`[clean-after-fail] ${item.roomId}: ${item.error}`)
    }
    if (cleaned.failed.length > 0) failures.push(...cleaned.failed)
  }
  if (failures.length > 0) {
    console.error(`  失败/异常: ${failures.length} 个`)
    process.exitCode = 1
  }
}

main().catch((err) => {
  console.error(err)
  process.exit(1)
})
