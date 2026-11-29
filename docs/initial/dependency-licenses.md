# 配布依存関係とライセンス

Go 1.23、CGO_ENABLED=0、windows/amd64 の製品 EXE を対象に、go list -deps -json ./cmd/... から使用パッケージとモジュールを取得する。モジュールルートから使用パッケージまでの LICENSE / LICENCE / COPYING / COPYRIGHT / NOTICE / PATENTS / AUTHORS を _app/licenses に収集し、一覧を _app/THIRD-PARTY-NOTICES.txt に出力する。Go 本体の LICENSE/PATENTS も同梱する。ライセンス原文がない依存物は梱包エラーとする。

[CI 46213705193](https://github.com/hatolife/VRCWorldStorage/actions/runs/46213705193) の実際の収集対象:

| モジュール | バージョン | 同梱ファイル |
| --- | --- | --- |
| github.com/dustin/go-humanize | v1.0.1 | LICENSE |
| github.com/mattn/go-isatty | v0.0.20 | LICENSE |
| github.com/ncruces/go-strftime | v0.1.9 | LICENSE |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | LICENSE |
| modernc.org/libc | v1.55.3 | AUTHORS, COPYRIGHT-MUSL, LICENSE, LICENSE-GO |
| modernc.org/mathutil | v1.6.0 | AUTHORS, LICENSE |
| modernc.org/memory | v1.8.0 | AUTHORS, LICENSE, LICENSE-GO, LICENSE-MMAP-GO |
| modernc.org/sqlite | v1.34.5 | AUTHORS, LICENSE |

go.mod の間接依存と実行バイナリの依存は必ずしも一致しない。梱包時の一覧を正とする。ライセンス原文の個別精査・追加義務の確認は未完了。依存更新時は再確認する。VRCX-0 は上流スキーマを調査しただけで Rust ソースを同梱しない。
