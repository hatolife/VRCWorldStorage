# VRCWorldStorage

VRChat のワールド情報をローカルに永続保存し、お気に入りをファイルとして自由に整理して、公式同期領域の変更を VRChat と同期するツール。

**データが主体であり、アプリケーションは交換可能な操作手段である。**

利用者自身が任意の言語・ツールで保存データを読み書きし、独自データや機能を追加できる構成を目指す。汎用形式と文書化した入出力を優先し、本体の改造や専用 SDK を必須にしない。

![合成データを使ったデスクトップ版のワールド一覧と詳細](docs/initial/desktop-example.png)

## Windows で始める

1. [開発版の配布ページ](https://github.com/hatolife/VRCWorldStorage/releases) から最新の ZIP をダウンロードし、書き込める場所にすべて展開する。
2. `VRCWorldStorage.exe` を開く。画面の表示には Microsoft Edge WebView2 ランタイムが必要。`_app` は同じ場所に置いておく。
3. 「VRCX」または「VRCX-0」からこの PC のお気に入りを取り込む。保存後の検索・閲覧・整理はオフラインで利用できる。
4. エクスプローラーでは番号付きの VRChat フォルダーを使い、アプリでは「条件で分類」でタグ・作者・説明などからまとめて移動できる。VRChat を右クリックすると、領域全体の ZIP 保存やログイン管理を選べる。
5. 「バックアップ」は手元のライブラリをそのまま ZIP に保存する。前回の所属との比較には「差分を確認」、公式への書き込みには「VRChat に反映」を使う。

[デスクトップ版の使い方](docs/initial/desktop.md) と [BAT・CLI の操作手順](docs/initial/operations.md) を参照。公式からの取得、ワールドタグや公開画像の取得、公式への変更にはそれぞれ確認がある。新しく展開したフォルダーごとに保存データは独立する。

## 背景

VRChat のお気に入り枠には上限があり、VRC+ の利用者でも多数のワールドを整理するには手間がかかる。また、ワールドが非公開・削除等で取得不能になると、以前の名前や画像、説明などを振り返ることが難しくなる。

本プロジェクトはこの二つの問題を解決する。ワールド本体やアセットをダウンロード・復元するものではない。

## 主な機能

- ローカルのお気に入りを無制限に分類し、Windows エクスプローラーで編集する。
- VRChat 同期用とローカル専用のお気に入り領域を分け、編集後に明示的に差分同期する。構造破損や大規模変更を検出し、警告・復元を提供する。
- 保存済みの情報と画像をカード・一覧で閲覧する。検索、ピン留め、個人メモ、独自タグ、未分類からの再登録に対応する。
- VRCX / VRCX-0 のローカルデータを読み取り専用で取り込む。
- VRChat との通信は独立した API クライアントで行う。VRCX 等の常駐を前提としない。

公式同期は本人利用向けの試験機能。利用条件を確認のうえ、対象と変更内容を確認して実行する。初期版の適用上限は 1 ワールド、最大 2 操作。

## 開発方針

Windows デスクトップ版、Go 製のディスパッチャ（vrcws.exe）、独立ツール群、起動用 BAT が同じファイルを使用する。機能は原則として小さなサブコマンドまたは独立した実行ファイルに分割する。ファイルを永続データの正本とし、メモリ上の索引を優先する。DB は必要に応じて再生成可能なキャッシュとしてのみ利用する。Git は任意とする。CLI と BAT には GUI を必要としない。開発用の簡易設定 UI はローカルブラウザーでも利用できる。GitHub Releases の ZIP を展開して使うポータブル配布を基本とし、開発段階では展開先ごとにデータを独立させる。外部取得原本、管理用の正本、再生成可能な生成物を分離する。当面は v0.0.1 固定で、ZIP 名を VRCWorldStorage.v0.0.1.YYYYMMDD-HHMMSS.<sha7>.zip に統一し、過去ビルドからの取得原本再利用は開発・デバッグコスト削減専用とする。初期は後方互換性維持の実装を禁止し、独立ツールへの分割を優先する。

## 開発状況

2026-12-30 現在、v0.0.1 の初期実装中。通常の Windows CI では Go と画面の操作、展開後のコマンドと WebView2 の起動を検証する。全回帰試験は Actions で手動の full=true を指定する。実機と合成試験の確認範囲は [実装進捗](docs/initial/progress.md) を参照。

## 現行 ZIP の操作

引数なしで起動するデスクトップ版と、個別に実行できるツールを同梱する。オフライン一括試験は `_app/vrcws.exe check`、過去の診断を含む試験は `_app/vrcws.exe check --full`。クリック用の `00 - check-all.bat` は通信を含む。[実機確認手順](docs/initial/real-machine-check.md) を参照。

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
