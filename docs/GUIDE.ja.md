# Topophany ユーザーガイド

デプロイ、通知、復旧、同期、Windows SCM の手順は [ネイティブ運用ガイド](OPERATIONS.ja.md) を参照してください。

[English](GUIDE.md) · [简体中文](GUIDE.zh.md)

Topophany は、観測点ごとの測定結果を確認するためのツールです。Worker
が設定されたチェックを実行し、Collector が結果とインシデントを保存します。
端末では TUI と CLI で同じ観測結果を確認できます。

## はじめに

インストール前に、実環境に接続せずに TUI を試せます。

```sh
topo preview --lang ja
topo preview --lang ja --scenario 2
```

`x` でシナリオを選択します。`Enter` で選択行の証拠を開き、`/` で
絞り込みます。`?` で情報ページを開き、もう一度 `?` で元の画面に戻ります。
プレビューには合成データが表示されます。

Collector に接続するには、管理者から URL、プロジェクト ID、閲覧用
トークンを受け取ります。ログインや一時接続でプライベート CA を使う場合は
`--ca-file ca.pem` と `--server` に指定した HTTPS の URL が必要です。
保存済みの接続ではプロファイルの CA 設定を使います。

```sh
topo login --profile ops --server https://collector.example.invalid:7447 --project lab
topo profiles use ops
topo preferences set --lang ja
topo
```

トークンはプロンプトで入力します。自動化には `--token-stdin`、
`--credential-file`、`--token-env` のいずれかを使います。接続先一覧は
`topo profiles show ops` で確認できます。

## 測定結果を調べる

```sh
topo status --lang ja
topo show checks home-http --lang ja
topo history home-http --lang ja
topo problems
```

同じサービスでも、観測点ごとに到達性や遅延が異なる場合があります。
`--observer ID` で観測点を指定します。TUI の Incidents では `b` で
対象が同じインシデントをまとめ、詳細画面の `g` で関連するチェックや
サーバーを開けます。端末が OSC 52 を許可していれば、`y` で ID や
表示用の証拠をコピーできます。`V` で保存されたビューを切り替えます。

端末から現在のマシンだけを確認する場合は、Collector なしでも使えます。

```sh
topo local add --id ssh --kind tcp 127.0.0.1:22
topo local status
topo --source local
```

[ローカルチェックの設定項目](REFERENCE.md#local-checks-this-machine)

## トポロジーと運用

`topo edit --config topology.json` でローカルのトポロジーを開きます。
追加は `a`、編集は `e`、削除は `d` です。チェックを選んで Space を
押すと一時停止と有効化を切り替えます。`I` は ID とトポロジー内の
参照を更新します。`S` は外部ソース、`R` はアドレス一覧、`Ctrl-S`
はファイルへの保存です。

```sh
topo validate --config topology.json
topo init --role server --config topology.json --server https://collector.example.invalid:7447 --dir server-bundle
topo install --bundle server-bundle --dry-run
```

ドライランで設定とサービス定義を確認し、表示された
`bundle_sha256` を `topo install --bundle server-bundle --bundle-sha256`
に渡します。Worker には、その観測点用の登録情報を使います。同じホスト
で複数の Worker を動かすには、各 Worker のバンドルに `--named-worker`
と個別の `--observer` を指定します。

Collector で定期バックアップを設定した場合は `topo backup --data DIR`
で追加のスナップショットを作成できます。`topo alerts status --data DIR`
で通知先への配信状況を確認できます。外部ソースの CPU、メモリ、ディスクは
外部監視システムの報告であり、Worker が測定するネットワーク応答とは別に
扱われます。

- [プローブとトポロジーのリファレンス](REFERENCE.md)
- [運用手順と障害復旧（日本語）](OPERATIONS.ja.md) · [英語](OPERATIONS.md)
- [外部ソースの設定](EXTERNAL-ADAPTERS.md)
- [認証情報と通信の保護](SECURITY.md)
