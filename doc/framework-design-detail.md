# Framework 详细开发计划（v0）

## 1. 总体原则

目标：在不引入 IoC 框架的前提下，采用“启动期初始化资源、运行期直接复用”的方式，减少每次请求的资源准备开销。

结论：可以做，而且很适合当前阶段。但需要明确区分两类上下文：

- 应用级上下文（全局共享，进程生命周期）
- 请求级上下文（每次请求独立）

## 2. 上下文分层设计

### 2.1 应用级上下文（AppContext）

`AppContext` 由 `main` 在启动时构建并注入到各层（handler/service/repository）。

建议包含：

- `BaseCtx`：进程级 `context.Context`（用于优雅退出、后台任务控制）
- `Config`：全局配置对象（环境变量解析结果）
- `DB`：PostgreSQL 连接池（`*sql.DB` 或 `*gorm.DB`）
- `Redis`：Redis 客户端（如 `*redis.Client`）
- `Logger`：统一日志对象（后续可替换为 zap/slog）
- `NowFn`（可选）：时间函数注入，方便测试

说明：这些资源都适合“用空间换时间”，在启动时初始化一次，失败就 fail fast。

### 2.2 请求级上下文（RequestContext）

请求级数据不进入全局 `AppContext`，由中间件在每个请求中设置。

建议包含：

- `uid`（登录用户 ID）
- `request_id`
- trace/span 信息（后续接可观测性时扩展）

结论：`uid` 不应放进全局大 context；应放在 `gin.Context` 或从 `r.Context()` 派生的 request context 中。

## 3. Handler 封装方式

建议使用依赖注入式 Handler：

- 定义 `type Handler struct { app *AppContext }`
- 提供 `func NewHandler(app *AppContext) *Handler`
- 路由注册阶段把 `Handler` 实例挂载到路由

这样可以做到：

- 所有 handler 共享启动期初始化资源
- 依赖显式，代码可测
- 不需要 IoC 容器也能清晰组织依赖

## 4. main 进程启动顺序（建议）

1. 读取并校验配置（Config）
2. 初始化日志（Logger）
3. 初始化 PostgreSQL 连接并 ping
4. 初始化 Redis 连接并 ping
5. 创建 `BaseCtx`（支持 signal cancel）
6. 组装 `AppContext`
7. 构建 Router、Middleware、Handler
8. 启动 HTTP Server
9. 监听退出信号，执行优雅关停（HTTP shutdown + DB/Redis close）

## 5. 当前阶段可接受的取舍

- 先不引入 IoC：可接受
- 先用手工注入依赖：推荐
- 先集中在 `main` 做资源装配：可接受

后续复杂度上来后再演进：

- `bootstrap`/`wire` 分层
- 按模块拆分 provider
- 引入配置热更新或更细粒度生命周期管理

## 6. 立即落地任务（下一步）

1. 在 `framework/internal` 新增 `appctx`（或 `bootstrap`）包定义 `AppContext`
2. 在 `config` 增加 PG/Redis 配置项
3. 在 `main` 中接入 PG/Redis 初始化和健康检查
4. 增加鉴权中间件：把 `uid` 写入请求上下文
5. 提供读取 `uid` 的 helper，供 handler/service 使用

## 7. 中间件与基础组件选型（当前结论）

- PostgreSQL：`sqlx` + `pgx/v5/stdlib`
- Redis：`github.com/redis/go-redis/v9`
- Kafka：`github.com/segmentio/kafka-go`

消息队列抽象策略：

- 在 `internal/mq` 定义业务语义接口 `Publisher`
- 在 `pkg/mq/kafka` 实现 Kafka 适配
- 后续上阿里云 RocketMQ 时，新增 `pkg/mq/rocketmq` 适配，不改业务层调用

## 8. 模块依赖最小化原则（新增）

为降低耦合与后续替换成本，框架按“能力下沉、编排上浮”的原则组织依赖：

- `pkg/*` 负责复杂基础能力实现（如 PG/Redis/Kafka 客户端细节）
- `internal/bootstrap` 只做初始化编排，不承载底层实现细节
- `main` 负责启动时参数收集与生命周期管理（如 CPU core 数、signal、shutdown）

实践示例（PostgreSQL）：

- 由 `main` 获取 CPU core 数并放入 `AppContext`
- `bootstrap.InitPostgres` 只转发配置参数，不再持有或构造底层复杂配置结构体
- `pkg/db/postgres.Open(...)` 接收显式参数并完成连接池计算（按核数缩放）

收益：

- 减少 `bootstrap` 与 `pkg` 的结构体级双向耦合
- 降低模块间隐式依赖，参数边界清晰
- 后续替换实现（如连接池策略、驱动版本）时对上层影响更小

## 9. 标识符与 UUID 选型（已定）

对外暴露、跨系统、跨语言需要稳定标识时，**统一使用 UUID v7**（RFC 9562），而不是随机无序的 v4。

采用 v7 的主要理由：

- **标准化**：有明确规范；社区与运行时对「未来标准库支持」的预期更清晰（当前 Go 标准库仍无独立 `uuid` 包，以本仓库工具链为准）。
- **去中心化生成**：无需集中发号服务即可生成全局唯一 ID。
- **大致按时间有序**：相比传统随机 UUID，对 B-tree 索引更友好（仍非严格单调，高并发下会有同一毫秒内的乱序，但总体优于纯随机）。
- **跨语言通用**：各语言生态普遍可按同一规范实现与互通。

### 9.1 Go 中的实现约定

- **依赖**：`github.com/gofrs/uuid/v5`（本仓库 `go.mod` 已引入）。
- **生成**：在写入数据库或返回给客户端前，使用 `uuid.NewV7()`（需处理返回的 `error`，生产代码禁止静默忽略）。
- **封装**：业务代码可优先调用 `github.com/brick/gin-ai-starter/framework/pkg/uuidv7` 的 `New()`，避免各处散落第三方 import。

示例（直接依赖库）：

```go
import "github.com/gofrs/uuid/v5"

id, err := uuid.NewV7()
if err != nil {
    return err
}
_ = id.String() // 标准 8-4-4-4-12 字符串形式
```

### 9.2 与数据库列的配合

- PostgreSQL 列类型使用 **`UUID`** 存储上述值即可。
- 若表上同时存在内部自增主键（如 `BIGSERIAL`）与对外 `uuid`：**对外 API、日志、事件载荷优先使用 `uuid`（v7）**；`id` 仅作库内关联与 join 优化。
- **注意**：数据库函数 `gen_random_uuid()` 生成的是**随机 UUID（语义上接近 v4）**，与「全链路 v7」策略不一致。若某表已采用本节的 v7 约定，应在应用层生成并写入 `uuid` 列，或迁移中去掉该列上的 `DEFAULT gen_random_uuid()`，避免混用两种来源。

本仓库后续新增需要「对外 UUID」的表与接口，均按本节执行。

## 10. 用户账户状态与安全会话（已定方向）

本节记录与用户注册/登录及后台管控相关的**已定产品与安全约束**，作为实现与评审依据。细节（如 JWT 过期时间、refresh 具体载体）可在不违背本节原则的前提下用配置与后续小节补全。

### 10.1 账户状态（`users.status`）

- **存储类型**：`SMALLINT`，与迁移中 `COMMENT ON COLUMN users.status` 一致；应用层以常量枚举维护含义，**不在库内使用 PostgreSQL ENUM 类型**（避免类型变更运维成本）。
- **取值（当前）**：`1` = active（正常）；`2` = banned（封禁）。扩展新状态须**迁移 + 代码常量**同步，禁止魔法数散落。
- **封禁效果（范围）**：用户**不可登录**；所有**需要鉴权**的接口一律拒绝。不要求禁止同一邮箱再次注册（与「仅封禁账号」语义一致）。
- **生效速度**：须在**鉴权链路**中校验当前账户状态（可直接读 PostgreSQL，或读 Redis 等缓存镜像以换延迟；缓存须定义失效/更新策略，避免封禁后长时间仍放行）。
- **解封**：与封禁对称，将 `status` 恢复为 active 即可；**不做**单独审计表或「谁/何时/因何封禁」字段（实现从简；若合规要求变化，再单独立项）。
- **后台操作者**：封禁/解封由**独立后台系统、独立账号**触发；用户侧 API 通过**与用户 JWT 分离**的鉴权方式接受后台调用（如服务间密钥、独立 JWT 签发方、mTLS 等），**不**将管理员混入普通 `users` 表用角色区分。

### 10.2 登录凭证形态：access + refresh（方案 B）

- **结论**：采用 **短生命周期 access token + 较长生命周期 refresh token**，以缩小 access 泄露后的可用窗口，并便于在服务端做撤销、轮换与会话控制。
- **相对「仅 access JWT」**：纯无状态长 access 要么泄露窗口大，要么过期极短导致体验差；在「安全优先」目标下，**B 更合适**，前提是 refresh 的存储、传输、轮换与吊销实现到位（否则不如短 access + 严格传输与最小暴露面）。

### 10.3 全局单一「有效 access」代（服务端承认的会话代数）

- **目标**：同一用户账号在任意时刻，服务端**只承认一代** access（新登录或刷新策略导致的「换代」后，此前签发的 access 一律视为无效，即使尚未到 JWT `exp`）。
- **实现要点**：**不能**仅靠无状态 JWT 自证；须在服务端维护**可变绑定信息**，并在**每次**校验 access 时核对，例如：
  - **用户级 `token_version`（或 `session_id`）**：持久化列 **`users.token_version`**（**`framework/migrations/0002_users_token_version.*`**，自 **1** 起单调递增）；写入 JWT 自定义 claim；登录/刷新/踢线时递增；中间件校验签名后比对 claim 与库中的当前值；或
  - **每用户单槽 `jti`**：服务端仅保留当前合法 `jti`，新会话覆盖旧槽，校验时比对。
- **产品含义**：默认等价于**全局单会话**（新登录会使其它端 access 立即失效），除非后续扩展为「每设备一条 session」（需单独设计与数据模型）。
- **性能与折中**：每请求至少一次 Redis/DB（或合并读）。可与 **10.1** 中的 `status` 校验**合并为单次读取或单次 pipeline**，避免鉴权链路上多次往返。

### 10.4 实现时与文档其它章节的衔接

- **对外主体标识**：JWT `sub`（及日志、对外 API）优先使用用户的 **UUID v7 字符串**，与第 9 节一致；内部 `BIGSERIAL` 仅用于库内关联。
- **请求上下文**：鉴权中间件在验证 JWT 与会话代数、账户状态通过后，将解析得到的用户标识写入 `gin.Context` / `request.Context`（与第 2.2 节「请求级上下文」一致），供 handler/service 使用。
- **待后续单独定稿的项**（不改变本节已定原则）：refresh token 的**客户端载体**（如 Web 的 httpOnly Secure Cookie vs 移动端安全存储）、access/refresh 的**具体 TTL 数值**、密钥轮换等，在专用配置与安全清单中写死并评审。**注册验证成功后的首签响应**已定为「同响应携带双 token」，第一版 **`data` 内 JSON 字段**见 **11.9.8**；**refresh 轮换与重用检测**首版已定见 **11.9.15**；Cookie 化等演进仍属本节「待单独定稿」范围。

## 11. 注册与邮箱验证（安全策略，已定）

本节与第 10 节衔接：描述**注册链路**上已对齐的安全与产品约束。**主流程已定**：用户**一步**提交**规范化邮箱 + 密码** → 将 **`password_hash`** 与**邮箱验证码 OTP** 的哈希写入 **Redis**（带 **TTL**，见 **11.7**）→ 用户在前端输入**邮件中的验证码** → **`INSERT users`** 成功后 **删除对应 Redis key**（详见 **11.7**、**11.8**）。**不再使用** PostgreSQL `registration_pending` 表。具体数值以配置为准，上线前结合监控与邮件服务商配额再调参。

### 11.1 防枚举（对外响应）

- **原则**：邮箱已注册与「新用户进入验证流程」在**可区分维度上尽量一致**（HTTP 状态、JSON 结构、对外文案），避免攻击者用响应判断某邮箱是否已在库中。注册与验证路径上稳定 **`code` / 文案 key** 见 **11.9.6**。

### 11.2 注册耗时侧信道（与防枚举配套，已定）

- **原则**：**`POST /api/v1/register`**（一步提交规范化**邮箱 + 密码**）在各业务分支下（含「邮箱已在 `users`」或「Redis 中已有在途注册」等仍与「进入待发验证邮件流程」**对外不可区分**的情形），须**拉齐服务端耗时**，使攻击者难以用**响应时间**可靠推断该邮箱是否已在库。
- **实现方向**：对存在「早返回」风险的分支，仍执行与真实登记**同 bcrypt cost** 的哈希计算（如对**丢弃用**随机或占位口令执行与登记用户密码**相同参数**的 **bcrypt**），避免「仅将写入 Redis 的分支才走慢哈希」带来的时间差；若改为经评审的**统一延迟**方案，须证明与 bcrypt 路径在统计上不可区分或满足同等威胁模型。**本仓库第一版已定采用 bcrypt 拉齐路径，见 11.9.4。**
- **运维与滥用面**：拉齐耗时增加 CPU；须与 **11.4 限流**、容量规划及过载策略一并评审，避免该路径被单独用作 CPU 耗尽型攻击（滥用面仍主要由限流与本节共同约束）；Redis 在途 key 的体量由 **TTL** 与注册量共同约束，须监控异常暴涨。

### 11.3 邮箱验证与登录

- **原则**：用户提交注册后，**仅进入「待邮箱验证」流程**；**须验证邮箱并成功完成 `INSERT users`** 之后，才在 **`users` 表**形成可长期关联的账号主体（见 **11.7**）。在**邮箱未验证、未完成落库之前**不签发完整 **access + refresh**（见第 10.2 节）。**验证成功并在同一 HTTP 响应内签发登录态**的约定见 **11.9.8**。未验证态的权限边界在实现与产品文案中单独立项，须避免「未验证却等同已验证」的越权。

### 11.4 限流（多维度 + NAT 下的 IP 策略）

已评审采纳以下策略（**宽 IP、严邮箱、分路由**）：

- **`POST /api/v1/register`（提交注册）**：对 **客户端 IP** 与 **规范化后的邮箱** **分别计数**，**任一维度超限即返回 429**（Redis 集中存储，多副本一致）。不在此用「过严的每 IP 注册次数」代表「每人一个账号」——IP 桶的目标是**挡明显自动化与洪峰**，而非在 NAT 场景下绑定唯一自然人。
- **`POST /api/v1/register/verify`**、**`POST /api/v1/auth/login`**、**`POST /api/v1/auth/refresh`**、**`POST /api/v1/auth/logout`**：首版须**分路由、分桶**限流（维度与阈值见 **`RL_*`** / **11.9.5**），避免与注册提交混用同一计数器导致误限或绕过。
- **「重发验证邮件」类接口**：以 **每邮箱冷却 + 每日上限** 为主（防滥用与**邮件轰炸他人**）；**IP 为辅**，防换邮箱绕过。
- **若存在「注册前票据」接口**（如 `GET` 获取短期 `ticket` 再 `POST` 注册）：对该 **GET** 同样做 **IP 限流**，避免脚本刷票。
- **NAT 与误伤**：接受「公司/校园/运营商出口」共享 IP 带来的误伤可能；通过 **偏宽的 IP 阈值**（短窗口内较高配额、长窗口总量封顶）、**429 + `Retry-After`**、以及与 **邮箱维度 / 邮箱验证** 组合，把误伤控制在可接受范围；用监控与客服反馈迭代阈值。
- **客户端 IP 获取**：经反向代理时，仅从**可信边界**解析 `X-Forwarded-For` / `Forwarded` 等头；禁止盲信客户端任意伪造的头；与运维约定「最外层」取链上哪一跳作为限流与审计用的客户端 IP。**实现约定（含无 `X-Forwarded-For` 时的回退）见 11.9.1。**
- **配置**：窗口长度、各桶上限等由环境变量控制，见 `framework/.env.example` 中以 **RL_** 为前缀的项；进程内由 **`config.Load()`**（失败则返回 **`error`**，无代码内默认值）读入 **`Config.RateLimit`**；实现时统一引用此处，避免魔法数散落。**限流挂载方式与 429 响应形态见 11.9.5。**

### 11.5 可选增强（未单独定稿为必选）

- **无感人机 / 风控**（如 Turnstile、hCaptcha、reCAPTCHA 等）：可作为**提高批量成本**的叠加层；与「老式看图验证码易被破解」不是同一概念。是否第一版接入、以及厂商选型，在不影响 11.1～11.7 的前提下单独评审。
- **注册前短期 `ticket`**：可选；用于「先 GET 再 POST」、提高无脑脚本成本，并可与后续 **Cookie + refresh** 场景下的 CSRF 策略衔接；**不替代**限流与邮箱验证。

### 11.6 注册密码策略（已定）

- **最小长度**：**12** 个字符（按 Unicode 码点计数，或以实现语言/库约定为准并在评审中写死，须与前端校验一致）。
- **复杂度**：在 **大写字母、小写字母、数字、符号** 四类中，须至少覆盖 **其中三类**（「符号」含标点及经产品允许的 Unicode 符号类；具体字符类定义在实现清单中枚举，避免仅 ASCII 导致国际化密码被误拒）。
- **最大长度**：设置**上限**以减轻 **bcrypt 计算与内存 DoS** 风险，并与 **bcrypt 仅使用前 72 字节** 的常见行为对齐——推荐以 **UTF-8 字节长度 ≤ 72** 作为硬上限（或等价：在规范化后截断/拒绝超长，须在错误提示上不泄露内部细节）；若采用更长上限，须在实现上明确与哈希库的字节语义及拒绝策略一致。
- **弱口令与常见密码**：在 **11.5** 可选增强之外，仍建议维护**小体量内置弱口令表**或后续接入 **HIBP 等离线/在线校验**；与「三类字符」规则叠加，不满足则拒绝注册（错误文案须**泛化**，避免与防枚举响应形成可区分指纹）。**第一版范围见 11.9.7。**
- **演进**：若后续改为 **zxcvbn 等强度分**替代「三类字符」规则，须在威胁建模上不弱于本节意图，并单独立项评审。

### 11.7 用户落库时机（已定）

- **原则**：**仅在邮箱验证成功之后**，才将账号写入 **`users`** 表。注册请求到达后，**在途状态**存于 **Redis**（下文称 **pending**，非 PG 表），**不**在验证完成前插入 `users`。
- **动机**：正式用户表（`users`）中尽量不保留「从未完成验证」的长期孤儿行；与 **11.3**「验证后再具备正式账号语义」一致。注意：该选择与「防枚举 / 拉齐耗时」**正交**，仍须在 Redis pending 与验证链路上实现 **11.1、11.2、11.4** 等约束。
- **实现要点（须在代码中落实）**：
  - **Redis key**：使用配置项 **`REGISTRATION_PENDING_REDIS_KEY_PREFIX`**（进程内 **`Config.Registration.PendingRedisKeyPrefix`**，默认 `reg:pending:v1:`）为前缀，后缀建议为**规范化邮箱的 SHA256 十六进制**（或其它稳定、可复现、避免在监控里裸曝邮箱的编码），使「一邮箱一条在途」与 O(1) 访问成立。同一邮箱重复注册时用 **`SET` + `EX`/`EXPIRE`**（或 **`HSET` + `EXPIRE`**）整体覆盖旧值并重算 TTL。
  - **Redis 值结构**：推荐使用 **Hash** 字段至少包含 **`password_hash`**、**`verification_code_hash`**（OTP **HMAC 摘要**，算法与输入绑定见 **11.9.23**；**明文码**仅存在于邮件与用户输入，禁止落日志）、可选 **`attempts`**（验证码错误次数，防爆破）。**过期**：对整 key 设置 **`TTL = Config.Registration.PendingVerificationTTLSec`**（环境变量 **`REGISTRATION_PENDING_VERIFICATION_TTL_SEC`**，默认 **300** 秒，合法范围建议 **30 秒～7 天**）。每次**重发 OTP**须**换新码**并**重置 TTL**。
  - **邮箱验证码（OTP）**：格式见 **11.9.3**；邮件正文发送**短时一次性验证码**；验证接口对用户提交的码做**常数时间比较**（或哈希比对）；须配合 **11.4** 对「提交验证码」接口限流，并配合 Hash 内 **`attempts`** 或独立计数 key 限制**连续错误次数**（策略写进实现清单）。
  - **验证成功路径**：**`POST /api/v1/register/verify`** 在 OTP 与 pending 校验通过后，**PostgreSQL 与 Redis 的不可逆顺序**见 **11.9.24**（**禁止**在 **`COMMIT` 之前 `DEL` pending**；**`COMMIT` 失败则不得签发 JWT、不得改 `refresh:cur`**）。
  - **清理与运维**：**主要靠 Redis TTL** 自动淘汰过期 pending，**不需要** PostgreSQL 式「按过期时间扫表删除」。须知晓：**Redis 进程重启**（未配置持久化或数据未恢复）会丢失 TTL 未耗尽的在途注册，产品上表现为需重新注册；若不能接受，可改回 PG pending 或启用 Redis 持久化策略并由运维评审。
  - **防枚举与文案**：对外仍遵守 **11.1**；「Redis 已有在途」与「新建在途」的响应形态须一并纳入不可区分设计（若产品接受弱区分，须单独立项并评估风险）。

### 11.8 注册与邮箱验证流程图（已定方案总览）

下图对应 **11.7**：**验证成功后才写入 `users`**；在途数据在 **Redis**（pending key + TTL），**不**使用 PostgreSQL pending 表。图中省略可选的 **11.5**「先 GET `ticket` 再 POST」、无感人机等增强，实现时可在「提交注册」前插入同源步骤。

```mermaid
flowchart TD
  A["用户提交注册 邮箱+密码"] --> B{"限流通过 RL_*"}
  B -->|否| B429["返回 429 可带 Retry-After"]
  B -->|是| C["校验密码策略 11.6"]
  C -->|不合规| CE["返回 400 泛化错误体"]
  C -->|合规| D["防枚举响应形态 + 拉齐耗时 11.1 / 11.2"]
  D --> E["SET Redis pending Hash EX TTL 含 password_hash 与 verification_code_hash"]
  E --> F["发送含 OTP 的验证邮件"]
  F --> G["HTTP 响应与新建待发信场景对外一致"]
  G --> H["用户查看邮件获取验证码"]
  H --> I["POST 提交邮箱 + OTP 限流与错误次数策略"]
  I --> J{"OTP 正确且 key 未过期"}
  J -->|否| JF["泛化错误 不泄露枚举"]
  J -->|是| K["PG 事务 INSERT users 含 uuid v7 等 COMMIT 后 DEL Redis key"]
  K --> L["账号就绪 进入登录与 access refresh 流程 第 10 节"]
```

**对照（未采用、仅便于讨论对齐）**：若产品改为「**先只提交邮箱** → 邮件 OTP → **再在页面设密码**」，则 Redis 中可不存 `password_hash`，仅存 OTP 相关字段；代价是多一步交互。当前文档以**一步提交邮箱+密码**为主方案，故 Redis pending **须含 `password_hash`**（见 11.7）。

### 11.9 注册与认证 HTTP 路径（首版，已定前缀）

对外统一挂在 **`/api/v1`** 下（与后续其它业务 API 同前缀，便于网关与版本管理）：

| 用途 | 方法 | 路径 |
|------|------|------|
| 一步提交规范化邮箱 + 密码，进入待发验证邮件流程 | `POST` | **`/api/v1/register`** |
| 提交邮箱 + OTP，校验通过后 `INSERT users` 并清理 Redis pending | `POST` | **`/api/v1/register/verify`** |
| 用 refresh JWT 轮换会话（**11.9.15**），返回新 **access + refresh** | `POST` | **`/api/v1/auth/refresh`** |
| 已验证用户邮箱 + 密码登录，签发 **access + refresh**（**11.9.16**） | `POST` | **`/api/v1/auth/login`** |
| 吊销当前会话（**11.9.19**） | `POST` | **`/api/v1/auth/logout`** |
| 重发 OTP（与 **11.4** 一致） | `POST` | **`/api/v1/register/resend`** — **首版不实现路由**；**`RL_RESEND_*`** 配置保留供后续开放该接口时使用。 |

请求/响应 JSON 字段名、成功时 `data` 形状及是否与「防枚举」分支完全一致，见 **11.9.14**；须遵守第 **12** 节错误体与 i18n 约定。

### 11.9.1 客户端 IP（反代、`X-Forwarded-For` 与回退）

- **策略（与 11.4 一致）**：进程部署在 **Ingress / 负载均衡之后**时，应用侧配置 **Gin `TrustedProxies`**（或等价），仅当直连对端落在可信列表内时才采信 **`X-Forwarded-For` / `X-Real-IP`** 等解析出的客户端 IP；**禁止**对不可信来源盲信客户端可伪造的转发头（参见 Gin 文档 `SetTrustedProxies` / `ClientIP` 语义）。
- **当不存在 `X-Forwarded-For`（及同类头）时**：客户端 IP **回退为 `RemoteAddr` 的对端地址**（本地直连、或未写转发头的环境常见）；**不会**因此导致未定义行为或崩溃。
- **生产运维约定**：**最外层入口须为应用写入真实客户端 IP**（通常经 `X-Forwarded-For` 或云平台等价字段）。若生产路径上长期缺失该头，则 `RemoteAddr` 多为**内网上一跳**，多用户会落入**同一 IP 限流桶**，与「宽 IP、严邮箱」及审计意图不符，应通过 Ingress / Gateway 配置纠正，而非在应用内盲信任意 `X-Forwarded-For`。

### 11.9.2 邮件出站与环境（第一版已定）

- **范围**：第一版（实现与联调阶段）以 **`APP_ENV=dev`（或等价「仅日志发信」配置）** 为主：`internal/email.Sender` 对注册 OTP **只打结构化日志、不真正投递**（与当前 `MailLogOnly` 行为一致），便于本地与 CI 跑通 **11.7 / 11.8** 全链路。
- **非 dev（staging / prod）**：在接入 **SMTP 或云厂商 HTTP API** 之前，**不**承诺真实投递；当前代码路径下非 dev 发信会返回 **`email.ErrNoTransport`**。产品上须二选一直至邮件打通：**不在公网暴露注册接口**，或暴露时发信失败须返回与 **11.1 防枚举** 一致的**泛化错误体**（不得因「未配置邮件」与正常分支形成可区分指纹）。
- **后续迭代**：真实出站以单独立项为准，在 `config` / `.env.example` 增加 **`MAIL_*`**（或供应商专用变量）并实现非 dev 的 `Sender`；未改前本节约定继续有效。

### 11.9.3 邮箱 OTP 格式（已定）

- **形态**：**6 位纯数字**，每位为 **`0`–`9`**；使用加密安全随机源生成（如 Go **`crypto/rand`**），在 **`000000`–`999999`** 范围内均匀采样（含前导零；展示与输入均为 6 字符）。
- **熵与配套**：单码空间为 **10^6**（一百万种组合），须与 **`REGISTRATION_PENDING_VERIFICATION_TTL_SEC`**、**11.4** 限流、以及 Redis Hash 内 **`attempts`**（或等价）**组合**使用，限制在线猜测次数；**禁止**仅靠加长 OTP 替代限流与过期。
- **存储与传输**：**明文 OTP 仅**出现在出站邮件与用户输入中；写入 Redis 的为 **`verification_code_hash`**（具体哈希算法在实现中选定，须抗离线暴力且比对为常数时间）；**禁止**将明文 OTP 写入应用日志。
- **用户输入**：可对用户字符串做**去空白**规范化；长度或字符非 6 位数字时的错误响应须与 **11.1** 防枚举策略一致（与「码错误」对外不可区分或按统一规则处理）。

### 11.9.4 注册接口 bcrypt 耗时拉齐（第一版已定）

- **目标**：落实 **11.2**：在 **`POST /api/v1/register`** 上，凡在通过 **11.4** 限流与 **11.6** 密码格式校验之后、返回与「新用户进入验证流程」**对外一致**的成功响应（或与之不可区分的统一形态）之前，各业务分支在 **bcrypt 调用次数与 cost** 上须一致，避免仅靠「是否写 Redis」区分耗时。
- **做法（已定）**：全进程使用**单一 cost 配置**（如环境变量 + `Config`，禁止分支间硬编码不同 cost）。在上述「防枚举统一」相关分支中，**每个分支恰好执行一次** **`bcrypt.GenerateFromPassword(..., cost)`**：
  - **将写入 Redis pending（真实在途登记）**的分支：对用户密码执行这一次 bcrypt，结果写入 **`password_hash`**。
  - **不写入 Redis、但与成功路径对外同形**的分支（如邮箱已在 `users`、在途 key 被覆盖等仍须与「新发验证邮件」不可区分的情形）：对**加密安全的随机丢弃口令**（长度落在 **11.6** 允许范围内即可）执行这一次 bcrypt，**结果丢弃**，不落库、不写 Redis。
- **禁止**：某分支 0 次 bcrypt、另分支 1 次；或同一「统一形态」族内出现不同 cost。若未来某分支合法需要第二次慢哈希，其它分支须增加**同 cost 的第二次 dummy bcrypt**，并在评审中写明。
- **滥用面**：拉齐增加 CPU；仍须依赖 **11.4** 限流与容量规划；监控 **`/api/v1/register` 延迟与 CPU**。

### 11.9.5 注册限流实现形态与 429（第一版已定）

- **落点**：对 **`POST /api/v1/register`**、**`POST /api/v1/register/verify`**、**`POST /api/v1/auth/login`**、**`POST /api/v1/auth/refresh`**、**`POST /api/v1/auth/logout`** 采用 **Gin 中间件**，在业务 handler 之前完成 Redis 计数与拒绝判断；**`/api/v1/register/resend`** 首版不挂载，故中间件**不**覆盖该路径。**`auth/*`** 须各自使用**与注册不同的限流键维度**（**`RL_AUTH_LOGIN_*`**、**`RL_AUTH_REFRESH_*`**、**`RL_AUTH_LOGOUT_*`**，实现 PR 写入 **`Config.RateLimit`** 与 **`.env.example`**），避免与 **`RL_REGISTER_*`** 混桶导致误伤或绕过。
- **HTTP 429**：触限时状态码为 **429**，且响应须设置 **`Retry-After`** 头，值为**非负整数秒**（建议与当前窗口剩余或冷却剩余对齐，具体算法在实现与评审中写死）。
- **JSON 体**：须符合第 **12** 节约定：使用 **`i18n.JSONError`**（或等价封装）。稳定 **`code`**：**`rate_limited`**；本地化 **`message`** 使用 Bundle key **`error.rate_limited`**（`en` / `zh` 同时维护、语义等价）。

### 11.9.6 注册、验证与认证接口稳定错误 `code`（第一版已定）

与 **11.1** 防枚举及 **12** 节 JSON 形状配套，下列 **`code`** 为机器稳定值，须与 **`internal/i18n`** 中 **`Msg*` / `error.*` 文案 key** 成对维护（`en` / `zh` 语义等价）。

| 场景 | HTTP | `code` | `message` Bundle key |
|------|------|--------|-------------------------|
| 限流 | 429 | `rate_limited` | `error.rate_limited` |
| 请求体 **JSON** 无法解析、或违反基本契约（缺字段等） | 400 | `invalid_request` | `error.invalid_request` |
| 密码不符合 **11.6**（不区分具体哪条规则，对外泛化） | 400 | `invalid_password` | `error.invalid_password` |
| 邮箱格式非法（规范化后仍无效） | 400 | `invalid_email` | `error.invalid_email` |
| **`POST /api/v1/register/verify`**：OTP 错误、已过期、无 pending 等须防枚举时 | 400 | `verification_failed` | `error.verification_failed` |
| 注册成功及与「已进入验证流程」**对外不可区分**的成功分支 | 200 | （无 `error` 字段） | 成功体仅用 **`data`**，形状在 OpenAPI / 评审中写死，与 **12** 节一致 |
| **`POST /api/v1/register/verify` 成功**（事务已提交、`users` 行已存在） | 200 | （无 `error` 字段） | **`data`** 内除用户标识外须含 **access + refresh** 及元数据，见 **11.9.8** 与第 **10** 节 |
| **Refresh 轮换**：`jti` 与 Redis 当前槽不一致、或检出重用（见 **11.9.15**） | 401 | `session_revoked` | `error.session_revoked` |
| **`POST /api/v1/auth/login`**：邮箱或密码错误、或用户不存在（须**防枚举**，对外同形） | 401 | `invalid_credentials` | `error.invalid_credentials` |
| **`POST /api/v1/auth/login`**：账户 **banned**（**10.1**，可区分于凭据错误） | 403 | `account_disabled` | `error.account_disabled` |
| **`auth/refresh`**、**`auth/logout`**：refresh JWT 无法解析、签名失败、`typ`≠`refresh`、过期等 | 401 | `invalid_token` | `error.invalid_token` |
| **受保护接口**（见 **11.9.22**）：缺失 **`Authorization`**、方案非 **`Bearer`**、或 **access 串为空** | 401 | `unauthenticated` | `error.unauthenticated` |
| **受保护接口**：已带 **`Bearer`**，但 access JWT 无法解析、签名失败、`typ`≠`access`、**`exp` 已过** | 401 | `invalid_token` | `error.invalid_token` |
| **受保护接口**：access JWT 合法但 **`tv`** 与 **`users.token_version`** 不一致 | 401 | `session_revoked` | `error.session_revoked` |

实现时优先引用 **`internal/i18n`** 已导出的 **`Code*`** / **`Msg*`** 常量，避免 handler 内硬编码字符串。

**说明**：**`missing_uid`**（`CodeMissingUID`）为 **`X-User-ID`** 过渡方案保留；**Bearer 落地后**，受保护路径缺鉴权须使用 **`unauthenticated`**，**`GET /api/v1/me`** 不得再依赖 **`missing_uid`**。

### 11.9.7 弱口令与常见密码（第一版已定）

- **范围**：第一版**仅**落实 **11.6** 中的**最小长度**、**三类字符复杂度**与**最大长度（UTF-8 字节上限）**校验；**不**实现内置弱口令表，**不**接入 **HIBP** 或其它在线泄露库校验。
- **演进**：弱口令表、HIBP k-匿名、**zxcvbn** 等作为后续独立迭代项，落地时仍须使用 **`invalid_password`**（或届时评审统一的 code）与 **11.1** 防枚举要求，不得因新增规则在错误形态上产生新指纹。

### 11.9.8 验证成功后的登录态（第一版已定）

- **产品选择（已定）**：**`POST /api/v1/register/verify`** 在校验 OTP 成功、**PostgreSQL 事务提交**且 Redis pending 清理策略执行完毕后，**同一 HTTP 200 响应**内向客户端返回 **access token + refresh token**（形态与第 **10.2** 节「方案 B」一致），使用户无需再调单独「注册后登录」接口即可完成首登。
- **与第 10 节衔接**：
  - **`sub`（及对外日志/API）**：使用 **`users.uuid`** 的 **UUID v7 字符串**（见 **10.4**、第 **9** 节）。
  - **全局单一会话代数（10.3）**：签发前须在服务端建立或更新**可变绑定**（**`users.token_version`**，见迁移 **`0002_users_token_version`**；或等价方案 Redis 单槽 **`jti`**）；**JWT 自定义 claim** 须携带与之对应的值，**鉴权中间件**在校验签名后**必须**比对库/缓存中的当前值；**新用户首签**时须在 **`INSERT users`** 同一事务内写入 **`token_version = 1`**（与列默认值一致，便于显式与评审），避免「无状态 JWT 单独自证」。
  - **账户状态（10.1）**：签发前须确认 **`users.status`** 为 active；封禁用户不得签发。
- **响应形状（第一版）**：成功体仍为 **`{"data":{...}}`**（第 **12** 节）。**`data` 至少包含**：`access_token`、`refresh_token`、`token_type`（如 **`Bearer`**）、`expires_in`（access 剩余秒）；可并列返回 `user`（如 `uuid`、`email`）供客户端展示。**第一版 refresh 与 access 一并放在 JSON `data` 内**（便于多端与集成测试）；若后续 Web 端改为 **httpOnly Cookie** 仅承载 refresh，须在专用迭代中修订本节并保留移动端/ API 兼容策略。
- **仍须在实现 PR 中写死并评审的项**（不改变本节已定原则，对应 **10.4**）：**JWT 算法**（如 HS256 与对称密钥环境变量）、**access / refresh 的 TTL** 数值；**refresh 轮换与重用检测**见 **11.9.15**（首版已定须实现）。未评审前不得在生产使用默认硬编码密钥。

### 11.9.9 对外 JSON 命名（第一版已定）

- **约定**：HTTP API 请求/响应体中的**业务字段**统一使用 **`snake_case`**（如 **`email`**、**`password`**、**`access_token`**、**`expires_in`**、**`token_type`**），与 **11.9.6**、**11.9.8** 已列字段一致；**禁止**在同一 API 中混用 **`camelCase`**，避免客户端与 OpenAPI 生成器分裂。

### 11.9.10 `POST /api/v1/register` 成功体 `data`（防枚举，第一版已定）

- **目标**：与 **11.1** 一致，凡对外表现为「已进入邮箱验证流程」的成功响应，**`data` 形状与字段集合固定**，不随「邮箱是否已在 `users`」「Redis 是否已有在途」等分支变化。
- **已定形状**：**`{"next":"verify_email"}`**（仅此字段即可；若后续需扩展，只可增加**所有成功分支均返回**的字段，且须评审防枚举影响）。

### 11.9.11 JWT 首版算法、claim 与配置项（第一版已定）

- **算法**：**HS256**（对称密钥）；密钥来自环境变量 **`JWT_SECRET`**；**`config.Load()` 或等价校验**须保证长度 **≥ 32**（字节或字符数以实现为准并在评审写死），生产**禁止**使用仓库示例明文。
- **TTL（秒）**：**`JWT_ACCESS_TTL_SEC`**、**`JWT_REFRESH_TTL_SEC`** 由环境变量读入进程配置，**不设代码内魔法默认值**；建议在 **`.env.example`** 中给出**仅作文档参考**的示例数（如 access **900**、refresh **604800**），真实默认值由运维按环境写入 `.env`。
- **Access JWT 自定义 claim（除标准 `sub` / `exp` / `iat` 外）**：
  - **`sub`**：**UUID v7 字符串**（与 **`users.uuid`** 一致）。
  - **`tv`**：**整数**，与 **`users.token_version`** 一致；鉴权中间件须比对。
  - **`typ`**：固定字符串 **`access`**，防止 refresh 被误用作 access。
  - **可选**：access 首版**可不**含 **`jti`**（会话轮换与重用以 refresh 槽位为准，见 **11.9.15**）。
- **Refresh JWT**：须含 **`sub`**、**`tv`**、**`typ`=`refresh`**、**`jti`**（每次签发的**唯一**字符串，建议 UUID/高熵 hex）、**`exp` 晚于 access**；**`jti` 与轮换、重用检测**见 **11.9.15**。

### 11.9.12 可信代理 CIDR（与 11.9.1 配套，第一版已定）

- **环境变量**：**`HTTP_TRUSTED_PROXY_CIDRS`**，为**逗号分隔**的 IPv4/IPv6 **CIDR** 列表（如 Kubernetes Node/Pod 网段、Ingress 反代出口）。解析结果用于配置 **Gin `SetTrustedProxies`**（或等价）。
- **空值语义**：变量**未设置或为空**时，**不信任**转发头取客户端 IP，**仅使用 `RemoteAddr`**（本地开发、或无反代环境）。生产有 Ingress 时**必须**配置为与实际反代一跳匹配的 CIDR，否则 **11.4** 按 IP 限流易失真。

### 11.9.13 `bcrypt` cost（第一版已定）

- **环境变量**：**`BCRYPT_COST`**，整型，合法范围与 **`golang.org/x/crypto/bcrypt`** 一致（常用 **4–31**；默认建议 **10**，与 Go **`bcrypt.DefaultCost`** 一致）。
- **加载策略**：由 **`config.Load()`** 读入；非法值 fail fast；**`11.9.4` 拉齐路径**须使用**同一配置值**。

### 11.9.14 注册与验证请求体（第一版已定）

与 **11.9.9** `snake_case` 一致：

| 路径 | 请求体 JSON（字段均为 string，密码与 OTP 语义由实现校验） |
|------|-------------------------------------------------------------|
| **`POST /api/v1/register`** | **`{"email":"...","password":"..."}`** |
| **`POST /api/v1/register/verify`** | **`{"email":"...","code":"..."}`**（**`code`** 为 **6** 位数字 OTP，可与 **11.9.3** 展示形式一致） |
| **`POST /api/v1/auth/refresh`** | **`{"refresh_token":"..."}`**（值为 **refresh JWT 字符串**；**禁止**放在 query 以免进日志与 Referer） |
| **`POST /api/v1/auth/login`** | **`{"email":"...","password":"..."}`**（邮箱须与注册相同的**规范化**规则） |
| **`POST /api/v1/auth/logout`** | **`{"refresh_token":"..."}`**（须为**当前** refresh JWT；见 **11.9.19**） |

### 11.9.15 Refresh 轮换与重用检测（第一版已定）

- **目标**：落实 **10.4** 与对齐结论「首版即做」：**每次签发的 refresh** 带唯一 **`jti`**；服务端维护「当前唯一合法 refresh **`jti`**」槽位，**轮换**时原子替换；**重用**已作废的 refresh 时吊销会话代数，防止窃取后重放。
- **Redis 槽位（推荐）**：键 **`refresh:cur:{sub}`**，值为**当前合法** refresh JWT 的 **`jti` claim**（字符串）；**TTL** 与 **`JWT_REFRESH_TTL_SEC`** 一致，每次成功签发或成功轮换 refresh 时 **`SET` 并刷新 TTL**；与 **`DEL` pending** 的先后见 **11.9.24**。
- **HTTP 路径（已定）**：**`POST /api/v1/auth/refresh`**（见 **11.9** 路径表）；**无需** access 头即可调用，请求体见 **11.9.14**。
- **校验顺序（首版须实现）**：① 校验请求内 **refresh JWT** 签名、`typ=refresh`、`exp`；② 读 **`users`** 比对 **`tv`** 与 **`sub`**；③ 读 Redis **`refresh:cur:{sub}`** 与 token 内 **`jti`** **字符串相等**。
- **成功轮换**：HTTP **200**，**`{"data":{...}}`** 形状与 **11.9.8** 一致（至少 **`access_token`**、**`refresh_token`**、**`token_type`**、**`expires_in`**）；签发**新** access + refresh（**新 `jti`**，**`tv` 不变**除非产品另定）；**原子**将 Redis 槽位更新为新 **`jti`**。
- **重用检测**：若签名与 **`tv`** 曾有效但 **Redis 槽位缺失或与 `jti` 不一致**（含旧 token 再次提交），视为 **reuse / 失窃重放风险**：执行 **`UPDATE users SET token_version = token_version + 1`**（或等效），**`DEL refresh:cur:{sub}`**，返回 **401** 及 **11.9.6** 表内 **`session_revoked`**（须 i18n）。**禁止**仅返回 200 而不处理代数。
- **首登**：**`POST /api/v1/register/verify`** 成功后的 **PG 提交、签发 JWT、`SET refresh:cur`、`DEL` pending** 全顺序见 **11.9.24**。

### 11.9.16 邮箱密码登录（`POST /api/v1/auth/login`，第一版已定）

- **用途**：已落库且邮箱已验证的用户，用**规范化邮箱 + 密码**换取 **access + refresh**；成功响应 **`data`** 形状与 **11.9.8** / **11.9.15** 一致（含 **`refresh:cur:{sub}`** 槽位写入）。
- **与第 10.3 节（全局单一会话）**：登录成功视为**新会话代数**：在签发 JWT 前执行 **`UPDATE users SET token_version = token_version + 1`**（或等价原子递增），使此前签发的 access 在中间件比对 **`tv`** 时立即失效；随后签发的新 token 中 **`tv`** 须与库中**新值**一致，并 **`SET refresh:cur:{sub}`** 为新 refresh 的 **`jti`**（覆盖旧槽）。
- **凭据错误防枚举**：**未知邮箱**、**密码错误**须返回**相同** HTTP **`401`**、**`code`=`invalid_credentials`**、**`message`** 见 **11.9.6**（**禁止**用「用户不存在」等可区分文案）；实现上建议对不存在用户仍执行**与真实用户相同 cost** 的 **bcrypt 比对路径**（对随机盐或固定 dummy 哈希做 **`CompareHashAndPassword`**），以缩小**耗时侧信道**（与 **11.2** 精神一致）。
- **封禁（10.1）**：若邮箱命中且 **`users.status`** 为 banned，返回 **403**、**`account_disabled`**（可与凭据错误区分，属产品明确策略）；**不得**签发 token。
- **限流**：见 **11.9.5**（**`RL_AUTH_LOGIN_*`**）。

### 11.9.17 `Content-Type` 与 JSON（第一版已定）

- **请求/响应**：上述 **`POST`** 业务体均使用 **`Content-Type: application/json`**；UTF-8 文本；非法 JSON、**`Content-Type`** 非 JSON、或缺必填字段时返回 **400**、**`invalid_request`**（见 **11.9.6**）。

### 11.9.18 邮箱规范化（第一版已定）

- **与迁移注释一致**（`0001`：`email` 由应用层规范化后写入）：**首尾**按 Unicode **`TrimSpace`**；**全串**按 **`strings.ToLower`（UTF-8）** 转小写后作为**存储与比对**主键（首版可覆盖常见 ASCII 邮箱；**EAI / 国际化本地部分**须单独立项后再放宽规则）。
- **域名 Punycode**：若需支持**非 ASCII 域名**，在 **`@` 之后**对域名段使用 **`golang.org/x/net/idna`**（或等价）转 **Punycode** 再与库内存储一致；首版若仅面向 ASCII 域名，可在评审中明确「仅 **`ToLower` 全串`**」并记录风险。

### 11.9.19 登出（`POST /api/v1/auth/logout`，第一版已定）

- **用途**：用户主动结束会话：校验请求体 **`refresh_token`**（refresh JWT）合法且 **`typ=refresh`**、**`jti`** 与 **`refresh:cur:{sub}`** 一致后，执行 **`UPDATE users SET token_version = token_version + 1`**（或等价），**`DEL refresh:cur:{sub}`**；返回 **200** 与 **`{"data":{"ok":true}}`**（或空对象 **`{}`**，须与客户端约定且保持 **12** 节 **`data`** 形状）。
- **幂等**：对**已失效或不匹配槽位**的 refresh 再次调用 logout，返回 **401**、**`code`=`invalid_token`**（与 **11.9.21** 一致），**不**再 bump **`token_version`**（避免滥用登出接口刷代数）。
- **限流**：**`RL_AUTH_LOGOUT_*`**（见 **11.9.5**）。**不得**仅凭 **`X-User-ID`** 头认定身份（该头为过渡/调试用途，见 **11.9.20**）。

### 11.9.20 匿名路由与身份头（第一版已定）

- **不须携带 access JWT 的路由（白名单）**：**`GET /health`**、**`POST /api/v1/register`**、**`POST /api/v1/register/verify`**、**`POST /api/v1/auth/login`**、**`POST /api/v1/auth/refresh`**、**`POST /api/v1/auth/logout`**。鉴权中间件须将上述路径列入**白名单**，不得要求 **`Authorization: Bearer`**。
- **`GET /api/v1/me`**：**不在**白名单；**必须**携带合法 **access JWT**（**11.9.22**）。与当前仓库若仍存在 **`GET /me`** 的过渡实现，须在引入 **Bearer** 鉴权中间件的同一变更中**迁移为** **`GET /api/v1/me`** 并**停止**依赖 **`X-User-ID`** 作为身份源。
- **`X-User-ID`**（见 `UIDMiddleware`）：**不得**作为任何 **`/api/v1/**`** 或 **`auth/*`** 的**信任身份来源**；首版对齐 **A** 后，**受保护路由仅认 Bearer access**；该头若保留于进程内，仅作遗留兼容且**不得**参与鉴权决策，直至代码删除。

### 11.9.21 `invalid_token` 使用边界（第一版已定）

- **适用**：**`auth/refresh`**、**`auth/logout`** 在 **refresh** JWT 解析失败、签名错误、**`typ`≠`refresh`**、**`exp` 已过**等；以及**受保护接口**上 **access** JWT 解析/签名/**`typ`≠`access`**/**`exp`** 等「令牌本身不成立」的情形（**11.9.6**）。
- **与 `session_revoked` 区分**：**`session_revoked`** 用于 **11.9.15** 的 refresh **重用检测**、以及 **access** 在校验通过 JWT 后 **`tv`** 与库不一致（会话已被登录/登出/轮换吊销）；**`invalid_token`** 用于令牌**格式或密码学校验未通过**时尚未进入 **`tv`** 业务比对、或比对前即失败的情况。

### 11.9.22 Bearer 鉴权范围（第一版已定，对齐选项 A）

- **规则**：凡路径以 **`/api/v1/`** 开头、且**不在** **11.9.20** 白名单内的 **HTTP** 请求，**一律**要求请求头 **`Authorization: Bearer <access_jwt>`**；**`GET /health`**（不在 **`/api/v1/`** 下）保持无 Bearer。
- **校验顺序（建议中间件）**：解析 **`Bearer`** → 校验 **access** JWT（含 **`typ`=`access`**、**`exp`**、签名）→ 读库比对 **`users.token_version`** 与 claim **`tv`** → 将 **`sub`（uuid）** 写入 **`gin.Context` / `request.Context`**（与 **10.4** 一致），供 handler 使用。
- **错误码**：缺头/非 Bearer/空 token → **401 `unauthenticated`**；JWT 不合法 → **401 `invalid_token`**；**`tv`** 不匹配 → **401 `session_revoked`**（见 **11.9.6**）。

### 11.9.23 邮箱 OTP 持久化哈希（`verification_code_hash`，第一版已定）

- **算法**：**HMAC-SHA256**（**RFC 2104**），**不得**对用户密码 OTP 使用 **bcrypt**（短 OTP + 已有 **TTL/限流/attempts**，bcrypt 仅增加 **verify** 热路径 CPU；密码仍用 **bcrypt**，见 **11.9.13**）。
- **密钥**：环境变量 **`REGISTRATION_OTP_PEPPER`**（进程内建议挂在 **`Config.Registration`** 下专用字段），与 **`JWT_SECRET`** **分离**，便于密钥轮换互不牵连；加载时校验长度 **≥ 32**（字节或字符数以实现评审写死），生产禁止示例明文。
- **消息串（UTF-8，须版本前缀防算法升级串线）**：**`v1:`** + **规范化邮箱**（与 **11.9.18** 一致）+ **`:`** + **6 位数字 OTP**（与 **11.9.3** 一致，**不含**空白或其它分隔符插入 OTP 中间）。示例逻辑：`v1:user@example.com:042391`。
- **存储**：**`verification_code_hash`** = **`HMAC-SHA256(pepper, message)`** 的 **十六进制小写**（**64** 字符）或标准 **Base64**（实现选定一种并**写死**）。
- **校验**：对用户输入 OTP 在服务端用**同一规则**重算 HMAC，与 Redis 字段比较须使用 **`hmac.Equal`**（或长度一致下的 **`subtle.ConstantTimeCompare`**），**禁止**短路与提前返回导致非恒定时间。
- **动机摘要**：Redis 泄露时攻击者仍缺 **pepper** 难以离线枚举；HMAC 计算快，适合高 QPS 验证接口。

### 11.9.24 `POST /api/v1/register/verify` 成功后的执行顺序（第一版已定）

以下顺序在**同一请求**、**同一 handler** 内**串行**执行；**不得**依赖跨 PostgreSQL 与 Redis 的分布式事务。

1. **校验**：规范化邮箱、**HMAC OTP**（**11.9.23**）、pending key 存在且未过期、**`attempts`** 等业务规则（**11.7**、**11.4**）。
2. **PostgreSQL**：在**单事务**内 **`INSERT users`**（**UUID v7**、**`email`**、**`password_hash`**、**`status`** = **`active`**、**`token_version`** = **1** 等），**`COMMIT`**。若 **`COMMIT` 失败**，整请求失败，**不**执行下列 Redis 与 JWT 步骤。
3. **签发 JWT**：仅在 **`COMMIT` 成功之后**，生成 **access** 与 **refresh**（**`typ`**、**`jti`**、**`tv`** = **1** 等，见 **11.9.8**、**11.9.11**）。
4. **`SET refresh:cur:{sub}`**：将**新 refresh** 的 **`jti`** 写入槽位（**11.9.15**），**须在 `COMMIT` 之后**（**`sub`** 以落库行为准）。
5. **`DEL` pending key**：在 **`COMMIT` 之后**执行，建议紧接在 **`SET refresh:cur`** 之后、**返回 HTTP 200 之前**，以缩短「已落库但 pending 仍在」的窗口；**禁止**在 **`COMMIT` 之前 `DEL`**。
6. **响应**：返回 **200** 与 **11.9.8** 约定的 **`data`**。

**`DEL` 失败或超时**：记 **`error` 级日志**，可对 **`DEL` 做有限次同步重试**；若仍失败，依赖 **`users.email` UNIQUE`** 防止重复 **`INSERT`**，pending 由 **TTL** 最终回收（与 **11.7** 运维说明一致）。**不得**因 **`DEL` 失败而回滚已提交的 `INSERT`**（无补偿事务前提下以审计与告警为主）。

## 12. API 错误与 i18n（已定）

- **目标**：HTTP JSON 错误体**稳定、可机读**，`message` 随客户端语言切换（至少 **英文 `en`** 与 **简体中文 `zh`**）。
- **语言解析顺序**：查询参数 **`?lang=`**（`en` / `zh` 及其常见别名）优先，其次 **`Accept-Language`**（使用 `golang.org/x/text/language` 与英语、中文匹配），最后 **`DEFAULT_LOCALE`** 环境变量（见 `framework/.env.example`），映射到进程内 **`Config.I18n.DefaultLocale`**。
- **中间件**：`LocaleMiddleware` 在每个请求上解析语言并写入 `gin.Context`（键见 `internal/i18n.ContextLocaleKey`），须在业务 handler 之前注册（见 `cmd/server/main.go`）。
- **文案载体**：`internal/i18n/locales/en.json` 与 `zh.json` 扁平 **key → 字符串**；启动时 `i18n.Load()` 嵌入加载，放入 **`AppContext.I18n`**。新增错误时：**同时**补中英文 key；**禁止**在 handler 里硬编码对用户可见的长句（开发日志仍可用英文技术描述）。
- **JSON 形状（错误）**：`{"error":{"code":"<机器码>","message":"<本地化文案>"}}`。`code` 保持稳定（如 `missing_uid`）；`message` 来自 Bundle。**防枚举等业务**若需弱化文案，仍须遵守第 **11.1** 节，不得因 i18n 在语言之间产生可区分指纹（各语言应语义等价且同结构）。
- **JSON 形状（成功）**：`{"data":{...}}`；由 **`internal/httputil.JSONOK` / `JSONData`** 写出，与错误体并列便于客户端统一解析。
- **辅助函数**：`internal/i18n` 提供 **`JSONError`**、稳定 **`Code*`** / **`Msg*`** 常量；handler 只传 code 与 message key。

## 13. Panic / Recover 分层约定

本节约定「在哪一层 recover、recover 之后做什么」，与官方语义及常见 HTTP 框架行为对齐，避免把「请求级容错」与「进程根失败」混为一谈。

### 13.1 语言与运行时事实（必读）

- **`recover` 只对当前 goroutine 生效**：另一个 goroutine 里的 panic **不能**被 `main` 里的 defer 接住。见 [Go Wiki: PanicAndRecover](https://go.dev/wiki/PanicAndRecover) 与 [Defer, Panic, and Recover](https://go.dev/blog/defer-panic-and-recover)。
- **包边界**：对外 API 应以 **`error` 返回**为主；包内可用 panic 快速 unwind 再转 error（标准库 `encoding/json` 即此模式），见上述 Wiki 示例。

### 13.2 本仓库分层策略

| 层级 | 目标 | 实现要点 |
|------|------|----------|
| **HTTP 单次请求** | 单个 handler 崩溃不拖死整进程 | 使用 **`gin.Recovery()`**（见 [gin/recovery.go](https://github.com/gin-gonic/gin/blob/master/recovery.go)）：记录栈、对当前请求返回 **500**，进程继续服务其它请求。 |
| **`main` 与 `ListenAndServe` 所在 goroutine** | 启动或监听路径上的 panic 往往表示**不可继续安全服务**；需要**结构化日志**且**明确失败信号**给编排 | `cmd/server/main.go` 中 **`logPanicAndExit`**：`slog` 记录 `panic` 值与 **`debug.Stack()`**，然后 **`os.Exit(2)`**（与业务 **`os.Exit(1)`** 区分）。不在此层「recover 后继续跑」以免 **exit 0 或假存活**（监听已死、`main` 仍阻塞等）。 |
| **业务库 / `internal/*`** | 默认可预期失败走 **`error`** | 与 [Uber Go Style Guide — Don’t Panic](https://github.com/uber-go/guide/blob/master/style.md#dont-panic) 一致：生产路径避免把 panic 当常规控制流；**退出进程**优先用 **`os.Exit` / 返回 `error` 到 `main`**，而非用 panic 结束程序。 |

### 13.3 与编排（Kubernetes 等）的关系

进程应以**非零退出码**表示异常结束，便于 **`restartPolicy`** / 告警与 **`kubectl logs --previous`** 排查。recover 的价值在于：**在退出前**把 panic 与栈写入统一日志（如 JSON `slog`），而不是替代「失败即退出」的语义。运维侧可参考 [How To Crash With Kubernetes and Go](https://www.frogtoss.com/labs/how-to-crash-with-kubernetes-and-go.html) 等文，与退出码、日志采集策略一并设计。

### 13.4 后续扩展

若新增**长期运行的后台 goroutine**（消费循环、定时任务等），须**单独**在其入口使用 defer + recover（或抽成小工具），明确策略是：**仅打日志 + 上报**、**触发进程级 shutdown**、还是**带退避的重启循环**；禁止默认依赖「`main` 里一个 recover 包打天下」。
