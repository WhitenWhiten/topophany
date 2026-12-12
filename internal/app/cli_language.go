package app

import (
	"flag"
	"fmt"
	"strings"
)

var helpWords = map[string][2]string{
	"Omit --monitor for a single --json snapshot. Use topo monitor run NAME for a standalone client or direct panel.":   {"用 --json 读取单次快照时请移除 --monitor。要单独运行客户端或直连面板，请用 topo monitor run NAME。", "--json でスナップショットを一度だけ取得するには --monitor を外してください。クライアントまたは直接接続のパネルを単独で動かすには topo monitor run NAME を使います。"},
	"Direct sources do not establish incidents. Use topo status --source direct --profile NAME to see current reports.": {"直连来源无法判定事件。请用 topo status --source direct --profile NAME 查看当前上报数据。", "直接接続で取得したデータからはインシデントを判定できません。topo status --source direct --profile NAME で現在の報告を確認してください。"},
	"Each setup answer must fit in 4096 bytes.":                                                {"每项配置的输入不能超过 4096 字节。", "各設定項目の入力は 4096 バイト以内にしてください。"},
	"--ca-file requires an explicit HTTPS --server URL.":                                       {"使用 --ca-file 时，请用 --server 指定 HTTPS 地址。", "--ca-file を使う場合は --server に HTTPS の URL を指定してください。"},
	"Enter a token of 1 to 1024 printable ASCII characters without spaces.":                    {"请输入 1 到 1024 个可打印 ASCII 字符组成的令牌，不能含空格。", "トークンは空白を除く表示可能な ASCII 文字で 1～1024 文字にしてください。"},
	"Enter a UTF-8 account (1 to 256 bytes) and password (1 to 4096 bytes).":                   {"请使用 UTF-8 输入账号（1 到 256 字节）和密码（1 到 4096 字节）。", "アカウント（1～256 バイト）とパスワード（1～4096 バイト）を UTF-8 で入力してください。"},
	"Objects to save (for example #1,#3 or object IDs, at most 20)":                            {"要保存的对象（例如 #1,#3，也可输入对象 ID，最多 20 项）", "保存する項目（例 #1,#3、または項目 ID、最大 20 件）"},
	"Saved profile %s. Open it with topo --source direct --profile %s.":                        {"已保存配置 %s。使用 topo --source direct --profile %s 打开。", "プロファイル %s を保存しました。topo --source direct --profile %s で開けます。"},
	"Use --direct-root %q with this profile.":                                                  {"使用该配置时请加上 --direct-root %q。", "このプロファイルには --direct-root %q を指定してください。"},
	"Invalid profile name. Use letters, digits, dots, underscores or hyphens.":                 {"配置名称无效。请使用字母、数字、点、下划线或连字符。", "プロファイル名が無効です。英数字、ピリオド、アンダースコア、ハイフンを使用してください。"},
	"Invalid source ID. Use up to 64 letters, digits, dots, underscores or hyphens.":           {"来源 ID 无效。请使用最多 64 个字母、数字、点、下划线或连字符。", "ソース ID が無効です。英数字、ピリオド、アンダースコア、ハイフンを最大 64 文字まで使用できます。"},
	"Source not found. Check the profile and source ID.":                                       {"找不到来源。请检查配置名称和来源 ID。", "ソースが見つかりません。プロファイル名とソース ID を確認してください。"},
	"Source already exists. Use topo setup --task direct --reauth to replace its credentials.": {"来源已存在。请用 topo setup --task direct --reauth 更换凭据。", "ソースは登録済みです。認証情報を更新するには topo setup --task direct --reauth を実行してください。"},
	"Reauthenticating %s.": {"正在为 %s 重新认证。", "%s を再認証します。"},
	"Enter a source display name of up to 128 bytes without control characters.": {"请输入不含控制字符且最多 128 字节的来源名称。", "ソースの表示名を入力してください。上限は 128 バイトで、制御文字は使えません。"},
	"Choose a listed source type.":                                                                                         {"请选择列出的来源类型。", "表示されたソース種別から選んでください。"},
	"Use the Beszel Hub base URL.":                                                                                         {"请输入 Beszel Hub 的根 URL。", "Beszel Hub のベース URL を入力してください。"},
	"Use the Komari server base URL.":                                                                                      {"请输入 Komari 面板的根 URL。", "Komari サーバーのベース URL を入力してください。"},
	"Use the CF-Server-Monitor Worker base URL.":                                                                           {"请输入 CF-Server-Monitor Worker 的根 URL。", "CF-Server-Monitor Worker のベース URL を入力してください。"},
	"Use the Nezha Dashboard base URL.":                                                                                    {"请输入哪吒面板的根 URL。", "Nezha Dashboard のベース URL を入力してください。"},
	"Use the published Uptime Kuma page URL ending in /status/SLUG.":                                                       {"请输入已发布的 Uptime Kuma 状态页 URL，结尾为 /status/SLUG。", "末尾が /status/SLUG の公開済み Uptime Kuma ページの URL を入力してください。"},
	"Check the source URL. Use the panel address without credentials, a query or a fragment.":                              {"请检查来源 URL。请填写面板地址，不带凭据、查询参数或片段。", "ソース URL を確認してください。認証情報、クエリ、フラグメントを含まないパネルのアドレスを使用してください。"},
	"Trusted CA PEM path (blank for system trust)":                                                                         {"信任的 CA PEM 路径（留空使用系统信任库）", "信頼する CA PEM のパス（空欄でシステムの信頼ストアを使用）"},
	"A trusted CA file requires an HTTPS source URL.":                                                                      {"请使用 HTTPS 来源 URL 来配置受信 CA 文件。", "信頼する CA ファイルを指定するには HTTPS のソース URL が必要です。"},
	"Check the trusted CA PEM path.":                                                                                       {"请检查受信 CA PEM 路径。", "信頼する CA PEM のパスを確認してください。"},
	"Allow unencrypted HTTP for this source (y/N)":                                                                         {"是否为此来源允许未加密的 HTTP（y/N）", "このソースに暗号化されていない HTTP を許可しますか（y/N）"},
	"Use an HTTPS URL or explicitly allow HTTP for this source.":                                                           {"请使用 HTTPS URL，或明确允许此来源使用 HTTP。", "HTTPS URL を使用するか、このソースの HTTP を明示的に許可してください。"},
	"Use a Beszel account with access to the systems or a PocketBase token.":                                               {"请使用能访问这些主机的 Beszel 账户或 PocketBase Token。", "システムにアクセスできる Beszel アカウントか PocketBase トークンを使用してください。"},
	"Use an administrator API key for Komari private nodes or anonymous access for public nodes.":                          {"Komari 私有节点使用管理员 API Key，公开节点可匿名访问。", "Komari の非公開ノードには管理者 API キーを、公開ノードには匿名アクセスを使用できます。"},
	"Use a Worker-issued JWT for private CF-Server-Monitor sources or anonymous access for public ones.":                   {"CF-Server-Monitor 私有来源使用 Worker 签发的 JWT，公开来源可匿名访问。", "非公開の CF-Server-Monitor には Worker が発行した JWT を使用し、公開ソースには匿名アクセスを使用できます。"},
	"Use a Nezha token with nezha:inventory:read for the servers you want to monitor.":                                     {"请使用对所选服务器拥有 nezha:inventory:read 权限的哪吒 Token。", "対象サーバーの nezha:inventory:read 権限を持つ Nezha トークンを使用してください。"},
	"Uptime Kuma published status pages use anonymous access.":                                                             {"Uptime Kuma 已发布的状态页使用匿名访问。", "公開済みの Uptime Kuma ステータスページには匿名でアクセスします。"},
	"Choose an authentication mode from %s.":                                                                               {"请选择一种认证方式（%s）。", "認証方式を %s から選んでください。"},
	"Enter the name of an environment variable containing the credential.":                                                 {"请输入保存凭据的环境变量名。", "認証情報を保持する環境変数名を入力してください。"},
	"The private credential file could not be read. Check its path and permissions.":                                       {"无法读取私有凭据文件。请检查文件路径和权限。", "非公開の認証情報ファイルを読み取れません。パスと権限を確認してください。"},
	"Use --credential-file outside a terminal.":                                                                            {"在非交互式终端中请使用 --credential-file。", "端末以外では --credential-file を使ってください。"},
	"Connecting and discovering accessible objects…":                                                                       {"正在连接并查找可访问的对象…", "接続してアクセス可能な項目を探しています…"},
	"Too many objects to list. Limit the objects visible to this credential.":                                              {"可列出的对象过多。请缩小此凭据可访问的范围。", "一覧の項目数が上限を超えています。この認証情報で参照できる範囲を絞ってください。"},
	"No accessible objects. Check the credential's permissions or the items published on the status page.":                 {"没有可访问的对象。请检查凭据权限或状态页公开的监控项。", "アクセス可能な項目がありません。認証情報の権限や公開ページの監視項目を確認してください。"},
	"The new credential must have access to every object selected for this source.":                                        {"新凭据需要能读取此来源已选择的所有对象。", "新しい認証情報には、ソースで選択済みの全項目へのアクセス権が必要です。"},
	"Choose an object number shown in the list.":                                                                           {"请选择列表中显示的序号。", "一覧の項目番号を選んでください。"},
	"Reading the first upstream samples…":                                                                                  {"正在读取首批上游样本…", "最初の上流サンプルを読み込んでいます…"},
	"The first read failed. Open the saved profile to retry.":                                                              {"首读失败。打开已保存的配置可重试。", "最初の取得に失敗しました。保存済みプロファイルを開いて再試行してください。"},
	"The first read timed out. Open the saved profile to retry.":                                                           {"首读超时。打开已保存的配置可重试。", "最初の取得がタイムアウトしました。保存済みプロファイルを開いて再試行してください。"},
	"%s reported at %s (%s)":                                                                                               {"%s 于 %s 上报（%s）", "%s の報告時刻は %s（%s）"},
	"%s last reported at %s. Check whether the upstream agent is still reporting.":                                         {"%s 最近一次上报于 %s。请检查上游是否仍在上报。", "%s の最終報告は %s です。上流の報告が続いているか確認してください。"},
	"%s is waiting for its first upstream sample.":                                                                         {"%s 正在等待上游首次上报。", "%s の最初の上流サンプルを待っています。"},
	"Check that the credential is valid and has not expired.":                                                              {"请检查凭据是否有效、是否过期。", "認証情報が有効で、期限が切れていないか確認してください。"},
	"The source denied access. Check that the credential can read these objects.":                                          {"来源拒绝访问。请检查凭据是否有权读取这些对象。", "ソースに拒否されました。対象項目の読み取り権限を確認してください。"},
	"TLS verification failed. Check the URL hostname or supply a trusted CA PEM file.":                                     {"TLS 验证失败。请检查 URL 的主机名，或提供受信 CA PEM 文件。", "TLS の検証に失敗しました。URL のホスト名を確認するか、信頼する CA PEM ファイルを指定してください。"},
	"Could not reach the source. Check the URL, port and network connection.":                                              {"无法连接来源。请检查 URL、端口和网络连接。", "ソースに接続できません。URL、ポート、ネットワーク接続を確認してください。"},
	"Check that the URL points to the expected panel or published status page and that the upstream version is supported.": {"请确认 URL 指向所选面板或已发布的状态页，并检查所用上游版本是否受支持。", "URL が対象のパネルまたは公開済みページを指しているか、上流のバージョンが対応しているか確認してください。"},
	"The source is rate limiting reads. Wait and try again.":                                                               {"来源限制了读取频率。请稍后重试。", "ソースがリクエストを制限しています。時間をおいて再試行してください。"},
	"Choose accessible objects from the numbered list.":                                                                    {"请从编号列表选择可访问的对象。", "番号付き一覧からアクセス可能な項目を選んでください。"},
	"Select at most 20 objects per source and 256 per profile.":                                                            {"每个来源最多选择 20 项，每份配置最多 256 项。", "ソースごとに最大 20 件、プロファイルごとに最大 256 件を選べます。"},
	"The profile changed during setup. Run setup again with the current profile.":                                          {"配置在向导运行期间发生了变化。请用当前配置重新运行向导。", "設定中にプロファイルが変更されました。現在のプロファイルで設定をやり直してください。"},

	"Task":                        {"任务", "タスク"},
	"Website health URL":          {"网站健康检查 URL", "サイトのヘルスチェック URL"},
	"New configuration directory": {"新配置目录", "新しい設定ディレクトリ"},
	"Role (server/worker/client)": {"角色（server/worker/client）", "役割（server/worker/client）"},
	"New bundle directory":        {"新部署包目录", "新しいバンドルディレクトリ"},
	"Reviewed topology JSON":      {"已审阅拓扑 JSON", "確認済みトポロジー JSON"},
	"Collector HTTPS URL":         {"采集器 HTTPS URL", "コレクター HTTPS URL"},
	"Enrollment credentials file": {"注册凭据文件", "登録認証情報ファイル"},
	"Trusted CA PEM path (blank for system trust or saved CA)": {"信任的 CA PEM 路径（留空使用系统或保存的 CA）", "信頼する CA PEM パス（空ならシステムまたは保存済み CA）"},
	"Observer ID":              {"观测点 ID", "観測点 ID"},
	"Profile name":             {"配置名称", "プロファイル名"},
	"Source ID":                {"来源 ID", "ソース ID"},
	"Source display name":      {"来源显示名称", "ソース表示名"},
	"Source type (%s)":         {"来源类型（%s）", "ソース種別（%s）"},
	"Source URL":               {"来源 URL", "ソース URL"},
	"Authentication (%s)":      {"认证方式（%s）", "認証方式（%s）"},
	"Beszel account":           {"Beszel 账户", "Beszel アカウント"},
	"Credential (not echoed):": {"凭据（输入不回显）：", "認証情報（入力は非表示）："},
	"Choose what to do:":       {"选择任务：", "タスクを選択："},
	"  website — monitor an HTTP(S) application from this machine":                                                                      {"  website — 从本机监控 HTTP(S) 应用", "  website — このマシンから HTTP(S) アプリを監視"},
	"  direct  — read external resources without a collector":                                                                           {"  direct  — 无需采集器读取外部来源", "  direct  — コレクターなしで外部ソースを読み取り"},
	"  network — prepare a reviewed multi-location deployment":                                                                          {"  network — 准备已审阅的多地部署", "  network — 確認済みの複数拠点デプロイを準備"},
	"Use the same reviewed topology on each collector and worker. Setup prepares an installation bundle; review it before installing.":  {"在各采集器和 worker 使用同一已审阅拓扑。此向导只准备安装包，请审阅后安装。", "各コレクターと worker で同じ確認済みトポロジーを使います。セットアップはバンドルを準備するので、確認後にインストールしてください。"},
	"Stream accepts requests on stdin and writes frames on stdout; client, direct or credential-free preview.":                          {"流从标准输入接收请求并向标准输出写帧；支持 client、direct 或无凭据演示。", "ストリームは標準入力から要求を受け標準出力へフレームを出力。client、direct、認証不要のプレビューに対応。"},
	"Configure imports a template; run starts a client or direct panel; preview reads the current output. Changes apply after restart.": {"configure 导入模板；run 启动客户端或直连面板；preview 读取当前输出。修改重启后生效。", "configure はテンプレート取り込み、run は client・direct パネル起動、preview は現在の出力確認。変更は再起動後に適用。"},
	"Configuration and updates are independently disabled until locally enabled. Use each command with --help; see docs/MANAGEMENT.md.": {"配置和更新分别默认禁用，需本地启用。各子命令加 --help 查看；参见 docs/MANAGEMENT.md。", "設定と更新は個別に既定で無効です。ローカルで有効化してください。各コマンドの --help と docs/MANAGEMENT.md を参照。"},
	"client or direct":                        {"来源：client 或 direct", "ソース：client または direct"},
	"managed rotating log; empty uses stderr": {"受管理轮转日志；留空使用标准错误", "管理されたローテーションログ。空は標準エラー"},
	"managed log size limit (64 KiB..1 GiB)":  {"受管理日志大小上限（64 KiB..1 GiB）", "管理ログのサイズ上限（64 KiB..1 GiB）"},
	"saved panel to attach to this process":   {"附加到此进程的已保存面板", "このプロセスに接続する保存済みパネル"},
	"5m, 1h or 1d":                            {"汇总步长：5m、1h 或 1d", "集計間隔：5m、1h、1d"},
	"Go runtime SOFT memory target (bytes or e.g. 128MiB); 0 preserves GOMEMLIMIT":                             {"Go 运行时软内存目标（字节或如 128MiB）；0 保留 GOMEMLIMIT", "Go ランタイムのソフトメモリ目標（バイトまたは 128MiB など）。0 は GOMEMLIMIT を維持"},
	"NEW monitoring directory (refuses existing files)":                                                        {"新监控目录（拒绝已有文件）", "新規監視ディレクトリ（既存ファイルは拒否）"},
	"RFC3339 incident time; compare equal windows before and after":                                            {"RFC3339 事件时间；比较前后等长窗口", "RFC3339 の発生時刻。前後の同じ長さの期間を比較"},
	"absolute archive directory":                                                                               {"归档目录绝对路径", "アーカイブディレクトリの絶対パス"},
	"absolute or relative output JSON path":                                                                    {"输出 JSON 的绝对或相对路径", "出力 JSON の絶対または相対パス"},
	"adaptive checkpoint ceiling (checkpoint-bytes..128 MiB)":                                                  {"自适应检查点上限（checkpoint-bytes..128 MiB）", "適応型チェックポイント上限（checkpoint-bytes..128 MiB）"},
	"address definition NAME=ADDRESS":                                                                          {"地址定义 NAME=ADDRESS", "アドレス定義 NAME=ADDRESS"},
	"bounded state budget, at most 128 MiB":                                                                    {"状态存储预算，最多 128 MiB", "状態保存予算、最大 128 MiB"},
	"client view or worker observer":                                                                           {"客户端视角或 worker 观测点", "クライアントの表示観測点または worker の観測点"},
	"client, direct, collector or worker":                                                                      {"角色或来源：client、direct、collector 或 worker", "役割・ソース：client、direct、collector、worker"},
	"comma-separated SHA-256 digests":                                                                          {"逗号分隔的 SHA-256 摘要", "カンマ区切りの SHA-256 ダイジェスト"},
	"comma-separated application IDs for a status token":                                                       {"状态令牌的应用 ID，逗号分隔", "状態トークンのアプリ ID（カンマ区切り）"},
	"comma-separated check IDs, at most 8":                                                                     {"检查 ID，逗号分隔，最多 8 个", "チェック ID（カンマ区切り、最大 8 件）"},
	"comma-separated key IDs":                                                                                  {"密钥 ID，逗号分隔", "鍵 ID（カンマ区切り）"},
	"comma-separated local signing key files":                                                                  {"本地签名密钥文件，逗号分隔", "ローカル署名鍵ファイル（カンマ区切り）"},
	"comma-separated reverse proxy socket IPs for a larger pending quota":                                      {"反向代理连接 IP，逗号分隔，用于更高待处理配额", "待機接続枠を増やすリバースプロキシの接続元 IP（カンマ区切り）"},
	"comma-separated tested prior versions; omitted means no unattended recovery":                              {"已测试旧版本，逗号分隔；省略表示不允许无人值守恢复", "検証済み旧バージョン（カンマ区切り）。省略時は無人復旧なし"},
	"comma-separated worker versions tested with the new collector":                                            {"与新采集器测试过的 worker 版本，逗号分隔", "新コレクターとの検証済み worker バージョン（カンマ区切り）"},
	"credential file for --profiles (default normal discovery)":                                                {"--profiles 使用的凭据文件（默认自动查找）", "--profiles 用の認証ファイル（既定は通常の探索）"},
	"current-state source: client, direct or local (synthetic: topo preview)":                                  {"当前状态来源：client、direct 或 local（模拟：topo preview）", "現在の状態ソース：client、direct、local（模擬：topo preview）"},
	"delete an unused address definition":                                                                      {"删除未使用的地址定义", "未使用のアドレス定義を削除"},
	"destination collector data directory (use --live while running)":                                          {"目标采集器数据目录（运行时加 --live）", "宛先コレクターデータディレクトリ（実行中は --live）"},
	"direct profile to migrate":                                                                                {"要迁移的直连配置", "移行する直接接続プロファイル"},
	"disable ANSI colors":                                                                                      {"禁用 ANSI 颜色", "ANSI 色を無効化"},
	"display interval (1s..1h); freshness changes and 10s publisher renewal may write sooner":                  {"显示间隔（1s..1h）；时效变化及每 10s 发布者续期可能提前写入", "表示間隔（1s..1h）。鮮度変更や 10s ごとの発行更新で早く書き込む場合あり"},
	"duration of each comparison window":                                                                       {"每个比较窗口的时长", "各比較期間の長さ"},
	"emit the exact viewer diagnostic state as JSON":                                                           {"以 JSON 输出查看端实际诊断状态", "ビューアーの実際の診断状態を JSON 出力"},
	"enable subsequent starts; changes require restart":                                                        {"启用后续启动；修改需重启", "次回以降の起動を有効化。変更には再起動が必要"},
	"exact origin allowed to read viewer APIs in a browser (disabled by default)":                              {"允许浏览器读取查看 API 的精确源地址（默认禁用）", "ブラウザーの閲覧 API 読み取りを許可する正確なオリジン（既定は無効）"},
	"exact published stable tag":                                                                               {"已发布的精确稳定标签", "公開済みの正確な安定版タグ"},
	"exact stable release tag":                                                                                 {"精确稳定发布标签", "正確な安定版リリースタグ"},
	"expected project":                                                                                         {"预期项目", "期待するプロジェクト"},
	"explicit monitor configuration root":                                                                      {"显式监控配置根目录", "明示的なモニター設定ルート"},
	"explicit monitor configuration root (also for service accounts)":                                          {"显式监控配置根目录（也适用于服务账户）", "明示的なモニター設定ルート（サービスアカウントも対象）"},
	"explicitly allow plaintext non-loopback HTTP (unsafe without a secure tunnel)":                            {"明确允许非环回明文 HTTP（没有安全隧道时不安全）", "ループバック以外の平文 HTTP を明示許可（安全なトンネルがなければ危険）"},
	"expose aggregate collector metrics at /metrics":                                                           {"在 /metrics 提供采集器聚合指标", "/metrics でコレクターの集約メトリクスを公開"},
	"fixed RFC3339 window end; defaults to collector snapshot time":                                            {"固定窗口结束时间（RFC3339）；默认采集器快照时间", "固定の期間終了時刻（RFC3339）。既定はコレクタースナップショット時刻"},
	"hard budget for pending observations; quarantine has its own, at least as large":                          {"待发样本硬预算；隔离区有独立且不小于此值的预算", "送信待ちサンプルのハード予算。隔離領域には同等以上の独立予算"},
	"hard cap on long-term rollups, in encoded bytes (64 KiB..64 MiB)":                                         {"长期汇总编码字节硬上限（64 KiB..64 MiB）", "長期集計のエンコード済みバイト数上限（64 KiB..64 MiB）"},
	"hard pending record limit (1..1000000); bounds the in-memory index":                                       {"待发记录硬上限（1..1000000）；限制内存索引", "送信待ち記録の上限（1..1000000）。メモリー内索引も制限"},
	"how far back rollups reach, such as 24h, 7d or 90d (default a day of 5m, a week of 1h, 90 days of 1d)":    {"汇总回溯时长如 24h、7d、90d（默认：5m 一天、1h 一周、1d 九十天）", "集計の過去期間（24h、7d、90d など）。既定：5m は 1 日、1h は 1 週、1d は 90 日"},
	"idle heartbeat interval (1s..1m), capped at one third of observer stale_seconds":                          {"空闲心跳间隔（1s..1m），最多观测点 stale_seconds 的三分之一", "アイドル時心拍間隔（1s..1m）、観測点 stale_seconds の 3 分の 1 以下"},
	"incident ID; compare around its start":                                                                    {"事件 ID；比较开始前后", "インシデント ID。開始前後を比較"},
	"include raw TLS handshake source addresses in viewer snapshots (privacy-sensitive)":                       {"查看快照包含原始 TLS 握手来源地址（隐私敏感）", "閲覧スナップショットに TLS 接続元の生アドレスを含める（プライバシー情報）"},
	"initial observer view (default: all observers)":                                                           {"初始观测点视角（默认全部）", "初期観測点（既定はすべて）"},
	"initial scenario index, already in effect; x in the TUI lists names":                                      {"初始场景索引；终端按 x 列出场景名称", "初期シナリオ番号。TUI の x で名前を一覧表示"},
	"inspect a local running viewer instead of making a new connection":                                        {"检查运行中的本地查看端", "実行中のローカルビューアーを検査"},
	"kernel HARD cap incl. child processes (Linux cgroup v2 or Windows Job Object); unavailable fails startup": {"内核硬上限含子进程（Linux cgroup v2 或 Windows Job Object）；不可用则启动失败", "子プロセスを含むカーネル上限（Linux cgroup v2/Windows Job Object）。利用不可なら起動失敗"},
	"list saved client profile names, projects and active selection; then exit":                                {"列出保存的客户端名称、项目和当前选择后退出", "保存済みプロファイル名・プロジェクト・現在の選択を表示して終了"},
	"list template metadata as JSON":                                                                           {"以 JSON 列出模板元数据", "テンプレートメタデータを JSON 出力"},
	"local collector or worker data directory":                                                                 {"本地采集器或 worker 数据目录", "ローカルのコレクターまたは worker データディレクトリ"},
	"local default-off controller policy":                                                                      {"默认关闭的本地控制器策略", "既定で無効なローカルコントローラーポリシー"},
	"local default-off management acceptance policy":                                                           {"默认关闭的本地管理接收策略", "既定で無効なローカル管理受け入れポリシー"},
	"local execution context (required for once)":                                                              {"本地执行上下文（once 必需）", "ローカル実行コンテキスト（once で必須）"},
	"local inventory file, or - for stdin; no commands are executed":                                           {"本地清单文件，或 - 读取标准输入；不执行命令", "ローカルインベントリーファイル、または標準入力の -。コマンドは実行しません"},
	"local note for this token":                                                                                {"此令牌的本地备注", "このトークンのローカルメモ"},
	"local publisher root":                                                                                     {"本地发布者信任根", "ローカル発行者ルート"},
	"local topology JSON to edit (created on first save if missing)":                                           {"要编辑的本地拓扑 JSON（不存在则首次保存创建）", "編集するローカルトポロジー JSON（なければ初回保存で作成）"},
	"locally installed publisher root":                                                                         {"本地安装的发布者信任根", "ローカルに導入した発行者ルート"},
	"managed log backups (1..10)":                                                                              {"受管理日志备份数量（1..10）", "管理ログのバックアップ数（1..10）"},
	"manifest, publication, catalog or root":                                                                   {"类型：manifest、publication、catalog 或 root", "種類：manifest、publication、catalog、root"},
	"maximum retained raw history rows; per-check state tails retained separately":                             {"保留的原始历史行数上限；各检查状态尾部独立保留", "生履歴の最大保存行数。各チェックの末尾状態は別途保持"},
	"merge paused candidates into a reviewed topology":                                                         {"将暂停候选项合并到已审阅拓扑", "一時停止済み候補を確認済みトポロジーに統合"},
	"minimum journal bytes before checkpoint (1 KiB..128 MiB)":                                                 {"检查点前最小日志字节数（1 KiB..128 MiB）", "チェックポイント前の最小ジャーナルサイズ（1 KiB..128 MiB）"},
	"minimum permitted stable tag":                                                                             {"允许的最低稳定标签", "許可する最小の安定版タグ"},
	"monitor configuration root":                                                                               {"监控配置根目录", "モニター設定ルート"},
	"monotonically increasing catalog version":                                                                 {"单调递增的目录版本", "単調増加するカタログバージョン"},
	"new collector topology path":                                                                              {"新采集器拓扑路径", "新しいコレクタートポロジーパス"},
	"new manifest or publication receipt path":                                                                 {"新清单或发布回执路径", "新しいマニフェストまたは公開受領記録のパス"},
	"new metadata output file":                                                                                 {"新元数据输出文件", "新しいメタデータ出力ファイル"},
	"new private offline publisher key directory":                                                              {"新私密离线发布者密钥目录", "新しい非公開オフライン発行者鍵ディレクトリ"},
	"new private receipt file to review and sign":                                                              {"待审阅和签名的新私密回执文件", "確認・署名する新しい非公開受領ファイル"},
	"new signed envelope path":                                                                                 {"新签名封装路径", "新しい署名済みエンベロープのパス"},
	"new topology file; existing files are refused":                                                            {"新拓扑文件；拒绝已有文件", "新しいトポロジーファイル。既存ファイルは拒否"},
	"new topology path; omit for candidate report":                                                             {"新拓扑路径；省略则输出候选报告", "新しいトポロジーパス。省略時は候補レポート"},
	"new verified public root file":                                                                            {"新已验证公开根文件", "新しい検証済み公開ルートファイル"},
	"observer scope for a worker token":                                                                        {"worker 令牌的观测点范围", "worker トークンの観測点範囲"},
	"optional expiry timestamp in RFC3339":                                                                     {"可选过期时间（RFC3339）", "有効期限（任意、RFC3339）"},
	"optional reviewed topology to compare with the running process":                                           {"可选已审阅拓扑，用于对比运行进程", "実行中プロセスと比較する確認済みトポロジー（任意）"},
	"optional saved topo --json snapshot for migration comparison":                                             {"可选已保存 topo --json 快照，用于迁移比较", "移行比較用の保存済み topo --json スナップショット（任意）"},
	"overall first-attempt wait for direct and local reads (0..5m)":                                            {"直连和本地读取首次尝试的总体等待时长（0..5m）", "直接接続・ローカル読み取りの初回待機時間（0..5m）"},
	"pending connections per configured proxy IP (16..64)":                                                     {"每个配置代理 IP 的待处理连接数（16..64）", "設定済みプロキシ IP ごとの待機接続数（16..64）"},
	"permit a query on an HTTPS --url in the private topology":                                                 {"允许私密拓扑的 HTTPS --url 含查询参数", "非公開トポロジーの HTTPS --url のクエリを許可"},
	"permit an HTTPS website URL with a query":                                                                 {"允许 HTTPS 网站 URL 含查询参数", "クエリ付き HTTPS サイト URL を許可"},
	"trusted CA PEM file for an HTTPS direct source":                                                           {"HTTPS 直连来源的受信 CA PEM 文件", "HTTPS 直接接続ソースで信頼する CA PEM ファイル"},
	"explicitly allow HTTP for this direct source":                                                             {"明确允许此直连来源使用 HTTP", "この直接接続ソースで HTTP を明示的に許可"},
	"reauthenticate an existing direct source":                                                                 {"为已有直连来源重新认证", "既存の直接接続ソースを再認証"},
	"previous locally trusted publisher root":                                                                  {"此前本地信任的发布者根", "以前にローカルで信頼した発行者ルート"},
	"previous signed catalog for refresh":                                                                      {"用于刷新的此前签名目录", "更新用の以前の署名済みカタログ"},
	"print one snapshot without terminal control":                                                              {"打印一次快照，不使用终端控制", "端末制御なしでスナップショットを一度出力"},
	"print one synthetic snapshot and exit":                                                                    {"打印一次模拟快照后退出", "模擬スナップショットを一度出力して終了"},
	"print protocol, version, sources, visuals and metrics; then exit":                                         {"打印协议、版本、来源、显示方式和指标后退出", "プロトコル・バージョン・ソース・表示・メトリクスを出力して終了"},
	"private catalog signing key for refresh":                                                                  {"刷新目录用的私密签名密钥", "カタログ更新用の非公開署名鍵"},
	"private client credentials":                                                                               {"私密客户端凭据", "非公開クライアント認証情報"},
	"private collector authorization file":                                                                     {"私密采集器授权文件", "非公開コレクター認可ファイル"},
	"private direct configuration root":                                                                        {"私密直连配置根目录", "非公開直接接続設定ルート"},
	"private direct profile root":                                                                              {"私密直连配置根目录", "非公開直接接続プロファイルルート"},
	"private local runtime report (not a shareable diagnostic export)":                                         {"私密本地运行报告（不可作为公开诊断导出）", "非公開ローカル実行レポート（公開共有用の診断ではありません）"},
	"private local session directory":                                                                          {"私密本地会话目录", "非公開ローカルセッションディレクトリ"},
	"private source token/password file; never a command-line secret":                                          {"私密来源令牌/密码文件；不在命令行放秘密", "非公開ソーストークン・パスワードファイル（コマンド引数に秘密を入れない）"},
	"profile":                                                                         {"配置名称", "プロファイル"},
	"project ID for a new topology file":                                              {"新拓扑文件的项目 ID", "新しいトポロジーファイルのプロジェクト ID"},
	"proposed ingestion window":                                                       {"计划的接收时间窗口", "予定する受信期間"},
	"proposed raw history count limit":                                                {"计划的原始历史条数上限", "予定する生履歴件数上限"},
	"proposed receipt count limit":                                                    {"计划的回执条数上限", "予定する受領記録件数上限"},
	"proposed state budget, at most 128 MiB":                                          {"计划的状态预算，最多 128 MiB", "予定する状態予算、最大 128 MiB"},
	"publisher trust root":                                                            {"发布者信任根", "発行者の信頼ルート"},
	"report collector and worker agreement as JSON":                                   {"以 JSON 报告采集器和 worker 一致性", "コレクターと worker の一致状態を JSON 出力"},
	"required previous revision when applying":                                        {"应用时必需的先前修订", "適用時に必須の以前のリビジョン"},
	"reviewed deployment host for Compose published ports":                            {"Compose 发布端口使用的已审阅部署主机", "Compose 公開ポート用の確認済みデプロイ先ホスト"},
	"reviewed desired topology":                                                       {"已审阅的目标拓扑", "確認済みの目的トポロジー"},
	"reviewed local topology":                                                         {"已审阅本地拓扑", "確認済みローカルトポロジー"},
	"reviewed metadata JSON":                                                          {"已审阅元数据 JSON", "確認済みメタデータ JSON"},
	"reviewed proposed topology":                                                      {"已审阅候选拓扑", "確認済み候補トポロジー"},
	"reviewed replacement revision from --dry-run":                                    {"--dry-run 审阅的替换修订", "--dry-run で確認した置換リビジョン"},
	"reviewed replacement topology; batch local edits":                                {"已审阅替换拓扑；批量本地编辑", "確認済み置換トポロジー。ローカル一括編集"},
	"reviewed topology for validating token scopes":                                   {"验证令牌范围的已审阅拓扑", "トークン範囲検証用の確認済みトポロジー"},
	"root transition signed by both old and new root thresholds":                      {"由新旧根阈值共同签名的根变更", "旧・新ルート両方のしきい値で署名したルート移行"},
	"running viewer ID from topo sessions":                                            {"topo sessions 中运行的查看端 ID", "topo sessions の実行中ビューアー ID"},
	"saved GitHub draft release metadata":                                             {"已保存 GitHub 草稿发布元数据", "保存済み GitHub リリース下書きメタデータ"},
	"saved client credential file":                                                    {"已保存客户端凭据文件", "保存済みクライアント認証ファイル"},
	"saved client profile (resolved once at configuration)":                           {"已保存客户端配置（配置时解析一次）", "保存済みクライアントプロファイル（設定時に一度解決）"},
	"select a service's checks (at most 8)":                                           {"选择某服务的检查（最多 8 个）", "サービスのチェックを選択（最大 8 件）"},
	"source snapshot or collector data directory (live sources require --backup-dir)": {"来源快照或采集器数据目录（在线来源需 --backup-dir）", "ソースのスナップショットまたはデータディレクトリ（実行中は --backup-dir が必要）"},
	"ssh, compose (YAML or rendered JSON), or tailscale (status JSON)":                {"格式：ssh、compose（YAML 或渲染后的 JSON）、tailscale（状态 JSON）", "形式：ssh、compose（YAML または展開済み JSON）、tailscale（状態 JSON）"},
	"structured comparison with original coverage and contract metadata":              {"保留原始覆盖和契约元数据的结构化比较", "元の範囲と契約メタデータを含む構造化比較"},
	"target OS":                              {"目标操作系统", "対象 OS"},
	"target architecture":                    {"目标架构", "対象アーキテクチャ"},
	"template JSON to import; - reads stdin": {"要导入的模板 JSON；- 读取标准输入", "取り込むテンプレート JSON。- は標準入力"},
	"topology to render with synthetic evidence (default: built-in complex homelab)": {"使用模拟证据渲染的拓扑（默认内置复杂家庭实验室）", "模擬証拠で表示するトポロジー（既定は内蔵ホームラボ）"},
	"unique token name": {"唯一令牌名称", "一意のトークン名"},
	"validate replacement and report measurement changes without writing": {"验证替换并报告测量变化，不写入", "置換を検証し、書き込まず計測変更を報告"},
	"validate the change and list affected measurements without writing":  {"验证变更并列出受影响测量，不写入", "変更を検証し、書き込まず影響する計測を表示"},
	"verified exact tag commit":                                                               {"已验证精确标签提交", "検証済みの正確なタグコミット"},
	"viewer, worker, or product status":                                                       {"角色：viewer、worker 或产品状态", "役割：viewer、worker、プロダクト状態"},
	"wait up to 5m for the first current sample (0 takes one snapshot)":                       {"等待首个当前样本，最多 5m（0 仅获取一次快照）", "最初の有効サンプルを最大 5m 待つ（0 は一度だけ取得）"},
	"website HTTP(S) URL; generate a real check without making requests":                      {"网站 HTTP(S) URL；生成真实检查但不发请求", "サイトの HTTP(S) URL。要求を送らず実チェックを生成"},
	"website, direct or network":                                                              {"任务：website、direct 或 network", "タスク：website、direct、network"},
	"worker that will read the sources":                                                       {"读取这些来源的 worker", "ソースを読み取る worker"},
	"write a shareable diagnostic report without URLs or credentials":                         {"输出可分享的诊断报告，不含 URL 或凭据", "URL・認証情報なしの共有可能な診断レポートを出力"},
	"write the built-in topology JSON to stdout and exit":                                     {"将内置拓扑 JSON 写到标准输出后退出", "内蔵トポロジー JSON を標準出力して終了"},
	"saved client credentials":                                                                {"已保存的客户端凭据", "保存済みクライアント認証情報"},
	"saved profile (default active)":                                                          {"已保存的连接配置（默认当前配置）", "保存済みプロファイル（既定は現在の設定）"},
	"private file containing a temporary bearer token":                                        {"保存临时令牌的私密文件", "一時トークンを含む非公開ファイル"},
	"temporary collector URL override":                                                        {"临时覆盖采集器 URL", "コレクター URL の一時上書き"},
	"expected project ID; required without saved credentials":                                 {"预期项目 ID；没有保存凭据时必填", "期待するプロジェクト ID。保存済み認証情報がなければ必須"},
	"explicit consent for plaintext non-loopback URL":                                         {"明确允许非环回明文 URL", "ループバック以外の平文 URL を明示的に許可"},
	"custom trusted CA for an explicit server override":                                       {"显式覆盖服务器时信任的自定义 CA", "サーバー上書き時に信頼する独自 CA"},
	"read bearer token from stdin (no terminal required)":                                     {"从标准输入读取令牌（无需终端）", "標準入力からトークンを読み込む（端末不要）"},
	"save a reference to an environment variable containing the token":                        {"保存令牌环境变量的引用", "トークンを含む環境変数への参照を保存"},
	"explicitly allow plaintext non-loopback HTTP":                                            {"明确允许非环回明文 HTTP", "ループバック以外の平文 HTTP を明示的に許可"},
	"new private credential JSON path":                                                        {"新私密凭据 JSON 路径", "新しい非公開認証 JSON のパス"},
	"administrator-owned helper registration":                                                 {"管理员所有的辅助程序注册文件", "管理者所有のヘルパー登録ファイル"},
	"local policy with configuration acceptance disabled":                                     {"禁用配置接收的本地策略", "設定の受け入れを無効化したローカルポリシー"},
	"stopped installation data directory":                                                     {"已停止实例的数据目录", "停止済みインストールのデータディレクトリ"},
	"reviewed local topology to resume":                                                       {"用于恢复的已审阅本地拓扑", "再開する確認済みローカルトポロジー"},
	"new private directory for controller keys":                                               {"控制器密钥的新私密目录", "コントローラー鍵の新しい非公開ディレクトリ"},
	"controller identity":                                                                     {"控制器身份", "コントローラー識別情報"},
	"new absolute local policy path":                                                          {"新本地策略绝对路径", "新しいローカルポリシーの絶対パス"},
	"existing local policy path":                                                              {"已有本地策略路径", "既存のローカルポリシーパス"},
	"project":                                                                                 {"项目", "プロジェクト"},
	"observer":                                                                                {"观测点", "観測点"},
	"worker or collector":                                                                     {"角色：worker 或 collector", "役割：worker または collector"},
	"installation ID (random if omitted)":                                                     {"安装 ID（省略则随机生成）", "インストール ID（省略時はランダム）"},
	"controller ID":                                                                           {"控制器 ID", "コントローラー ID"},
	"HTTPS management origin":                                                                 {"HTTPS 管理源地址", "HTTPS 管理オリジン"},
	"private CA file":                                                                         {"私有 CA 文件", "プライベート CA ファイル"},
	"private management credential JSON":                                                      {"私密管理凭据 JSON", "非公開管理認証 JSON"},
	"locally verified controller trust":                                                       {"本地验证的控制器信任文件", "ローカルで検証したコントローラー信頼ファイル"},
	"reviewed configuration constraints":                                                      {"已审阅配置约束", "確認済み設定制約"},
	"require administrator-owned policy and trust":                                            {"要求策略和信任文件归管理员所有", "管理者所有のポリシーと信頼ファイルを要求"},
	"reviewed local software update policy":                                                   {"已审阅的本地软件更新策略", "確認済みローカルソフトウェア更新ポリシー"},
	"locally installed official publisher trust root":                                         {"本地安装的官方发布者信任根", "ローカルに導入した公式発行者の信頼ルート"},
	"absolute local policy path":                                                              {"本地策略绝对路径", "ローカルポリシーの絶対パス"},
	"config, updates or status":                                                               {"能力：config、updates 或 status", "機能：config、updates、status"},
	"reviewed local topology, required to enable configuration":                               {"已审阅本地拓扑；启用配置接收时必需", "確認済みローカルトポロジー。設定有効化時に必須"},
	"reviewed topology":                                                                       {"已审阅拓扑", "確認済みトポロジー"},
	"new absolute constraints file":                                                           {"新约束文件绝对路径", "新しい制約ファイルの絶対パス"},
	"explicit comma-separated destination networks for reviewed hostnames":                    {"已审阅主机名的目标网络，逗号分隔", "確認済みホスト名の宛先ネットワークをカンマ区切りで指定"},
	"permit reviewed checks to be disabled or removed":                                        {"允许暂停或移除已审阅检查", "確認済みチェックの無効化・削除を許可"},
	"additional reviewed topologies to authorize, comma separated":                            {"额外授权的已审阅拓扑，逗号分隔", "追加で許可する確認済みトポロジーをカンマ区切りで指定"},
	"controller policy":                                                                       {"控制器策略", "コントローラーポリシー"},
	"CA file":                                                                                 {"CA 文件", "CA ファイル"},
	"reviewed private deployment JSON; no credentials":                                        {"已审阅私密部署 JSON；不含凭据", "確認済み非公開デプロイ JSON（認証情報なし）"},
	"target platform; cross-platform bundles need --binary and absolute target paths":         {"目标平台；跨平台包需 --binary 和绝对目标路径", "対象プラットフォーム。別 OS 用には --binary と絶対宛先パスが必要"},
	"optional private CA PEM (worker/client; otherwise system trust or saved CA)":             {"可选私有 CA PEM；省略则使用系统信任或保存的 CA", "プライベート CA PEM（任意）。省略時はシステムまたは保存済み CA"},
	"absolute runtime directory; client defaults to OS config/topophany":                      {"运行目录绝对路径；client 默认 OS 配置目录/topophany", "実行ディレクトリの絶対パス。client の既定は OS 設定/topophany"},
	"use a separate service and default directories for this project and observer":            {"为此项目和观测点使用独立服务和默认目录", "このプロジェクトと観測点専用のサービスと既定ディレクトリを使用"},
	"matching target binary; defaults to this executable on native platform":                  {"匹配目标平台的二进制；本平台默认当前程序", "対象に対応するバイナリ。同じ OS では既定で現在の実行ファイル"},
	"additional comma-separated server certificate names/IPs":                                 {"额外服务器证书名称/IP，逗号分隔", "追加サーバー証明書名/IP をカンマ区切りで指定"},
	"original administrator server bundle containing the private CA":                          {"含私有 CA 的原始管理员服务器包", "プライベート CA を含む元の管理者サーバーバンドル"},
	"new private directory for the renewed server certificate and key":                        {"续期服务器证书和私钥的新私密目录", "更新したサーバー証明書・鍵の新しい非公開ディレクトリ"},
	"certificate lifetime in days (1..366, bounded by CA expiry)":                             {"证书有效天数（1..366，不超过 CA 到期日）", "証明書の有効日数（1..366、CA の期限内）"},
	"local default-off management policy":                                                     {"默认关闭的本地管理策略", "既定で無効なローカル管理ポリシー"},
	"reviewed LOCAL topology; never downloaded as executable work":                            {"已审阅本地拓扑；不会下载作为可执行任务", "確認済みローカルトポロジー。実行タスクとしてダウンロードしません"},
	"this executor's observer identity":                                                       {"此执行端的观测点身份", "この実行側の観測点識別情報"},
	"0600 worker credential file":                                                             {"权限为 0600 的 worker 凭据文件", "権限 0600 の worker 認証ファイル"},
	"credential profile (default active)":                                                     {"凭据配置（默认当前配置）", "認証プロファイル（既定は現在の設定）"},
	"exclusive durable outbox directory":                                                      {"独占持久化发件箱目录", "排他使用する永続送信箱ディレクトリ"},
	"bounded probe concurrency (1..32)":                                                       {"探针并发数（1..32）", "プローブの同時実行数（1..32）"},
	"stopped backup data directory; original contents are never rewritten":                    {"已停止的备份数据目录；不改写原始内容", "停止済みバックアップデータディレクトリ。元の内容は変更しません"},
	"matching reviewed topology":                                                              {"匹配的已审阅拓扑", "対応する確認済みトポロジー"},
	"optional collector auth file to validate":                                                {"可选的待验证采集器认证文件", "検証するコレクター認証ファイル（任意）"},
	"collector or worker":                                                                     {"角色：collector 或 worker", "役割：collector または worker"},
	"proposed collector state budget":                                                         {"计划的采集器状态预算", "予定するコレクター状態予算"},
	"proposed collector raw-history limit":                                                    {"计划的采集器原始历史上限", "予定するコレクター生履歴上限"},
	"proposed collector receipt limit":                                                        {"计划的采集器回执上限", "予定するコレクター受領記録上限"},
	"proposed collector ingestion window":                                                     {"计划的采集器接收时间窗口", "予定するコレクター受信期間"},
	"proposed worker outbox record limit":                                                     {"计划的 worker 发件箱记录上限", "予定する worker 送信箱件数上限"},
	"maximum bytes to copy to private scratch (1 MiB..8 GiB)":                                 {"复制到私密临时目录的字节上限（1 MiB..8 GiB）", "非公開一時領域にコピーする最大バイト数（1 MiB..8 GiB）"},
	"print the scenarios as JSON":                                                             {"以 JSON 输出场景", "シナリオを JSON で出力"},
	"named-view registry (default beside preferences)":                                        {"命名视图表（默认与偏好文件同目录）", "名前付きビュー一覧（既定は設定ファイルと同じ場所）"},
	"saved observer perspective":                                                              {"保存的观测点视角", "保存する観測点"},
	"open this view on synthetic evidence":                                                    {"以模拟证据打开此视图", "模擬証拠でこのビューを開く"},
	"initial text filter":                                                                     {"初始文本筛选", "初期テキストフィルター"},
	"group the Incidents tab by declared target":                                              {"按声明目标对事件页分组", "宣言された対象ごとにインシデントをまとめる"},
	"local startup preferences file (default OS config directory/topophany/preferences.json)": {"本地启动偏好文件（默认 OS 配置目录/topophany/preferences.json）", "ローカル起動設定（既定は OS 設定/topophany/preferences.json）"},
	"what the Overview shows first: network or products":                                      {"概览初始内容：network 或 products", "概要の初期表示：network または products"},
	"initial page: overview, topology, servers, services, paths, checks, incidents, observers, about": {"初始页面：overview、topology、servers、services、paths、checks、incidents、observers、about", "初期ページ：overview、topology、servers、services、paths、checks、incidents、observers、about"},
	"start with groups collapsed (default expanded)":                                                  {"启动时折叠分组（默认展开）", "起動時にグループを折りたたむ（既定は展開）"},
	"use equal-sized Servers cards":                                                                   {"使用等大小的服务器卡片", "サーバーカードを同じ大きさにする"},
	"show the Services tab as cards rather than a list":                                               {"服务页使用卡片视图", "サービスタブをカード表示"},
	"show maps without surrounding panels on Overview/Topology":                                       {"概览/拓扑地图隐藏周围面板", "概要/トポロジーの地図で周囲のパネルを隠す"},
	"initial map mode: auto, virtual, geo, network":                                                   {"初始地图模式：auto、virtual、geo、network", "初期地図モード：auto、virtual、geo、network"},
	"draw providers' logos; needs a Nerd Font in the terminal":                                        {"显示提供商图标；终端需 Nerd Font", "プロバイダーロゴを表示（端末に Nerd Font が必要）"},
	"Topophany — where your network stands, seen from where, and on what evidence":                    {"Topophany — 网络状态、观测视角与证据", "Topophany — ネットワークの状態、観測点、その証拠"},
	"diagnose enrollment and wait for the first sample":                                               {"诊断接入并等待首个样本", "登録状態を診断し最初のサンプルを待つ"},
	"guided website, direct resources or network setup":                                               {"引导配置网站、直连资源或网络", "サイト・直接接続リソース・ネットワークの設定ガイド"},
	"the whole UI on synthetic evidence; x switches scenarios":                                        {"用模拟证据体验界面；x 切换场景", "模擬データで画面を試す。x でシナリオを切り替え"},
	"a local demo: a topology, credentials and a collector to run":                                    {"生成本地演示拓扑、凭据和采集器启动配置", "ローカルデモのトポロジー・認証情報・起動設定を生成"},
	"prepare real website monitoring from this machine":                                               {"从本机准备真实网站监控", "このマシンから実際のサイト監視を準備"},
	"save and verify a connection to a collector":                                                     {"保存并验证采集器连接", "コレクター接続を保存・検証"},
	"open the TUI on the saved connection":                                                            {"使用保存的连接打开终端界面", "保存した接続で TUI を開く"},
	"list running local viewers":                                                                      {"列出运行中的本地查看端", "実行中のローカルビューアーを一覧表示"},
	"inspect exactly what that viewer displays":                                                       {"检查该查看端实际显示的内容", "指定ビューアーの実際の表示内容を確認"},
	"related incidents, evidence and next actions":                                                    {"关联事件、证据与下一步操作", "関連インシデント・証拠・次の操作"},
	"the Overview as text; its exit status says it too":                                               {"以文字和退出码表示概览状态", "概要をテキストと終了コードで表示"},
	"a tab, or the evidence behind one entry in it":                                                   {"显示页面或其中一项的证据", "タブまたは項目の証拠を表示"},
	"compare observers or incident before/after windows":                                              {"比较观测点或事件前后时间窗口", "観測点またはインシデント前後の期間を比較"},
	"a check's recent samples":                                                                        {"检查的近期样本", "チェックの最近のサンプル"},
	"how a check fared, hour by hour, from its rollups":                                               {"按小时汇总检查表现", "時間ごとのチェック集計を表示"},
	"one authenticated snapshot as JSON":                                                              {"以 JSON 输出一个认证后的快照", "認証済みスナップショットを JSON で出力"},
	"external source TUI without a collector":                                                         {"直接读取外部来源的终端界面", "外部ソースを直接読む TUI"},
	"list direct profiles (independent of client profiles)":                                           {"列出直连配置（与客户端配置独立）", "直接接続プロファイル一覧（クライアント設定とは独立）"},
	"bounded direct configuration API":                                                                {"有输入限制的直连配置 API", "入力制限付き直接接続設定 API"},
	"list this machine's own checks: a proxy engine, websites, ports, hosts":                          {"列出本机检查：代理内核、网站、端口、主机", "このマシンのチェック一覧：プロキシ・サイト・ポート・ホスト"},
	"save a local check":                                                                              {"保存本地检查", "ローカルチェックを保存"},
	"read the local checks from this machine":                                                         {"读取本机检查", "このマシンのローカルチェックを読む"},
	"open a terminal view of the local checks":                                                        {"打开本地检查终端视图", "ローカルチェックの端末ビューを開く"},
	"bounded local check configuration API":                                                           {"有输入限制的本地检查配置 API", "入力制限付きローカルチェック設定 API"},
	"read a temporary bearer token from stdin":                                                        {"从标准输入读取临时令牌", "標準入力から一時トークンを読み込む"},
	"read a temporary token from a private file":                                                      {"从私密文件读取临时令牌", "非公開ファイルから一時トークンを読み込む"},
	"run a collector, optionally with checks of its own":                                              {"运行采集器，可同时执行本机检查", "コレクターを起動し、任意で自身のチェックも実行"},
	"run a reviewed topology's checks from this machine":                                              {"在本机执行已审阅拓扑的检查", "確認済みトポロジーのチェックをこのマシンで実行"},
	"host a role under Windows Service Control Manager":                                               {"通过 Windows 服务控制管理器运行角色", "Windows SCM で役割を実行"},
	"run local checks once; write observations as JSON":                                               {"执行一次本地检查并以 JSON 输出", "ローカルチェックを一度実行し JSON 出力"},
	"review an offline paused inventory":                                                              {"审阅离线导入的暂停清单", "オフラインの一時停止済みインベントリーを確認"},
	"choose a reviewed, paused starter topology":                                                      {"选择已审阅且暂停的入门拓扑", "確認済み・一時停止済みの初期トポロジーを選択"},
	"add, edit and delete topology entities in a TUI":                                                 {"在终端界面增删改拓扑实体", "TUI でトポロジー要素を追加・編集・削除"},
	"check a topology; print revision and coverage hints":                                             {"验证拓扑，打印修订和覆盖提示", "トポロジーを検証し、リビジョンと範囲のヒントを表示"},
	"emit structured command errors on stderr":                                                        {"向标准错误输出结构化命令错误", "標準エラーに構造化エラーを出力"},
	"inspect or edit address definitions; report changed checks":                                      {"查看或编辑地址定义并报告受影响检查", "アドレス定義を表示・編集し、変更されたチェックを報告"},
	"export a redacted topology":                                                                      {"导出已脱敏拓扑", "機密を除去したトポロジーを出力"},
	"opt-in configuration delivery and verified release updates":                                      {"显式启用配置分发与已验证版本更新", "明示的に有効化する設定配布と検証済み更新"},
	"make a private server, worker or client bundle":                                                  {"创建私密 server、worker 或 client 包", "非公開の server・worker・client バンドルを作成"},
	"issue a new collector certificate under the bundle's CA":                                         {"使用包内 CA 签发新采集器证书", "バンドルの CA で新しいコレクター証明書を発行"},
	"request a live collector backup":                                                                 {"请求在线采集器备份", "オンラインのコレクターバックアップを要求"},
	"backfill observations, rollups and incidents (use --live for a running destination)":             {"回填观测、汇总与事件（目标运行中用 --live）", "観測・集計・インシデントを補完（稼働中の宛先は --live）"},
	"install a reviewed bundle (--dry-run, --rollback DIR)":                                           {"安装已审阅包（--dry-run、--rollback DIR）", "確認済みバンドルをインストール（--dry-run、--rollback DIR）"},
	"inspect notification delivery without exposing URLs":                                             {"检查通知投递而不暴露 URL", "URL を公開せず通知送信状態を確認"},
	"explicitly test one configured notification destination":                                         {"显式测试一个通知目标", "設定した通知先を明示的にテスト"},
	"verify recovery in an isolated copy with this binary":                                            {"用当前二进制在隔离副本验证恢复", "このバイナリで隔離コピーの復旧を検証"},
	"inspect private local process revision and lease":                                                {"检查本机私密进程修订和租约", "ローカルの非公開プロセスのリビジョンとリースを確認"},
	"inspect configuration agreement at every collector address":                                      {"检查各采集器地址的配置一致性", "各コレクターの設定一致を確認"},
	"preflight collector storage before a migration":                                                  {"迁移前检查采集器存储预算", "移行前にコレクターのストレージを確認"},
	"make a random bearer token and its hash":                                                         {"生成随机令牌及哈希", "ランダムなトークンとハッシュを生成"},
	"manage local collector token hashes and scopes":                                                  {"管理本地采集器令牌哈希和权限范围", "ローカルのコレクタートークンハッシュと権限を管理"},
	"configure and run persistent display panels":                                                     {"配置和运行持久显示面板", "常設表示パネルを設定・実行"},
	"stream requested panels as NDJSON; --capabilities lists support":                                 {"以 NDJSON 流输出面板；--capabilities 列出能力", "パネルを NDJSON 配信。--capabilities で対応機能を表示"},
	"manage saved client profiles":                                                                    {"管理保存的客户端配置", "保存済みクライアントプロファイルを管理"},
	"named local views with perspective and filters":                                                  {"保存含视角和筛选的命名视图", "観測点とフィルターを含む名前付きビュー"},
	"the TUI's saved startup defaults":                                                                {"终端界面保存的启动默认值", "TUI の保存済み起動設定"},
	"print the version":                                                                               {"打印版本", "バージョンを表示"},

	"optional new check ID": {"可选的新检查 ID", "新規チェック ID（任意）"},
	"check display name":    {"检查显示名称", "チェック表示名"},
	"probe type: http, tcp, tls, icmp, host, dns, tailscale, wireguard or cloudflared": {"探针类型：http、tcp、tls、icmp、host、dns、tailscale、wireguard 或 cloudflared", "プローブ種別：http、tcp、tls、icmp、host、dns、tailscale、wireguard、cloudflared"},
	"check interval in seconds":                                     {"检查间隔（秒）", "チェック間隔（秒）"},
	"timeout in seconds":                                            {"超时（秒）", "タイムアウト（秒）"},
	"expected HTTP status":                                          {"预期 HTTP 状态码", "期待する HTTP ステータス"},
	"record name for a DNS check":                                   {"DNS 检查的记录名称", "DNS チェックのレコード名"},
	"DNS record type (defaults to A)":                               {"DNS 记录类型（默认 A）", "DNS レコード種別（既定 A）"},
	"udp, tcp, dot or doh":                                          {"协议：udp、tcp、dot 或 doh", "プロトコル：udp、tcp、dot、doh"},
	"peer name for Tailscale or public key for WireGuard":           {"Tailscale 对端名称或 WireGuard 公钥", "Tailscale ピア名または WireGuard 公開鍵"},
	"WireGuard interface":                                           {"WireGuard 接口", "WireGuard インターフェース"},
	"absolute path to a private CA for a TLS check":                 {"TLS 检查私有 CA 的绝对路径", "TLS チェックのプライベート CA の絶対パス"},
	"destination state budget":                                      {"目标状态存储预算", "宛先の状態保存予算"},
	"destination rollup budget":                                     {"目标汇总存储预算", "宛先の集計保存予算"},
	"reviewed local topology JSON":                                  {"已审阅的本地拓扑 JSON", "確認済みローカルトポロジー JSON"},
	"0600 collector token-hash configuration":                       {"权限为 0600 的采集器令牌哈希配置", "権限 0600 のコレクタートークンハッシュ設定"},
	"0600 webhook configuration; no alerts when empty":              {"权限为 0600 的 webhook 配置；留空不发送告警", "権限 0600 の webhook 設定。空の場合は通知なし"},
	"exclusive local journal directory":                             {"独占的本地日志目录", "排他使用するローカルジャーナルディレクトリ"},
	"write live collector backups to this directory":                {"将在线采集器备份写入此目录", "オンラインのコレクターバックアップの保存先"},
	"live backup interval (at least 1m)":                            {"在线备份间隔（至少 1m）", "オンラインバックアップ間隔（最短 1m）"},
	"collector listen address":                                      {"采集器监听地址", "コレクターの待受アドレス"},
	"visible collector instance ID":                                 {"可见的采集器实例 ID", "表示するコレクターインスタンス ID"},
	"optional local observer ID; otherwise collect only":            {"可选本地观测点 ID；省略则仅接收数据", "ローカル観測点 ID（任意）。省略時は受信のみ"},
	"bounded local probe concurrency (1..32)":                       {"本地探针并发数（1..32）", "ローカルプローブの同時実行数（1..32）"},
	"PEM server certificate":                                        {"PEM 服务器证书", "PEM サーバー証明書"},
	"PEM server private key":                                        {"PEM 服务器私钥", "PEM サーバー秘密鍵"},
	"allow TLS file symlinks confined to this directory":            {"允许限制在此目录内的 TLS 文件符号链接", "このディレクトリ内に限定した TLS ファイルのシンボリックリンクを許可"},
	"raw history/receipt retention and maximum accepted sample age": {"原始历史和回执保留期限及接收样本的最长年龄", "生履歴・受領記録の保存期間と受信可能なサンプルの最大経過時間"},
	"maximum deduplication receipts":                                {"去重回执数量上限", "重複排除受領記録の上限"},
	"read rollups in slots of 5m, 1h or 1d instead of samples":      {"按 5m、1h 或 1d 读取汇总而非原始样本", "生サンプルではなく 5m・1h・1d の集計を読み込む"},

	"absolute private local check configuration root":                          {"本地检查私密配置的绝对路径", "ローカルチェックの非公開設定ルートの絶対パス"},
	"absolute private direct configuration root":                               {"直连私密配置的绝对路径", "直接接続の非公開設定ルートの絶対パス"},
	"print JSON (list)":                                                        {"以 JSON 输出列表", "一覧を JSON で出力"},
	"read one bounded JSON request through EOF":                                {"从标准输入读取一个有大小限制的 JSON 请求直到 EOF", "標準入力から EOF までサイズ制限付き JSON リクエストを読み込む"},
	"collector data directory (status)":                                        {"采集器数据目录（状态）", "コレクターのデータディレクトリ（状態）"},
	"private alerts configuration (test)":                                      {"私密告警配置（测试）", "非公開の通知設定（テスト）"},
	"reviewed topology for validating alert routes":                            {"用于验证告警路由的已审阅拓扑", "通知経路を検証する確認済みトポロジー"},
	"one webhook ID to test":                                                   {"要测试的一个 webhook ID", "テストする webhook ID"},
	"manual notification quiet duration, up to 24h":                            {"手动静默通知的时长，最长 24h", "通知を手動で停止する期間、最大 24h"},
	"notification quiet mode: delay or suppress (quiet)":                       {"通知静默模式：delay 延后或 suppress 抑制", "通知停止モード：delay（延期）または suppress（抑止）"},
	"preview a quiet/resume change without writing":                            {"预览静默或恢复变更，不写入", "通知停止・再開の変更を書き込まずに確認"},
	"structured status without webhook URLs or credentials":                    {"输出不含 webhook URL 或凭据的结构化状态", "webhook URL や認証情報を含まない構造化状態"},
	"apply to a running destination collector":                                 {"应用到运行中的目标采集器", "実行中の宛先コレクターに適用"},
	"maximum wait for a live snapshot or sync receipt":                         {"等待在线快照或同步回执的最长时间", "オンラインスナップショットまたは同期結果の最大待機時間"},
	"use the source for conflicting sealed buckets of equal width":             {"同宽度封存桶冲突时采用来源数据", "同じ幅の確定済みバケットが競合した場合はソースを採用"},
	"stopped source collector snapshot or data directory":                      {"已停止的来源采集器快照或数据目录", "停止済みソースコレクターのスナップショットまたはデータディレクトリ"},
	"stopped destination collector data directory":                             {"已停止的目标采集器数据目录", "停止済み宛先コレクターのデータディレクトリ"},
	"destination's reviewed topology":                                          {"目标采集器已审阅的拓扑", "宛先の確認済みトポロジー"},
	"destination collector retention":                                          {"目标采集器保留期限", "宛先コレクターの保存期間"},
	"destination raw history limit":                                            {"目标原始历史条数上限", "宛先の生履歴件数上限"},
	"destination receipt limit":                                                {"目标回执数量上限", "宛先の受領記録数上限"},
	"optional earliest original sample timestamp (RFC3339)":                    {"可选的最早原始采样时间（RFC3339）", "最も古い元の計測時刻（任意、RFC3339）"},
	"data directory of a running collector configured with --backup-dir":       {"已配置 --backup-dir 的运行中采集器数据目录", "--backup-dir を設定した実行中コレクターのデータディレクトリ"},
	"maximum wait for the backup (1s..5m)":                                     {"等待备份的最长时间（1s..5m）", "バックアップの最大待機時間（1s..5m）"},
	"server, worker or client":                                                 {"角色：server、worker 或 client", "役割：server、worker または client"},
	"NEW private deployment bundle directory":                                  {"新建私密部署包目录", "新規の非公開デプロイバンドルディレクトリ"},
	"reviewed topology (server/worker)":                                        {"已审阅的拓扑（server/worker）", "確認済みトポロジー（server/worker）"},
	"collector HTTPS origin URL":                                               {"采集器 HTTPS 源地址", "コレクターの HTTPS オリジン URL"},
	"project ID (client)":                                                      {"项目 ID（client）", "プロジェクト ID（client）"},
	"worker or optional server observer ID":                                    {"worker 或可选的 server 观测点 ID", "worker または任意の server 観測点 ID"},
	"existing enrollment credentials instead of --token-stdin":                 {"已有注册凭据，替代 --token-stdin", "--token-stdin の代わりに既存の登録認証情報を使用"},
	"absolute collector/outbox directory":                                      {"采集器或发件箱目录的绝对路径", "コレクター・送信箱ディレクトリの絶対パス"},
	"unprivileged service user (Unix)":                                         {"非特权服务用户（Unix）", "非特権サービスユーザー（Unix）"},
	"read a private enrollment/viewer token from stdin":                        {"从标准输入读取私密注册或查看令牌", "標準入力から非公開の登録・閲覧トークンを読み込む"},
	"prompt for missing non-secret setup values":                               {"交互询问缺少的非机密设置", "不足している非機密の設定を対話で入力"},
	"reviewed local installation bundle":                                       {"已审阅的本地安装包", "確認済みのローカルインストールバンドル"},
	"restore a private installer backup":                                       {"恢复私密安装备份", "非公開のインストールバックアップを復元"},
	"verify payloads and print installation paths without writing":             {"验证内容并打印安装路径，不写入", "内容を検証し、書き込まずにインストール先を表示"},
	"bundle receipt retained from --dry-run review":                            {"--dry-run 审阅时保留的包回执", "--dry-run 確認時に保存したバンドル受領値"},
	"verify TLS, project and role credentials before installing worker/client": {"安装 worker/client 前验证 TLS、项目和角色凭据", "worker/client のインストール前に TLS・プロジェクト・役割認証を検証"},
	"Get started":                            {"快速开始", "はじめに"},
	"Read what the TUI shows":                {"读取观测结果", "観測結果を確認する"},
	"Run":                                    {"运行采集器和 Worker", "Collector と Worker を実行する"},
	"Describe your network":                  {"配置拓扑", "トポロジーを設定する"},
	"Deploy":                                 {"部署", "デプロイ"},
	"Settings":                               {"设置", "設定"},
	"interface language: en, zh or ja":       {"界面语言，可选 en、zh、ja", "表示言語。en、zh、ja から選択"},
	"observer view (default all)":            {"观测点视角，默认为全部", "観測点を指定。既定ではすべて"},
	"print the view as JSON":                 {"以 JSON 输出视图", "ビューを JSON で出力"},
	"destination credential file":            {"保存凭据的文件", "認証情報の保存先"},
	"profile name to create/update":          {"要创建或更新的连接配置名称", "作成または更新する接続プロファイル名"},
	"HTTPS collector URL":                    {"采集器的 HTTPS URL", "Collector の HTTPS URL"},
	"expected project identity (required)":   {"预期的项目 ID（必填）", "接続先プロジェクト ID（必須）"},
	"private file containing a bearer token": {"保存 Bearer 令牌的私有文件", "Bearer トークンを保存した非公開ファイル"},
	"custom trusted server CA":               {"用于验证服务器的私有 CA", "サーバー認証に用いるプライベート CA"},
	"samples to read, newest first (1..500)": {"读取的样本数量（1…500），最新在前", "読み取るサンプル数（1～500）。新しい順"},
	"registered Windows service name":        {"已注册的 Windows 服务名称", "登録済みの Windows サービス名"},
}

func helpLocale(language string) int {
	switch language {
	case "zh":
		return 0
	case "ja":
		return 1
	default:
		return -1
	}
}

func localizedRootHelp(language string) string {
	index := helpLocale(language)
	if index < 0 {
		return help
	}
	commands, _, _ := strings.Cut(help, "status, show and history")
	lines := strings.Split(commands, "\n")
	for i, line := range lines {
		if translated, ok := helpWords[line]; ok {
			lines[i] = translated[index]
			continue
		}
		// A command and its description are separated by at least two spaces.
		// Keep command syntax exactly as documented.
		trimmed := strings.TrimLeft(line, " ")
		if gap := strings.Index(trimmed, "  "); gap >= 0 {
			description := strings.TrimSpace(trimmed[gap:])
			if translated, ok := helpWords[description]; ok {
				lines[i] = strings.TrimSuffix(line, description) + translated[index]
			}
		} else if translated, ok := helpWords[trimmed]; ok {
			lines[i] = strings.TrimSuffix(line, trimmed) + translated[index]
		}
	}
	return strings.Join(lines, "\n") + localizedHelpDetails[index]
}

func localizeUsage(f *flag.FlagSet) {
	defaultUsage := f.Usage
	f.Usage = func() {
		language := localeLanguage()
		if lang := f.Lookup("lang"); lang != nil {
			language = lang.Value.String()
		}
		index := helpLocale(language)
		if index < 0 {
			defaultUsage()
			return
		}
		prefix := [2]string{"用法", "使い方"}
		name := f.Name()
		if name != "topo" {
			name = "topo " + name
		}
		fmt.Fprintf(f.Output(), "%s %s %s\n", prefix[index], name, [2]string{"[选项]", "[オプション]"}[index])
		// Only descriptions are localized. Flag names, defaults and explicit
		// backquoted metavariables still come from the standard flag package.
		original := make(map[*flag.Flag]string)
		f.VisitAll(func(option *flag.Flag) {
			if translated, ok := helpWords[option.Usage]; ok {
				original[option] = option.Usage
				option.Usage = translated[index]
			}
		})
		defer func() {
			for option, usage := range original {
				option.Usage = usage
			}
		}()
		f.PrintDefaults()
	}
}

// localizedSyntax only handles application-owned help syntax, never command
// output or errors returned by a remote collector.
func localizedSyntax(s string) string {
	index := helpLocale(localeLanguage())
	if index < 0 {
		return s
	}
	s = strings.ReplaceAll(s, "Usage:", [2]string{"用法：", "使い方："}[index])
	s = strings.ReplaceAll(s, "[options]", [2]string{"[选项]", "[オプション]"}[index])
	s = strings.ReplaceAll(s, "Set flags:", [2]string{"设置选项：", "設定オプション："}[index])
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if pair, ok := helpWords[line]; ok {
			lines[i] = pair[index]
		}
	}
	return strings.Join(lines, "\n")
}

var localizedHelpDetails = [2]string{
	`status、show、history 以文字或 --json 输出观测结果。TAB 可选 overview、topology、
servers、services、paths、checks、incidents、observers、map、products。
status 退出码：0 当前检查全部通过；2 需要处理；3 缺少当前证据；4 无采集器响应。
用 topo preview [--scenario N] status（或 show、history）读取模拟证据；
topo preview scenarios 列出场景。--lang en|zh|ja 选择语言，默认采用
TOPO_LANG、LC_ALL、LC_MESSAGES 或 LANG。

直连支持 --json、status、show 和 monitor configure/run。资源来源报告 CPU、内存和磁盘，
Uptime Kuma 报告监控项状态与心跳时间。单次读取默认最多等待 15s，可用 --wait 修改。
直连历史返回 history_unsupported_in_direct_mode。--direct-root ABS_PATH
仅覆盖私密直连配置目录。配置 API 1 见 docs/DIRECT.md。

终端操作：1–9 或 Tab 切页，↑↓ 或 jk 移动，Enter 证据，/ 筛选，v 观测点，
m z f p 地图，P 产品视图，r 刷新，逗号设置，? 关于，q 退出；也支持鼠标。
编辑器：a 添加，A 应用，e 编辑，d 删除，I 重命名 ID，S 来源，R 地址，
Space 暂停/启用检查，u 撤销，Ctrl-S 保存。演示：x 场景，D 调试叠层。

启动参数仅覆盖本次设置：--mode network|products、--page PAGE、
--map-mode auto|virtual|geo|network、--groups-collapsed、--uniform-cards、
--service-cards、--full-map、--nerd-font-icons（布尔选项均支持 =false）、
--preferences PATH。设置页面可应用本次或保存为以后启动的默认值，例如：
  topo preferences set --page servers --uniform-cards=true

凭据和偏好位于操作系统用户配置目录的 topophany/ 下。
topo COMMAND --help 查看选项。监控不会修改路由、代理策略或 TUN 设置。
服务更新需要本地显式接受管理。部署和恢复步骤见 docs/OPERATIONS.zh.md。
`,
	`status、show、history は観測結果をテキストまたは --json で出力します。
TAB は overview、topology、servers、services、paths、checks、incidents、
observers、map、products です。status の終了コード：0 正常、2 要対応、
3 現在の証拠なし、4 コレクター応答なし。
topo preview [--scenario N] status（show、history も可）は模擬証拠を読み、
topo preview scenarios はシナリオを表示します。--lang en|zh|ja で言語を選択し、
既定では TOPO_LANG、LC_ALL、LC_MESSAGES、LANG を参照します。

直接接続も --json、status、show、monitor configure/run に対応します。
リソースソースは CPU・メモリー・ディスクを、Uptime Kuma は監視状態とハートビート時刻を報告します。
単発読み取りは既定で最大 15s（--wait で変更）。直接接続の履歴は
history_unsupported_in_direct_mode を返します。--direct-root ABS_PATH
は非公開の直接接続設定ルートだけを変更します。API 1 は docs/DIRECT.md を参照。

端末操作：1–9 または Tab でタブ、↑↓ または jk で移動、Enter で証拠、
/ で絞り込み、v で観測点、m z f p で地図、P で製品、r で更新、
カンマで設定、? で情報、q で終了。マウスにも対応します。
編集：a 追加、A アプリ、e 編集、d 削除、I ID 変更、S ソース、R アドレス、
Space チェック停止/有効化、u 取り消し、Ctrl-S 保存。デモ：x シナリオ、D デバッグ。

起動引数は今回だけ設定を上書きします：--mode network|products、--page PAGE、
--map-mode auto|virtual|geo|network、--groups-collapsed、--uniform-cards、
--service-cards、--full-map、--nerd-font-icons（真偽値は =false も可）、
--preferences PATH。設定画面では今回だけ適用するか、次回用に保存できます。
  topo preferences set --page servers --uniform-cards=true

認証情報と設定は OS ユーザー設定ディレクトリの topophany/ に保存します。
topo COMMAND --help で引数を確認します。監視は経路・プロキシポリシー・TUN を
変更しません。サービス更新はローカルで管理を明示的に許可する必要があります。
デプロイと復旧の手順は docs/OPERATIONS.ja.md を参照してください。
`,
}

func cliText(text string) string {
	return cliTextFor(localeLanguage(), text)
}

func cliTextFor(language, text string) string {
	index := helpLocale(language)
	if index >= 0 {
		if pair, ok := helpWords[text]; ok {
			return pair[index]
		}
	}
	return text
}
