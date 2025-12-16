## 目标
- 在“Voice Cloning”页将 Speaker ID 改为可从“声音复刻资源”列表选择，并支持为资源设置/修改别名（用户命名），与声音ID关联。
- 在“Text to Speech”页将音色分为“预制音色”和“复刻音色”两类，均从配置/资源接口动态填充。
- 保持现有 TTS 参数（speed/pitch/volume）从滑块生效，且自动根据 `S_` 前缀选择 `volcano_icl` 集群。

## 数据结构
- 扩展配置到两个文件（便于区分静态与动态）：
  - `config/voices.json`：预制音色列表（已有），包含 `scene/name/voice_type/languages`。
  - `config/clone_resources.json`：复刻资源列表，字段：
    - `voice_id`（等同 voice_type，形如 `S_...`）
    - `alias`（用户可编辑的显示名，默认与 `voice_id` 相同）
    - `status`（训练成功/未上传数据）
    - `expires_at`（到期时间，ISO8601 或 `YYYY/MM/DD HH:mm` 字符串）
    - `remaining_uses`（剩余次数，整数）
- 新增别名映射文件：`config/speaker_alias.json`（仅保存用户自定义的别名），结构：`[{ voice_id, alias }]`。

## 后端接口
- `GET /api/voices`：返回预制音色列表（已实现，保持不变）。
- `GET /api/clone_resources`：返回复刻资源列表（从 `config/clone_resources.json` 读取）。
- `POST /api/speaker_alias`：提交 `{ voice_id, alias }` 保存/更新别名（写入 `config/speaker_alias.json` 并在响应中合并到 `clone_resources` 返回）。
- `GET /api/speaker_alias`：返回当前所有别名映射，用于前端初始化。
- 现有接口保持：
  - `POST /api/voiceclone/upload`（不变，传入所选 `speaker_id`）
  - `POST /api/voiceclone/status`（不变，传入所选 `speaker_id`）
  - `POST /api/tts`（不变，但音色选择源于新的分组 UI）

## 前端改造
- 顶部 Tabs 保持。
- TTS（预制/复刻分组）：
  - 增加单选或下拉分组：“预制音色”“复刻音色”。
  - 预制音色：从 `/api/voices` 填充；项显示 `name (voice_type)`。
  - 复刻音色：从 `/api/clone_resources` 填充；项显示 `alias | voice_id`，并在右侧展示 `status/剩余次数/到期时间`（可在选择后显示）。
- Voice Cloning 页：
  - 将 `Speaker ID` 输入框替换为可搜索下拉（来自 `/api/clone_resources`），默认选中第一条“训练成功”的资源（如存在）。
  - 添加“别名”输入框和“保存别名”按钮，调用 `POST /api/speaker_alias` 更新。
  - 在提交训练/查询状态后，保留原有输出，但同时刷新一次 `/api/clone_resources` 更新显示的剩余次数。

## 交互与校验
- 复刻音色选择后：
  - 若 `status != 训练成功`，生成 TTS 时给出提示（仍允许用作 `speaker_id` 训练但不用于 TTS）。
- 到期时间：
  - 若 `expires_at` 过期或 `remaining_uses == 0`，在下拉项上标记不可用状态（灰显并禁止选择用于生成），但仍允许查询训练。
- 别名：
  - 别名不为空、长度受限（例如 1–32），保存后刷新列表显示。

## 技术要点
- 速度/音高/音量已在 `audio` 字段中传递，符合文档要求（而非 `extra_param`）。
- 集群：`S_` 前缀自动走 `volcano_icl`，预制音色默认 `volcano_tts`。
- 文件 IO：读资源、写别名时做并发互斥（Go 使用 `sync.Mutex` 或原子写）。
- 安全：不在日志打印敏感信息；仅保存别名映射，不保存访问凭证。

## 实施步骤
1. 新增 `config/clone_resources.json` 并填充你提供的 10 条资源（前两条 `status=训练成功`，其余 `未上传数据`，到期与剩余次数按你提供的值）。
2. 后端新增 `GET /api/clone_resources`、`GET/POST /api/speaker_alias`，并在 `/api/voices` 保持现状。
3. 前端：
   - TTS 增加分组选择与两个下拉；将所选 `voice_type` 填入生成请求。
   - Voice Cloning 页替换为资源下拉，并添加别名保存交互；提交后刷新资源列表展示 `remaining_uses`。
4. 校验：
   - 构建并本地跑服务，测试 TTS 预制与复刻音色切换、速度调整是否明显生效。
   - 测试别名增改、资源状态展示与不可用项。

## 交付
- 代码改动集中在：
  - `webserver/main.go`（新接口与读写文件）
  - `webserver/static/index.html`（UI 调整）
  - `webserver/static/app.js`（数据加载、交互逻辑）
  - `config/clone_resources.json`、`config/speaker_alias.json`

请确认以上方案，我将按此实现并把你的资源列表完整录入，同时改造前后端以支持选择、命名与分组。