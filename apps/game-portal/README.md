# Game Portal

卡通风格的玩家端总入口，进入狼人杀或杀手 3.0。

```bash
cd apps/game-portal
npm install
npm run dev            # http://127.0.0.1:5180

# 一键启动总入口 + 两个客户端 + 后端
./scripts/demo.sh portal
```

- `VITE_WEREWOLF_URL`：狼人杀客户端地址
- `VITE_KILLER3_URL`：杀手 3.0 客户端地址
- 每张卡片都有「进入牌桌」和「一键演示」
