# ネイティブ環境のデプロイと運用

[利用ガイド](GUIDE.ja.md) · [中文](OPERATIONS.zh.md) · [English](OPERATIONS.md)

以下の大文字のパス、ID、受領値は自分の環境の値に置き換えます。設定、トークン、
秘密鍵、バックアップは実行アカウントと管理者だけが読めるようにしてください。
Unix の非公開ファイルは `chmod 600`、ディレクトリは `chmod 700` にします。
`TOPO_LANG=ja topo COMMAND --help` で日本語のヘルプを表示します。JSON キー、
状態コード、外部の証拠は元の値を保持します。

## インストール、確認、再読み込み

`topo setup` または `topo init --url https://example.com/health --dir website`
で開始し、生成した topology.json を確認して、表示されたコマンドで起動します。
本番の役割別バンドルは次のように作成します。

```sh
topo init --role server --config topology.json --dir server-bundle
topo install --bundle server-bundle --dry-run
topo install --bundle server-bundle --bundle-sha256 REVIEW_RECEIPT
```

dry-run が返した受領値全体を保存します。内容が変わった場合は再確認が必要です。
Linux/macOS のサービス登録には管理者権限を使いますが、サービスは root 以外の
ユーザーで動かします。worker は `--role worker --observer ID` を指定し、
`--credentials FILE` または `--token-stdin` で登録認証情報を渡します。
`--named-worker` は同じマシンの複数観測点に異なるサービス名を割り当てます。
各 worker のインストール先と outbox は別々にします。別 OS 向けには
`--platform`、対応する `--binary`、インストール先とデータの絶対パスも必要です。

```sh
topo validate --config topology.json
sudo systemctl reload topophany-server
topo rollout --config topology.json --json
topo runtime --data COLLECTOR_DATA --config topology.json --json
topo doctor --credentials credentials.json --wait 90s
```

サービス名はインストーラーの出力に合わせます。Unix では対象プロセスに
`kill -HUP PID` も使えます。コレクターはトポロジー、auth、alerts、TLS 証明書対を、
worker はトポロジー、送信認証情報、CA を再読み込みします。失敗時は元の設定を
維持して理由をログに残します。管理対象インスタンスは割り当てられたトポロジーを
保ち、ローカル認証情報などを再読み込みします。起動引数を変える場合は再起動が
必要です。rollout は公開契約と worker の報告を比較し、runtime はローカルの
非公開プロセス情報を比較します。runtime の出力は公開共有用ではありません。
`topo install --rollback BACKUP` には表示された
`INSTALL_DIR/.backups/install-*` を渡します。`.backups/rollback.key` も保持し、
バックアップを移動・変更しないでください。ロールバックは履歴 DB を移行しません。

## コントロールプレーンの再読み込み

独立・組み込みコントローラーは、ポリシーと参照ファイルを更新してから SIGHUP で
再読み込みできます。コントローラーホストで `kill -HUP CONTROLLER_PID` を実行し、
ログと登録ノード状態を確認します。インストール一覧、管理認証情報、署名鍵、TLS
証明書対、発行者更新信頼を検証してから新しい設定を有効化します。既存登録の
sequence と generation は保持され、番号をリセットしません。登録削除は保留中の
命令を取り消します。再登録には同じプロジェクト・役割・観測点と新しいノード
セッションが必要です。`enabled:false` は現在の待受で管理要求を停止し、SIGHUP で
再有効化できます。待受アドレス、controller ID、データディレクトリ、authority epoch
の変更には再起動または別途用意したコントローラーが必要です。観測用 auth.json と
管理用認証情報を混用しないでください。

## Windows SCM

新しいバンドルは専用の仮想サービスアカウントで自動起動するネイティブ SCM
サービスを登録し、昇格した管理者権限が必要です。アカウントは自身の実行ファイルと
役割設定を読み取り・実行し、自身のデータディレクトリだけを完全制御します。
クライアント認証情報とロールバック秘密は対象外です。旧ログオンタスクは対応する
インストールバックアップから復元できます。手動登録では「サービスとしてログオン」
が許可された専用の非管理者アカウントに同じ原則で権限を与えます。同じデータを使う
既存プロセスを停止し、管理者 PowerShell で登録します。

```powershell
$account = Get-Credential '.\topophany-worker'
$bin = '"C:\Program Files\Topophany\topo.exe" windows-service --name TopophanyWorker -- worker --observer office --config "C:\ProgramData\Topophany\topology.json" --credentials "C:\ProgramData\Topophany\worker-credentials.json" --data "C:\ProgramData\Topophany\worker-data"'
New-Service -Name TopophanyWorker -BinaryPathName $bin -Credential $account -StartupType Automatic
Start-Service TopophanyWorker
Get-Service TopophanyWorker
Stop-Service TopophanyWorker
```

`--name` と登録名を一致させます。コレクターは `serve` とその引数に置き換えます。
SCM の停止は通常の終了を待ちます。変更後は Stop-Service/Start-Service で再起動し、
ログと doctor の実サンプルで確認します。

## 通知の言語、経路、停止

非公開の alerts.json を作り、URL を自分の通知先に置き換えます。

```json
{"schema":1,"webhooks":[{"id":"ops","language":"ja","format":"json","url":"https://alerts.example.com/hook","events":["incidents","observers"],"repeat_seconds":3600}]}
```

`serve --alerts alerts.json` で起動します。ntfy、slack、discord、telegram、bark、
feishu、wecom、dingtalk、gotify、pushover、pagerduty、smtp も対応しており、それぞれ
の宛先と認証設定が必要です。`language` は en/zh/ja で、表示文だけを変更し、
イベントの識別情報は変えません。`url_env` と `bearer_env` はサービス環境から
秘密を読み取ります。公開トポロジーに認証情報を入れないでください。

```sh
topo alerts test --config topology.json --alerts alerts.json --webhook ops
topo alerts status --data COLLECTOR_DATA --json
topo alerts quiet --config topology.json --alerts alerts.json --webhook ops --for 30m --mode suppress
topo alerts resume --config topology.json --alerts alerts.json --webhook ops
```

test は実際に送信します。quiet/resume 後はコレクターを再読み込みします。
delay は延期、suppress は停止期間中の新しい通知を抑止します。プローブと
イベント記録は続きます。状態には待機件数、失敗した宛先、キューの保存状態が
含まれます。通知の失敗は監視対象の障害ではありません。重複送信は起こり得るため、
受信側でイベント識別情報を使って重複排除します。
`services`、`applications`、`environments`、`nodes`、`node_groups`、`severities`
で経路を絞り込みます。重大度は critical/warning/info です。
`group_by_target` は同じ対象を関連付け、`inhibit_dependencies` は依存関係から
生じる二次通知を抑止しますが元のイベントは消しません。`escalation_seconds`、
`repeat_seconds`、`flap_seconds` はエスカレーション、繰り返し、フラップを制御
します。二重コレクターは異なるインスタンス ID と `primary_instance`、`failover`
を設定します。待機系は主系が継続して応答しない場合に引き継ぎます。ネットワーク
分断時には二重通知が起こり得ます。

## オンラインバックアップ、復旧、履歴同期

起動時に `--backup-dir BACKUP_ROOT --backup-every 24h` を指定します。

```sh
topo backup --data COLLECTOR_DATA --wait 30s
topo recovery --data SNAPSHOT_DIR --config topology.json --auth auth.json
```

backup は実際の保存先を表示します。recovery は隔離した非公開コピーで検証し、
プローブや通知は起動しません。実環境と同じストレージ予算を渡します。対応する
設定、認証情報、証明書も別に保存します。実際の復旧では対象コレクターを停止し、
元のデータを保持して、検証済みスナップショットを新しい非公開データディレクトリ
にコピーします。対応する設定で起動し doctor/status で確認します。書き込み中の
ディレクトリの単純コピーを整合性のあるバックアップとして扱わないでください。

```sh
# 宛先を停止してオフライン取り込み
topo sync --from SNAPSHOT_DIR --to REPLICA_DATA --config topology.json
# 宛先を動かしたまま取り込み、完了を待機
topo sync --live --from PRIMARY_DATA --to REPLICA_DATA --config topology.json --wait 1m
```

ソースが実行中ならオンラインバックアップの設定が必要で、まず整合性のある
スナップショットを要求します。両者のコレクター ID は異なり、プロジェクトと
計測契約は一致する必要があります。生サンプルは元の時刻を保ち、宛先の保存期間内
で契約が一致するものだけを取り込みます。集計履歴と終了したインシデントも補完
できます。欠測を正常に置き換えません。同じ幅の確定済みバケットが競合した場合は
既定で宛先を保持し競合数を報告します。確認後に `--prefer-source-archive` を
明示した場合のみソースを採用します。`--since RFC3339` は開始時刻を制限します。
`--retention`、`--max-history`、`--max-receipts`、`--state-bytes`、
`--rollup-bytes` を宛先の予算に合わせ、返された件数と履歴を確認します。

```sh
topo history CHECK --step 1h --span 7d --lang ja
topo compare --checks CHECK_A,CHECK_B --step 5m --span 1h
```

### サービスアカウントの権限とレプリカの協調

オンライン backup/sync はデータディレクトリ内の非公開ローカル要求・受領記録で
サービスと協調します。操作側には該当ディレクトリへの書き込みが必要で、sync は
ソースと宛先の両方へのアクセスが必要です。Unix はコレクターのサービスアカウント
または root で実行します。例：
`sudo -u COLLECTOR_USER topo backup --data COLLECTOR_DATA`。
異なるサービスアカウント間の同期は許可された root 操作で行います。コマンドは
非公開 writer.lock の所有者に合わせて新しい要求・一時ファイルの所有権を渡すため、
グループや全ユーザーへの書き込みを開放しません。writer.lock は非公開の通常ファイル
として保持し、ディレクトリや要求をシンボリックリンクにしないでください。Windows
SCM 環境では昇格した管理者で実行し、制限された DACL で対象サービスに新要求への
アクセスを渡します。Everyone にデータを公開しません。

停止中の宛先はコマンドで指定した予算を使い、`--live` の宛先は実行中のトポロジーと
保存制限を使います。実行中ソースには `--backup-dir` が必要です。一貫したコピーを
作り、宛先が一時要求を取り込みます。その間も宛先は計測受信・読み取りに対応します。
`--wait` はスナップショットと宛先結果の待機を制限します。タイムアウトは取り消し
ではないため、再試行前に backup の受領記録、`replica-sync-result.json`、ログを確認
してください。

sync は契約が一致する保存済み生サンプルを宛先の生履歴行数で途中打ち切りせずに
再生します。履歴枠は最新の行を残し、受信した各サンプルは集計に一度だけ反映します。
再実行は受領記録で重複排除します。`--retention` と `--since` は生証拠を選択し、
宛先の受信期間より古い確定集計と終了済みインシデントも取り込めます。重複集計は
加算せず、既定ではローカルを保持して競合数を報告します。`--prefer-source-archive`
で置換できるのは境界が完全一致するバケットだけです。ローカルと重なるイベントは
ローカルを保持します。集計・イベントの容量不足は既存内容を保持して明示的に失敗
しますが、既に確定した生バッチは残り安全に再試行できます。3 つの保存領域は単一
トランザクションではありません。心拍、進行中インシデント、通知キューは同期せず
ローカルに残します。元サンプルを失った最近の欠落バケットは受信期間外になるまで
安全に統合できません。

## ソース、リソース、新しいチェック

ローカルチェックにコレクターは不要です。
`topo local add --kind http https://example.com/health` で登録し、
`topo local status` または `topo --source local` で表示します。
DNS は `--kind dns`、`--dns-name`、`--dns-type` を使用します。
Tailscale/WireGuard は `--peer`、WireGuard は必要なら `--interface` も指定します。
結果はこのマシンからの観測範囲だけを示します。

`topo sources list --json` は直接接続プロファイルを表示します。
`topo sources export --profile ID --output candidate.json` はサーバー ID を
保持し、チェックを一時停止した移行用トポロジーを生成します。アドレスと必要な
環境変数を確認して有効化します。認証情報は出力されません。直接接続には移行する
履歴がありません。ネイティブ編集画面では S が外部ソース、R がアドレス、A が
アプリの管理、Ctrl-S が保存です。外部ソースは source と external object で
結び付けます。リソース値、上流の自己申告状態、能動的チェックを区別してください。
第三者の証拠テキストは原文で保持されます。

サービスに HTTP アプリチェックと `availability_scope` を設定します。TCP/TLS の
接続成功だけでアプリ可用性を判断しません。`tls_min_days:14` は証明書期限の
事前警告、`max_duration_ms` は遅延上限、`policy_threshold` はポリシー異常の
連続確定回数です。HTTP `json_equals` は JSON Pointer を使い、例えば
`{"/status":"ok","/ready":true}` を設定できます。欠落と null は異なります。
新しいフィールドを有効にする前に全コンポーネントを更新し、設定を検証・配布・
再読み込みして、実際の証拠を確認してください。

## Nezha と Uptime Kuma のソース

`TOPO_LANG=ja topo setup --task direct` を実行し、プロファイル名、ソース ID、
表示名、アダプター、URL を入力します。Nezha は `nezha`、Dashboard のベース URL、
`token` 認証を選びます。トークンは非表示で入力し、端末外では
`--credential-file PRIVATE_FILE` を使います。サーバー ID は数字文字列です。
Kuma は `uptime-kuma`、公開済み `https://kuma.example.com/status/SLUG`、
`anonymous` を指定します。パスワード・トークンは受け付けず、非公開・未公開ページ
には使えません。表示された上流 ID で監視項目を選び保存します。

```sh
topo --source direct --profile PROFILE_ID
topo status --source direct --profile PROFILE_ID --lang ja
topo sources export --profile PROFILE_ID --output collector-candidate.json
```

Kuma は公開ページのメタデータと heartbeat を取得するので、通常のトポロジーの
source は `max_pages:2` を設定します。直接接続では自動設定されます。
`external.object` は監視項目の数字 ID、`external.report` は `status` です。
状態 0 は down、1 は up、2/3 は unknown。元の心拍時刻で有効性を判定し、
欠落・期限切れ・取得失敗を新しい正常状態にはしません。Kuma 状態は上流の観測で、
現在の Topophany 観測点の能動測定でも Beszel のような CPU・ディスク値でも
ありません。アプリ可用性には別途 HTTP アプリチェックを設定します。

## コンテナー実行とイメージ公開

`deploy/compose.example.yaml` と `deploy/Caddyfile.example` を基に構成できます。
確認したトポロジー、auth、TLS 証明書対を非公開 runtime ディレクトリに置き、
非 root の `TOPO_RUN_AS` に読み取りとデータディレクトリの書き込みを許可します。
`TOPO_RUNTIME_DIR`・`TOPO_DATA_DIR` は絶対パスにします。証明書 DNS SAN は
`collector.internal`、または Caddy の `TOPO_COLLECTOR_NAME` を実際の SAN に
合わせます。公開 CA のみを `/etc/caddy/topophany-ca.pem` にコピーし、
`TOPO_PUBLIC_HOST` と DNS を設定します。

```sh
docker compose -f deploy/compose.example.yaml config
caddy validate --config deploy/Caddyfile.example --adapter caddyfile
docker compose -f deploy/compose.example.yaml up -d
```

Caddy は CA と SAN でバックエンド TLS を検証し、コレクターの公開先は
`127.0.0.1:7447` だけです。公開ドメインへの接続と、外部から 7447 に直接接続
できないことを確認します。例の本文上限は 1 MiB、上流接続数は 16。コメントの
レート制限には追加 caddy-ratelimit モジュールが必要で、標準 Caddy では使えません。

以下はメンテナー用で、利用者が署名鍵を作る必要はありません。信頼できるオフライン
環境で `topo management release keygen --dir /private/new-publisher` を実行し、
root・release・catalog の鍵を分離して管理します。公開ルートのリポジトリー識別情報
と指紋を確認し、保護された変更でノードと `.github/topophany-publisher.json` に
導入します。GitHub immutable releases、ブランチ・タグ保護、`release` 環境承認を
有効にし、`TOPOPHANY_MANAGED_RELEASES=true` を設定します。正確なコミットを
検証して安定版タグを push すると、下書き、バイナリー、出所が証明された
Linux amd64/arm64 の `topophany.oci.tar` が生成されます。

下書きのリリース JSON とアーカイブを保存し、タグのコミットを確認します。
ローカルパスは絶対パスを使います。

```sh
topo management release manifest --trust-file ROOT --release-json RELEASE_JSON \
  --artifacts-dir ARCHIVE_DIR --commit COMMIT --rollback-from vX.Y.Z \
  --compatible-workers vX.Y.Z --output MANIFEST
topo management release sign --kind manifest --input MANIFEST \
  --key-files RELEASE_KEY --output topophany-update.json
```

互換バージョンは実際に検証したものだけを指定します。署名ファイルを同じ下書きに
アップロードし、保護された main の `.github/workflows/managed-release.yml` を
正確な安定版 tag で手動実行します。署名・GitHub 出所証明・アセット ID/サイズ/
ダイジェストを確認し、変更不能なリリースを公開してから同じ OCI を
`ghcr.io/whitenwhiten/topophany:TAG` に manifest ダイジェストを保持してコピー
します。再ビルドはしません。中断時は同じタグで再実行してコピーを完了できます。
OCI のない旧下書きはイメージ公開を省略し、新たに補いません。利用側ではリリース
とレジストリーのダイジェストを確認し、バージョンまたは digest を固定します。

自動更新には有効な署名済みセキュリティカタログも必要です。
`topo management release catalog --trust-file ROOT --catalog-version N --minimum-version TAG
--output CATALOG` で単調増加するカタログを生成し、`topo management release sign --kind catalog`
で署名して main の `update-metadata/security.json` に公開します。既定の有効期間は
24 時間です。導入済みの発行者ルートは `catalog_max_age_hours` を 24–168 時間に
設定できます。確認済みルートのポリシーが許可期間を定め、鏡像側のカタログ変更だけ
では延長できません。更新は `topo management release refresh-catalog --trust-file ROOT
--previous SIGNED_CATALOG --key-file CATALOG_KEY --output NEW_SIGNED_CATALOG`
で最低バージョンと失効項目を保持します。`catalog-signing` と
`catalog-publication` 環境を別々に設定し、署名環境に `TOPOPHANY_CATALOG_KEY` を
登録して、`TOPOPHANY_CATALOG_REFRESH=true` で 6 時間ごとの更新を有効化できます。
失敗・スキップ・承認遅延を監視し、main の競合時は新しいポリシーを再取得します。
強制上書きはしません。ワークフローは最初の信頼確立や本番鍵生成を行いません。

## 非公開更新ミラーと GitHub API 枠

コントローラーまたは更新 helper に `TOPO_RELEASE_GITHUB_TOKEN` を設定すると、
認証付き GitHub API 枠を利用できます。トークンは GitHub API オリジンだけに送り、
アセットのリダイレクトでは認証情報を除去します。導入済み信頼ルートは公式
リポジトリー・所有者と正確な `vX.Y.Z` 安定版タグを固定し、トークンは署名認可の
代わりにはなりません。

アーカイブだけをミラーする場合、HTTPS のルート配下に `sha256/ARCHIVE_SHA256` を
置き、`TOPO_RELEASE_MIRROR=https://mirror.example.com/topophany` を設定します。
メタデータは公式 GitHub を使います。ノードがミラーにしか接続できない場合は署名済み
公開受領記録と現在のセキュリティカタログも配置します。GitHub に接続できる発行者
マシンで公開済みの変更不能リリースを検証し、結果を確認して署名します。例のバージョン
は対象バージョンに置き換えてください。

```sh
topo management release mirror-receipt --trust-file /private/publisher-root.json \
  --version v1.7.0 --output /private/published.json
topo management release sign --kind publication --input /private/published.json \
  --key-files /private/release-key.json --output /private/receipt.json
```

署名済み receipt.json をミラールートの `releases/v1.7.0.json`、現在の署名カタログを
`security.json`、元のアーカイブを `sha256/ARCHIVE_SHA256` にコピーします。

```text
releases/v1.7.0.json
security.json
sha256/ARCHIVE_SHA256
```

各検証プロセスのサービス環境に
`TOPO_RELEASE_METADATA_MIRROR=https://mirror.example.com/topophany` を設定し、
OS の信頼ストアにミラーの TLS CA を導入します。既定では同じルートからアーカイブ
も取得し、別の保存先は `TOPO_RELEASE_MIRROR` で上書きします。サービス環境の変更後
は対象プロセスを再起動します。ミラーへの要求は直接 HTTPS です。
各ノードは公開後署名、内蔵マニフェスト、選択アセットの識別情報とダイジェスト、
記録済みの下限以上で期限内のカタログを検証します。更新・失効のたびにミラーの
カタログも同期し、古いカタログで失効を戻さないでください。ミラーに置くのは公開
署名済み成果物だけで、秘密署名鍵は発行者の管理下に保持します。
