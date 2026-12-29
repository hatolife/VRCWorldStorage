# 配布依存関係とライセンス

Go 1.23、CGO_ENABLED=0、windows/amd64 の製品 EXE を対象に、go list -deps -json ./cmd/... から使用パッケージとモジュールを取得する。モジュールルートから使用パッケージまでの LICENSE / LICENCE / COPYING / COPYRIGHT / NOTICE / PATENTS / AUTHORS を _app/licenses に収集し、一覧を _app/THIRD-PARTY-NOTICES.txt に出力する。Go 本体の LICENSE/PATENTS も同梱する。ライセンス原文がない依存物は梱包エラーとする。

[CI 46213705193](https://github.com/hatolife/VRCWorldStorage/actions/runs/46213705193) の実際の収集対象:

| モジュール | バージョン | 同梱ファイル | ライセンス |
| --- | --- | --- | --- |
| github.com/dustin/go-humanize | v1.0.1 | LICENSE | MIT |
| github.com/mattn/go-isatty | v0.0.20 | LICENSE | MIT |
| github.com/ncruces/go-strftime | v0.1.9 | LICENSE | MIT |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | LICENSE | BSD-3-Clause |
| modernc.org/libc | v1.55.3 | AUTHORS, COPYRIGHT-MUSL, LICENSE, LICENSE-GO | BSD-3-Clause、musl の MIT 等、Go の BSD-3-Clause |
| modernc.org/mathutil | v1.6.0 | AUTHORS, LICENSE | BSD-3-Clause |
| modernc.org/memory | v1.8.0 | AUTHORS, LICENSE, LICENSE-GO, LICENSE-MMAP-GO | BSD-3-Clause（Go / mmap-go 含む） |
| modernc.org/sqlite | v1.34.5 | AUTHORS, LICENSE | BSD-3-Clause |

go.mod の間接依存と実行バイナリの依存は必ずしも一致しない。梱包時の一覧を正とする。[CI 46214583343 の package ログ](https://github.com/hatolife/VRCWorldStorage/actions/runs/46214583343/job/141196054445) で実際の同梱ライセンス原文を確認。MIT は著作権表示と許諾文を保持、BSD-3-Clause はバイナリ配布時に著作権・条件・免責を同梱し、無断で著作者名による推奨・宣伝を行わない。Go の PATENTS を保持する。musl の COPYRIGHT-MUSL は MIT と内部の BSD 等の由来・例外を含むため全文を保持する。SQLite 本体はパブリックドメインであり Go ラッパーの BSD-3-Clause とは区別する（https://sqlite.org/copyright.html）。

この確認は同梱したライセンス原文を対象とする。依存の全ソースファイルに埋め込まれた個別著作権の網羅的な法務監査ではない。依存更新時は再確認する。VRCX-0 は上流スキーマを調査しただけで Rust ソースを同梱しない。

## デスクトップ版の配布

Windows 版で github.com/wailsapp/go-webview2 v1.0.22 と同モジュール内の webviewloader を利用する。配布試験でルートの LICENSE と webviewloader/LICENSE の両方を確認する。golang.org/x/sys v0.27.0 は LICENSE と PATENTS、github.com/Microsoft/go-winio v0.6.2 は LICENSE を収集する。WebView2 ランタイム本体は端末のものを利用する。

アイコンと Windows リソースを作る開発用ツールは github.com/tc-hib/winres と golang.org/x/image/vector を使用する。ツールと Playwright は ZIP に含めない。梱包の依存一覧は製品コマンドを対象とし、開発ツールを区別する。

描画済みページ取得では github.com/gorilla/websocket v1.5.3 を使用し、AUTHORS と LICENSE を同梱する。ブラウザーは ZIP に含めない。
