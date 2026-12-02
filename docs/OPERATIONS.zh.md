# 原生部署与运维

[使用指南](GUIDE.zh.md) · [日本語](OPERATIONS.ja.md) · [English](OPERATIONS.md)

以下命令中的大写路径、ID 和回执须换成自己的值。配置、令牌、私钥、备份应只允许
运行账户和管理员读取。Unix 私密文件使用 `chmod 600`，目录使用 `chmod 700`。
`TOPO_LANG=zh topo COMMAND --help` 查看中文帮助；JSON 键、状态码和外部证据保留原文。

## 安装、检查与热重载

先运行 `topo setup` 或 `topo init --url https://example.com/health --dir website`，
审阅生成的 topology.json；按打印的命令启动采集器。真实部署使用明确的角色包：

```sh
topo init --role server --config topology.json --dir server-bundle
topo install --bundle server-bundle --dry-run
topo install --bundle server-bundle --bundle-sha256 REVIEW_RECEIPT
```

保留 dry-run 返回的完整回执。安装内容改变后必须重新审阅。Linux/macOS 服务安装
需管理员权限，服务使用非 root 账户；worker 包使用 `--role worker --observer ID`，
通过 `--credentials FILE` 或 `--token-stdin` 提供注册凭据；`--named-worker` 可为
同一机器的多个观测点分配不同服务名，各 worker 必须使用独立安装和 outbox 目录。
跨平台生成还要提供 `--platform`、匹配的 `--binary` 和绝对安装、数据路径。

```sh
topo validate --config topology.json
sudo systemctl reload topophany-server
topo rollout --config topology.json --json
topo runtime --data COLLECTOR_DATA --config topology.json --json
topo doctor --credentials credentials.json --wait 90s
```

服务名以安装器输出为准。Unix 也可向目标进程发送 `kill -HUP PID`。
采集器重读拓扑、auth、alerts 和 TLS 证书对；worker 重读拓扑、投递凭据和 CA。
失败会保留原配置并记录原因。受管理实例保留分配的拓扑，但仍重读本地凭据等配置。
命令行参数改变需重启。`rollout` 比较采集器公开契约与 worker 报告；`runtime`
比较本机私密进程摘要，输出不适合公开分享。安装器打印的
`INSTALL_DIR/.backups/install-*` 可用 `topo install --rollback BACKUP` 回滚，
同时保留 `.backups/rollback.key`，不要移动或修改备份。回滚不迁移历史数据库。

## 控制面策略热重载

独立控制器和嵌入式控制器都可在替换控制器策略及其引用文件后发送 `SIGHUP`。
在控制器主机执行 `kill -HUP CONTROLLER_PID`，随后检查日志和已注册节点状态。
新的安装清单、管理凭据、签名密钥、TLS 证书对和发布者更新信任全部验证通过才激活；
已有注册保留 sequence 和 generation 计数，不因重载重新编号。删除注册会撤销其
待执行命令；重新注册要求相同项目、角色、观测点以及新的节点会话。
设置 `enabled:false` 会暂停当前监听器上的管理请求，之后可用 SIGHUP 再启用。
绑定监听地址、controller ID、数据目录或 authority epoch 改变时仍需重启，或另行
配置新控制器。不要把 observation 的 auth.json 与控制面的管理凭据混用。

## Windows SCM

新安装包默认注册自动启动的原生 SCM 服务，使用独立虚拟服务账户，安装需提升的
管理员权限。账户仅可读取/执行自己的二进制和角色配置，并完全控制自身数据目录；
不能读取客户端凭据或回滚密钥。旧登录任务仍可由对应安装备份回滚恢复。
手动注册时，使用具备“作为服务登录”权限的独立非管理员账户，按同样原则配置权限。
先停止使用同一数据目录的旧进程，在管理员 PowerShell 中运行：

```powershell
$account = Get-Credential '.\topophany-worker'
$bin = '"C:\Program Files\Topophany\topo.exe" windows-service --name TopophanyWorker -- worker --observer office --config "C:\ProgramData\Topophany\topology.json" --credentials "C:\ProgramData\Topophany\worker-credentials.json" --data "C:\ProgramData\Topophany\worker-data"'
New-Service -Name TopophanyWorker -BinaryPathName $bin -Credential $account -StartupType Automatic
Start-Service TopophanyWorker
Get-Service TopophanyWorker
Stop-Service TopophanyWorker
```

`--name` 必须与注册名称相同。采集器替换为 `serve` 及其参数。SCM 停止会等待正常
关闭；修改后用 Stop-Service/Start-Service 重启，并检查日志及 doctor 的真实样本。

## 通知语言、路由和静默

创建私密 alerts.json，将地址替换为自己的接收端：

```json
{"schema":1,"webhooks":[{"id":"ops","language":"zh","format":"json","url":"https://alerts.example.com/hook","events":["incidents","observers"],"repeat_seconds":3600}]}
```

用 `serve --alerts alerts.json` 启动。也支持 ntfy、slack、discord、telegram、bark、
feishu、wecom、dingtalk、gotify、pushover、pagerduty 和 smtp；各平台需要自己的
接收地址和认证字段。`language` 可设 en/zh/ja，只翻译展示文字，不改事件身份。
`url_env`、`bearer_env` 可从服务环境读取秘密；不要把秘密放进公开拓扑。

```sh
topo alerts test --config topology.json --alerts alerts.json --webhook ops
topo alerts status --data COLLECTOR_DATA --json
topo alerts quiet --config topology.json --alerts alerts.json --webhook ops --for 30m --mode suppress
topo alerts resume --config topology.json --alerts alerts.json --webhook ops
```

test 会真实发送。quiet/resume 修改后重载采集器；delay 延迟通知，suppress 抑制
静默期间的新通知，探针和事件记录仍运行。状态包括待发送、失败目标和队列持久化，
不能把投递失败当成被监控服务故障。重复投递是可能的，接收端按事件身份去重。
可用 `services`、`applications`、`environments`、`nodes`、`node_groups`、
`severities` 限定路由；严重级别为 critical/warning/info。
`group_by_target` 关联同一目标；`inhibit_dependencies` 抑制依赖产生的次级通知，
不会删除原始事件；`escalation_seconds`、`repeat_seconds`、`flap_seconds`
控制升级、重复和抖动。双采集器用不同实例 ID，配置 `primary_instance` 和
`failover`；备机只在主机持续不可用后接管，网络分区可能重复投递。

## 在线备份、恢复和历史同步

启动采集器时设置 `--backup-dir BACKUP_ROOT --backup-every 24h`：

```sh
topo backup --data COLLECTOR_DATA --wait 30s
topo recovery --data SNAPSHOT_DIR --config topology.json --auth auth.json
```

备份命令打印实际快照位置。recovery 在隔离私密副本中检查，不启动探针或通知；
传入与部署相同的存储预算。另行备份匹配的配置、凭据和证书。真正恢复前停止目标
采集器，保留原数据目录，把已验证快照复制为新的私密数据目录，再用对应配置启动，
用 doctor/status 检查。不要把正在写入的数据目录直接复制当作一致快照。

```sh
# 目标停止：离线导入
topo sync --from SNAPSHOT_DIR --to REPLICA_DATA --config topology.json
# 目标运行：在线导入并等待回执
topo sync --live --from PRIMARY_DATA --to REPLICA_DATA --config topology.json --wait 1m
```

源若在运行，需配置在线备份；命令先请求一致快照。两端必须是不同采集器身份，
项目与测量契约必须匹配。原始样本保留时间戳，只导入目标保留窗口内的匹配样本；
汇总历史和已关闭事件也可回填，不将缺失历史填成正常。同宽度封存桶冲突默认保留
目标并报告冲突数，审阅后才能显式加 `--prefer-source-archive` 采用来源。
`--since RFC3339` 限制起始时间，`--retention`、`--max-history`、`--max-receipts`、
`--state-bytes`、`--rollup-bytes` 应与目标预算一致。完成后检查返回计数和历史：

```sh
topo history CHECK --step 1h --span 7d --lang zh
topo compare --checks CHECK_A,CHECK_B --step 5m --span 1h
```

### 服务账户权限与副本协作

在线 backup/sync 通过采集器数据目录中的本地私密请求和回执与服务协作。操作员必须
能写相应目录；sync 同时需要源、目标目录的访问权。在 Unix 上以采集器服务账户或
root 运行：例如 `sudo -u COLLECTOR_USER topo backup --data COLLECTOR_DATA`。
跨两个不同服务账户同步时用授权的 root 操作；命令会按各自私密 writer.lock 的所有者
移交新建的请求/暂存文件，不需要开放组或所有人写权限。保留私密的普通 writer.lock，
不要用符号链接代替数据目录或请求。Windows SCM 部署用提升的管理员执行本地操作，
由受限 DACL 将新请求访问权授予对应服务账户，不向 Everyone 开放数据。

离线目标使用命令给出的预算；`--live` 目标以正在运行的拓扑和存储限制为准。运行中的
来源必须配置 `--backup-dir`，先生成一致快照，再交由目标消费暂存请求；目标在此期间
可继续接收样本和提供读取。`--wait` 同时约束快照和目标回执等待；超时不表示操作已
撤销，重试前检查 backup 回执、`replica-sync-result.json` 和采集器日志。

sync 会重放所有保留且契约匹配的原始样本，不以目标原始历史行数上限提前截断；历史
配额保留最新行，每个被接收的样本仍只计入汇总一次。重复执行以回执去重。原始证据受
`--retention`、`--since` 限制，接收窗口之前的封存汇总和已结束事件可另行导入。
汇总重叠不会相加；默认本地桶获胜并计冲突，`--prefer-source-archive` 仅替换边界完全
相同的冲突桶。与本地事件重叠的事件保持本地版本。汇总或事件存储容量不足会明确失败
并保留已有内容；此前已提交的原始批次仍然持久化，可安全重试，这三个存储不是单一
事务。心跳、活跃事件和告警队列不从来源同步。近期缺失桶若原始样本已丢弃，必须等它
退出接收窗口后才能安全合并。

## 来源、资源和新检查

本机检查不需采集器：`topo local add --kind http https://example.com/health`，
随后 `topo local status` 或 `topo --source local`。DNS 用 `--kind dns` 和
`--dns-name`、`--dns-type`；Tailscale/WireGuard 指定 `--peer`，WireGuard
还可指定 `--interface`。本机结果只代表本机观测范围。

`topo sources list --json` 读取直连配置；`topo sources export --profile ID
--output candidate.json` 生成保留服务器 ID、默认暂停的采集器拓扑。审阅地址和
所需环境变量，再启用检查；凭据不导出。没有直连历史可以迁移。
原生编辑器按 S 管理外部来源、R 管理地址定义、A 管理应用，Ctrl-S 保存。
外部来源按 source 与 external object 绑定；资源读数、上游自报健康和主动探测
应分别解释，第三方文本保留原文。

为服务设置 HTTP 应用检查及 `availability_scope`，避免用 TCP/TLS 连接成功证明
应用可用。`tls_min_days:14` 提前警告证书到期；`max_duration_ms` 限制延迟；
`policy_threshold` 指定连续策略异常次数。HTTP `json_equals` 使用 JSON Pointer，
例如 `{"/status":"ok","/ready":true}`；缺失与 null 不同。启用新字段前升级
采集器、worker 和客户端，验证配置、分发并重载，再确认实际证据。

## Nezha 与 Uptime Kuma 来源

运行 `TOPO_LANG=zh topo setup --task direct`，依次输入配置名、来源 ID、显示名、
来源类型和 URL。Nezha 使用 `nezha`、Dashboard 根 URL、`token` 认证；令牌在终端
隐藏输入，非终端运行用 `--credential-file PRIVATE_FILE`。服务器 ID 为数字字符串。
Kuma 使用 `uptime-kuma`、已发布的 `https://kuma.example.com/status/SLUG` 和
`anonymous`；不接受账户密码或令牌，私有或未发布页面不能用此适配器。
按向导列出的名称和编号选择监控项，例如 `#1,#3`，也可输入上游 ID。保存后
向导会读取首批样本。私有 CA 可通过向导填写或通过 `--ca-file` 指定。
局域网 HTTP 需要在向导中确认，或在命令中加 `--allow-insecure`。
哪吒 Token 需要更换时，运行 `topo setup --task direct --reauth`，填写原配置
名称和来源 ID。打开或导出已保存的配置：

```sh
topo --source direct --profile PROFILE_ID
topo status --source direct --profile PROFILE_ID --lang zh
topo sources export --profile PROFILE_ID --output collector-candidate.json
```

Kuma 读取公开页面元数据和 heartbeat，每轮至少需要两页请求预算；普通拓扑 source
配置 `max_pages:2`，直连自动设置。`external.object` 是监控项的数字 ID，
`external.report` 使用 `status`。状态 0 为 down、1 为 up、2/3 为 unknown，
原始心跳时间决定时效；缺失、陈旧或错误响应不会被当作新鲜正常。
在直连总览按 `6` 打开检查列表，查看每个 Kuma 监控项的状态、延迟和最后心跳。
`topo status --source direct --profile PROFILE_ID` 也会列出这些读数。
心跳过期后，当前状态显示未知，并保留最后一次心跳的时间。
Kuma 状态代表其上游监控结果，不是当前 Topophany 观测点的主动测量，也不是
Beszel 类 CPU/磁盘资源读数。需要应用可用性判断时另配 HTTP 应用检查。

## 容器运行与镜像发布

运行实例可从仓库的 `deploy/compose.example.yaml` 与 `deploy/Caddyfile.example`
开始。将审阅的拓扑、auth、TLS 证书对放入私密 runtime 目录，为非 root 的
`TOPO_RUN_AS` 授予读取权和数据目录写权限。使用绝对 `TOPO_RUNTIME_DIR` 与
`TOPO_DATA_DIR`；证书 DNS SAN 需为 `collector.internal`，否则将 Caddy 的
`TOPO_COLLECTOR_NAME` 改为实际 SAN。只把公开 CA 复制到
`/etc/caddy/topophany-ca.pem`，设置 `TOPO_PUBLIC_HOST` 并配置 DNS。

```sh
docker compose -f deploy/compose.example.yaml config
caddy validate --config deploy/Caddyfile.example --adapter caddyfile
docker compose -f deploy/compose.example.yaml up -d
```

Caddy 通过 CA 和 SAN 验证后端 TLS；采集器只发布到 `127.0.0.1:7447`。
检查公网域名可访问而公网不能直接访问 7447。示例请求体上限 1 MiB、上游连接数
16；注释中的请求限速依赖额外 caddy-ratelimit 模块，标准 Caddy 不能直接启用。

以下是维护者的发布流程，普通使用者无需签发版本。先离线执行
`topo management release keygen --dir /private/new-publisher`，独立保管根密钥、
release 密钥和 catalog 密钥。审阅公开根的仓库身份和指纹，再通过受保护变更安装到
节点及 `.github/topophany-publisher.json`。启用 GitHub immutable releases、
分支/标签保护和 `release` 环境审批，设置 `TOPOPHANY_MANAGED_RELEASES=true`。
测试确切提交后推送审阅的稳定标签，构建产出草稿、二进制和已证明来源的
Linux amd64/arm64 `topophany.oci.tar`。

保存草稿发布 JSON、下载归档并确认标签提交；使用绝对本地路径：

```sh
topo management release manifest --trust-file ROOT --release-json RELEASE_JSON \
  --artifacts-dir ARCHIVE_DIR --commit COMMIT --rollback-from vX.Y.Z \
  --compatible-workers vX.Y.Z --output MANIFEST
topo management release sign --kind manifest --input MANIFEST \
  --key-files RELEASE_KEY --output topophany-update.json
```

兼容列表只能填实际测试过的版本。将签名文件上传至该草稿，在受保护 main 上手动
运行 `.github/workflows/managed-release.yml`，tag 输入精确稳定标签。晋升验证
签名、GitHub 来源证明、资产 ID/大小/摘要，发布不可变版本后将同一 OCI 归档以
保留 manifest 摘要的方式复制到 `ghcr.io/whitenwhiten/topophany:TAG`。
不重新构建镜像；中断后可用同一标签重新运行以补完复制。旧草稿若没有 OCI 资产
则跳过镜像发布，不会补造。使用端核对发布和注册表摘要后固定版本或 digest。

自动更新还需要有效的签名安全目录。`topo management release catalog --trust-file ROOT
--catalog-version N --minimum-version TAG --output CATALOG` 生成单调递增目录，
用 `topo management release sign --kind catalog` 签名并发布到 main 的 `update-metadata/security.json`。
目录默认 24 小时过期；已安装的发布者信任根可设置 `catalog_max_age_hours` 为
24–168 小时，按已审阅的根策略确定允许的有效期，不能仅修改镜像上的目录放宽限制。续期用 `topo management release refresh-catalog --trust-file ROOT
--previous SIGNED_CATALOG --key-file CATALOG_KEY --output NEW_SIGNED_CATALOG`；
保留最低版本和撤销项。可在分别配置 `catalog-signing`、`catalog-publication` 环境后
设置 `TOPOPHANY_CATALOG_REFRESH=true` 启用每六小时刷新，签名环境秘密名为
`TOPOPHANY_CATALOG_KEY`。监控失败/跳过和审批延迟；并发 main 更新时重新读取策略，
不要强制覆盖。工作流不会自动建立最初信任或生成生产密钥。

## 私有更新镜像与 GitHub 配额

控制器或更新 helper 可设置 `TOPO_RELEASE_GITHUB_TOKEN` 使用认证后的 GitHub API
配额。令牌只发送到 GitHub API 源，下载资产跳转时移除凭据。验证仍由已安装的信任根
固定官方仓库、所有者身份和精确 `vX.Y.Z` 稳定标签；令牌不替代签名授权。

仅镜像归档时，在 HTTPS 镜像根下提供 `sha256/ARCHIVE_SHA256`，设置
`TOPO_RELEASE_MIRROR=https://mirror.example.com/topophany`，元数据仍来自官方 GitHub。
若节点只能访问镜像，还须镜像已签名发布回执和当前安全目录。在可访问 GitHub 的
发布者机器验证已发布的不可变版本，审阅回执后签名（示例版本须替换）：

```sh
topo management release mirror-receipt --trust-file /private/publisher-root.json \
  --version v1.7.0 --output /private/published.json
topo management release sign --kind publication --input /private/published.json \
  --key-files /private/release-key.json --output /private/receipt.json
```

将签名 receipt.json 放到镜像根下 `releases/v1.7.0.json`，当前签名目录放到
`security.json`，原始归档字节放到 `sha256/ARCHIVE_SHA256`。镜像目录如下：

```text
releases/v1.7.0.json
security.json
sha256/ARCHIVE_SHA256
```

在每个验证进程的服务环境设置
`TOPO_RELEASE_METADATA_MIRROR=https://mirror.example.com/topophany`，并在其操作系统
信任库安装镜像 TLS CA。默认从相同根下载归档；若归档另存，可用 `TOPO_RELEASE_MIRROR`
覆盖归档根。修改服务环境后重启相关进程。镜像请求使用直接 HTTPS。
每个节点仍验证发布后签名、内嵌清单、选定资产身份和摘要，以及不低于本机已记录版本
下限的有效安全目录。每次续期或撤销后同步镜像目录；不能用陈旧目录恢复被撤销版本。
镜像仅保存公开签名产物，所有签名私钥始终由发布者保管。
