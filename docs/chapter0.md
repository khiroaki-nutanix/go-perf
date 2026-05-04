# Chapter 0: 環境セットアップ

このチュートリアルでは以下のツールを使用します。Chapter 0 では各ツールのインストールと動作確認を行います。

> **前提 (OS)**: **ネイティブ Linux 環境**で実行することを想定しています。  
> WSL2 は `perf` の一部機能および Parca Agent の eBPF プログラムロードに制限があるため、WSL2 では正しく動作しない場合があります。
>
> **前提 (ディストリビューション)**: パッケージのインストール手順は **Ubuntu などの Debian 系ディストリビューション** (`apt`) を前提としています。  
> Red Hat 系（Fedora, RHEL など）の場合は `apt` を適宜 `dnf` / `yum` に読み替えてください。

---

## 0-1. Go (1.22 以上)

### インストール確認

```bash
go version
```

`go version go1.22.0 linux/amd64` 以上が表示されれば問題ありません。

### インストールされていない場合

[go.dev/dl](https://go.dev/dl/) から Linux 向けのアーカイブをダウンロードしてインストールします。

```bash
# 例: Go 1.22.5 を /usr/local にインストール
curl -OL https://go.dev/dl/go1.22.5.linux-amd64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.22.5.linux-amd64.tar.gz
```

`~/.bashrc`（または `~/.profile`）に以下を追加してパスを通します。

```bash
export PATH=$PATH:/usr/local/go/bin
export PATH=$PATH:$(go env GOPATH)/bin
```

設定を反映します。

```bash
source ~/.bashrc
go version
```

---

## 0-2. perf

### インストール

`perf` は Linux カーネルのバージョンに対応したパッケージを使用する必要があります。

```bash
sudo apt update
sudo apt install -y linux-tools-common linux-tools-generic linux-tools-$(uname -r)
```

> カーネルバージョン固有のパッケージ (`linux-tools-$(uname -r)`) が存在しない場合は `linux-tools-generic` のみで代替できます。

### 動作確認

```bash
perf --version
```

### カーネルパラメータの設定

`perf` をルート権限なしで使用するためにカーネルパラメータを変更します。

```bash
# 現在のセッションに適用
sudo sh -c 'echo 1 > /proc/sys/kernel/perf_event_paranoid'
sudo sh -c 'echo 0 > /proc/sys/kernel/kptr_restrict'
```

再起動後も設定を維持するには `/etc/sysctl.d/99-perf.conf` に書き込みます。

```bash
sudo tee /etc/sysctl.d/99-perf.conf <<'EOF'
kernel.perf_event_paranoid = 1
kernel.kptr_restrict = 0
EOF
sudo sysctl --system
```

### debugfs のマウント確認

```bash
mount | grep debugfs
```

何も表示されない場合はマウントします。

```bash
sudo mount -t debugfs none /sys/kernel/debug
```

---

## 0-3. hey（HTTP 負荷テストツール）

サーバー型プログラムへの負荷をかけるために使用します。

```bash
go install github.com/rakyll/hey@latest
hey 2>&1 | head -3
```

`Usage:` から始まるヘルプが表示されれば正常にインストールされています。

---

## 0-4. benchstat（ベンチマーク結果比較ツール）

ボトルネック修正前後のベンチマーク結果を統計的に比較するために使用します。

```bash
go install golang.org/x/perf/cmd/benchstat@latest
benchstat --help
```

---

## 0-5. Parca Server

Parca Server は収集したプロファイルデータを保存し、ブラウザ UI を提供します。

### バイナリのダウンロード

```bash
mkdir -p ~/parca && cd ~/parca

PARCA_VERSION="v0.27.1"
curl -sL "https://github.com/parca-dev/parca/releases/download/${PARCA_VERSION}/parca_${PARCA_VERSION#v}_$(uname -s)_$(uname -m).tar.gz" \
  | tar xzf - parca

chmod +x parca
./parca --version
```

### 設定ファイルの作成

GitHub 上の `parca.yaml` は `scrape_configs` がコメントアウトされているため、以下のように必要な内容を直接書き込みます。

```bash
cat > ~/parca/parca.yaml <<'EOF'
object_storage:
  bucket:
    type: "FILESYSTEM"
    config:
      directory: "./tmp"

scrape_configs:
  - job_name: "default"
    scrape_interval: "2s"
    static_configs:
      - targets: ["127.0.0.1:7070"]
EOF
```

この設定では Parca Server が自分自身のプロファイルを収集します。  
Chapter 5 で使用する logserver のプロファイル収集は Parca Agent が eBPF で行うため、`parca.yaml` をさらに変更する必要はありません。

### 動作確認

```bash
cd ~/parca
./parca --config-path=parca.yaml
```

以下のようなログが表示され、ポート 7070 でリッスンしていれば正常です。

```
level=info name=parca ts=2026-05-04T05:05:58.70679572Z caller=server.go:88 msg="starting server" addr=:7070
```

ブラウザで `http://localhost:7070` にアクセスし、Parca の UI が表示されることを確認します。

確認後、`Ctrl+C` で停止してください。

---

## 0-6. Parca Agent

Parca Agent は eBPF を使用してプロセスの CPU プロファイルをサンプリングし、Parca Server に送信します。

> **注意**: Parca Agent の実行には root 権限（または `CAP_SYS_ADMIN`）が必要です。  
> また、eBPF の使用のためカーネル 5.3 以降が必要です。

### カーネルバージョン確認

```bash
uname -r
```

5.3 以上であることを確認します。

### バイナリのダウンロード

```bash
mkdir -p ~/parca && cd ~/parca

PARCA_AGENT_VERSION="v0.47.1"
curl -sL "https://github.com/parca-dev/parca-agent/releases/download/${PARCA_AGENT_VERSION}/parca-agent_${PARCA_AGENT_VERSION#v}_$(uname -s)_$(uname -m)" \
  -o parca-agent
chmod +x parca-agent
```

### 動作確認

```bash
./parca-agent --version
```

バージョン文字列が表示されれば取得成功です。  
実際の起動と設定は Chapter 5 で行います。

---

## 0-7. go tool pprof の動作確認

`go tool pprof` は Go に同梱されており、追加インストールは不要です。  
ブラウザ UI（フレームグラフ表示）に必要な `dot` コマンドも確認します。

```bash
# pprof 自体の確認
go tool pprof --help 2>&1 | head -5

# dot コマンドの確認（Graphviz）
dot -V
```

`dot` が見つからない場合はインストールします。

```bash
sudo apt install -y graphviz
dot -V
```

---

## 確認チェックリスト

セットアップ完了後、以下がすべて通ることを確認してください。

```bash
go version                        # go1.22.0 以上
perf --version                    # perf バージョンが表示される
cat /proc/sys/kernel/perf_event_paranoid  # 1 以下の数値
cat /proc/sys/kernel/kptr_restrict        # 0
hey 2>&1 | head -1                # "Usage:" から始まる行が表示される
benchstat --help 2>&1 | head -1   # Usage が表示される
~/parca/parca --version           # Parca バージョンが表示される
~/parca/parca-agent --version     # Parca Agent バージョンが表示される
dot -V                            # Graphviz バージョンが表示される
```

すべての確認が取れたら [Chapter 1](./chapter1.md) に進みます。
