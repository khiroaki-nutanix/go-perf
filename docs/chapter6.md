# Chapter 6: ボトルネックの修正と効果確認

この章では Chapter 2〜5 で特定したボトルネックを修正し、  
ベンチマークとプロファイルの再取得で改善幅を定量的に確認します。

**この章で行うこと:**

| セクション | 内容 |
|-----------|------|
| 6-1 | ボトルネックの振り返りと修正内容の解説 |
| 6-2 | benchstat でビフォー/アフターを定量比較 |
| 6-3 | 修正後の CPU プロファイルを解析 |
| 6-4 | 修正後のヒーププロファイルを解析 |
| 6-5 | CLI・サーバーを修正版に切り替える |

---

## 6-1. ボトルネックの振り返りと修正内容

`internal/analyzer/analyzer.go`（ボトルネック版）と  
`internal/analyzer/analyzer_fixed.go`（修正版）を並べて比較します。

### ボトルネック 1: ループ内での `regexp.MustCompile`

**修正前 (`analyzer.go`)**

```go
for _, line := range lines {
    re := regexp.MustCompile(`^(\S+)\s+(\S+)\s+(\S+)\s+(\d+)\s+(\d+)$`)
    m := re.FindStringSubmatch(line)
    ...
}
```

**修正後 (`analyzer_fixed.go`)**

```go
// パッケージ初期化時に一度だけコンパイル
var logLineRe = regexp.MustCompile(`^(\S+)\s+(\S+)\s+(\S+)\s+(\d+)\s+(\d+)$`)

func AnalyzeFixed(lines []string) map[string]*PathStats {
    for _, line := range lines {
        m := logLineRe.FindStringSubmatch(line)
        ...
    }
}
```

`regexp.MustCompile` は正規表現の構文解析・NFA/DFA 構築・最適化を毎回行います。  
100 万行を処理する場合、同一パターンを **100 万回コンパイル**していたことになります。  
パッケージレベルの変数に移すことでコンパイルはプロセス起動時の **1 回**になります。

### ボトルネック 2: 行ごとの `map[string]string` アロケーション

**修正前**

```go
fields := map[string]string{
    "path":    m[3],
    "status":  m[4],
    "latency": m[5],
}
path := fields["path"]
latency, _ := strconv.ParseInt(fields["latency"], 10, 64)
if strings.HasPrefix(fields["status"], "5") { ... }
```

**修正後**

```go
path := m[3]
statusCode, _ := strconv.Atoi(m[4])
latency, _ := strconv.ParseInt(m[5], 10, 64)
if statusCode >= 500 { ... }
```

正規表現のサブマッチ (`m[3]` など) はすでに文字列として取り出せるため、  
中間の `map[string]string` は不要です。  
また `strings.HasPrefix(status, "5")` の代わりに整数比較 `statusCode >= 500` に変えることで  
文字列操作のオーバーヘッドもなくなります。

### ボトルネック 3: `string +=` による文字列結合

**修正前 (`FormatResult`)**

```go
var result string
for path, s := range stats {
    result += fmt.Sprintf("path=...", ...)
}
return result
```

**修正後 (`FormatResultFixed`)**

```go
var sb strings.Builder
for path, s := range stats {
    fmt.Fprintf(&sb, "path=...", ...)
}
return sb.String()
```

`string +=` は毎回新しい文字列を確保してコピーするため O(n²) のアロケーションになります。  
`strings.Builder` は内部バッファを拡張しながら書き込むため O(n) です。  
今回は集計対象パスが約 10 件と少なく、単体のベンチマーク差は軽微ですが、  
出力行数が増えるほど効果が大きくなります。

---

## 6-2. benchstat でビフォー/アフターを定量比較

### ベンチマーク結果をファイルに保存

修正前後を同じベンチマーク名で別ファイルに保存することで、  
`benchstat` が対応する行を比較できます。

```bash
# 修正前（ボトルネック版）を before.txt に保存
go test ./internal/analyzer/ \
  -bench='^BenchmarkAnalyze$' \
  -benchmem -count=6 -benchtime=3s \
  2>&1 | grep '^Benchmark' > before.txt

# 修正後（修正版）を after.txt に保存（ベンチマーク名を揃えるため sed で置換）
go test ./internal/analyzer/ \
  -bench='^BenchmarkAnalyzeFixed$' \
  -benchmem -count=6 -benchtime=3s \
  2>&1 | grep '^Benchmark' \
  | sed 's/BenchmarkAnalyzeFixed/BenchmarkAnalyze/' > after.txt
```

### benchstat で比較

```bash
benchstat before.txt after.txt
```

出力例:

```
           │  before.txt  │           after.txt            │
           │    sec/op    │   sec/op     vs base            │
Analyze-22    821.46m ± 1%   76.93m ± 1%  -90.64% (p=0.002 n=6)

           │  before.txt   │          after.txt             │
           │     B/op      │     B/op      vs base          │
Analyze-22   1220.48Mi ± 0%   18.32Mi ± 0%  -98.50% (p=0.002 n=6)

           │  before.txt  │         after.txt               │
           │  allocs/op   │  allocs/op   vs base            │
Analyze-22    16100.8k ± 0%   200.0k ± 0%  -98.76% (p=0.002 n=6)
```

### 結果の読み方

| 指標 | 修正前 | 修正後 | 改善率 |
|------|--------|--------|--------|
| 実行時間 (`sec/op`) | 821 ms | 77 ms | **-90.6%** |
| アロケーション量 (`B/op`) | 1,220 MiB | 18 MiB | **-98.5%** |
| アロケーション回数 (`allocs/op`) | 16,100 k | 200 k | **-98.8%** |

`(p=0.002 n=6)` は統計的有意性を示します。  
`p=0.002` は「差が偶然である確率が 0.2%」であることを意味し、6 回の試行で信頼できる差が確認できています。

---

## 6-3. 修正後の CPU プロファイルを解析

修正後のプロファイルを取得して、ホットパスがどう変化したかを確認します。

```bash
go test ./internal/analyzer/ \
  -bench='^BenchmarkAnalyzeFixed$' \
  -benchtime=5s \
  -cpuprofile=cpu_fixed.prof

go tool pprof -http=:9090 cpu_fixed.prof
```

Top ビューの出力例:

```
      flat  flat%   sum%        cum   cum%
     2.10s 34.65% 34.65%      5.11s 84.32%  regexp.(*Regexp).doOnePass
     2.03s 33.50% 68.15%      2.03s 33.50%  regexp/syntax.(*Inst).MatchRunePos
     0.20s  3.30% 71.95%      1.44s 23.76%  regexp.onePassNext
     ...
```

修正前と修正後の Top の比較:

| 修正前のホットパス | 修正後のホットパス |
|-------------------|-------------------|
| `regexp/syntax.(*parser).newRegexp` — 正規表現の**コンパイル** | `regexp.(*Regexp).doOnePass` — 正規表現の**マッチング** |
| `regexp.makeOnePass` — DFA の最適化 | `regexp/syntax.(*Inst).MatchRunePos` — 文字のマッチング |
| `regexp.compile` (累積 98%) | `regexp.FindStringSubmatch` (累積 98%) |

修正後は **`regexp.compile` 系がホットパスから消え**、代わりに `doOnePass`（実際のパターンマッチング処理）が上位に現れています。  
これは「無駄な繰り返し作業」から「本来必要な計算」にシフトしたことを示しており、  
これ以上同じアプローチでの最適化は難しい状態です。

---

## 6-4. 修正後のヒーププロファイルを解析

```bash
go test ./internal/analyzer/ \
  -bench='^BenchmarkAnalyzeFixed$' \
  -benchtime=5s \
  -memprofile=mem_fixed.prof

go tool pprof -http=:9090 mem_fixed.prof
```

`alloc_space` で確認した Top の出力例:

```
      flat  flat%   sum%        cum   cum%
  707.06MB 50.54% 50.54%   707.06MB 50.54%  regexp.(*Regexp).doOnePass
  664.56MB 47.51% 98.05%  1371.63MB 98.05%  regexp.(*Regexp).FindStringSubmatch
    1.00MB  0.07% 99.14%  1372.63MB 98.12%  analyzer.AnalyzeFixed
```

修正前後のヒープアロケーション比較:

| 修正前の主なアロケーション源 | 修正後の主なアロケーション源 |
|-----------------------------|------------------------------|
| `regexp/syntax.(*parser).newRegexp` — 構文木ノードの生成 | `regexp.(*Regexp).doOnePass` — マッチング用の一時バッファ |
| `regexp.compile` 累積で **98%** | `regexp.FindStringSubmatch` — サブマッチ結果の `[]string` |

修正後に残るアロケーションは `FindStringSubmatch` が行ごとに返す `[]string`（サブマッチ結果）です。  
これは正規表現マッチングに本質的に必要なもので、さらに削減するには  
`regexp.(*Regexp).FindReaderSubmatchIndex` などアロケーションを避える API への変更が必要になります。

---

## 6-5. CLI・サーバーを修正版に切り替える

`cmd/loganalyzer/main.go` の `Analyze` / `FormatResult` 呼び出しを `AnalyzeFixed` / `FormatResultFixed` に変更します。  
`cmd/logserver/main.go` は JSON レスポンスを直接生成するため `FormatResult` を使用しておらず、`Analyze` → `AnalyzeFixed` の変更のみ必要です。

### loganalyzer の変更箇所

`cmd/loganalyzer/main.go` の以下の 2 行を変更します。

```go
// 変更前
stats := analyzer.Analyze(lines)
fmt.Print(analyzer.FormatResult(stats))

// 変更後
stats := analyzer.AnalyzeFixed(lines)
fmt.Print(analyzer.FormatResultFixed(stats))
```

### logserver の変更箇所

`cmd/logserver/main.go` の `analyzeHandler` 内の以下の 1 行を変更します。

```go
// 変更前
stats := analyzer.Analyze(req.Lines)

// 変更後
stats := analyzer.AnalyzeFixed(req.Lines)
```

### 変更後のビルドと動作確認

```bash
go build -o bin/loganalyzer ./cmd/loganalyzer
go build -o bin/logserver   ./cmd/logserver

# CLI の実行時間を修正前と比較
time ./bin/loganalyzer testdata/sample_1M.log > /dev/null
```

修正前が約 8 秒かかっていた処理が、修正後は **1 秒以下**で完了します。

### サーバーの応答速度確認

修正後のサーバーを起動してレイテンシを比較します。

```bash
./bin/logserver &

# 修正後のサーバーに負荷をかけて応答時間を確認
bash scripts/load_test.sh
```

`hey` の出力で `Average` レイテンシが大幅に短縮されていることを確認します。

---

## 確認チェックリスト

| 確認項目 | コマンド | 期待する結果 |
|---------|---------|-------------|
| benchstat 比較 | `benchstat before.txt after.txt` | 実行時間 -90%、アロケーション -98% |
| 修正後の CPU プロファイル | `go tool pprof -http=:9090 cpu_fixed.prof` | Top に `regexp.compile` 系が現れない |
| 修正後のヒーププロファイル | `alloc_space` で確認 | `regexp.compile` 累積がなくなり `FindStringSubmatch` が主要因 |
| CLI 切り替え後のビルド | `go build ./cmd/loganalyzer` | エラーなし |
| CLI 実行時間 | `time ./bin/loganalyzer testdata/sample_1M.log` | 修正前比 1/10 以下 |
| サーバー切り替え後のビルド | `go build ./cmd/logserver` | エラーなし |
