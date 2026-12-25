# Killer 3.0 Player Web

专用于 `ruleset=killer3` 的玩家客户端，复古警匪档案室风格。

```bash
cd apps/killer3-web
npm install
npm run dev            # http://127.0.0.1:5182

# 或从仓库根目录一键启动后端 + 本客户端
./scripts/demo.sh killer3
```

- Landing 的「演示模式」按钮：自动游客登录 + 建 9 人房
- 匹配队列、观战只读、WS `afterSeq` 断线补发
- AI 实时解说「现场笔录」
- Mock「看广告领积分」播放器
- 座位是嫌疑人/警员档案卡，角色为本地 SVG 卡通头像

所有身份与夜间情报只使用当前 `PlayerView` 投影。规则集、人数和演示参数集中在
`src/lib/config.ts`，可通过 `.env` 覆盖。
