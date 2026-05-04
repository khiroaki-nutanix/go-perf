# Chapter 1: サンプルプログラムの説明と動作確認

---

## 1-1. リポジトリ構造

```
go-perf/
├── cmd/
│   ├── loganalyzer/            # CLI プログラム
│   │   └── main.go
│   └── logserver/              # サーバープログラム
│       └── main.go
├── internal/
│   └── analyzer/
│       ├── analyzer.go         # 集計ロジック
│       ├── analyzer_fixed.go   # 改善版集計ロジック（Chapter 6 で使用）
│       └── analyzer_bench_test.go
├── scripts/
│   ├── gen_logs.go             # テストデータ生成スクリプト
│   └── load_test.sh            # サーバー負荷テストスクリプト
├── parca/
│   └── parca-agent.yaml        # Parca Agent 設定
├── testdata/                   # 生成したログファイルを置く場所
├── docs/
├── go.mod
└── README.md
```

---

## 1-2. サンプルプログラムの概要

### 処理対象のログフォーマット

サンプルプログラムが処理するのは、以下のフォーマットのアクセスログ行です。

```
TIMESTAMP METHOD PATH STATUS_CODE LATENCY_MS
```

例:

```
2024-01-01T00:00:00Z GET /api/users 200 42
2024-01-01T00:00:01Z POST /api/auth/login 500 128
```

### 集計ロジック (`internal/analyzer/`)

`analyzer.go` に実装されている `Analyze` 関数が中心的な処理を担います。

- 各ログ行を正規表現でパース（タイムスタンプ・メソッド・パス・ステータスコード・レイテンシを抽出）
- パスをキーにして、エラー件数（5xx）・合計レイテンシ・リクエスト数を集計
- `FormatResult` 関数で集計結果を人が読める形式の文字列に変換

`analyzer_fixed.go` には `AnalyzeFixed` / `FormatResultFixed` という改善版の実装が用意されています。Chapter 6 でこちらへの切り替えを行います。

### CLI プログラム (`cmd/loganalyzer/`)

シェルから起動してログファイルを処理し、集計結果を出力して終了するプログラムです。

```
入力: コマンドライン引数でファイルパスを指定、または標準入力から読み込む
処理: Analyze() で全行を集計
出力: 標準出力にパスごとの統計を表示
```

`-cpuprofile` / `-memprofile` フラグを指定するとプロファイルファイルを書き出せます（Chapter 2 で使用）。

### サーバープログラム (`cmd/logserver/`)

起動するとポート 8080 で HTTP サーバーとして稼働し続けるプログラムです。

| エンドポイント | メソッド | 説明 |
|---------------|---------|------|
| `/analyze` | POST | ログ行の配列を受け取り集計結果を JSON で返す |
| `/healthz` | GET | 死活確認（`ok` を返す） |
| `/debug/pprof/` | GET | pprof エンドポイント（Chapter 3 で使用） |

`/debug/pprof/` は `import _ "net/http/pprof"` によって自動登録されます。

---

## 1-3. テストデータの生成

ベンチマークと動作確認に使うログファイルを `scripts/gen_logs.go` で生成します。  
リポジトリルートで以下を実行してください。

```bash
# 10 万行（ベンチマーク・動作確認用）
go run ./scripts/gen_logs.go 100000 testdata/sample_100k.log

# 100 万行（より長時間のプロファイル取得に使用）
go run ./scripts/gen_logs.go 1000000 testdata/sample_1M.log
```

生成が完了すると標準エラーに件数とパスが表示されます。

```
generated 100000 lines -> testdata/sample_100k.log
```

ファイルサイズの目安:
- `sample_100k.log` ≈ 5 MB
- `sample_1M.log`   ≈ 46 MB

---

## 1-4. CLI の動作確認

### ビルド

```bash
go build -o bin/loganalyzer ./cmd/loganalyzer
```

### 実行

```bash
# ファイルを引数で指定
./bin/loganalyzer testdata/sample_100k.log

# 標準入力から渡す
cat testdata/sample_100k.log | ./bin/loganalyzer
```

出力例:

```
path=/api/auth/login               error_count= 1562 avg_latency_ms=   250.42 request_count=   9985
path=/api/cart                     error_count= 1560 avg_latency_ms=   249.73 request_count=   9962
path=/api/checkout                 error_count= 1498 avg_latency_ms=   249.46 request_count=   9960
...
```

実行時間の計測（後の章で比較するため基準値として記録しておく）:

```bash
time ./bin/loganalyzer testdata/sample_100k.log > /dev/null
```

---

## 1-5. サーバーの動作確認

### ビルドと起動

別のターミナルを開き、サーバーを起動します。

```bash
go build -o bin/logserver ./cmd/logserver
./bin/logserver
```

起動に成功すると以下のログが表示されます。

```
2024/01/01 00:00:00 starting logserver on :8080
2024/01/01 00:00:00 pprof available at http://localhost:8080/debug/pprof/
```

### ヘルスチェック

```bash
curl http://localhost:8080/healthz
```

`ok` が返れば正常です。

### `/analyze` エンドポイントの確認

サンプルのログ行を含む JSON を POST します。

```bash
curl -s -X POST http://localhost:8080/analyze \
  -H "Content-Type: application/json" \
  -d '{
    "lines": [
      "2024-01-01T00:00:00Z GET /api/users 200 42",
      "2024-01-01T00:00:01Z POST /api/auth/login 500 128",
      "2024-01-01T00:00:02Z GET /api/users 200 35"
    ]
  }' | python3 -m json.tool
```

出力例:

```json
{
    "stats": {
        "/api/auth/login": {
            "error_count": 1,
            "avg_latency_ms": 128.0,
            "request_count": 1
        },
        "/api/users": {
            "error_count": 0,
            "avg_latency_ms": 38.5,
            "request_count": 2
        }
    }
}
```

### 大量データでの確認（負荷テストスクリプト）

`scripts/load_test.sh` を使うと `hey` を使った連続リクエストを実行できます。

```bash
bash scripts/load_test.sh
```

デフォルトでは 200 リクエスト・並列 10 で `http://localhost:8080/analyze` を叩きます。  
引数でカスタマイズ可能です。

```bash
# bash scripts/load_test.sh [server_url] [sample_file] [requests] [concurrency]
bash scripts/load_test.sh http://localhost:8080 testdata/sample_100k.log 500 20
```

---

## 確認チェックリスト

| 確認項目 | コマンド | 期待する結果 |
|---------|---------|-------------|
| テストデータ生成 | `ls -lh testdata/` | `sample_100k.log` が存在する |
| CLI ビルド | `go build ./cmd/loganalyzer` | エラーなし |
| CLI 実行 | `./bin/loganalyzer testdata/sample_100k.log` | パス別の集計結果が表示される |
| サーバービルド | `go build ./cmd/logserver` | エラーなし |
| サーバー起動 | `./bin/logserver` | 起動ログが表示される |
| ヘルスチェック | `curl localhost:8080/healthz` | `ok` が返る |
| API 動作確認 | `curl -X POST ...` | JSON 形式の集計結果が返る |

すべての確認が取れたら [Chapter 2](./chapter2.md) に進みます。
