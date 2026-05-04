# Chapter 4: Linux perf によるプロファイリング（CLI / サーバー）

この章では Linux カーネル付属の `perf` ツールを使って loganalyzer（CLI）と logserver（サーバー）のプロファイルを取得・解析します。

`perf` の特徴は、**コードを一切変更せずに**サンプリングできることです。  
ハードウェアパフォーマンスカウンターを利用してカーネルレベルでサンプリングするため、  
Go ランタイム内部（GC・スケジューラ）やシステムコールのコストも可視化できます。

**この章で行うこと:**

| セクション | 内容 |
|-----------|------|
| 4-1 | `perf` の仕組みとフレームポインタについて |
| 4-2 | CLI（loganalyzer）のプロファイリング |
| 4-3 | `perf report` の読み方 |
| 4-4 | サーバー（logserver）のプロファイリング（`-p PID` 指定） |

---

## 4-1. perf の仕組みとフレームポインタ

### サンプリングの仕組み

`perf record` は指定したイベント（デフォルトは `task-clock`、一定時間間隔の CPU クロック）をトリガーに、  
実行中のプログラムのプログラムカウンタとコールスタックを記録します。  
記録データは `perf.data`（または `-o` で指定したファイル）に保存され、  
`perf report` で集計・表示します。

### フレームポインタについて

`perf` がコールスタックを正確に遡るには **フレームポインタ**（`rbp` レジスタ）が必要です。  
Go は **1.12 以降でデフォルトでフレームポインタを保持**するコードを生成するため、  
特別なビルドオプションは不要です。

> **注意**: cgo を使うライブラリが `-fomit-frame-pointer` でコンパイルされている場合は、  
> `--call-graph=dwarf` を使うと DWARF デバッグ情報でスタックを復元できますが、  
> オーバーヘッドが大きくなります。今回のサンプルには cgo を含まないため、  
> `--call-graph=fp`（フレームポインタ方式）を使用します。

---

## 4-2. CLI（loganalyzer）のプロファイリング

### perf record の実行

```bash
perf record -g --call-graph=fp -o perf_cli.data -- \
  bin/loganalyzer testdata/sample_1M.log > /dev/null
```

オプションの意味:

| オプション | 意味 |
|-----------|------|
| `-g` | コールグラフ（スタックトレース）を記録する |
| `--call-graph=fp` | フレームポインタ方式でコールスタックを展開する |
| `-o perf_cli.data` | 記録データの出力先ファイル名 |
| `--` | 以降がプロファイル対象のコマンドであることを示す |

実行が完了すると記録件数とファイルサイズが表示されます。

```
[ perf record: Woken up 35 times to write data ]
[ perf record: Captured and wrote 8.865 MB perf_cli.data (51002 samples) ]
```

> `testdata/sample_1M.log` がない場合は先に生成してください。
> ```bash
> go run ./scripts/gen_logs.go 1000000 testdata/sample_1M.log
> ```

### perf report の実行

```bash
perf report -i perf_cli.data --stdio --no-children
```

`--stdio` は TUI ではなく標準出力にテキストで出力するオプションです。  
`--no-children` についてはセクション 4-3 で説明します。

出力例（上位抜粋）:

```
# Samples: 124K of event 'task-clock:ppp'
# Event count (approx.): 31104000000
#
# Overhead  Command      Shared Object  Symbol
#
    13.47%  loganalyzer  loganalyzer    [.] runtime.tryDeferToSpanScan
     5.53%  loganalyzer  loganalyzer    [.] runtime.mallocgcSmallNoscan
     5.32%  loganalyzer  loganalyzer    [.] runtime.growslice
     3.44%  loganalyzer  loganalyzer    [.] regexp.makeOnePass.func1
     2.89%  loganalyzer  loganalyzer    [.] regexp.(*Regexp).doOnePass
     2.57%  loganalyzer  loganalyzer    [.] regexp.onePassCopy
     2.54%  loganalyzer  loganalyzer    [.] regexp.mergeRuneSets
     ...
```

---

## 4-3. perf report の読み方

### Overhead 列: flat と children

`perf report` の `Overhead` 列にはデフォルトで **children を含む累積コスト**が表示されます。  
`--no-children` を指定すると、その関数自身のサンプルのみ（flat）になります。

| 表示モード | 意味 | pprof との対応 |
|-----------|------|--------------|
| デフォルト（children あり） | 呼び出し先を含む累積コスト | `cum%` に相当 |
| `--no-children`（flat のみ） | その関数自身のコスト | `flat%` に相当 |

children あり（デフォルト）で見ると、`analyzer.Analyze` と `regexp.MustCompile` が明確に浮かび上がります。

```bash
perf report -i perf_cli.data --stdio
```

```
# Overhead  Command      Shared Object  Symbol
#
    99.36%  loganalyzer  loganalyzer    [.] runtime.goexit.abi0
    73.32%  loganalyzer  loganalyzer    [.] main.main
    71.99%  loganalyzer  loganalyzer    [.] github.com/.../analyzer.Analyze   ← 72%
    63.66%  loganalyzer  loganalyzer    [.] regexp.MustCompile                ← 64%
    63.61%  loganalyzer  loganalyzer    [.] regexp.compile
    30.56%  loganalyzer  loganalyzer    [.] regexp.compileOnePass
    23.58%  loganalyzer  loganalyzer    [.] regexp.makeOnePass
    21.60%  loganalyzer  loganalyzer    [.] regexp/syntax.parse
    ...
```

`analyzer.Analyze` の 72% の CPU 時間のうち、`regexp.MustCompile` が 64% を占めていることが読み取れます。

### Symbol 列のプレフィックス

| プレフィックス | 意味 |
|-------------|------|
| `[.]` | ユーザー空間のシンボル（実行バイナリ本体） |
| `[k]` | カーネル空間のシンボル |
| `[libXXX.so.N]` 等（DSO 名） | 共有ライブラリ（libc など）のシンボル |

### コールチェーンの確認

`perf report --stdio` はシンボルの下にコールチェーンを展開して表示します。

```
     5.32%  loganalyzer  loganalyzer    [.] runtime.growslice
            |
            ---runtime.growslice
               |--2.44%--regexp.mergeRuneSets
               |          regexp.makeOnePass.func1
               |          regexp.makeOnePass
               |          regexp.compileOnePass
               |          regexp.compile
               |          regexp.MustCompile
               |          github.com/.../analyzer.Analyze   ← ここから呼び出されている
               |          main.main
```

`runtime.growslice` のサンプルの 2.44% は `regexp.mergeRuneSets` → `regexp.MustCompile` → `analyzer.Analyze` という経路で呼ばれており、  
正規表現コンパイル中の内部スライス拡張コストであることがわかります。

### TUI モードでの操作（オプション）

`--stdio` を外すと対話的な TUI が起動します。  
TUI でのキー操作:

| キー | 操作 |
|------|------|
| `↑` `↓` | シンボル選択 |
| `Enter` | コールチェーンの展開・折りたたみ |
| `a` | アノテーション表示（ソースコード or 逆アセンブル） |
| `q` | 終了 |

---

## 4-4. サーバー（logserver）のプロファイリング

サーバーは常駐プロセスのため、`--` でコマンドを渡すのではなく  
**プロセス ID（PID）を指定**して記録します。

### ターミナル構成

**ターミナル 1** でサーバーを起動します。

```bash
./bin/logserver
```

**ターミナル 2** で以降の作業を行います。

### PID の確認

```bash
pgrep -f bin/logserver
```

または、サーバーの起動ログに表示された PID を使用します（`$!` で取得可能）。

```bash
./bin/logserver &
SERVER_PID=$!
echo "PID: $SERVER_PID"
```

### 負荷をかけながら perf record

CPU プロファイルに意味のあるサンプルを集めるために、記録中は継続的にリクエストを送ります。

```bash
# 負荷をバックグラウンドで実行
bash scripts/load_test.sh http://localhost:8080 testdata/sample_100k.log 5000 10 > /dev/null &

# PID を指定して 10 秒間記録（sudo が必要な場合あり）
perf record -g --call-graph=fp -o perf_server.data -p $SERVER_PID sleep 10

wait
```

`-p <PID>` と `sleep 10` を組み合わせることで「指定プロセスに対して 10 秒間記録」となります。

実行完了後:

```
[ perf record: Woken up 35 times to write data ]
[ perf record: Captured and wrote 8.865 MB perf_server.data (51002 samples) ]
```

### perf report で確認

```bash
perf report -i perf_server.data --stdio
```

children あり表示でのコールチェーン抜粋:

```
     3.22%  logserver  logserver  [.] regexp.makeOnePass.func1
            |
            ---regexp.makeOnePass.func1
               regexp.makeOnePass
               regexp.compileOnePass
               regexp.compile
               regexp.MustCompile
               github.com/.../analyzer.Analyze
               main.analyzeHandler               ← HTTP ハンドラから呼ばれている
               net/http.HandlerFunc.ServeHTTP
               net/http.(*ServeMux).ServeHTTP
               net/http.(*conn).serve
```

CLI と同じく `regexp.MustCompile` がボトルネックとして現れており、  
HTTP リクエスト処理の文脈（`analyzeHandler` → `Analyze`）から呼ばれていることも確認できます。

---

## 確認チェックリスト

| 確認項目 | コマンド | 期待する結果 |
|---------|---------|-------------|
| CLI の perf record | `perf record -g --call-graph=fp -o perf_cli.data -- bin/loganalyzer ...` | `perf_cli.data` が生成される |
| CLI の perf report (flat) | `perf report -i perf_cli.data --stdio --no-children` | `regexp.*` 関数が上位に並ぶ |
| CLI の perf report (children) | `perf report -i perf_cli.data --stdio` | `analyzer.Analyze` が 70% 超、`regexp.MustCompile` が 60% 超 |
| サーバーの起動と PID 確認 | `./bin/logserver & SERVER_PID=$!` | PID が取得できる |
| サーバーの perf record | `perf record -g --call-graph=fp -o perf_server.data -p $SERVER_PID sleep 10` | `perf_server.data` が生成される |
| サーバーの perf report | `perf report -i perf_server.data --stdio` | `regexp.MustCompile` → `analyzeHandler` のコールチェーンが確認できる |

すべての確認が取れたら [Chapter 5](./chapter5.md) に進みます。
