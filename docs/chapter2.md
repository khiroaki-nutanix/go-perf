# Chapter 2: runtime/pprof + go test によるプロファイリング（CLI）

この章では `go test` のベンチマーク機能と `runtime/pprof` パッケージを使って、CLI プログラム（loganalyzer）のパフォーマンスを計測・解析します。

**この章で行うこと:**

| セクション | 内容 |
|-----------|------|
| 2-A | `go test -bench` でベンチマーク計測（実行時間・アロケーション量） |
| 2-B | `-cpuprofile` で CPU プロファイルを取得し `go tool pprof` で解析 |
| 2-C | `-memprofile` でヒーププロファイルを取得し解析 |
| 2-D | CLI バイナリに直接 `-cpuprofile` フラグを渡して実行時プロファイルを取得 |

---

## 2-A. ベンチマーク計測

### ベンチマーク関数の構成

`internal/analyzer/analyzer_bench_test.go` には以下の 4 つのベンチマークが定義されています。

```go
func BenchmarkAnalyze(b *testing.B)          // ボトルネック版
func BenchmarkAnalyzeFixed(b *testing.B)     // 修正版（Chapter 6 で使用）
func BenchmarkFormatResult(b *testing.B)
func BenchmarkFormatResultFixed(b *testing.B)
```

Go のベンチマーク関数は `testing.B` を引数に取り、`b.N` 回ループを回します。  
`go test` ランナーが実行時間が安定するまで `b.N` を自動調整します。

### 実行

```bash
go test ./internal/analyzer/ \
  -bench=. \
  -benchmem \
  -count=3 \
  -benchtime=3s
```

オプションの意味:

| オプション | 意味 |
|-----------|------|
| `-bench=.` | すべてのベンチマーク関数を実行（正規表現） |
| `-benchmem` | アロケーション量も計測する |
| `-count=3` | 3 回繰り返して統計的なばらつきを確認する |
| `-benchtime=3s` | 1 回あたり最低 3 秒間実行する |

### 出力例と読み方

```
BenchmarkAnalyze-22         	       4	 821027953 ns/op	1279769136 B/op	16100790 allocs/op
BenchmarkAnalyze-22         	       4	 808791298 ns/op	1279759578 B/op	16100736 allocs/op
BenchmarkAnalyze-22         	       4	 811960540 ns/op	1279761736 B/op	16100764 allocs/op
BenchmarkAnalyzeFixed-22    	      46	  76449513 ns/op	  19211927 B/op	   200020 allocs/op
BenchmarkAnalyzeFixed-22    	      44	  76059076 ns/op	  19211968 B/op	   200021 allocs/op
BenchmarkAnalyzeFixed-22    	      46	  76130790 ns/op	  19211877 B/op	   200020 allocs/op
```

各列の意味:

| 列 | 内容 |
|----|------|
| `4` / `46` | `b.N`（3 秒以内に何回実行できたか） |
| `821027953 ns/op` | 1 回あたりの実行時間（約 821 ms） |
| `1279769136 B/op` | 1 回あたりのヒープアロケーション量（約 1.2 GB） |
| `16100790 allocs/op` | 1 回あたりのアロケーション回数（約 1,610 万回） |

ボトルネック版（`BenchmarkAnalyze`）と修正版（`BenchmarkAnalyzeFixed`）の比較:

| 指標 | ボトルネック版 | 修正版 | 改善比 |
|------|--------------|-------|--------|
| 実行時間 | ~821 ms | ~76 ms | **約 10.8 倍高速** |
| アロケーション量 | ~1.2 GB | ~19 MB | **約 66 倍削減** |
| アロケーション回数 | ~1,610 万回 | ~20 万回 | **約 80 倍削減** |

この数値だけでも「何かが大量にメモリを消費している」ことが明確ですが、  
どの関数が原因かはプロファイルを見て初めて分かります。

---

## 2-B. CPU プロファイルの取得と解析

### プロファイルの取得

```bash
go test ./internal/analyzer/ \
  -bench='^BenchmarkAnalyze$' \
  -benchtime=5s \
  -cpuprofile=cpu.prof
```

`'^BenchmarkAnalyze$'` の `$` は正規表現の終端を意味し、  
`BenchmarkAnalyzeFixed` を除外して `BenchmarkAnalyze` だけを実行します。  
シングルクォートで囲むことで、bash が `$` を変数展開しないようにします。

実行が完了すると `cpu.prof` が生成されます。

### go tool pprof UI の起動

```bash
go tool pprof -http=:9090 cpu.prof
```

`http://localhost:9090` がブラウザで開きます。

> SSH 経由でリモートマシンを使用している場合は、ローカルマシンからポートフォワードしてください。
> ```bash
> ssh -L 9090:localhost:9090 user@remote-host
> ```

### 各ビューの見方

ブラウザ上部のナビゲーションメニューから表示を切り替えられます。

#### Top ビュー（デフォルト）

関数ごとの CPU 時間を一覧表示します。

| 列 | 意味 |
|----|------|
| `flat` | その関数自身が使った CPU 時間 |
| `flat%` | 全体に占める割合 |
| `sum%` | 表の上から現在行までの `flat%` の累計（どこまでで全体の何割を説明できるかの目安） |
| `cum` | 呼び出し先も含めた累積 CPU 時間 |
| `cum%` | 累積の割合 |

実行すると上位に `regexp` パッケージ内の関数が並びます。

```
      flat  flat%   sum%        cum   cum%
     0.68s  7.79%  7.79%      0.76s  8.71%  runtime.tryDeferToSpanScan
     ...
     0.41s  4.70% 19.47%      0.64s  7.33%  regexp.onePassCopy
     0.39s  4.47% 23.94%      0.82s  9.39%  regexp.(*Regexp).doOnePass
     ...
     0.27s  3.09% 34.71%      1.97s 22.57%  regexp.makeOnePass.func1
     0.27s  3.09% 37.80%      2.68s 30.70%  runtime.mallocgc
     ...
```

`sum%` は上位行から現在行までの `flat%` の累計です。`regexp.*` 関数を個別に見ると各行の `flat%` は小さいですが、合計すると全体の大半を占めています。  
これらは正規表現のコンパイル処理（構文解析・最適化・コピー）にあたる関数群です。

#### Flame Graph ビュー

メニュー **View → Flame Graph** を選択します。

横幅が CPU 時間の割合を表し、呼び出しスタックが上に積み重なります。

- 一番下の広い帯が `testing.(*B).launch` など Go テストフレームワーク
- その上に `analyzer.Analyze` が現れる
- `analyzer.Analyze` の上に `regexp.MustCompile` → `regexp.compile` → `regexp/syntax.parse` ... と regexp のスタックが積み重なる
- `regexp.MustCompile` のブロックが `analyzer.Analyze` の帯のほぼ全幅を占めていることが確認できる

この「ほぼ全幅」が意味するのは、`Analyze` 関数が消費する CPU 時間のほとんどを  
正規表現のコンパイルに費やしているということです。

#### Graph ビュー

メニュー **View → Graph** を選択します。

呼び出しグラフとして表示されます。  
`regexp.MustCompile` から複数の内部関数へ矢印が広がり、そのまとまりが大きいことが視覚的にわかります。

#### Source ビュー

メニュー **View → Source** を選択し、検索ボックスに `Analyze` と入力します。

ソースコードの各行にサンプル数が表示されます。  
ループ内の `regexp.MustCompile(...)` の行に多くのサンプルが集中していることが確認できます。

---

## 2-C. ヒーププロファイルの取得と解析

### プロファイルの取得

```bash
go test ./internal/analyzer/ \
  -bench='^BenchmarkAnalyze$' \
  -benchtime=5s \
  -memprofile=mem.prof
```

### go tool pprof UI の起動

```bash
go tool pprof -http=:9090 mem.prof
```

### アロケーションの確認

ヒーププロファイルには以下の 4 つのサンプルタイプがあります。  
UI 右上の **SAMPLE** ドロップダウンで切り替えられます。

| サンプルタイプ | 意味 |
|--------------|------|
| `alloc_objects` | 確保されたオブジェクトの**個数**（GC 回収済みも含む） |
| `alloc_space` | 確保されたメモリの**総量**（GC 回収済みも含む） |
| `inuse_objects` | プロファイル取得時点で生存しているオブジェクトの個数 |
| `inuse_space` | プロファイル取得時点で生存しているメモリの量 |

ボトルネック調査では主に `alloc_space`（どこで多くのメモリを確保したか）を見ます。

**SAMPLE を `alloc_space` にして Top ビューを確認すると:**

```
      flat  flat%   sum%        cum   cum%
    2.24GB 23.51%         2.24GB 23.51%  regexp/syntax.(*parser).newRegexp
    1.95GB 20.44%         1.95GB 20.44%  regexp/syntax.(*compiler).inst
    1.77GB 18.54%         1.77GB 18.54%  regexp.onePassCopy
    0.86GB  9.01%         0.86GB  9.01%  regexp.mergeRuneSets.func2
    ...
                                 9.35GB 98.21%  regexp.compile  ← 累積で 98%
```

全アロケーションの 98% 以上が `regexp.compile` の呼び出しツリーに集中しています。  
これはループ内で `regexp.MustCompile` を呼ぶたびに正規表現のコンパイルが発生し、  
大量のオブジェクトが生成・廃棄されていることを示しています。

**Flame Graph に切り替えると:**

帯のほぼ全体が `regexp.compile` → `regexp/syntax.parse` の系統で埋まっており、  
`analyzer.Analyze` 本来の集計処理（`strconv.ParseInt` など）は非常に細い帯として現れます。

---

## 2-D. CLI バイナリへの直接埋め込みによるプロファイル取得

`go test` ではなく、実際の `loganalyzer` バイナリにプロファイルを取得させる方法です。  
本番に近い条件（ファイル I/O・バッファリング含む）での計測が可能です。

`cmd/loganalyzer/main.go` にはあらかじめ `-cpuprofile` / `-memprofile` フラグが組み込まれています。

### CPU プロファイルの取得

```bash
./bin/loganalyzer -cpuprofile=cpu_cli.prof testdata/sample_1M.log > /dev/null
```

> `sample_1M.log` は処理に約 8 秒かかるため、十分なサンプル数が得られます。  
> ファイルがない場合は先に生成してください:
> ```bash
> go run ./scripts/gen_logs.go 1000000 testdata/sample_1M.log
> ```

### メモリプロファイルの取得

```bash
./bin/loganalyzer -memprofile=mem_cli.prof testdata/sample_1M.log > /dev/null
```

### プロファイルの確認

```bash
go tool pprof -http=:9090 cpu_cli.prof
go tool pprof -http=:9090 mem_cli.prof
```

`go test` で取得したプロファイルと同様に、`regexp.MustCompile` がホットパスに現れます。  
バイナリから取得したプロファイルでは、ファイル読み込み（`bufio.Scanner`）のコストも含まれるため、  
より実際の処理比率に近い結果が得られます。

### runtime/pprof API の実装箇所（参考）

`cmd/loganalyzer/main.go` の該当箇所を抜粋します。

```go
if *cpuprofile != "" {
    f, _ := os.Create(*cpuprofile)
    defer f.Close()
    pprof.StartCPUProfile(f)
    defer pprof.StopCPUProfile()
}

// ... 処理 ...

if *memprofile != "" {
    f, _ := os.Create(*memprofile)
    defer f.Close()
    pprof.WriteHeapProfile(f)
}
```

`StartCPUProfile` から `StopCPUProfile` までの区間が CPU プロファイルの対象になります。  
`WriteHeapProfile` は呼び出し時点のヒープ状態を書き出します。

---

## 確認チェックリスト

| 確認項目 | コマンド | 期待する結果 |
|---------|---------|-------------|
| ベンチマーク実行 | `go test ./internal/analyzer/ -bench=. -benchmem` | ボトルネック版が修正版より 10 倍以上遅い |
| CPU プロファイル取得 | `-cpuprofile=cpu.prof` | `cpu.prof` が生成される |
| CPU Top ビュー | `go tool pprof -http=:9090 cpu.prof` | Top に `regexp.*` 関数が並ぶ |
| CPU Flame Graph | pprof UI → View → Flame Graph | `regexp.MustCompile` が帯の大半を占める |
| ヒーププロファイル取得 | `-memprofile=mem.prof` | `mem.prof` が生成される |
| ヒープ Top ビュー | `alloc_space` で確認 | `regexp.compile` の累積が 90% 超 |
| CLI プロファイル取得 | `./bin/loganalyzer -cpuprofile=... sample_1M.log` | `cpu_cli.prof` が生成される |

すべての確認が取れたら [Chapter 3](./chapter3.md) に進みます。
