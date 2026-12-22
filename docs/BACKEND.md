# 后端架构：三个业务模块 + Infra

JoyCurator 保持单进程、SQLite 和内嵌前端部署。主流程只有一条：

```mermaid
flowchart LR
  Workspace[app 工作区编排] --> Recognition[recognition 路径提取]
  Recognition --> Matching[matching 作品与季集]
  Matching --> Confirm[工作区人工确认]
  Confirm --> Preview[organizer 预览]
  Preview --> Execute[organizer 执行与记录]
```

## 职责与依赖

| 包 | 职责 |
| --- | --- |
| `app` | 构造与装配、HTTP、认证和配置接入、扫描识别及人工修正的工作区流程 |
| `recognition` | 规则编译、路径提取、脚本执行、试跑、样例与历史 |
| `matching` | 用户选作品后的详情查询、季集校验、工作区模型 |
| `organizer` | 整理及刮削预览、确认、双通道队列、资源占用、记录、重试与撤销 |
| `model` | 跨模块共享的设置、文件、作品、季集和媒体映射值 |
| `infra/sqlite` | SQL、事务、索引及持久化；当前数据严格解码 |
| `infra/tmdb` | HTTP、连接复用、限速、重试、响应转换及缓存 |
| `infra/fsops`、`infra/scanner` | 授权文件操作、身份与磁盘检查、目录遍历 |
| `rules`、`metadata` | 命名分类和 NFO 内容生成等纯计算 |
| `auth`、`trace`、`webui` | 密码与会话、诊断事件、静态资源 |

`recognition.Metadata/Rule/Step` 属于提取，`matching.Workspace/Item` 属于匹配，`organizer.Plan/Run/Batch/Operation/Work` 属于预览和执行。HTTP DTO 保持原字段，SQLite 通过固定列与有序子表组装这些类型。

消费方定义必要的存储和外部访问接口。recognition、matching 不依赖 infra；organizer 直接使用现有授权文件能力，不为每个函数增加接口。HTTP 只调用用例，不执行 SQL、媒体遍历和文件操作。

`organizer.New(Dependencies)` 一次接收全部依赖；没有初始化后的 setter、规划提交执行回调、通用任务总线或平行的 transport/repository 层。架构约束由 `tests/scripts/architecture_test.py` 检查。

## 启动、队列与关闭

`app.Open` 创建授权文件系统、SQLite、Coordinator、TMDB Pool、识别与匹配服务、共享预览缓存、配置和工作区，最后构造 organizer，恢复持久化等待队列并启动两个 worker，再接入 HTTP。

`Coordinator` 管理 organize/scrape 两个单 worker 通道，各自的活动任务、FIFO 等待列表、取消函数和资源占用；另持有识别取消函数、关闭状态与 worker 等待计数。提交、设置保存和工作区写入复用其锁；网络及文件校验在锁外完成，提交时锁内复核快照与 revision。整理逐作品执行，多个批次按提交顺序连续执行，单部失败继续后续任务。新建、重试和撤销都在 Run 与 `execution_queue` 同一事务写入后入队；重试位置取新队列序号。

两通道启动任务时一次取得所需读写占用；冲突只等待通知，不持有部分资源。整理完成的视频须先以一个事务保存操作检查点和媒体映射，再释放该视频的写占用；同一作品后续视频仍在复制时，刮削通道即可读取已登记视频。撤销／覆盖与刮削争用同一路径会等待，等待原因由 `/queue` 返回。整理来源与全部目标在任务排队或运行期间禁止重复提交。

关闭先拒绝准入并停止出队，取消两个通道的活动任务及识别，解锁等待 worker 保存结果，保留未开始队列，再关闭 TMDB 空闲连接和数据库。运行、排队或识别未结束时，系统设置都不能保存。不得持有准入锁等待 worker。SQLite 只打开一个连接，必须关闭 rows 后再进行依赖该连接的查询或写入。

## 提取、匹配与工作区

```text
Workspace.Start → 完整目录 scanner.Walk → recognition.ExtractTree → 保存本地候选快照
  → 主动搜索／选择作品 → matching.Resolver 季集校验与人工确认
  → organizer.BatchPreview → ExecuteBatch
```

自动识别仅提供离线候选及目录建议，不创建 TMDB 客户端。Confirm 才通过季集校验并授予确认；校验不自动补季号。原始 Metadata 与人工季集映射分开保存；预览直接使用已确认快照，不重新识别、不查询 TMDB、不探测视频。服务端保存工作区及 revision，浏览器只维护可编辑草稿和视图状态。工作区保存只提交变更文件；服务端基于原 revision 合并，拒绝修改已提交、已登记完成或状态不明的文件。作品批量操作只处理可编辑文件。`FileExecutions` 从持久化 Run 投影关联任务和锁定／完成状态，后台进度不写工作区、不增加编辑 revision；识别增量保存剥离临时投影，不覆盖运行状态。移出来源若含锁定文件则拒绝并报告任务。

正式识别按目录树保存共享轨迹：

```text
获取一次当前 Engine → StartTrace(running)
  → 固定身份及顺序 → Engine.Snapshot：最多 4 个 worker 逐文件分词与标注
  → 按路径顺序汇总 → 整树季集与片名建议（一次）
  → FinishTrace：一个事务保存目录快照、规则快照及终态
```

引擎在规则保存或启动时准备脚本、正则、参数、固定输出及摘要。脚本输入直接构造为逐层冻结的原生 JavaScript 数据，返回值有界读取后直接转换；每次调用仍创建独立运行时，共享编译内容不可变。普通识别使用 `min(4, GOMAXPROCS, 文件数)` 个 worker，协调端按路径顺序合并及更新进度；调试与 Observer 保持串行，复用同一文件处理核心。既有源码不自动替换，新默认脚本仅用于新配置及主动恢复默认。

正常取消、失败和优雅关闭保存已产生的快照内容及必要错误位置。强制退出时当前目录可能只有运行摘要；重启标记 interrupted，不补造详情。事务失败全部回滚，工作区只引用已提交成功的快照。规则保存先编译再持久化替换，正在处理的目录继续使用开始时的引擎。试跑和样例使用同一核心并收集完整步骤，不写正式历史或工作区。

TMDB Pool 复用连接池与请求起始限速，凭据、语言和诊断记录仍属于独立客户端快照。代理改变时关闭旧空闲连接，新请求使用新代理；已经发出的请求保留原快照。响应缓存仍为 24 小时，超时和重试语义保留。

## 统一预览、执行与记录

单部与多部统一经过 `/batches/preview` 和 `/batches/execute`。没有独立扫描、单作品预览执行或预览编辑／删除 API；修正工作区后重新预览。

整理预览只包含视频与同名字幕，按作品分组后检查跨作品目标冲突和合计空间；全部跳过也可执行媒体映射登记。跳过已有视频保留磁盘源文件，登记后退出整理选择。刮削可使用已登记视频，也可通过 Target 目录识别工作区确认未登记视频，另行生成 NFO 和图片计划。

两种预览共用 `PreviewCache`：15 分钟有效，合计最多 32 份，满额仅逐出最早预览，配置保存全部失效。预览不可变，提交检查用途、有效期、配置版本、工作区 revision、源文件、目标及映射；在 Coordinator 锁内复核快照并原子写入队列，成功后消费预览，重复确认失败。有效期只限制提交，已入队任务不受缓存逐出或过期影响；出队前重新核验配置、授权、身份、冲突与空间。刮削与整理不能交叉使用预览 ID。

每部作品一条 Run，批次通过 `batchId` 关联，不新增批次表。文件操作继续按阶段持久化；识别轨迹的集中写入策略不用于文件日志。保留复制、移动、硬链接、跳过、无备份覆盖、取消、独立重试和逆序撤销。状态不明的整理操作保留现场待人工核对。每个视频完成或校验跳过后立即登记，不等整部作品结束；后续保存与重试按身份和映射归属更新，不覆盖已完成的刮削状态。共享 NFO／图片只在既有记录、内容和文件身份均吻合时复用，外部变动仍拒绝执行。

每个操作的 `durationMs` 和 `speedBps` 为可空数值，随现有检查点保存。耗时覆盖本次执行、落盘、发布与执行中的检查点，不包含排队；成功内容写入的速度按实际写入字节除以该耗时计算，以十进制 MB/s 展示。失败、取消、空写入、硬链接与同盘重命名无速度。重试只更新重新执行项，撤销保留正向记录；异常退出不推算未完成项的指标。

任务列表和批次轮询直接读取 Run 摘要列，不访问操作内容与媒体映射子表；单条详情按表批量读取并按 position 组装，撤销操作通过独立存储键及父子关系重建。任务和队列分页返回 `RunPage`，批次列表返回 `BatchPage`，详情从持久化任务推导状态和队列位置；启动恢复只读取 running/queued 任务。用途、批次、状态及历史路径和工作区筛选有对应索引。

## 数据与验证

仅维护当前格式；不兼容旧字段、不迁移或自动重建数据。当前格式标识为 `PRAGMA user_version=9`，schema 定义在 `infra/sqlite/schema.go`。已有库先校验格式标识和表／索引完整定义，再执行业务恢复；旧 JSON 表格式直接报错并给出路径，不重置数据。新库建表、格式标识与首次配置在同一事务提交。启动先校验队列引用和状态一致性，再将原运行任务、运行工作区和轨迹标为 interrupted；原运行任务移出队列，不自动重试，原等待任务保持序号、重新校验后续跑。数据不一致明确报错，不自动修复。凭据不返回前端或写入诊断。

所有测试在根目录 `tests/`，Go 集中测试通过 overlay 加载。执行：

```sh
make check
make build
python3 tests/run_backend.py test -tags production ./internal/webui ./internal/app
python3 tests/run_backend.py test -run '^$' -bench 'BenchmarkRecognition2000|BenchmarkWorkspace2000|BenchmarkRunHistory|BenchmarkPreview1000' -benchtime=1x ./internal/infra/sqlite ./internal/app
```

测试覆盖路径规则、匹配、工作区 revision、共享预览缓存、摘要查询、原子轨迹、多批 FIFO、双通道重叠、逐视频登记、无部分锁的资源等待、文件级编辑限制、排队／运行取消、队尾重试、撤销、关闭和重启恢复。性能样本和测量边界见 [性能记录](PERFORMANCE.md)。

### 关系表与增量检查点

- 设置、分类条件、当前规则与样例分别落表；三阶段流水线有独立初始化标识；标注列表可为空，分词与裁决不可缺少。
- 工作区摘要、路径、文件、Metadata、季集、选中作品分别落表；不保存自动 TMDB 作品候选。作品标量与演员／国家／类型集合均为工作区私有快照，不按 TMDB ID 共享可变条目；Execution 仍为实时投影，不存入工作区。
- Run 摘要、操作及撤销后代、归属路径、映射快照与已登记媒体分开保存。`sequence` 保持创建顺序，队列 `position` 独立表示本次入队顺序；Operation.ID 不充当存储主键。操作内容为 BLOB。
- 普通识别只保存目录快照：上下文、来源、分词、候选、建议、跨文件引用、规则、摘要标识及错误位置均关系化；仅 Config.Params/Value、样例 Expected 和候选 Value 使用严格 JSON。调试在同一核心中捕获完整步骤，不将其写入普通历史。已确认作品按内容摘要保存不可变快照，映射、Run 和原登记通过关系表引用。
- 完整保存用于创建、结构变更与重试；`SaveCheckpoint` 仅保存 Run 摘要和指定位置的操作／映射，并原子登记已完成视频。`CheckpointWorkspace` 仅保存摘要和变化条目，以 revision 检查并在提交成功后增加 revision。后台执行投影不增加工作区 revision。
- 子表使用所属外键、级联删除、显式 position 与归属位置唯一约束。工作区 traceId 为可清理的历史引用，清理轨迹不删除工作区。多表详情通过读取事务保持同一快照。所有结果集先关闭再进行下一次查询；列表不组装操作，详情按表批量读取；单个刮削产物通过递归 CTE 只读取自身操作及撤销链。


系统维护入口由 `app/MaintenanceService` 校验截止时间与清理选项，存储实现集中在 `infra/sqlite/maintenance.go`。预览只统计，清理在同一事务删除符合结束时间的终态轨迹及过期缓存，所有轨迹子表通过外键级联删除，运行记录不参与；工作区保留可清理历史引用与原 revision。

轨迹完成使用 `traceBatch` 将不可变的新子记录按表分组、按父子依赖顺序批量插入，每条 SQL 最多 900 个绑定参数；不再为首次创建的候选子表执行 DELETE 或 UPSERT。最终摘要、Metadata 与目录快照仍在同一个事务提交。该策略只用于轨迹，不用于文件操作日志。

macOS 与 Linux 的 `Replace` 共用受限目录句柄、目标／暂存身份校验与独占重命名流程，旧文件在 journaled hold 路径保留至调用方清理，发布失败时尝试独占恢复，不能覆盖外部新增的目标。整理撤销在操作前核对记录身份与大小，并在检查点保存后复核，刮削继续校验内容哈希；视频不增加全文件哈希扫描。


`app/reidentify.go` 管理指定文件重跑：在 Coordinator 锁内按 revision 校验、检查执行投影并持久化 reidentifying 标记后才启动 worker；任务副本独立于 HTTP 回执。只读取／重建标记条目的原始 Metadata、候选和目录建议，沿用十条批次增量检查点；人工作品快照及季集保留。识别或保存失败和取消／重启后仍可用普通重试入口继续标记范围，不重扫其他来源。规则配置不变；重新识别沿用所属工作区的 Source／Target 访问范围。

刮削预览使用 `ScrapePreviewRequest{Paths,Content,OnlyMissing}`，内容选择在构建操作前过滤；仅 NFO 不调用 Artwork，图片模式不序列化 NFO。只补缺失在目标普通文件检查后跳过，预览保留跳过清单但不创建占有这些文件的操作；只把有实际操作归属的视频映射放入缓存 Plan 和 Run。缺失文件在确认／出队前出现时仍严格复核，不覆盖外部文件。取消、重试、共享产物及撤销继续依据既有操作与 owner/owners 快照。

### Target 目录刮削

工作区持久化 purpose，最近记录按用途选择；识别 worker、上下文收集、重新识别和人工更新根据保存的用途执行目录授权。Target 扫描复用身份／大小／mtime 均一致的登记，其他视频仍执行用户当前规则。布局推断及合法性在 matching 中保持无 I/O，访问与目录校验在 app／organizer。布局不改变六个识别元数据字段或用户脚本。

MediaLayout 记录作品目录、可空季目录、电影图片前缀和人工确认标记；media_mappings 与 run_mappings 持久化布局，workspace_items 同时保存扫描身份；workspace_confirmations 与 confirmation_episodes 保存确认快照、取值依据和最终集数。workspace_originals／run_originals 及各自季集子表保存不可变原登记快照，缺行表示扫描时未登记。全部使用关系表与级联外键，当前唯一存储格式为 9；旧库原样拒绝，不迁移或重建。

目录批量预览复用单作品产物规划器，统一检查跨组输出和磁盘容量；保存工作区 revision、设置版本和预览快照。批量确认逐项复核后同事务入队，实际登记在 worker 取得完整资源占用后，以 SaveCheckpoint 同事务提交新／修正映射及任务检查点；未改变的已有映射保留原归属。视频只有读占用，NFO／图片取得写占用。执行投影同时读取刮削任务，不增加工作区编辑 revision。重试接受尚未登记的原快照或本任务已提交的登记，拒绝外部登记变化；撤销不删除媒体，也不覆盖后来任务的登记。

默认识别仅保留六项核心身份。普通标注独立扫描原文与分词，片名最后执行，范围冲突集中在默认裁决脚本；不提供技术标签或发布组识别。默认目录模板移除 TMDB 标签，自定义 `{tmdb_id}` 仍有效。季海报在分季布局写入季目录 `poster.jpg`，平铺布局保留 `seasonNN-poster.jpg`，统一 JPEG。产物规划按完整路径区分作品与季海报，共享归属仍记录全部视频，两个刮削入口共用规划及校验逻辑。

用户确认入口位于 app/workspace_confirmation.go。candidates 复用持久化轨迹；confirm 在网络校验后重验 revision、设置版本、文件快照和执行占用，以单事务保存整批确认。普通 Update 的语义变更撤销确认；Organizer 预览与队列准入均比较确认记录、最终值和来源文件。当前工作区或确认依据引用的轨迹在单条清理与维护清理中均保留。


## 字幕

organizer/subtitle_sessions.go 管理共用池与手动关键词搜索；subtitle_folders.go 管理 Target 扫描、逐视频分配及恢复；subtitles.go 负责预览、入队和记录。三来源 HTTP 和 ZIP/RAR/7z 解析在 infra/subtitles。Assrt 使用关键词 q，OpenSubtitles 使用 query，SubDL 按关键词查询电影和剧集；不依赖 TMDB 识别或媒体登记。

来源密钥保存在主库 subtitle_sources。搜索、结果、资源、字幕 BLOB 和阶段进度写入独立 subtitles.db（格式 3），主库保持格式 9。subtitle_storage.go 恢复内存索引和下载去重；固定关系表保存来源凭据标识，不复制原始凭据。搜索结果按来源事务提交，成功资源及字节立即提交；保存失败明确反馈。最多 64 搜索及 256 MiB 字幕内容，无 TTL 和自动逐出。目录及有序分配仍在内存，最多 32 任务。重启把在途搜索和下载标为 interrupted，不自动请求来源。相同来源凭据、资源及文件 ID 的并发下载共用结果，成功资源即时入池，部分失败不丢弃已有字节。后台任务脱离请求取消，纳入 Coordinator 关闭取消和等待。包及单次准备最大 64 MiB，单字幕最大 8 MiB，包内最多 2000 文件；只读取普通文本字幕，不处理加密、分卷或嵌套包，不按来源路径解包到磁盘。

目录递归自然排序视频，不查询 TMDB、不创建媒体映射。扫描保存路径、身份、大小及修改时间，已有外置字幕只展示。允许人工季集差异和跨视频版本复用，同文件不能在一个视频重复选择。保存后定位下一未分配且未跳过视频。重扫保留未变化草稿，变化视频需重新确认，已提交快照保留。预览重验文件和设置，按顺序生成同语言同格式序号。

写入通过现有 Engine 的 subtitle_download 发布及撤销。当前格式 9：subtitle_videos 保存独立视频快照，subtitle_operations 保存来源快照，operations BLOB 保存最终内容。入队任务独立于池和草稿，重试不下载，不更新媒体刮削状态。Coordinator 一次取得视频读占用和全部字幕目标写占用，检查点事务完成后释放写占用。取消、重试、撤销和中断恢复沿用第三通道。旧格式原样拒绝，不迁移、不删除或重建。

Assrt 资源下载使用顶层原包 URL，本地 ZIP/RAR/7z 读取；不逐项请求 onthefly。搜索 filelist 的长度保留为来源文件数，在下载前展示并明确其与实际字幕数的区别。资源文件数元数据单独使用 resource_inventory 关系表，与下载字节及主库配置分离。

字幕来源在 infra/subtitles 同包拆为 assrt.go、opensubtitles.go、subdl.go，各自负责鉴权、分页、限速、协议 DTO 与错误。provider.go 的 Provider 契约为 Search / ResolveDownload / Test / Close，工厂仅在构造阶段选择来源，HTTP 通过 Options 注入。transport.go 不按来源分支；download.go 只消费瞬时 Download 描述，统一下载字节后交 archive.go 本地解压校验，进度仍由 progress.go 采集。organizer 继续拥有任务、去重和存储；测试不修改全局 DefaultTransport。

metadata.go 保存公开、类型化的来源信息，不保存原始响应或下载鉴权。Assrt 独立详情由 organizer/subtitle_details.go 去重后台运行，下载解析新鲜链接时同步补齐。SQLite subtitle_metadata.go 用独立来源表及有序文件／版本／链接子表保存，资源删除级联，metadata_status 独立保存详情状态，不混入下载生命周期。
