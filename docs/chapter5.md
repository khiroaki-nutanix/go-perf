# Chapter 5: Parca による継続的プロファイリング（サーバー）

この章では Parca を使って logserver の継続的プロファイリングを行います。

Parca の特徴は、**コードの変更なし・サーバーを止めることなく**、  
eBPF によるカーネルレベルのサンプリングで継続的にプロファイルを収集・蓄積できる点です。  
収集したデータは時系列として保存され、任意の時間帯のフレームグラフや**差分プロファイル**をブラウザ UI で確認できます。

**この章で行うこと:**

| セクション | 内容 |
|-----------|------|
| 5-1 | Parca の構成要素と役割 |
| 5-2 | Parca Server の起動 |
| 5-3 | logserver の起動と負荷の準備 |
| 5-4 | Parca Agent の起動 |
| 5-5 | Parca UI でのフレームグラフ確認 |
| 5-6 | 収集状況のメトリクス確認 |

---

## 5-1. Parca の構成要素と役割

| コンポーネント | 役割 |
|--------------|------|
| **Parca Server** | プロファイルデータの受信・保存・UI 提供（ポート 7070） |
| **Parca Agent** | eBPF でホスト上のプロセスを CPU サンプリングし、Parca Server へ gRPC で送信（ポート 7071 でメトリクス公開） |

Parca Agent はカーネルに eBPF プログラムをロードし、全プロセスのスタックトレースを一定間隔でサンプリングします。  
`parca-agent.yaml` の `relabel_configs` で送信対象プロセスを絞り込めます。

```
[logserver] ──eBPF サンプリング──▶ [Parca Agent] ──gRPC──▶ [Parca Server] ──UI──▶ ブラウザ
```

---

## 5-2. Parca Server の起動

**ターミナル 1** で Parca Server を起動します。

```bash
cd ~/parca
./parca --config-path=parca.yaml
```

起動に成功すると以下のログが表示されます。

```
level=info name=parca ts=... caller=server.go:88 msg="starting server" addr=:7070
```

ブラウザで `http://localhost:7070` を開き、Parca の UI が表示されることを確認します。  
この時点ではまだプロファイルデータがないため、ドロップダウンは空です。

> SSH 経由でリモートマシンを使用している場合は、ポートフォワードしてください。
> ```bash
> ssh -L 7070:localhost:7070 user@remote-host
> ```

---

## 5-3. logserver の起動と負荷の準備

**ターミナル 2** で logserver を起動します。

```bash
cd ~/go-perf
go build -o bin/logserver ./cmd/logserver
./bin/logserver
```

起動確認:

```bash
curl http://localhost:8080/healthz
```

---

## 5-4. Parca Agent の起動

**ターミナル 3** で Parca Agent を起動します。  
eBPF プログラムをカーネルにロードするため **root 権限（sudo）が必要**です。

```bash
sudo ~/parca/parca-agent \
  --log-level=info \
  --node=go-perf-tutorial \
  --remote-store-address=localhost:7070 \
  --remote-store-insecure \
  --config-path=/home/ubuntu/go-perf/parca/parca-agent.yaml
```

> **注意**: `--config-path` はシェルの `~` 展開が行われないため、**フルパス**で指定する必要があります。  
> ユーザー名が異なる場合は `/home/<ユーザー名>/go-perf/parca/parca-agent.yaml` に置き換えてください。  
> パスを確認するには `echo $(pwd)/parca/parca-agent.yaml` をリポジトリルートで実行してください。

オプションの意味:

| オプション | 意味 |
|-----------|------|
| `--node=go-perf-tutorial` | このホストを識別するラベル名 |
| `--remote-store-address=localhost:7070` | プロファイルの送信先（Parca Server の gRPC アドレス） |
| `--remote-store-insecure` | TLS なしの平文 gRPC を使用する |
| `--config-path=...` | relabel_configs などを記述した設定ファイル |

起動すると以下のようなログが出力されます。

```
parca-agent, version 0.47.1 ...
time="..." level=info msg="eBPF tracer loaded"
time="..." level=info msg="Attached tracer program"
time="..." level=info msg="Attached sched monitor"
```

`"eBPF tracer loaded"` と `"Attached tracer program"` が表示されれば、  
eBPF プログラムがカーネルにロードされてサンプリングが開始されています。

### relabel_configs の役割

リポジトリに同梱の `parca/parca-agent.yaml` には以下の設定があります。

```yaml
relabel_configs:
  - source_labels: [comm]
    regex: logserver
    action: keep
```

`comm` はプロセス名（実行ファイルのベース名）を表すラベルです。  
この設定により **logserver プロセスのサンプルのみ** Parca Server に送信されます。  
他のプロセスのサンプルは収集されますがフィルタされます（セクション 5-6 で確認方法を示します）。

### 負荷をかける

**ターミナル 4** で logserver に継続的にリクエストを送ります。

```bash
cd ~/go-perf
bash scripts/load_test.sh http://localhost:8080 testdata/sample_100k.log 10000 20
```

Parca Agent のサンプリング間隔は デフォルト 10 秒のため、  
プロファイルが Parca Server に届くまでに **1〜2 分程度**かかります。

---

## 5-5. Parca UI でのフレームグラフ確認

### プロファイルの選択

`http://localhost:7070` をブラウザで開き、以下の手順で操作します。

1. **Profile type** ドロップダウンをクリックする
2. `On-CPU` を選択する  
   （Parca Agent が収集する CPU プロファイルの型名）
3. フィルタ入力欄（`filter profiles... eg. node="test"` というプレースホルダーのテキストボックス）に `comm="logserver" (comm Equals logserver)` と入力する
4. **"Search"** ボタンをクリックする

### 時系列グラフの確認

検索後、縦軸が CPU サンプル数・横軸が時刻の時系列グラフが表示されます。  
負荷をかけた時間帯に山が現れているはずです。

### フレームグラフの表示

時系列グラフ上の任意の点をクリックすると、その時点のフレームグラフが下部に表示されます。

フレームグラフの見方（Parca UI）:

| 操作 | 説明 |
|------|------|
| 横幅 | CPU サンプル数の割合（広いほど CPU を多く使用） |
| クリック | そのフレームを起点に拡大表示 |
| ホバー | 関数名・サンプル数・割合をポップアップ表示 |
| 上部検索ボックス | 関数名でハイライト |

`regexp.MustCompile` → `regexp.compile` → `regexp/syntax.parse` のスタックが  
`analyzer.Analyze` の大部分を占めているのが確認できます。

### 差分プロファイル（Diff）

Parca UI では **2 つの時間帯のフレームグラフを重ねて差分を表示**できます。  
これは pprof や perf にはない Parca 固有の機能です。

1. **"Compare"** ボタン（または "Diff" モード）を選択する
2. 比較元・比較先の時刻範囲をそれぞれ選択する
3. 増加したフレームが赤、減少したフレームが緑で表示される

Chapter 6 でボトルネックを修正した後に同じ手順で差分を確認すると、  
`regexp.MustCompile` 系のフレームが大幅に縮小していることを視覚的に確認できます。

---

## 5-6. 収集状況のメトリクス確認

Parca Agent はポート 7071 で Prometheus 形式のメトリクスを公開しています。  
プロファイルが正しく収集・送信されているかを以下のコマンドで確認できます。

```bash
curl -s http://localhost:7071/metrics | grep "parca_reporter\|grpc_client.*Write"
```

正常に動作している場合の出力例:

```
grpc_client_handled_total{...,grpc_method="Write",...,grpc_code="OK"} 18
grpc_client_msg_sent_total{grpc_method="Write",...} 36
parca_reporter_samples_total{type="cpu"} 2774
parca_reporter_skipped_by_relabeling 531
```

| メトリクス | 意味 |
|-----------|------|
| `parca_reporter_samples_total{type="cpu"}` | 収集した CPU サンプルの総数 |
| `parca_reporter_skipped_by_relabeling` | relabel_configs でフィルタされたサンプル数（logserver 以外） |
| `grpc_client_handled_total{grpc_code="OK",grpc_method="Write"}` | Parca Server への送信成功ストリーム数 |

`parca_reporter_samples_total` が増加し、`grpc_client_handled_total` に `grpc_code="OK"` が記録されていれば、  
Parca Server へのプロファイル送信が正常に動作しています。

### 補足: `type="memory"` が 0 のままである理由

メトリクスを確認すると `parca_reporter_samples_total{type="memory"}` は常に 0 です。  
これは**想定通りの動作**です。

Parca Agent がサポートするプロファイルタイプと有効状態:

| type | 仕組み | デフォルト |
|------|--------|-----------|
| `cpu` | eBPF perf events によるスタックサンプリング | **有効** |
| `memory` | eBPF uprobes で malloc/free を捕捉 | 無効 |
| `offcpu` | スリープ・I/O 待ちなど CPU 外時間の計測 | 無効 |
| `gpu` | GPU カーネル実行時間の計測 | 無効 |

メモリプロファイリングを有効にするには `--memory-profiling-enabled` フラグを追加します。

```bash
sudo ~/parca/parca-agent \
  --node=go-perf-tutorial \
  --remote-store-address=localhost:7070 \
  --remote-store-insecure \
  --config-path=/home/ubuntu/go-perf/parca/parca-agent.yaml \
  --memory-profiling-enabled
```

ただし、Parca Agent のメモリプロファイリングは C/C++ の `malloc`/`free` を uprobe で捕捉する仕組みのため、  
**Go プログラムには効果が限定的**です。Go は独自のメモリアロケータを持ち `malloc` を直接呼ばないためです。  
Go プログラムのヒープアロケーション詳細を調べる場合は、Chapter 2・3 で行った  
`runtime/pprof` 経由（`-memprofile` フラグや `/debug/pprof/heap`）が適切です。

---

## 確認チェックリスト

| 確認項目 | 操作 | 期待する結果 |
|---------|------|-------------|
| Parca Server 起動 | `./parca --config-path=parca.yaml` | `"starting server" addr=:7070` ログが出る |
| UI アクセス | ブラウザで `http://localhost:7070` | Parca のトップページが表示される |
| logserver 起動 | `./bin/logserver` | `ok` が返る（healthz 確認） |
| Parca Agent 起動 | `sudo ./parca-agent ...` | `"eBPF tracer loaded"` ログが出る |
| サンプル収集確認 | `curl localhost:7071/metrics \| grep samples_total` | `type="cpu"` のカウントが増加する |
| Parca Server への送信確認 | `curl localhost:7071/metrics \| grep "Write.*OK"` | `grpc_code="OK"` のカウントが記録される |
| フレームグラフ確認 | Parca UI → Search → グラフをクリック | フレームグラフが表示され `regexp.MustCompile` が確認できる |

すべての確認が取れたら [Chapter 6](./chapter6.md) に進みます。
