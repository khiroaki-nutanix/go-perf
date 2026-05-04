# Go パフォーマンス解析チュートリアル — 事前計画書 (preplan_01)

## 1. チュートリアルの目的と方針

Go で書かれた CLI プログラムおよびサーバー型プログラムに対して、複数の手法でパフォーマンストレースを取得し、ボトルネックを特定する実践的なチュートリアルを構築する。

- **対象 OS**: Linux のみ
- **対象読者**: Go の基本的な文法を理解しており、パフォーマンス解析を初めて学ぶエンジニア

---

## 2. サンプルプログラムの概要

### 2.1 ボトルネック設計方針

「一目見ただけではわからないが、プロファイルを読めば納得できる」レベルのボトルネックを採用する。  
具体的には **「ループ内での正規表現のコンパイル」と「不必要な文字列アロケーション」の複合** を選定する。

**選定理由:**
- `regexp.MustCompile` がループ外に置くべきことは Go を書き慣れた人には自明だが、コードを一読しただけでは見落としやすい
- pprof の CPU プロファイルを見ると `regexp.Compile` 系の関数がホットパスに現れ、「どこで時間を使っているか」が直感的に理解できる
- ヒーププロファイルも同時に意味を持ち、GC 圧力も観察できる
- 実務でも起こりうるシナリオ（ログ行の検証・集計）を模している

### 2.2 想定処理: ログ集計ツール

大量のアクセスログ行（フォーマット: `TIMESTAMP METHOD PATH STATUS_CODE LATENCY_MS`）を読み込み、  
パスごとに「ステータスコード 5xx の件数」「平均レイテンシ」を集計する処理を行う。

**ボトルネック箇所（意図的な欠陥）:**

| # | 箇所 | 欠陥 | 効果 |
|---|------|------|------|
| 1 | ログ行のパース | `regexp.MustCompile(...)` をループ内で毎回呼ぶ | CPU ホットスポット（コンパイルコストの浪費） |
| 2 | ステータスコード文字列の変換 | `fmt.Sprintf` で毎回新規文字列を生成してから比較 | 不要なヒープアロケーション |
| 3 | 集計結果の文字列構築 | `string +=` で出力文字列を逐次結合（O(n²) アロケーション） | ヒーププロファイルで顕著なアロケーション増 |

修正版では `regexp.Compile` をループ外に移動、`strings.Builder` を使用、整数比較に切り替えることで大幅な改善を示す。

---

### 2.3 CLI プログラム (`cmd/loganalyzer/`)

```
入力: 標準入力 または ファイルパス引数 でログファイルを受け取る
処理: 全行を読み込みパース・集計
出力: 標準出力にパスごとの集計結果を表示して終了
```

- 大量行（100 万行程度）を生成するデータ生成スクリプトも同梱する
- `go test -bench` での計測 / `runtime/pprof` の埋め込み / `perf record` / Parca エージェント の 4 通りすべてに対応できる設計にする

### 2.4 サーバー型プログラム (`cmd/logserver/`)

```
起動: go run ./cmd/logserver  →  :8080 でリッスン開始
API:
  POST /analyze   Body: JSON { "lines": ["..."] }
                  Response: JSON { "stats": { "/path": { "error_count": N, "avg_latency_ms": F } } }
  GET  /healthz   ヘルスチェック
```

- HTTP ハンドラの中で CLI と同じ集計ロジックを呼び出す構造にする
- `net/http/pprof` を `/debug/pprof` に登録し、サーバー稼働中にオンデマンドでプロファイルを取得できるようにする

---

## 3. チュートリアルの章構成（手順の概要）

```
Chapter 0: 環境セットアップ
Chapter 1: サンプルプログラムの説明と動作確認
Chapter 2: runtime/pprof + go test によるプロファイリング（CLI）
Chapter 3: net/http/pprof によるプロファイリング（サーバー）
Chapter 4: Linux perf によるプロファイリング（CLI / サーバー共通）
Chapter 5: Parca による継続的プロファイリング（サーバー）
Chapter 6: ボトルネックの修正と効果確認
Chapter 7: 今後の学習指針
```

### Chapter 0: 環境セットアップ
- Go のインストール確認 (1.22+)
- `perf` のインストールと権限設定
- Parca Server / Parca Agent のバイナリ取得とセットアップ
- `go tool pprof` の動作確認

### Chapter 1: サンプルプログラムの説明と動作確認
- リポジトリ構造の説明
- ログデータ生成スクリプトの実行
- CLI / サーバー両プログラムの起動確認

### Chapter 2: runtime/pprof + go test（CLI）

**2-A: go test -bench によるベンチマーク計測**
- `_test.go` ファイルに `BenchmarkAnalyze` を定義
- `go test -bench=. -benchmem` で実行時間・アロケーション量を確認

**2-B: CPU プロファイルの取得**
- `go test -bench=. -cpuprofile=cpu.prof` でプロファイル取得
- `go tool pprof -http=:9090 cpu.prof` でフレームグラフを表示
- `regexp.MustCompile` がホットパスに現れることを確認

**2-C: ヒーププロファイルの取得**
- `-memprofile=mem.prof` で取得
- アロケーション量の多い箇所を確認

**2-D: コードへの runtime/pprof 直接埋め込み**
- `runtime/pprof.StartCPUProfile` / `StopCPUProfile` を `main` に追加
- 通常の `go run` 実行でもプロファイルファイルを生成する方法を示す

### Chapter 3: net/http/pprof（サーバー）
- サーバー起動 → `hey` / `curl` で負荷をかける
- `go tool pprof http://localhost:8080/debug/pprof/profile?seconds=30` でライブ取得
- ゴルーチンプロファイル (`/debug/pprof/goroutine`) の確認も行う

### Chapter 4: Linux perf（CLI / サーバー）
- Go バイナリにフレームポインタ付きでビルド (`-gcflags="-e" GOFLAGS="-trimpath"` の注意点含む)
- `perf record -g --call-graph=fp -- ./loganalyzer ...` で記録
- `perf report` でホットシンボルを確認
- サーバーに対してプロセス ID 指定での `perf record -p <PID>` も示す

### Chapter 5: Parca による継続的プロファイリング（サーバー）
- Parca Server (収集・保存・UI) と Parca Agent (eBPF ベースのプロファイラ) の役割説明
- Parca Server バイナリを直接起動する手順
- Parca Agent バイナリをサーバープロセスに向けて設定・起動する手順
- Parca UI でフレームグラフ・差分プロファイルを確認する手順

### Chapter 6: ボトルネックの修正と効果確認
- 3 つのボトルネックを修正
- ベンチマーク・プロファイルの再取得で改善幅を定量的に示す
- `benchstat` でビフォー/アフターを比較

### Chapter 7: 今後の学習指針

このチュートリアルで扱った内容を起点に、さらなる学習へとつながるテーマを提示する。  
各テーマについて「学ぶべき概念」と「ハンズオンで試せる項目」を列挙する。

#### 7-1. C/C++ プログラムのプロファイリング
- Go と異なりランタイムが薄いため、フレームポインタ・デバッグ情報（DWARF）・最適化フラグの扱いが重要
- `perf` + `addr2line` によるシンボル解決、`Valgrind/callgrind` による命令レベルの計測
- フレームグラフ生成での注意点（インライン展開・名前マングリング）
- 適切な難易度: コンパイルオプションと計測精度の関係を体験できる小規模 C++ プログラムを題材にする

#### 7-2. Python のプロファイリング
- インタープリタ言語ならではの「Python コード層」と「C 拡張ライブラリ層」の分離した計測
- サンプリングプロファイラ `py-spy`（コード変更不要、本番適用可）と、確定的プロファイラ `cProfile`（標準ライブラリ）の使い分け
- スクリプト言語で起こりやすいボトルネックパターン（内包表記・NumPy 境界・GIL 競合）
- 適切な難易度: `cProfile` → `py-spy` の流れで同一ボトルネックを計測し、見え方の違いを比較する

#### 7-3. Go 並行処理のプロファイリング
- Chapter 2〜3 で扱った CPU/ヒーププロファイルの自然な発展
- ゴルーチンリークの検出（goroutine プロファイルの定点観測）
- ミューテックス競合の計測（`-mutex-profile-fraction` フラグ、`/debug/pprof/mutex`）
- `go tool trace` による並行処理のタイムライン可視化（goroutine スケジューリング・GC の影響）
- 適切な難易度: 意図的に競合を起こした HTTP サーバーを題材にし、trace で原因箇所を特定する

#### 7-4. bpftrace によるカスタムトレーシング
- Chapter 4 の `perf` の発展として、eBPF を活用した動的トレーシング
- uprobe/kprobe で任意の関数の引数・戻り値・呼び出し頻度を記録するワンライナー
- レイテンシヒストグラムや頻度分布の可視化（eBPF maps）
- 適切な難易度: 既存の logserver に対して bpftrace ワンライナーを段階的に書き、`perf` では見えなかった情報を引き出す体験

#### 7-5. CPU キャッシュ効率とメモリアクセスパターン
- `perf stat` によるハードウェアカウンタ（キャッシュミス・分岐予測ミス）の計測
- データ構造のメモリレイアウトがキャッシュ効率に与える影響（行優先 vs 列優先アクセス、構造体のパディング）
- false sharing（複数 goroutine が同一キャッシュラインを更新する競合）の検出と回避
- 適切な難易度: 行列演算やスライス操作の異なる実装を `perf stat -e cache-misses` で比較する

#### 7-6. ストレージ I/O がボトルネックになるケース

学習概念:
- HDD と SSD の物理特性の違い（シーク時間・回転待ち・IOPS・スループット）と、それぞれに適したアクセスパターン（シーケンシャル vs ランダム）
- Linux I/O スタックの概要（アプリケーション → VFS → ページキャッシュ → ブロック層 → ドライバ）
- バッファ付き I/O（`os.File` の通常書き込み）と Direct I/O（`O_DIRECT`）の違い、および `io_uring` による非同期 I/O
- I/O の並列化戦略（goroutine によるコンカレント read/write、バッチ処理、プリフェッチ）
- データ配置の最適化（セクタ・ブロックサイズへのアラインメント、ランダム小書き込みを避ける設計）
- Linux カーネルチューニング（I/O スケジューラの選択: `none`/`mq-deadline`/`bfq`、リードアヘッドサイズ、ページキャッシュの活用）
- ファイルシステムの特性と選択（ext4 vs XFS のマウントオプション、ジャーナリングモード）

計測ツール:
- `iostat -xz 1` でデバイスの使用率・待ち行列・レイテンシをリアルタイム監視
- `iotop` でプロセスごとの I/O 使用量を確認
- `fio` でデバイスのシーケンシャル/ランダム IOPS・スループットをベンチマーク
- `blktrace` / `blkparse` でブロックレイヤーの I/O リクエストをトレース
- `perf record -e block:block_rq_issue` で I/O 発行のコールスタックを取得

ハンズオン項目:
1. `fio` でシーケンシャル読み込みとランダム読み込みの IOPS 差を計測し、デバイス特性を体感する
2. バッファ付き書き込み・`O_DIRECT` 書き込み・`mmap` の 3 方式を実装し `iostat` で比較する
3. ログファイルを 1 行ずつ `fsync` する実装と、バッファリングしてまとめて書き込む実装のスループット差を計測する
4. I/O スケジューラを `mq-deadline` → `none` に変更し、NVMe SSD での効果（差の小ささ）と HDD での効果を比較する
5. `blktrace` でランダム書き込みの I/O キューの深さとレイテンシを可視化し、`fio` のキュー深さパラメータとの対応を確認する

#### 7-7. ネットワークがボトルネックになるケース（TCP/IP）

学習概念:
- TCP/IP スタックの概要（ソケットバッファ・カーネル処理・コピーコスト）と、アプリケーション層から見えるレイテンシ・スループットの要因分解
- Nagle アルゴリズムと `TCP_NODELAY`、および小さなメッセージを多数送る場合の影響
- TCP コネクションのライフサイクルとコスト（3-way handshake・TIME_WAIT・keep-alive・コネクションプール設計）
- TCP スロースタートと輻輳制御アルゴリズム（Cubic・BBR）がスループットに与える影響
- マルチコア NIC でのスケーリング（RSS/RPS/XPS: 割り込みを複数 CPU に分散させる仕組み）
- Linux カーネルチューニング（`tcp_rmem`/`tcp_wmem` のソケットバッファサイズ、`tcp_tw_reuse`、バックログキューサイズ）
- 非対称・複雑なルーティング環境での問題（MSS クランピング、PMTUD ブラックホール、非対称 NAT での TIME_WAIT）

計測ツール:
- `ss -ti` でソケットごとの再送回数・RTT・輻輳ウィンドウサイズを確認
- `iperf3` で TCP スループットと並列ストリーム数の関係を計測
- `tcpdump` / `Wireshark` でパケットレベルの挙動（再送・ウィンドウスケーリング・ゼロウィンドウ）を観察
- `/proc/net/snmp` / `netstat -s` で TCP エラー統計（再送・タイムアウト・バッファオーバーフロー）を収集
- `perf record -e net:*` または `bpftrace` でカーネルの送受信コールスタックをトレース
- `tc qdisc` でネットワーク遅延・パケットロスをエミュレートして挙動を確認

ハンズオン項目:
1. `iperf3` で並列ストリーム数（`-P 1`/`-P 4`/`-P 16`）によるスループット変化を計測し、TCP スロースタートとコネクション数の関係を体感する
2. HTTP/1.1（コネクション毎リクエスト）・HTTP/1.1 keep-alive・HTTP/2 多重化の 3 パターンを実装し、`hey` でレイテンシ分布を比較する
3. `TCP_NODELAY` の有無でチャット型（小さいメッセージを頻繁に送る）通信のレイテンシがどう変化するかを計測する
4. `tc netem` でパケットロス率 0.01%/0.1%/1% を設定し、`ss -ti` の再送カウンタとスループット低下の関係を観察する
5. `bpftrace` で `tcp_sendmsg` の呼び出しごとのバイト数分布をヒストグラムで取得し、小さな送信が多発していないかを確認する

---

## 4. リポジトリ構造（予定）

```
go-perf/
├── cmd/
│   ├── loganalyzer/        # CLI プログラム
│   │   └── main.go
│   └── logserver/          # サーバープログラム
│       └── main.go
├── internal/
│   └── analyzer/
│       ├── analyzer.go        # 集計ロジック（ボトルネック版）
│       ├── analyzer_fixed.go  # 集計ロジック（修正版、同一ブランチに同梱）
│       └── analyzer_bench_test.go
├── scripts/
│   ├── gen_logs.go         # ログデータ生成スクリプト
│   └── load_test.sh        # hey を使ったサーバー負荷テストスクリプト
├── parca/
│   └── parca-agent.yaml    # Parca Agent 設定ファイル
├── docs/
│   └── (各 Chapter の Markdown ドキュメント)
├── go.mod
└── README.md
```

---

## 5. コード以外に準備が必要なリソース

### 5.1 ツール類（Linux ホストにインストール）

| ツール | 用途 | インストール方法 |
|--------|------|-----------------|
| `go` 1.22+ | ビルド・テスト・pprof | [go.dev/dl](https://go.dev/dl/) |
| `linux-tools-generic` / `linux-perf` | `perf` コマンド | `apt install linux-tools-generic` |
| `hey` | HTTP 負荷テスト | `go install github.com/rakyll/hey@latest` |
| `benchstat` | ベンチマーク結果比較 | `go install golang.org/x/perf/cmd/benchstat@latest` |
| Parca Server バイナリ | プロファイルデータの収集・保存・UI 提供 | GitHub Releases からダウンロード |
| Parca Agent バイナリ | eBPF ベースのプロセスプロファイリング | GitHub Releases からダウンロード |

### 5.2 Parca 関連リソース

| リソース | 内容 |
|----------|------|
| Parca Server バイナリ | GitHub Releases から取得（`v0.22+` 推奨）。`./parca --config-path=parca.yaml` で起動。UI: `http://localhost:7070` |
| Parca Agent バイナリ | GitHub Releases から取得（`v0.33+` 推奨）。eBPF を使用するため `CAP_SYS_ADMIN` またはルート権限が必要 |
| `parca/parca-agent.yaml` | ターゲットプロセス・サンプリング間隔の設定ファイル（リポジトリに同梱） |

### 5.3 カーネル・OS 設定

| 設定 | 理由 | 方法 |
|------|------|------|
| `perf_event_paranoid = 1` 以下 | `perf` のユーザー空間からの使用 | `echo 1 \| sudo tee /proc/sys/kernel/perf_event_paranoid` |
| `kptr_restrict = 0` | カーネルシンボルの解決 | `echo 0 \| sudo tee /proc/sys/kernel/kptr_restrict` |
| フレームポインタ有効ビルド | `perf` / Parca がコールグラフを正しく取得するため | Go 1.12+ はデフォルトで `fp` を保持するが、cgo 使用時は注意 |
| `debugfs` マウント確認 | `perf` の一部機能に必要 | `mount \| grep debugfs` |

### 5.4 サンプルログデータ

- `scripts/gen_logs.go` が生成するが、**あらかじめ生成済みの `sample_100k.log` / `sample_1M.log` を同梱**することで、データ生成手順をスキップしても動作確認できるようにする
- ファイルサイズの目安: 10 万行 ≈ 5 MB、100 万行 ≈ 46 MB

---

## 6. 各手法の適用範囲まとめ

| 手法 | CLI | サーバー | コード変更 | 権限要件 |
|------|-----|---------|-----------|---------|
| `go test -bench` + `runtime/pprof` | ◎ | △（ハンドラ単体テストとして） | 必要（test コード追加） | 不要 |
| `net/http/pprof` | × | ◎ | 必要（import 追加のみ） | 不要 |
| `linux perf` | ◎ | ◎ | 不要 | `perf_event_paranoid` 設定 |
| Parca | △（短命プロセスは不向き） | ◎ | 不要 | `CAP_SYS_ADMIN` / root |

---

## 7. 決定済み事項

| 項目 | 決定内容 |
|------|---------|
| Parca Agent の取得・実行方法 | GitHub Releases からバイナリを取得し直接実行。Docker は使用しない |
| Parca Server の取得・実行方法 | GitHub Releases からバイナリを取得し直接実行。Docker は使用しない |
| フレームグラフツール | `go tool pprof -http` 内蔵のフレームグラフ表示のみ使用。`FlameGraph` リポジトリは使用しない |
| 修正版コードの提示方法 | `analyzer.go`（ボトルネック版）と `analyzer_fixed.go`（修正版）を同一ブランチに同梱 |

> **注意**: Parca Agent は eBPF を使用するため WSL2 環境では動作しない場合がある。ネイティブ Linux 環境での実行を前提とし、その旨をチュートリアル冒頭に明記する。
