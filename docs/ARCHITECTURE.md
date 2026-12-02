# 多端架构

本文档定义 DEEIX Chat 的仓库结构、各端职责边界、共享代码规则与安全约束。新增客户端必须遵循本文档；与本文档冲突的实现视为架构违规。

## 1. 仓库结构

```text
DEEIX-Chat/
├── backend/                  Go 服务，唯一的业务真相（鉴权、授权、模型路由、文件、计费、审计）
├── apps/                     客户端应用，每个平台一个目录
│   ├── web/                  Next.js 静态导出（现有）
│   └── mobile/               Expo / React Native（规划中）
├── packages/
│   ├── api-contract/         后端 Swagger → TypeScript 类型，所有客户端的唯一 API 来源
│   └── core/                 平台无关的客户端逻辑：鉴权状态机、服务器地址解析、能力声明解析
├── deploy/                   Docker 部署：compose 方案、配置模板、可选服务；可整体拷到服务器
├── scripts/sync-version.mjs  根目录 VERSION 驱动所有包与 Go 版本号
├── docs/
├── Dockerfile                应用镜像（唯一留在根目录的部署文件，构建上下文是仓库根）
└── .github/workflows/
```

依赖方向只允许向下：

```text
apps/*  →  packages/core  →  packages/api-contract  →  backend/docs/swagger.json
```

- `apps/*` 之间不得互相 import。
- `packages/core` 不得 import 任何 `apps/*`。
- `packages/api-contract` 只包含生成产物，不得手写逻辑。

## 2. 各端职责边界

逐功能支持情况见 [平台矩阵](./platform-matrix.md)。

| 端 | 定位 | 功能范围 | 不做什么 |
|---|---|---|---|
| Web (`apps/web`) | 完整产品 | 全部功能，包括 Admin | — |
| 移动（规划中） | 个人客户端 | 覆盖范围见平台矩阵 | 管理后台 |

## 3. 共享代码规则

### `packages/core`

- **可在 Node 里单测。** `pnpm --filter @deeix/core test` 使用 Node 内置 test runner，不需要浏览器或设备。
- **按需增长。** 只在第二个客户端真的需要时才把逻辑从 `apps/web` 抽进来，不预建空目录。
  - 例外：`ui-block`（交互式组件引擎：宽容 JSON 解析、表达式、模板与状态求值）目前只有 Web 使用，仍放在 core。它是纯逻辑，且与后端提示词共享契约（函数表、原语与示例须与 `backend/internal/application/uicomponent` 的提示词一致）；渲染（React 组件）留在 `apps/web/shared/components/markdown/ui-blocks`。

### UI 不共享，逻辑必须共享

- Web 用 React DOM，移动端用 React Native，两者 UI 层完全独立。
- 鉴权、token 续期、服务器发现、流式响应（NDJSON）解析、消息 reducer 这类逻辑一旦有第二个客户端需要，只允许存在于 `packages/core`。当前鉴权状态机、服务器地址与能力解析已在 core；流解析与消息 reducer 仍在 `apps/web`，移动端立项时抽取。

## 4. 客户端与服务端的契约

所有客户端都是"连接用户自己部署的服务器"，因此：

- 浏览器会话通过 HttpOnly Cookie 续期。无 Origin 且带有 `X-Client-Platform: mobile` 的原生客户端通过请求体续期，两者共用令牌轮换和吊销逻辑。
- **协议版本协商。** 后端暴露 `serverVersion` 与客户端协议版本；客户端启动时协商，不兼容则明确提示，而不是让功能随机失效。
- **功能显隐来自服务器声明。** 部署形态差异来自能力声明：客户端启动时读取 `GET /api/v1/capabilities`（失败则视为全部可用），组件通过 `useFeature` / `<FeatureGate>`、页面通过 `useSectionGuard` 决定显示什么；管理员运行时开关（如处理步骤显示）通过 `useFeaturePolicy` 读取。

### 服务器能力声明（capabilities）


**端点** `GET /api/v1/capabilities`，公开、`Cache-Control: public, max-age=300`，响应 `data.features` 是扁平布尔对象：

| 键 | 含义  | 关闭时受影响的路由 |
|---|---|---|
| `multiUser` | 多个账号：账号管理、权限组 | `/admin/users*`、`/admin/user-auth-events`、`/admin/permission-groups*`、`/admin/models/:id/permission-groups` |
| `registration` | 自行注册 | `/auth/register/*` |
| `identityProviders` | 第三方登录与身份绑定 | `/auth/providers*`（公开与管理）、`/me/identities*` |
| `accountSecurity` | 密码、邮箱、两步验证、会话、注销 | `/auth/password/*`、`/auth/2fa/*`、`/me/2fa*`、`/me/email/*`、`/me/delete/*`、`DELETE /me`、`/auth/sessions*`、`/auth/logout-all` |
| `announcements` | 系统公告 | `/admin/announcements*`、`/announcements/:id/*`；**例外**：`GET /announcements` 返回空列表（老客户端轮询它） |
| `billingGating` | 计费规则可以拒绝请求 | `/billing/plans*`、`/billing/redemption*`、`/billing/payments/*`、`/billing/subscriptions`、`/admin/billing/accounts/*/balance`、`/admin/payment-orders`、`/admin/redemptions`；`billing.mode` 与 `billing.payment_providers` 两个设置项锁定 |
| `usageMetering` | 记录用量与费用 | —— |
| `contentModeration` | 内容审核 | `/admin/content-moderation*` |
| `sharing` | 对话公开分享 | `/conversations/:id/share*`、`/conversations/shares/revoke`、`/shared-conversations/*` |

服务器模式全部为 `true`；"当前是否配置了 X"由各功能自己的端点回答，不进能力位。

能力键由 `config.Config.Capabilities()` 统一维护。

**后端执法**：`middleware.FeatureGate.Require(<键>)` 挂在路由组上（不逐条挂），能力关闭时整组返回 `404` `feature.disabled`，`details.feature` 为键名；设置项被锁定时另带 `details.keys`。用 404 而不是 403：语义是"这台服务器没有这个功能"，对任何身份都一样。`Require` 对契约外的键名在注册时 panic。

**前端消费**：`packages/core` 的 `resolveCapabilities` 容错解析（缺失或非布尔的键一律视为 `true`）；`shared/capabilities` 的 `CapabilitiesProvider` 按服务器地址缓存一次，收到 `feature.disabled` 自动重拉；组件只通过 `useFeature` / `<FeatureGate>` 读取；侧栏与路由守卫共用同一张 section 表（`isSectionAvailable` / `useSectionGuard`），被隐藏的页面 URL 直达时重定向。

**演进规则**：只增不删；新键的默认值必须是"与今天行为一致"的值（通常 `true`）；不表达"为什么"（不加 `mode`、`edition`）；不表达"多少"（配额有自己的端点）。


## 5. 安全约束


1. **Access token 只存内存。** 现有 Web 端以 `Authorization: Bearer` 携带内存中的 access token，这一模型保持不变，任何端都不得把 access token 写入持久存储。
2. **Refresh token 的存放按端区分，读取路径互不回退。**
   - Web：HttpOnly cookie（现状），服务端管理生命周期。
   - 移动：`SecureStore` / Keystore。
   - `X-Client-Platform` 声明为原生客户端时，后端**只**从请求体读 refresh token，且**只**经响应体下发；浏览器路径**只**认 cookie。刻意不做交叉回退，避免两种投递方式混用导致凭据状态不一致。
   - 轮换写回由持有 token 的一方完成，浏览器由服务端通过 Set-Cookie 更新。`packages/core` 的 `AuthHost.refreshSession` 只拿到 `{accessToken, sessionID}`。
3. **续期与登出的顺序只有一份。** 401 判定、并发续期去重、续期失败后的清理顺序都在 `packages/core` 的状态机里实现，各端只注入存储与网络。
4. **深链接必须校验。** 自定义 scheme 回调携带的 state/nonce 必须与发起时匹配，防止回调劫持。
5. **刷新令牌重用检测。** 轮换后旧 token 保留 15s 宽限期（`refreshTokenPreviousHashGrace`），用于容忍丢失的轮换响应。**宽限期外再次出现已轮换的 token 视为泄露，整个会话立即吊销**（OAuth 2.1 §4.3.1），`revoke_reason = refresh_token_reuse`，并记录 `refresh_token_reuse_detected` 审计事件。这保证攻击者即使在宽限期内截获并使用了旧 token，也无法在受害者下一次刷新后继续持有会话。仓储层的吊销在事务内提交、事务外报告，避免被回滚。
6. **第三方登录只有一条流程：服务器回调。** 登录、注册、账号身份绑定在所有端都走授权桥：客户端 `POST /authorize`（绑定为 `/me/identities/providers/:slug/authorize`，需登录态）取得身份源授权 URL → 身份源回调 `<PUBLIC_API_BASE_URL>/api/v1/auth/providers/:slug/callback` → 服务器用自己的 PKCE 换取身份源令牌并拉取资料 → 把一次性 grant 重定向回客户端 → 客户端用自己的 PKCE verifier `POST /exchange`。身份源的 code 与 client secret 不经过浏览器；绑定的 grant 记录发起用户，只能由同一用户兑换。没有“前端回调”降级路径：`PUBLIC_API_BASE_URL` 未配置时第三方登录整体不可用，管理后台给出提示。

## 6. 版本与发布

- `node scripts/sync-version.mjs --check` 在 `predev` / `prebuild` 与 CI 中执行，版本不同步即失败。
- GitHub Actions 构建并发布 GHCR 镜像。
- Docker 镜像内静态产物路径固定为 `/app/frontend/out`，与 `FRONTEND_DIST_DIR` 及现有部署配置兼容；仓库内构建路径为 `apps/web/out`。
