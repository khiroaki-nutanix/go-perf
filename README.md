# go-perf

> **Note**: All tutorial documents in this repository are written in **Japanese**.  
> **Note**: This repository was created with [Cursor](https://www.cursor.com/) using the **Claude Sonnet 4.6** model.

## Overview (English)

**go-perf** is a hands-on tutorial for performance profiling of Go programs on **Linux**.

Starting from a deliberately slow Go application — a log analyzer CLI and an HTTP server — the tutorial walks through multiple profiling techniques to identify and fix CPU and memory bottlenecks.

### What You Will Learn

- How to collect CPU and heap profiles with **`runtime/pprof`** and **`go test -bench`**
- How to expose live profiling endpoints in a running server via **`net/http/pprof`**
- How to profile any binary without code changes using **Linux `perf`**
- How to perform continuous profiling with **Parca** (eBPF-based, agent + server)
- How to measure the impact of fixes with **`benchstat`** and verify them with profiles

### Tutorial Structure

| Chapter | Title |
|---------|-------|
| [Chapter 0](docs/chapter0.md) | Environment Setup |
| [Chapter 1](docs/chapter1.md) | Sample Programs and Verification |
| [Chapter 2](docs/chapter2.md) | Profiling with `runtime/pprof` + `go test` (CLI) |
| [Chapter 3](docs/chapter3.md) | Profiling with `net/http/pprof` (Server) |
| [Chapter 4](docs/chapter4.md) | Profiling with Linux `perf` (CLI / Server) |
| [Chapter 5](docs/chapter5.md) | Continuous Profiling with Parca (Server) |
| [Chapter 6](docs/chapter6.md) | Fixing Bottlenecks and Measuring Improvements |
| [Chapter 7](docs/chapter7.md) | Further Learning Guidance |

### Requirements

- **OS**: Native Linux only (Ubuntu or other Debian-based distributions recommended)  
  WSL2 is **not supported** for `perf` and Parca Agent (eBPF limitation)
- **Go**: 1.22 or later
- See [Chapter 0](docs/chapter0.md) for full setup instructions

### Repository Structure

```
go-perf/
├── cmd/
│   ├── loganalyzer/        # CLI program (reads log files, outputs per-path stats)
│   └── logserver/          # HTTP server (POST /analyze, GET /healthz, /debug/pprof/)
├── internal/
│   └── analyzer/
│       ├── analyzer.go         # Bottleneck version
│       ├── analyzer_fixed.go   # Optimized version (used in Chapter 6)
│       └── analyzer_bench_test.go
├── scripts/
│   ├── gen_logs.go         # Test data generator (//go:build ignore)
│   └── load_test.sh        # Load test script using hey
├── parca/
│   └── parca-agent.yaml    # Parca Agent configuration
├── docs/                   # Tutorial chapters (Japanese)
├── plans/                  # Planning documents (Japanese)
├── AGENTS.md               # AI agent guidance
└── go.mod
```

---

## 概要 (日本語)

**go-perf** は、**Linux** 上で動作する Go プログラムのパフォーマンスプロファイリングを学ぶハンズオンチュートリアルです。

意図的に遅く実装したログ集計 CLI とHTTP サーバーを題材に、複数の手法でボトルネックを特定・修正する一連の流れを体験できます。

### 学習内容

- **`runtime/pprof`** および **`go test -bench`** による CPU プロファイルとヒーププロファイルの取得
- 稼働中のサーバーから **`net/http/pprof`** でライブプロファイルを取得する方法
- コードを変更せずにバイナリをプロファイリングする **Linux `perf`** の使い方
- eBPF ベースの継続的プロファイリングツール **Parca**（Agent + Server）のセットアップと活用
- **`benchstat`** による修正前後の定量比較とプロファイルでの改善確認

### チュートリアル構成

| Chapter | タイトル |
|---------|---------|
| [Chapter 0](docs/chapter0.md) | 環境セットアップ |
| [Chapter 1](docs/chapter1.md) | サンプルプログラムの説明と動作確認 |
| [Chapter 2](docs/chapter2.md) | `runtime/pprof` + `go test` によるプロファイリング（CLI） |
| [Chapter 3](docs/chapter3.md) | `net/http/pprof` によるプロファイリング（サーバー） |
| [Chapter 4](docs/chapter4.md) | Linux `perf` によるプロファイリング（CLI / サーバー） |
| [Chapter 5](docs/chapter5.md) | Parca による継続的プロファイリング（サーバー） |
| [Chapter 6](docs/chapter6.md) | ボトルネックの修正と効果確認 |
| [Chapter 7](docs/chapter7.md) | 今後の学習指針 |

### 動作環境

- **OS**: ネイティブ Linux のみ（Ubuntu 等の Debian 系ディストリビューション推奨）  
  WSL2 は `perf` および Parca Agent（eBPF）の制限により**非対応**
- **Go**: 1.22 以上
- 詳細なセットアップ手順は [Chapter 0](docs/chapter0.md) を参照してください
