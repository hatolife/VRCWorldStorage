# VRCWorldStorage

VRChat のワールド情報をローカルに永続保存し、お気に入りをファイルとして自由に整理して、公式同期領域の変更を VRChat と同期するツール。

**データが主体であり、アプリケーションは交換可能な操作手段である。**

利用者自身が任意の言語・ツールで保存データを読み書きし、独自データや機能を追加できる構成を目指す。汎用形式と文書化した入出力を優先し、本体の改造や専用 SDK を必須にしない。

## 背景

VRChat のお気に入り枠には上限があり、VRC+ の利用者でも多数のワールドを整理するには手間がかかる。また、ワールドが非公開・削除等で取得不能になると、以前の名前や画像、説明などを振り返ることが難しくなる。

本プロジェクトはこの二つの問題を解決する。ワールド本体やアセットをダウンロード・復元するものではない。

## 主要機能（計画）

- ローカルのお気に入りを無制限に分類し、Windows エクスプローラーで編集する。
- VRChat 同期用とローカル専用のお気に入り領域を分け、編集後に明示的に差分同期する。構造破損や大規模変更を検出し、警告・復元を提供する。
- 一度管理対象になったワールドの情報・画像を保持する。初期は保存を優先し、専用閲覧機能は後から整備する。
- VRCX / VRCX-0 のローカルデータを読み取り専用で取り込む。
- VRChat との通信は独立した API クライアントで行う。VRCX 等の常駐を前提としない。

個人メモ・独自タグ・評価・コメントの専用管理は将来の低優先度の拡張候補とする。

## 開発方針

Go 製のディスパッチャ専用メイン EXE（vrcws.exe）、独立ツール群、起動用 BAT ファイルを中心に、専用 GUI なしで使えることを目指す。機能は原則として小さなサブコマンドまたは独立した実行ファイルに分割する。ファイルを永続データの正本とし、メモリ上の索引を優先する。DB は必要に応じて再生成可能なキャッシュとしてのみ利用する。Git は任意とする。Chrome 等の特定ブラウザーには依存しない。開発用の簡易設定 UI はローカルブラウザーで提供する方針。GitHub Releases の ZIP を展開して使うポータブル配布を基本とし、開発段階では展開先ごとにデータを独立させる。外部取得原本、管理用の正本、再生成可能な生成物を分離する。当面は v0.0.1 固定で、ZIP 名を VRCWorldStorage.v0.0.1.YYYYMMDD-HHMMSS.<sha7>.zip に統一し、過去ビルドからの取得原本再利用は開発・デバッグコスト削減専用とする。初期は後方互換性維持の実装を禁止し、独立ツールへの分割を優先する。

## 開発状況

2026-11-29: 初期実装中。設定 UI、VRCX / VRCX-0 のローカル原本取得、原本検証・旧ビルド再利用、ワールド情報・画像の永続保存、分類・復元、模擬同期と故障復旧を段階的に実装。合成 DB による Windows/Linux CI を実施済み。通常 CI は Windows の現行機能と配布試験に絞る。全回帰試験は Actions の手動 full=true、実機の旧診断は _app/vrcws.exe check --full。実機確認・最新 CI の状況は進捗資料を参照。進捗は [実装進捗](docs/initial/progress.md) を参照。資料中のデータ形式、コマンド名、認証方式等の候補は確定仕様ではない。

## 現行 ZIP の操作

[初期開発 ZIP の操作手順](docs/initial/operations.md) を参照。取得、原本検証、再利用、ワールド情報の保存を独立実行できる。画像・分類・復元と隔離した模擬同期も実行可能。実サービスへの接続は無効。[実機確認手順](docs/initial/real-machine-check.md) を参照。

## 開発資料

開発エージェントは作業開始時に [AGENTS.md](AGENTS.md) を参照する。現在の開発段階は初期実装（v0.0.1）。

- [資料の構成と適用範囲](docs/README.md)
- [初期実装方針](docs/initial/policy.md)
- [初期実装の開発ルール](docs/initial/development-rules.md)
- [将来実装方針](docs/future/README.md)

- [要求仕様](docs/common/requirements.md)
- [設計思想](docs/philosophy/README.md)
- [アーキテクチャ](docs/initial/architecture.md)
- [データ形式](docs/initial/data-format.md)
- [配布ZIP・データ配置・バージョン間の再利用](docs/initial/distribution.md)
- [配布依存関係とライセンス](docs/initial/dependency-licenses.md)
- [設定設計・開発用設定 UI](docs/initial/configuration.md)
- [同期設計](docs/initial/synchronization.md)
- [認証・API 通信](docs/initial/authentication.md)
- [関連製品と参考資料](docs/research/related-projects.md)
- [開発計画・検証項目](docs/common/roadmap.md)
- [実装実行計画・確認ゲート](docs/initial/implementation-plan.md)
- [VRCX ローカルお気に入り取得 PoC](docs/research/poc-vrcx-import.md)

VRChat の非公式ツールとして開発する。VRChat の利用規約・ガイドラインを尊重する。個人の保存データや認証情報をこのソースコードリポジトリに含めない。

## ライセンス

本プロジェクトのソースコードおよび付属ドキュメントは [MIT License](LICENSE) で公開する。第三者のライブラリ等には各自のライセンスが適用される。VRChat から取得したワールド情報・画像、利用者の保存データおよび独自ツールに本プロジェクトの MIT ライセンスが自動的に適用されるわけではない。
