# Werewolf Player Web

专用于 `ruleset=werewolf` 的玩家客户端，暖米白羊皮纸 + 鎏金古典风格。

```bash
cd apps/werewolf-web
npm install
npm run dev            # http://127.0.0.1:5175
```

默认代理 `http://127.0.0.1:10000`，可用 `VITE_API_PROXY` 覆盖。

网络 ruleset、默认人数和演示参数集中在 `src/lib/config.ts`，可通过 `.env` 覆盖；
组件里不再散落 `werewolf` / `?demo=1` 字符串。

## 演示入口

- Landing 的「演示模式」按钮：自动游客登录 + 建 12 人房
- 可选 URL 参数（默认 `demo=1`，可通过 `.env` 的 `VITE_DEMO_FLAG` / `VITE_DEMO_VALUE` 调整）
- Landing 页可进入匹配队列；演示模式会自动补齐其余席位
- 角色卡片使用本地 SVG 卡通立绘（`public/roles/`），右下角标注角色
- 顶部可打开“看广告领积分”Mock 播放器
- “模拟断线”按钮 2.5 秒后自动重连，验证 afterSeq 补发

## 后端依赖

- `POST /api/v1/auth/guest`
- `POST /api/v1/rooms` (`rule_set=werewolf`)
- `GET /api/v1/rooms/{id}/view|events|spectate`
- `GET /api/v1/rooms/{id}/ws?token=&after=`
- `/api/v1/matchmaking/{join,leave,status}`
- `POST /api/v1/rooms/{id}/agent/runs` (`scenario=commentary`)
- `GET /api/v1/ads/rewarded/config`
- `GET /api/v1/me/wallet`
- `POST /api/v1/ads/rewarded/mock-ssv`

所有座位身份与夜间情报都只使用当前 `PlayerView` 投影。
