# <img src="public/mark.svg" width="34" alt=""> Cairn

[English](README.md) · [導入手順](#導入手順) · [実験ノート](docs/experiments.md) · [MCP連携](docs/mcp.md) · [MITライセンス](LICENSE)

**Cairnは実験記録・文献・LaTeX原稿を一元管理する個人向けの研究支援システムです。**

原稿中の主張に実験結果や文献を関連付け、執筆中に根拠を確認できます。実験で使用した手法・ツール・データを個別に登録し、別の実験への転用も検討できます。

![音声同期ツールの転用先候補を表示した探索画面](docs/images/explore.png)

*画面例の実験記録と測定値はすべて架空のデータです。*

## 音声認識実験での利用例

雑音除去の前後で音声認識の単語誤り率（WER）を比較します。画面例では、乱数シードを変えて3回実行した結果、平均WERは原音で12.7%、スペクトルマスク適用後で約12.6%です。この実験で開発した音声同期ツールを別の実験に転用する手順を示します。

1. **探索**で音声同期ツールとドリフト率の算出方法を個別に登録し、元の実験記録を指定します。
2. **目的を追加**で「複数端末で収録した音声の同期」と「字幕の表示遅延の測定」を登録します。**検証案を作成**で前者を検証の目的に指定し、後者への転用方法と制約を記録します。
3. **実験**で手法と乱数シードを指定し、実行ごとに測定値・終了状態・欠損件数を記録します。検証案を割り当てた実験では、次の実行を計画する前に結果の解釈を記録します。
4. **管理**で原稿中の主張に実験結果を関連付けます。本文の変更や実験結果の追加に応じて、再確認が必要な主張が一覧に表示されます。

![雑音除去の手法と乱数シードごとに単語誤り率を比較する実験ノート](docs/images/experiments.png)

## 導入手順

Cairnは個人のNixOSホストで稼働します。ブラウザはTailscale Serve経由でGoサーバに接続します。Overleaf Community Editionには全端末から同一の専用アカウントで接続します。サービスは非公開で運用し、信頼できる原稿のみを開いてください。

- [新規インストール](README.md#set-up-a-new-host)にはNix、rootless Podman、systemdユーザーサービス、Tailscaleが必要です。
- [アップグレード](docs/operations.md#upgrade-an-existing-installation)時は初期設定用の `prepare` と `activate` を再実行しないでください。
- 既存データを移行する場合は[移行手順](docs/migration.md)と[バックアップ・復元手順](docs/operations.md#external-backup-and-recovery)を参照してください。

起動後に `https://<MagicDNSホスト名>:8446/papers/` を開きます。「探索」の「要素を追加」でツールを登録し、「目的を追加」で同じタグを指定します。ツールの詳細画面で「転用先の候補」を確認できます。

## 主な機能

| 画面 | 機能 |
| --- | --- |
| [原稿](docs/workspace.md#write-and-review) | Overleaf CEでの執筆、PDFの版間比較、SyncTeXによるTeXソースとPDF間の双方向検索 |
| [文献](docs/workspace.md#reference-library) | DOI・arXiv・PDFからの文献登録、全文検索、引用の挿入 |
| [探索](docs/exploration.md) | 手法やデータの転用先の比較、検証案と結果の解釈の記録 |
| [実験](docs/experiments.md) | Python SDKによる結果の記録、実行条件の比較、LaTeX用の図表作成 |
| [研究](docs/experiments.md#research-dashboard-and-alerts) | 実験の進捗、欠損、未分析の結果の確認 |
| [管理](docs/workspace.md#trace-claims-and-freeze-a-manuscript) | 主張と根拠の照合、査読対応、投稿版の保存 |

[ローカルMCPクライアント](docs/mcp.md)と[研究室ホスト](docs/experiments.md#deployment)の設定は任意です。初期状態では研究室ホストは未登録です。実験の実行とGPUの予約は利用者またはエージェントが行います。

[開発とテスト](CONTRIBUTING.md) · [データの取り扱い](SECURITY.md) · [Lucideアイコンのライセンス](docs/images/LICENSE-lucide.txt)
