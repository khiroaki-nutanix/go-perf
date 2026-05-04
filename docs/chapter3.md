# Chapter 3: net/http/pprof によるプロファイリング（サーバー）

この章では稼働中のサーバー（logserver）から `net/http/pprof` 経由でプロファイルを取得し、解析します。  
Chapter 2 との最大の違いは **サーバーを止めずに、リクエストを処理している最中にプロファイルを取得できる** 点です。

**この章で行うこと:**

| セクション | 内容 |
|-----------|------|
| 3-1 | `net/http/pprof` の仕組みとエンドポイント一覧 |
| 3-2 | サーバーの起動と pprof エンドポイントの事前確認 |
| 3-3 | 負荷をかけながら CPU プロファイルを取得・解析 |
| 3-4 | ヒーププロファイルの取得・解析 |
| 3-5 | ゴルーチンプロファイルの確認 |

---

## 3-1. net/http/pprof の仕組み

`cmd/logserver/main.go` に以下の 1 行があります。

```go
import _ "net/http/pprof"
```

このブランクインポートだけで、`net/http` のデフォルトマルチプレクサ（`http.DefaultServeMux`）に  
`/debug/pprof/` 以下のハンドラが自動登録されます。  
`logserver` は `http.ListenAndServe(addr, nil)` を使っているため、  
`nil`（= `DefaultServeMux`）がそのまま使われ、追加コードなしで pprof が有効になっています。

登録されるエンドポイントの一覧:

| エンドポイント | 内容 |
|--------------|------|
| `/debug/pprof/` | 利用可能なプロファイルのインデックスページ（ブラウザで確認可） |
| `/debug/pprof/profile?seconds=N` | N 秒間の CPU プロファイルを取得（デフォルト 30 秒） |
| `/debug/pprof/heap` | ヒープ（メモリ）プロファイルのスナップショット |
| `/debug/pprof/goroutine` | 全ゴルーチンのスタックトレース |
| `/debug/pprof/allocs` | 過去のメモリアロケーションのサンプリング |
| `/debug/pprof/block` | 同期プリミティブでのブロック状態のスタックトレース |
| `/debug/pprof/mutex` | 競合しているミューテックスのスタックトレース |
| `/debug/pprof/trace?seconds=N` | N 秒間の実行トレース |

---

## 3-2. サーバーの起動と事前確認

**ターミナル 1** でサーバーを起動します。

```bash
go build -o bin/logserver ./cmd/logserver
./bin/logserver
```

起動ログ:

```
2026/01/01 00:00:00 starting logserver on :8080
2026/01/01 00:00:00 pprof available at http://localhost:8080/debug/pprof/
```

**ターミナル 2** に切り替えて、以降の操作をすべてここで行います。

### ヘルスチェック

```bash
curl http://localhost:8080/healthz
```

`ok` が返れば正常です。

### pprof インデックスページの確認

```bash
curl -s http://localhost:8080/debug/pprof/ | grep -A1 '<tr>'
```

または、ブラウザで `http://localhost:8080/debug/pprof/` を開くと  
プロファイル種別の一覧と現在の数（アクティブなゴルーチン数など）がテーブルで確認できます。

---

## 3-3. 負荷をかけながら CPU プロファイルを取得

`/debug/pprof/profile` は **アクセスした瞬間から N 秒間サーバー側で CPU サンプリングを開始**します。  
サーバーが実際のリクエストを処理していない間はほとんど何もサンプリングされないため、  
**プロファイル取得と並行して負荷をかける** 必要があります。

### 手順

以下の 2 つのコマンドをほぼ同時に実行します。  
`&` でバックグラウンドに回す順番は負荷→プロファイルの順にします。

```bash
# 負荷をバックグラウンドで実行（30 秒以上かかるよう十分な数を指定）
bash scripts/load_test.sh http://localhost:8080 testdata/sample_100k.log 5000 10 > /dev/null &

# 10 秒間の CPU プロファイルを取得してブラウザ UI を起動
go tool pprof -http=:9090 'http://localhost:8080/debug/pprof/profile?seconds=10'
```

> SSH 経由でリモートマシンを使用している場合は、事前にポートフォワードしてください。
> ```bash
> ssh -L 9090:localhost:9090 user@remote-host
> ```

`go tool pprof` を実行すると以下のメッセージが表示されます。

```
Fetching profile over HTTP from http://localhost:8080/debug/pprof/profile?seconds=10
Saved profile in ~/pprof/pprof.logserver.samples.cpu.001.pb.gz
```

10 秒後にブラウザが開き、プロファイル解析 UI が表示されます。  
取得したプロファイルは `~/pprof/` に自動保存されるため、後で再度開くことができます。

```bash
go tool pprof -http=:9090 ~/pprof/pprof.logserver.samples.cpu.001.pb.gz
```

### プロファイルの読み方

**Top ビュー** を確認すると:

```
      flat  flat%   sum%        cum   cum%
     2.07s  9.39%  9.39%      2.07s  9.39%  runtime.futex
     0.93s  4.22% 13.61%      1.28s  5.81%  runtime.tryDeferToSpanScan
     ...
     0.48s  2.18% 26.04%      1.40s  6.35%  regexp.onePassCopy
     0.46s  2.09% 28.13%      4.36s 19.78%  runtime.growslice
     ...
```

`regexp.onePassCopy` や `runtime.growslice`（regexp 内部からの呼び出し）が上位に並び、  
`runtime.futex` は GC 負荷による goroutine 同期待ちを示しています。  
Chapter 2 と同様、regexp のコンパイル処理がボトルネックとなっていることが確認できます。

**Flame Graph ビュー**（View → Flame Graph）では:

- `net/http.(*conn).serve` → `main.analyzeHandler` → `analyzer.Analyze` → `regexp.MustCompile` という呼び出し経路が大部分を占める
- HTTP リクエスト処理のほとんどの時間が `regexp.MustCompile` 以下のスタックで費やされていることが視覚的にわかる

---

## 3-4. ヒーププロファイルの取得

ヒーププロファイルは CPU プロファイルと異なり **瞬時にスナップショットを取得**します。  
負荷がかかっている最中に取得することで、多くのアロケーションが積み上がった状態を観察できます。

```bash
# 負荷をバックグラウンドで実行
bash scripts/load_test.sh http://localhost:8080 testdata/sample_100k.log 5000 10 > /dev/null &

# ヒーププロファイルを取得してブラウザ UI を起動
go tool pprof -http=:9090 http://localhost:8080/debug/pprof/heap

wait
```

**SAMPLE を `alloc_space` に切り替えて Top ビューを確認すると:**

```
      flat  flat%   sum%        cum   cum%
 2791.30MB 22.08% 22.08%  2791.30MB 22.08%  regexp/syntax.(*parser).newRegexp
 2637.39MB 20.86% 42.94%  2637.39MB 20.86%  regexp/syntax.(*compiler).inst
 2233.80MB 17.67% 60.61%  2233.80MB 17.67%  regexp.onePassCopy
 ...
                                12467.25MB 98.61%  regexp.compile  ← 累積 98.6%
```

アロケーションの 98.6% が `regexp.compile` 系の関数に集中しており、  
これはリクエストごとに正規表現が再コンパイルされていることを示しています。

---

## 3-5. ゴルーチンプロファイルの確認

ゴルーチンプロファイルは **全ゴルーチンの現在のスタックトレース** を表示します。  
サーバーが遅い処理でブロックしている場合に「どこで詰まっているか」を特定するのに有効です。

負荷をかけている最中に取得します。

```bash
bash scripts/load_test.sh http://localhost:8080 testdata/sample_100k.log 5000 10 > /dev/null &
sleep 1
curl -s 'http://localhost:8080/debug/pprof/goroutine?debug=1' | head -30
wait
```

出力例:

```
goroutine profile: total 22
10 @ ... net/http.(*connReader).backgroundRead ...

1 @ ...
#  regexp.makeOnePass.func1
#  regexp.makeOnePass
#  regexp.compileOnePass
#  regexp.compile
#  regexp.Compile
#  regexp.MustCompile
#  github.com/khiroaki-nutanix/go-perf/internal/analyzer.Analyze  ← analyzer.go:24
#  main.analyzeHandler                                             ← main.go:39
```

このスタックトレースは **現在 `regexp.MustCompile` を実行中のゴルーチンが存在する**ことを直接示しています。  
`analyzer.go:24` という行番号が示す通り、ループ内の `regexp.MustCompile` 呼び出しが  
リクエスト処理をブロックしている状況が確認できます。

### ゴルーチン数の変化に注目する

アイドル状態（リクエストがない状態）では `goroutine profile: total 3` 程度ですが、  
負荷がかかると `total 22` のように増加します。  
ゴルーチン数が際限なく増え続ける場合はゴルーチンリーク、  
特定のスタックで多数のゴルーチンが滞留している場合は処理のボトルネックを示すことがあります。

---

## 確認チェックリスト

| 確認項目 | 操作 | 期待する結果 |
|---------|------|-------------|
| サーバー起動 | `./bin/logserver` | 起動ログが表示される |
| pprof インデックス確認 | `curl http://localhost:8080/debug/pprof/` | プロファイル種別の一覧が返る |
| CPU プロファイル取得 | `go tool pprof -http=:9090 '.../profile?seconds=10'` | 10 秒後にブラウザ UI が開く |
| CPU Flame Graph | pprof UI → View → Flame Graph | `regexp.MustCompile` が帯の大半を占める |
| ヒーププロファイル取得 | `go tool pprof -http=:9090 '.../heap'` | `alloc_space` で `regexp.compile` が 98% 超 |
| ゴルーチンプロファイル確認 | `curl '.../goroutine?debug=1'` | スタックに `analyzer.Analyze` と `regexp.MustCompile` が含まれる |

すべての確認が取れたら [Chapter 4](./chapter4.md) に進みます。
