# 実装進捗

2026-11-29。製品版番号は v0.0.1 固定。旧形式の互換処理は追加しない。

| ID | 状態 | 実装・確認内容 |
| --- | --- | --- |
| A01 | DONE | 独立 EXE、ディスパッチャ、doctor、Go/Python/プロセス結合試験。 |
| A02 | DONE（初期基盤） | Windows amd64 ZIP、JST/sha7、build-info、実装済み BAT、配布ライセンス収集。 |
| A03 | DONE（自動試験範囲） | 設定の型・既定値・厳格読込、保存排他、リビジョン、作業領域初期化、再解析ポイント拒否、独立ログレベルと run-id。 |
| A04 | DONE（自動試験範囲） | ループバック、Host/Origin/セッショントークン、POST、項目別フォーム、設定と既定値、JSON プレビュー、保存競合検出。 |
| B01 | DONE（favorites JSON 範囲） | manifest v1、ハッシュ、サイズ、完全性、未知版と未知項目拒否、意味検証、ステージングと新規確定、競合・残留一時領域試験。 |
| B02 | DONE（実 DB 取得確認済み・内容照合は残る） | Go 読み取り専用、WAL、欠落・重複・日本語パス、Python PoC と直接比較、カスタム DB パス設定。 |
| B03 | DONE（実 DB 取得確認済み・内容照合は残る） | VRCX-0 v2.35.0 上流スキーマ調査、独立 CLI、登録順保持、合成 fixture。利用者環境で実 DB 取得成功。件数・所属の目視照合は F01。 |
| B04 | DONE（自動試験範囲） | 旧ビルド降順探索、破損候補除外、現在の原本を優先、排他、中断時の残留領域を無視、既存原本不変、確定直前キャンセルと再実行試験。 |
| C01 | DONE（自動試験範囲） | world.json v2、初回情報・項目ごとの取得元・欠落/空値区別・お気に入り経験・登録日時、古い原本の再取り込み、未知項目拒否、メモ非変更。 |
| C02 | DONE（自動試験範囲） | PNG/JPEG の初回画像保存・ハッシュ検証・64px ICO 再生成。最新画像の明示更新は初期後の候補。Explorer は F01。 |
| C03 | DONE（自動試験範囲） | Local の参照生成、二領域走査、グループ対応、名前制約、重複検出、アイコン修復・未所属列挙。Explorer は F01。 |
| C04 | DONE（自動試験範囲） | 構造検証、ID 差分、大規模変更警告、基準永続化、CLI。 |
| C05 | DONE（自動試験範囲） | JST の正常世代、復元プレビュー・適用、退避、メモ保護、欠落ディレクトリ復元・中断注入。重複・不正 URL は修正まで停止。 |
| C06 | DONE（補助原本・模擬範囲） | VRCX/VRCX-0 専用 Local 範囲、計画ダイジェスト、競合停止、退避、再実行、模擬公式原本取り込み。 |
| D01 | DONE（公開資料調査範囲） | 2026-10-06 版 Creator Guidelines と非公式 API を再確認。適合する認証経路は未確定のため実サービスは無効。 |
| D02 | DONE（模擬範囲） | RemoteClient、ループバック限定 HTTP、800 件ページング、認証・429 異常。 |
| D03 | DONE（模擬範囲） | Base/Remote/Desired、アカウント・グループ・容量・取得可否の保護、満杯循環、競合試験。 |
| D04 | DONE（模擬範囲） | 操作前ジャーナル、適用後再取得、永続同期基準、応答不明時照合、明示再開・元所属復元、429/401/403/503・中断試験。 |
| D05 | DONE（模擬範囲） | 模擬原本、取得不可の記録、画像取得・正本保存・中断再開。 |
| E01 | DONE（自動試験範囲） | 展開 ZIP の合成 DB 取り込み・分類・復元・模擬同期試験、公開成功。配布試験の追加分は当該コミットの CI を確認する。 |
| E02 | DONE（資料・自動試験範囲） | 実機確認手順・期待結果・ログ収集・マスク方針。ZIP 直下にも CHECK.md と USAGE.md を配置。 |
| F01 | PARTIAL（利用者確認待ち） | 実機一括自動試験 14/14 合格（14 は通信なしのプレビュー）。実 DB 取得・統合、実分類生成、Explorer 起動・短縮名表示を確認済み。合成 ICO の Explorer 表示は利用者確認済み。公開画像取得・ICO 参照更新は実機で成功。実画像の Explorer 表示、実ブラウザー操作、実データ内容照合・分類操作が残る。旧ビルド探索の目視確認は保留。 |
| F02 | PARTIAL | 未認証 API 接続と認証状態管理に加え、本人端末の実験用認証 CLI・認証後の所属一覧取得を実装。未認証実通信 HTTP 401 は実機で確認済み。認証成立は未確認。自己利用の規約上の許容性未確定。永続セッション未実装。 |
| F03–F04 | BLOCKED | 認証済み取得の許容経路・実サービス・明示書き込み許可が必要。 |
| F05 | BLOCKED | G1/G2 の結果が必要。Git 連携は任意であり初期の自動試験には不要。 |

## CI の確認記録

- [46210488756](https://github.com/hatolife/VRCWorldStorage/actions/runs/46210488756): 開始時 dd4cb42、全ジョブ成功。
- [46213379195](https://github.com/hatolife/VRCWorldStorage/actions/runs/46213379195) ～ [46213705193](https://github.com/hatolife/VRCWorldStorage/actions/runs/46213705193): 安全パス、VRCX-0、設定 UI、C01、Python 比較、梱包の段階的な CI 成功。最後の run は 2fb8c09 の第三者ライセンス同梱 ZIP を公開。
- [46213974765](https://github.com/hatolife/VRCWorldStorage/actions/runs/46213974765): Windows/Linux 試験と梱包成功、release API が HTTP 403 で失敗。
- [46214045780](https://github.com/hatolife/VRCWorldStorage/actions/runs/46214045780): 取得元設定・再利用排他・中断処理追加後の Windows/Linux 試験成功。
- [46214110977](https://github.com/hatolife/VRCWorldStorage/actions/runs/46214110977): Linux 成功、Windows の go mod tidy -diff は CRLF/LF の差と判断。go.mod/go.sum の LF 固定を追加。
- [46214315007](https://github.com/hatolife/VRCWorldStorage/actions/runs/46214315007): LF 固定後、Windows/Linux の依存関係検証・単体/結合試験・梱包・公開の全ジョブ成功。
- [46214484922](https://github.com/hatolife/VRCWorldStorage/actions/runs/46214484922): 設定の並行保存と原本再利用中断・残留ロック試験追加後、全ジョブ成功。
- [46214583343](https://github.com/hatolife/VRCWorldStorage/actions/runs/46214583343): Windows/Linux 試験と梱包処理成功。展開後の BAT 起動試験、同梱ライセンス原文の確認を実施。
- [46214627537](https://github.com/hatolife/VRCWorldStorage/actions/runs/46214627537): VRCX/VRCX-0 混在の項目取得元と登録日時保持を追加し、Windows/Linux 試験成功。
- go.mod/go.sum は成功済み Windows CI の実出力から確定。以後 go mod tidy -diff、go mod verify を実行する。

最新の確認状況は [Actions](https://github.com/hatolife/VRCWorldStorage/actions) を参照。最新修正・資料の CI が未終了の段階では全体完了としない。

- 46214924491、46215519542、46215657524、46215806749、46215971259、46216046721、46216199488、46216320591: 開始時および C02〜C06、D01〜D04 の段階的 CI 全ジョブ成功。

- [46216644237](https://github.com/hatolife/VRCWorldStorage/actions/runs/46216644237)、[46216724616](https://github.com/hatolife/VRCWorldStorage/actions/runs/46216724616): 模擬原本・画像・同期統合の全ジョブ成功。
- [46216835724](https://github.com/hatolife/VRCWorldStorage/actions/runs/46216835724): Windows/Linux 試験成功、展開 ZIP の BAT・オフライン・模擬同期の全操作成功。ただし Python sqlite3 の context manager が接続を閉じないため、試験用 DB の一時ディレクトリ削除で WinError 32。closing による明示クローズを追加して修正。
- [46217118300](https://github.com/hatolife/VRCWorldStorage/actions/runs/46217118300) (71f5201)、[46217257265](https://github.com/hatolife/VRCWorldStorage/actions/runs/46217257265) (710d5fc)、[46217350530](https://github.com/hatolife/VRCWorldStorage/actions/runs/46217350530) (9e46cb5): 全ジョブ成功・ZIP 公開。最新の配布試験拡張は [Actions](https://github.com/hatolife/VRCWorldStorage/actions) で当該 SHA の結果を確認する。

- [46220311295](https://github.com/hatolife/VRCWorldStorage/actions/runs/46220311295): Origin 修正、Firefox/Chromium の実フォーム操作、Windows 配布試験、Release 全ジョブ成功。
- [46220950066](https://github.com/hatolife/VRCWorldStorage/actions/runs/46220950066) (20b26df)、[46221077607](https://github.com/hatolife/VRCWorldStorage/actions/runs/46221077607) (c4877a9): 一括試験・追加の隔離旧ビルドコピー試験を含む全ジョブ成功・ZIP 公開。

- [46223881693](https://github.com/hatolife/VRCWorldStorage/actions/runs/46223881693) (862e466): 新規展開から 00 のみで全 14 項目を実行する配布試験を含む全ジョブ成功・ZIP 公開。

## 実機確認結果

- 2026-11-29、配布 6e22788: 01、02、04 は利用者報告で終了コード 0（内容の詳細確認は残る）。03 の保存で invalid origin。Referrer-Policy: no-referrer が通常のフォーム POST の Origin を null にする問題を修正し、実ブラウザー試験を追加。05 は DB パス未指定で終了コード 2。標準 DB パスを両取得元の既定値とする修正済み。03、05 は新ビルドで再確認が必要。

- 2026-11-29、配布 8782c04: 01/02/04/05/06 の終了コード 0。03 は Origin 修正前のビルド。07 は引数不足で終了コード 2。07/08 の引数なし処理と 00 一括確認（03 HTTP 自動操作、専用領域、一覧出力）を追加。実機再確認は最新 ZIP で実施する。

- 2026-11-29、配布 20b26df: 利用者環境の 00 - check-all.bat は PASS=11 FAIL=0 SKIP=0、終了コード 0。01/02 初期化・ログ、03 HTTP 保存・再起動・復元・終了・Origin/CSRF 拒否、04/05 実 DB 取得、06 現在原本再利用、07 両原本検証、08 ワールド統合、09/10 合成画像・分類、11 模擬同期が合格。個人データ・原本・詳細ログは記録しない。実ブラウザー操作、Explorer、実際の旧ビルドコピー、実データの内容照合は未確認。c4877a9 の追加試験は CI 成功済みだが利用者環境では未確認。

- 2026-11-29: 利用者の Explorer 画像で合成ショートカットと ICO 表示を確認。06 の実際の旧ビルド目視確認は保留。実データ操作用に 12（追加専用ローカル準備・画像キャッシュ利用）と 13（Explorer 起動）を追加。画像の実取得数は利用者環境で確認する。

- 実データで 12 の全件ショートカット生成・日本語 Explorer 表示を確認。画像キャッシュからの取得は 0 件であり、画像 URL の存在とキャッシュ配置の診断を追加。公開画像の明示取得試験用 14 を追加。実通信は未確認。実データや個人パスは記録しない。

- 新規展開先で 14 を先に起動した際に favorites が存在せず終了コード 1、通信 0 件となることを実機で確認。未準備時は 12 の実行を案内する診断を追加。画像通信試験は未実施。

- 00 の対象を 12〜14 に拡大。新規展開先でも独立ライブラリを自動準備し、Explorer を開く。公開画像実取得は明示 --apply。今後の追加 BAT も全件一括確認を必須とし、CI で番号を照合する。

- 2026-11-29、配布 862e466: 利用者環境の 00 は PASS=14 FAIL=0 SKIP=0、終了コード 0。両実 DB の取得・統合・旧ビルドを模した原本コピー、12 の実分類全件生成、13 の Explorer 起動、14 の通信なしプレビューを確認。画像キャッシュ取得は 0 件、公開画像の取得候補あり、未対応 URL なし。Explorer の短縮表示名を画像で確認。公開画像への実通信は 0 件で未検証。個別ワールド情報・利用者パスは記録しない。

- 利用者指示により通常 CI を現行開発機能と Windows 配布確認に縮小。旧詳細試験は手動 full=true。01・02・04〜11 の配布 BAT を退役し 00 --full に保持。15 の未認証 API 接続確認を 00 に追加。規約上の認証制約を再確認。認証成立・実通信は未検証。

- 実機 50cf4d4: 現行 5 項目のオフライン試験成功。実通信は最初の画像 GET が HTTP 302 で停止し、15 未実施。配布 BAT を引数なしのクリック入口へ統一。画像の HTTPS リダイレクトを許可し、CDN の固定リストを廃止。実画像・API 再確認は新ビルドで行う。認証目標は VRCX 相当、許容経路未確定。

- 41ff022 の通常 CI 成功・ZIP 公開を確認。クリック専用 BAT と HTTPS リダイレクト対応を含む。認証応答状態管理（2FA 要求、検証後再確認、失効、拒否、制限）と単体試験を追加。実際の認証要求送信、資格情報管理は未実装。

- 配布 70dd8d1: 引数なしの 00 で現行 5 項目すべて成功。公開画像の実取得 20/20、ICO 参照修復 20、未認証 GET /auth/user は HTTP 401。認証成立ではない。利用者の画像は標準ブラウザーアイコン表示であり、取得済み 20 件の実表示は未確認。次の 00 は取得済み参照のみの目視用フォルダを開き、繰り返し通信を既定 3 件に減らす。実ワールド ID・利用者パスは記録しない。

- 画像取得・API 接続の実機成功を受け、認証状態管理だけでなく実際のログイン通信、メール/TOTP/OTP、メモリ上の Cookie、再確認、通常/VRC+ お気に入り全件取得、原本保存、ログアウトの実験用実装を追加。00/16 は引数なしのクリック入口。実アカウントは許容性の確認後に本人端末でのみ試験し、CI は合成応答のみ。実書き込みは未実装。

## 残る検証・制約

- A03/B04: 非協調プロセスが検査直後にパスを差し替える競合を完全には排除できない。強制終了でロックが残った場合は他のプロセスがないことを確認して手動解除する。物理電源断・実際の強制終了を伴う耐久試験は未実施。
- F01（PARTIAL）: 利用者環境の VRCX/VRCX-0 DB 取得・統合に成功。実データの件数・所属・詳細の目視照合、実ブラウザー操作、Explorer の実データのショートカット・短縮名表示は確認済み。実画像表示・移動・復元は未確認。合成 ICO 表示は確認済み。実際の旧ビルド探索は保留。実機固有の他の配置やスキーマ差を一般化して保証しない。両取得元は標準 DB パスを初期値とし、独自配置の場合は設定 UI または CLI で指定する。空グループ・公式側の完全性は保証しない。
- C02/C03/C05/D05: 初回画像保持・ICO・アイコン修復・欠落ディレクトリ復元・取得済み画像の検証後再利用を実装。重複・不正 URL は無断変更せず停止。物理電源断・非協調編集の耐久性には制約がある。明示最新画像更新は初期後の候補。実サービスは無効。
- 第三者ライセンス: 依存モジュールのライセンス・著作権等の原文を ZIP に同梱する処理と梱包試験は成功。実際の同梱原文を確認し、[dependency-licenses.md](dependency-licenses.md) に記録。
- 再開点: [実機確認手順](real-machine-check.md) の G1 のうち残る実データ目視確認を実施する。旧ビルド探索の目視確認は保留。一括試験 14 項目のオフライン実機確認は完了。公開画像取得・未認証 API 接続は実機合格。次は 00 の icon-preview で実画像表示を確認する。実サービスは適合する認証経路確定後に個別に検証し、書き込みは G2 の明示許可後に限定する。

操作方法は [operations.md](operations.md)、保存形式は [data-format.md](data-format.md)、VRCX-0 調査は [vrcx0-import.md](../research/vrcx0-import.md)。
