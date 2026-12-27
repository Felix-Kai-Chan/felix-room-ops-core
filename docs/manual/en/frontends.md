# Felix Room Ops Core — Frontend User Manual

[中文](../zh/frontends.md) | **English**

> Scope: the four Web apps under `apps/` (Portal + Werewolf + Killer 3.0 + Ops Control Plane), plus local demo launchers `scripts/demo.sh` and `scripts/concurrent.sh`.
>
> See also: [Chinese README](../../../README.md) · [English README](../../../README.en.md) · [中文使用说明书](../zh/frontends.md)

---

## Table of Contents

- [0. Frontend Overview](#0-frontend-overview)
- [1. Moonlight Playground (Portal, :5180)](#1-moonlight-playground-portal-5180)
- [2. Werewolf (:5175)](#2-werewolf-5175)
- [3. Killer 3.0 (:5176)](#3-killer-30-5176)
- [4. Ops Control Plane (:5177)](#4-ops-control-plane-5177)
- [5. Combined Workflows](#5-combined-workflows)
- [6. FAQ & Troubleshooting](#6-faq--troubleshooting)

---

## 0. Frontend Overview

| Frontend | Directory | Local URL | Start command | Notes |
|---|---|---|---|---|
| Moonlight Playground (Portal) | `apps/game-portal` | `http://127.0.0.1:5180/` | `./scripts/demo.sh portal` or `./scripts/demo.sh all` | Cartoon launcher for choosing a game table |
| Werewolf | `apps/werewolf-web` | `http://127.0.0.1:5175/` | `./scripts/demo.sh werewolf` | Pre-witch-hunter-idiot-villager ruleset, parchment style |
| Killer 3.0 | `apps/killer3-web` | `http://127.0.0.1:5176/` | `./scripts/demo.sh killer3` | Killer / Police / Doctor / Sniper / Civilian, case-file style |
| Ops Control Plane | `apps/ops-web` | `http://127.0.0.1:5177/` | `./scripts/demo.sh ops` | Multi-room monitoring, Agent Runs, Approvals, Eval & Guardrails |

### 0.1 Start Backend and Frontends First

```bash
# Recommended: Portal + both game clients + Ops + backend (PostgreSQL auto-started)
./scripts/demo.sh all

# Portal + both game clients + backend (no Ops)
./scripts/demo.sh portal

# Start a single frontend
./scripts/demo.sh werewolf
./scripts/demo.sh killer3
./scripts/demo.sh ops
```

`scripts/demo.sh` reuses an already-running backend on `:10000` and any frontend port already in use. The backend uses **PostgreSQL** automatically (explicit `DATABASE_URL`, then local PG, then `docker compose up -d db`, falling back to an in-memory Store). Use `DEMO_RESTART=1 ./scripts/demo.sh` to stop old processes on the demo ports first.

For PostgreSQL mode (persistence, multi-replica, K8s, fault drills), use `docker compose up --build` or `scripts/k8s*.sh`.

### 0.2 Local Guest Identities

No registration is required. Each frontend or driver script calls:

```http
POST /api/v1/auth/guest
```

It creates one independent guest identity (`player_id` + Bearer token) per seat, then creates the room and opens a WebSocket connection. Demo mode fills all seats with local guests automatically.

### 0.3 Browser and Language

- Use a recent Chrome / Edge / Safari.
- The three game UIs are Chinese-first; Ops has a built-in `中文 / EN` toggle.
- Documentation is bilingual; use the language links at the top of each page (this page defaults to English when opened from the English README).

---

## 1. Moonlight Playground (Portal, :5180)

![Moonlight Playground portal](../../assets/screenshots/portal.png)

### 1.1 Purpose

The Portal is the unified entry point. It does not host games directly; it lets players choose a table and provides:

- Two games: **Werewolf** and **Killer 3.0**
- Three actions per game: **Enter table**, **One-click demo**, **Invite friends**
- Distinct visual themes for each game

### 1.2 Page Elements

| Area | Element | Purpose |
|---|---|---|
| Top | Moonlight Playground logo | Entry brand / return to portal |
| Top-right | Cartoon table badge | Theme / status label |
| Hero | “Tonight, who will you play?” | Main headline; explains no registration is needed |
| Werewolf card | Enter table | Opens Werewolf at `http://127.0.0.1:5175/` |
| Werewolf card | One-click demo | Opens Werewolf with `?demo=1` (auto-create demo room) |
| Werewolf card | Invite friends | Invite/share entry per the page hint |
| Killer 3.0 card | Enter table | Opens Killer 3.0 at `http://127.0.0.1:5176/` |
| Killer 3.0 card | One-click demo | Opens Killer 3.0 with `?demo=1` |
| Killer 3.0 card | Invite friends | Invite/share entry |

### 1.3 Recommended Usage

- **First-time demo**: click a game’s **One-click demo**.
- **Create your own room**: **Enter table** → pick seat count → create room.
- **Port changes**: use `WEREWOLF_PORT`, `KILLER3_PORT`, `PORTAL_PORT` with `scripts/demo.sh`.

---

## 2. Werewolf (:5175)

![Werewolf landing page](../../assets/screenshots/werewolf-landing.png)

### 2.1 Landing Page

#### 2.1.1 Top Navigation

- **Back to home**: returns to the portal or leaves the current table view.
- Page title: `月蚀庄园 · 狼人杀` (Eclipse Manor · Werewolf).

#### 2.1.2 Main Controls

| Control | Description |
|---|---|
| Seat buttons `6 / 9 / 12 / 16` | Select table size; default is 12. 12 and 16 use the standard “Seer / Witch / Hunter / Idiot” board. |
| Create 12-player room | Creates a room with the selected seat count, fills local guests, and enters the table. |
| Matchmaking queue | Joins the queue; a dedicated table starts automatically when full. |
| Demo mode | Automatically creates a room, enters it, and plays the scripted demo with no manual steps. |
| Room ID input | Enter an existing room ID to spectate. |
| Spectate | Enabled once a room ID is entered; read-only viewing. |

#### 2.1.3 URL & Auto-login

- `?demo=1`: automatically requests guest identities, creates a room, and starts the demo.
- Session state is saved in browser `localStorage`. A refresh restores the room/view and reconnects WebSocket with `after` backfill.
- If a stale session remains, click **Back to home** or clear site `localStorage`.

### 2.2 Table UI

![Werewolf table in demo mode](../../assets/screenshots/werewolf-game.png)

#### 2.2.1 Top Status Bar

| Element | Description |
|---|---|
| `WEREWOLF · r_xxx` | Room ID |
| `LIVE` / `seq x/y` | Live WS state and event cursor; reconnects and backfills automatically |
| Back to home | Return to landing page |
| `0 积分` | Points counter; local demo uses a Mock rewarded-ad flow, no real payments |
| Leave (`离席`) | Leave/close the room; in local in-memory mode use Ops or scripts to clean up leftover rooms |
| `预女猎白 · N 人经典板` | Current ruleset and seat count |
| Dedicated table | This game is a private/dedicated table, not a shared matchmaking table |
| Demo view | Switch viewer seat while in demo mode |

#### 2.2.2 Center Table Area

- **Phase banner**: current round and phase, e.g. `第 3 日 · 猎人开枪`, `终局 · 真相大白`, `ROUND 3`, `HUNTER_SHOOT`.
- **Seat strip**: `Seat 01` … `Seat 16`.
- **Demo script panel**: script title, all speech/commentary lines, and playback progress. Outside demo mode it shows the currently visible events.
- **Your actions**: skills/actions available to the current player in this phase, or “no available skill”.
- **Advance phase**: manually advances the phase (useful when `PHASE_DURATION=0`).
- **Seat cards**: alive/out status, public role or hidden sealed identity.
  - Your own role is always visible.
  - Wolves can see wolf teammates.
  - All other roles come from the server-side `PlayerView` projection; the frontend never receives the full hidden state.

#### 2.2.3 Right Information Column

| Module | Description |
|---|---|
| Private intel / ONLY YOUR VIEW | Role description, teammates, skills, and private intel for the active viewer |
| Current phase | Phase name, description, `PHASE`, and `ROUND` |
| Storyteller notes | Read-only AI commentary/narration based only on public events, never hidden roles |
| All speech & commentary | Combined list; click **Refresh** to pull again |
| Manor chronicle | Event timeline: phase advances, vote results, winner, each with `seq` for gap diagnosis |

#### 2.2.4 End-of-game Screen

After the game finishes, the UI shows:

- Winning side (wolves / good)
- **All roles revealed** with alive/out status
- **Nightly checks and kills**: wolf target, witch potion usage, seer checks, hunter shots, round by round
- Full event chronicle and final `seq`

### 2.3 Roles, Actions, and Phases

#### 2.3.1 Roles

| Role | Faction | Ability |
|---|---|---|
| Wolf | Wolf faction | Night kill by majority; can self-kill or abstain; wolves see teammates |
| Seer | Good | Checks one player’s faction each night; results accumulate |
| Witch | Good | One antidote and one poison, mutually exclusive on the same night; can self-save on night 1 only; antidote must match the current wolf target |
| Hunter | Good | If killed by wolves or voted out (not poisoned), may shoot one player; cannot shoot if poisoned |
| Idiot | Good | First time voted out: reveals and survives, permanently loses vote; subsequent eliminations kill normally |
| Villager | Good | No night skill; daytime vote only |

#### 2.3.2 Standard Boards

- **12-player Seer/Witch/Hunter/Idiot**: 4 wolves + Seer + Witch + Hunter + Idiot + 4 villagers
- **16-player Seer/Witch/Hunter/Idiot**: 5 wolves + Seer + Witch + Hunter + Idiot + 7 villagers

#### 2.3.3 Phase Flow

```text
night → announce → [hunter_shoot] → [last_words] → speech → vote
      → [vote_pk | hunter_shoot | last_words] → check_winner → (night | finished)
```

- Sheriff election (`Election`) is reserved in the interface and currently skipped.
- Win condition is **side elimination (屠边)**: all wolves dead → good wins; all gods dead OR all villagers dead → wolves win (an absent side is ignored).

### 2.4 Common Operations

- **Watch demo**: `./scripts/demo.sh werewolf` or `http://127.0.0.1:5175/?demo=1`.
- **Play**: pick seats on Landing → create room → act/advance as prompted.
- **Matchmaking**: click **Matchmaking queue**; room starts when full.
- **Spectate**: enter room ID → **Spectate**.
- **Clean demo rooms**: `./scripts/concurrent.sh --clean-only`, or force-close rooms in Ops.

---

## 3. Killer 3.0 (:5176)

![Killer 3.0 landing page](../../assets/screenshots/killer3-landing.png)

### 3.1 Landing Page

#### 3.1.1 Top Navigation

- **Back to home**: returns to the portal or leaves the case file table.

#### 3.1.2 Main Controls

| Control | Description |
|---|---|
| Seat buttons `6 / 9 / 12 / 16` | Select number of case-file seats; default 12 |
| Create 12-player case file | Creates a room with the selected seat count, fills local guests, and enters |
| Matchmaking queue | Joins the Killer 3.0 queue; starts automatically when full |
| Demo mode | Creates a case file and plays the scripted Killer 3.0 demo |
| Case number input | Enter an existing room ID / case number to listen in |
| Listen in | Enabled after entering a case number; read-only spectating |

#### 3.1.3 URL & Auto-login

- `?demo=1`: auto guest login, room creation, and demo playback.
- Session persisted in `localStorage`; refresh restores the room and backfills events.

### 3.2 Table UI

![Killer 3.0 table in demo mode](../../assets/screenshots/killer3-game.png)

#### 3.2.1 Top Status Bar

| Element | Description |
|---|---|
| `第三档案室` / `KILLER 3.0 · r_xxx` | Page title and room ID |
| `LIVE` / `seq x/y` | Live connection and event sequence |
| Back to home | Return to landing |
| `0 积分` | Points and Mock rewarded-ad entry |
| Leave (`离席`) | Leave/close the room |
| Classic case board | Current ruleset and seat count |
| Confidential file / CASE FILE / CASE TIMELINE | Case and phase visual headers |
| Demo / Script playback | Full scripted lines and speech in demo mode |

#### 3.2.2 Center Case Area

- **Phase timeline**: `NIGHT → ANNOUNCE → SPEECH → VOTE → VERDICT`; completed phases get a check mark.
- **Result banner**: e.g. `CASE CLOSED · 档案已封存`, `好人阵营胜利`, `ROUND 02`, `PHASE / FINISHED`.
- **Role/case panel**: visible roles, last words, public info, round summaries.
- **Seat/case cards** (`CASE FILE`): show each seat’s status; click to inspect public info.
- **Your actions**: night skills or daytime vote available now; shows “no available skill” when idle.
- **Advance phase**: manually advance the phase.
- **Script playback**: speech, last words, testimony, and commentary in demo mode.
- **All speech & commentary**: combined public text; click **Refresh** to reload.
- **Refresh**: reload current view/events.

#### 3.2.3 Roles and Actions

| Role | Faction | Action | Notes |
|---|---|---|---|
| Killer | Killer faction | `night_kill` / `vote` | Majority target; can self-kill or kill teammate; tie/empty means no kill |
| Police | Good | `police_check` / `vote` | Majority target; shared result visible to all, returns only “Killer / Not Killer” |
| Doctor | Good | `doctor_heal` / `vote` | Can self-heal or heal empty |
| Sniper | Good | `sniper_shoot` / `vote` | Pierces doctor protection and kills directly; bullet count configured by `sniper_bullets` |
| Civilian | Good | `vote` | No night skill |

#### 3.2.4 Standard Presets

| Preset | Killers | Polices | Doctors | Snipers | Civilians |
|---|---:|---:|---:|---:|---:|
| `Preset9` (9 players) | 2 | 2 | 1 | 0 | 4 |
| `Preset12` (12 players) | 3 | 3 | 1 | 1 | 4 |
| `Preset16` (16 players) | 4 | 4 | 1 | 1 | 6 |

> The landing page offers 6 / 9 / 12 / 16 seats. Standard presets are 9 / 12 / 16; 6 is for smaller custom/test configurations.

#### 3.2.5 Key Rules

- **Phases**: `night → announce → [last_words] → speech → vote → [vote_pk] → [last_words] → check_winner → (night | finished)`
- **Doctor**:
  - No knife + heal → empty-shot count +1; 2 empty shots kill the doctor.
  - Knife + heal → saved; does not add an empty shot.
  - With `clear_shot_on_save=true`, a successful save clears existing empty shots.
- **Sniper**: pierces doctor protection; `sniper_bullets` defaults to 2, `-1` means can shoot every night.
- **Stacking**: knife + heal + shot → shot kills; knife + heal → saved.
- **Daytime**: highest votes eliminated; voted-out player gets last words; night-1 deaths get last words, later-night deaths do not.
- **Tie**: `tie_mode` = `no_elimination` (default, peaceful day) or `pk` (revote among tied candidates; a second tie is still a peaceful day).
- **Win modes**:
  - `parity` (default): living killers ≥ living good players;
  - `kill_all_police`: all polices dead;
  - `exterminate`: all good players dead.

### 3.3 Common Operations

- **Watch demo**: `./scripts/demo.sh killer3` or `http://127.0.0.1:5176/?demo=1`.
- **Create case file**: choose seats → **Create case file** → act at the table.
- **Matchmaking**: **Matchmaking queue** → auto-create when full.
- **Listen in**: enter case number → **Listen in** (read-only).
- **Clean case files**: `./scripts/concurrent.sh --clean-only` or force-close in Ops.

---

## 4. Ops Control Plane (:5177)

![Ops overview (Chinese)](../../assets/screenshots/ops-overview-zh.png)

![Ops Overview (English)](../../assets/screenshots/ops-overview-en.png)

### 4.1 Top Bar and Global Controls

| Control | Description |
|---|---|
| `中文 / EN` | Toggle the whole Ops UI language |
| `N pending approvals` | Number of pending Agent drafts; click to open Approvals |
| Nav: Overview / Rooms / Agent Runs / Approvals / Eval & Guardrails | Five main pages |
| `5m / 15m / 1h` | Overview time window |
| Refresh | Manually re-fetch |
| `Live 2s / Live 5s` | Auto-refresh interval |
| Pause / Resume | Pause or resume auto-refresh |
| Clock | Last refresh / current time |

> Ops reads rooms from `/api/v1/admin/rooms`, metrics from `/metrics`, and health from `/healthz`. Local demos need no `ADMIN_TOKEN`; set and save `X-Admin-Token` for staging/production.

### 4.2 Overview

#### 4.2.1 KPI Cards

| Metric | Meaning |
|---|---|
| Active rooms | Rooms not finished/closed; also shows total rooms and seats |
| WS connections | Active WebSocket connections from `/metrics` |
| Events/sec | Room event throughput from `/metrics` |
| Alive players | Living players across rooms, plus eliminated count |
| Pending drafts | Agent drafts awaiting human approval |
| Agent runs | Executed Agent runs and failure count |

#### 4.2.2 Charts and Panels

- **Live throughput**: room events/sec and active WS connections.
- **Agent source distribution**: `LIVE LLM` vs `RULE FALLBACK`, total runs, tokens, cost, tool errors, LLM attempts.
- **Room & node matrix**:
  - Each room shows ruleset, status (running / finished), owner node, round, and `seq`;
  - Colored dot = owner; red pulse = owner switch; amber pulse = seq anomaly;
  - Shows total rooms and stalled count.
- **Active alerts**: current alerts, or an all-clear notice.
- **Approval shortcut**: quick access to pending approvals.
- **Live event stream**: latest 20 room/Agent events.
- **Recent runs**: latest Agent runs.
- Quick buttons: **Create demo room**, **Re-fetch**.

#### 4.2.3 Typical Workflow

Run `./scripts/concurrent.sh` or `node scripts/concurrent-demo.mjs` while Ops is open to watch active rooms, throughput, the room matrix, and node changes in real time. The batch driver leaves finished rooms in place by default so you can inspect results in Ops.

### 4.3 Rooms

![Ops Rooms page](../../assets/screenshots/ops-rooms.png)

#### 4.3.1 Top Controls

| Control | Description |
|---|---|
| Search box | Filter by room ID / ruleset / phase |
| Refresh | Reload room list |
| X-Admin-Token input + Save | Store admin token (blank is fine for local demos) |
| Ruleset select (Werewolf / Killer 3.0) | Choose type for an Ops demo room |
| Ops demo room | Create a 12-player Ops demo room |

#### 4.3.2 Room Table

Columns: Room, Ruleset, Status (running / finished), Seats, Owner, Fencing token, Updated at, Actions.

- **Enter**: open the room workbench to inspect events, Agent runs, and details.
- **Force close room**: calls `DELETE /api/v1/admin/rooms/{id}`, closes the backend actor, removes the room from the list, and writes an audit log.
  - With blank local `ADMIN_TOKEN`, this works directly.
  - Non-local environments require the correct saved `X-Admin-Token`.
  - Finished rooms can also be force-closed to clean up the list.

### 4.4 Agent Runs

Subtitle: **Run list · Tool Span waterfall · Inspector / cost / guardrails**.

#### 4.4.1 Create a Run

| Control | Description |
|---|---|
| Search box | Filter by `trace_id` / room ID / summary |
| Room select | Target room |
| Scenario select | `Ops · ops_agent`, `Coach · review_coach`, `Commentary · commentary`, `Delegate · delegate` |
| Start | Create and run one Agent run |

#### 4.4.2 Run List and Details

- **Run list**: status, scenario, room, time; empty state prompts starting from the room workbench or this page.
- **Span waterfall**: tool call chain, durations, and order. Shows “This run has no tool-call spans” when empty.
- **Inspector**:
  - Input / output / total tokens, cost, attempts
  - Input/context, draft/output
  - Approval decision, tool calls, approval-required markers, errors
- **Guardrails**: `Approval required · writes always go through SubmitAction`; `LLM failures fall back to RULE FALLBACK`.
- **Scenarios**:
  - `delegate`: automated player; timeout fallback `abstain` or `follow`;
  - `ops_agent`: alert explanation + dry-run config suggestions;
  - `review_coach`: read-only review;
  - `commentary`: read-only live commentary.

### 4.5 Approvals

Subtitle: **Central approvals · dry-run diff / player actions / stale blocking / room audit ledger**.

#### 4.5.1 Pending Queue

- Lists drafts awaiting human confirmation with summary, confidence, room, expiry, and draft details.
- **Approve**: executes the draft (action or config suggestion); success toast “Draft approved”.
- **Reject**: discards the draft; toast “Draft rejected”.
- **Stale blocking**: if the room state changed after draft creation (`phase / round / latest_seq` snapshot mismatch), approval is rejected by the backend with a STALE notice and nothing is written. Re-run the Agent instead.
- Empty state when there are no pending drafts.

#### 4.5.2 Audit Ledger

- Pick an **audit room** to inspect its Agent approval, execution, and fallback records.
- Records include actor, viewer, scenario, prompt version, action, summary, and more; empty state when none exist.

### 4.6 Eval & Guardrails

Subtitle: **Tool whitelist, offline evaluation, prompt versions, and dry-run config delivery**.

- **Offline evaluation**: deterministic Agent Offline Eval baseline (the UI panel is marked MOCK; run the real CLI eval with `./scripts/m5-eval.sh`).
- **Tool whitelist matrix**: tool name, category, access level (read-only / write requires approval), required params, schema validation, and read-only execution notes.
- **Prompt versions**: version, scenario template, variable declarations, active status.
- **Config dry-run delivery**: preview diff for ad slot / carousel interval / enabled flag, plus **Submit approval**. The panel explicitly notes that the backend config delivery API is not yet available (`MOCK / no real write`) and never mutates the running process.

### 4.7 Permissions, Persistence, and Cleanup

| Topic | Description |
|---|---|
| Admin token | Blank `ADMIN_TOKEN` is fine locally; if set, save `X-Admin-Token` in Ops |
| Room cleanup | Force-close individually in Ops Rooms; or `./scripts/concurrent.sh --clean-only`; `--clean` cleans then runs a new batch |
| Local store mode | `scripts/demo.sh` auto-starts PostgreSQL by default; with `STORE=memory` it uses an in-memory Store, so restarting clears rooms and Agent data |
| PostgreSQL mode | Under Docker Compose / K8s, unclosed rooms are restored after restart; cleanup requires force-close or `--clean` |
| Audit | Force-close and Agent approval/execution/fallback events are audited or logged by the backend |

### 4.8 FAQ

- **Empty room list**: confirm backend on `:10000`; in non-local environments check `ADMIN_TOKEN` matches backend.
- **Metrics fetch failed / Gateway healthz unreachable**: check `:10000/healthz` and backend logs.
- **STALE on approve**: the room advanced after the draft was generated; re-run the Agent to produce a fresh draft.
- **Room pile-up**: force-close in Ops Rooms, or run `./scripts/concurrent.sh --clean-only`.

---

## 5. Combined Workflows

### 5.1 Start Everything and Watch Demos

```bash
./scripts/demo.sh all
```

Open:

- Portal: <http://127.0.0.1:5180/>
- Werewolf: <http://127.0.0.1:5175/>
- Killer 3.0: <http://127.0.0.1:5176/>
- Ops: <http://127.0.0.1:5177/>

### 5.2 One-command Concurrent Batch (37 + 34) Observed in Ops

```bash
# Close old rooms, then run 37 × 16-player + 34 × 12-player games (71 total) concurrently
./scripts/concurrent.sh --clean
```

Watch Ops Overview for:

- Active rooms rising quickly, then all rooms reaching “finished”
- Events/sec, WS connections, and alive players changing
- The room matrix filling with Werewolf / Killer 3.0 rooms
- Cleanup afterward with `--clean-only` or **Force close room**

### 5.3 Close Old Rooms Only

```bash
./scripts/concurrent.sh --clean-only
```

### 5.4 Clean Up Leftover Rooms

1. Open Ops **Rooms**, search/filter by status.
2. Click **Force close room** on target rooms.
3. Or run `./scripts/concurrent.sh --clean-only`.
4. In in-memory mode, restarting the backend also clears everything.

---

## 6. FAQ & Troubleshooting

| Symptom | Likely Cause | Fix |
|---|---|---|
| Blank page / unreachable | Frontend not running or port conflict | Re-run `./scripts/demo.sh all`; check `:5175`/`:5176`/`:5177`/`:5180` |
| Room creation fails | Backend down or expired token | Check `http://127.0.0.1:10000/healthz`; refresh to request a new guest token |
| WS offline / seq stops | Backend down, network/proxy issue | Check browser network tab; clients auto-reconnect with `after` backfill |
| Integration scripts return 401/403 | Wrong `ADMIN_TOKEN` or expired token | Save the correct `X-Admin-Token` in Ops; re-enter/refresh the game |
| Integration scripts return 429 | Per-player rate limit | Use `RATE_RPS=0` locally; tune limits for production |
| Old rooms won't disappear | Not force-closed / PG restore on restart | Force-close in Ops or use `--clean-only`; don't rely on restart alone |
| Agent approval fails | Draft is stale; room advanced | Re-run the Agent and approve the new draft |
| Wrong UI language | Ops language toggle / docs link | Use `中文 / EN` in Ops; use language links at the top of docs |

---

## 7. Related Documentation

- [中文 README](../../../README.md)
- [English README](../../../README.en.md)
- [中文使用说明书](../zh/frontends.md)
- [Benchmark](../../benchmark.md)
- [SLO](../../slo.md)
- [Runbook](../../runbook.md)
- [Owner failover demo](../../demo/owner-failover.gif) · [Agent approval demo](../../demo/agent-approval.gif)
- [Kubernetes deployment](../../../deploy/k8s/README.md)
