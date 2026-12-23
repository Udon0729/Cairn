# <img src="public/mark.svg" width="34" alt=""> Cairn

[English](README.md) · [導入手順](#導入手順) · [実験ノート](cairn-local/experiments.md) · [MCP連携](cairn-local/README.md) · [MITライセンス](LICENSE)

**研究の問い、実験結果、LaTeX原稿をひとつにつなぐ、個人向けのセルフホスト型ワークスペースです。**

原稿の一文から、その根拠になった実験や文献をたどれます。期待した差が出なかった実験からも、作成したツールや観察を取り出し、次の研究で使える場所を探せます。

![研究探索で、音声の時刻合わせツールを別の問いに使えるか検討する画面](docs/images/explore.png)

*画面は日本語です。掲載した研究課題と数値はすべて説明用の架空データです。*

## たとえば、音声認識の精度が改善しなかったら

雑音除去を試しても、単語誤り率はほとんど変わりませんでした。一方で、比較のために作った音声の時刻合わせツールが手元に残りました。

1. **探索**で、ツールと時間のずれを測る指標を別々に保存し、元の実験結果と結びつけます。
2. 別々の端末で録った対談の同期や、配信中の字幕の遅れなど、同じ技術を使えそうな問いを探します。
3. **実験**で条件とシードを決め、実行ごとの結果、失敗や欠損を記録します。探索と結びつけた実験では、結果を解釈してから次の検証に進みます。
4. **管理**で原稿中の主張と根拠を結びつけます。本文が変わったときや、新しい結果が主張に影響しそうなときに見直せます。

![実験ノートで複数の雑音除去手法とシードごとの単語誤り率を比較する画面](docs/images/experiments.png)

## 導入手順

Cairnは、個人のNixOSホストで使うことを想定しています。ブラウザはTailscale Serveを経由してGoサーバに接続します。各端末は専用のOverleaf Community Editionアカウントを共有します。信頼できる原稿だけを開き、サービスは非公開のまま運用してください。

- **初めて導入する場合**は[必要な環境とセットアップコマンド](README.md#set-up-a-new-host)を確認してください。Nix、rootless Podman、systemdユーザーサービス、Tailscaleを使います。
- **更新する場合**は[アップグレード手順](docs/operations.md#upgrade-an-existing-installation)に従ってください。初期設定用の `prepare` と `activate` は再実行しません。
- **既存の研究を移す場合**は[移行手順](cairn-local/migration.md)と[バックアップ・復元方法](docs/operations.md#external-backup-and-recovery)を確認してください。

起動後は `https://<MagicDNSホスト名>:8446/papers/` を開きます。まずは「探索」の「要素を追加」でツールを登録し、「問いを追加」で同じ能力タグを付けた問いを作ります。ツールの詳細に戻ると「転用先の候補」を確認できます。

## できること

| 画面 | 主な用途 |
| --- | --- |
| [原稿](docs/workspace.md#write-and-review) | Overleaf CEでの執筆、PDFの版比較、SyncTeXによる本文とPDFの移動 |
| [文献](docs/workspace.md#reference-library) | DOI、arXiv、PDFの取り込みと検索、引用の追加 |
| [探索](cairn-local/exploration.md) | 既存の手法やデータの転用先の検討、検証案と解釈の記録 |
| [実験](cairn-local/experiments.md) | Pythonからの記録、実行条件の比較、LaTeXの図表作成 |
| [研究](cairn-local/experiments.md#research-dashboard-and-alerts) | 実行中の実験、欠損、未分析の結果の確認 |
| [管理](docs/workspace.md#trace-claims-and-freeze-a-manuscript) | 主張と根拠の照合、査読対応、投稿版の保存 |

ブラウザだけでも利用できます。必要に応じて[ローカルのMCPクライアント](cairn-local/README.md)や[研究室ホストとの連携](cairn-local/experiments.md#deployment)を追加できます。研究室ホストは初期状態では未設定です。実験の実行やGPUの予約は利用者またはエージェントが行います。

[開発とテスト](CONTRIBUTING.md) · [データの取り扱い](SECURITY.md) · [画面内のLucideアイコンのライセンス](docs/images/LICENSE-lucide.txt)
