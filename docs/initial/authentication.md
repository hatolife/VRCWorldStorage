# 認証・VRChat API（検討中）

適用範囲: 初期実装（将来候補への言及は拡張点・比較用）。[初期方針](policy.md) と [設計思想](../philosophy/README.md) を参照。

## 方針

VRCX / VRCX-0 を通常動作の仲介にせず、独立した API クライアントで VRChat と通信する方向。認証と通信の実装は未決定。ローカル編集、保存済み原本の取り込み、将来の閲覧、同期計画の純粋計算は認証なしで動作させる。最新リモート状態の取得や画像のネットワーク取得とは区別する。

VRChat 自身が使用する API は一般開発者向けの安定した公式 SDK/API ではなく、コミュニティの仕様書や SDK は非公式。仕様変更や利用条件の変更を考慮する。

公式の [Creator Guidelines](https://hello.vrchat.com/creator-guidelines) と [Terms of Service](https://hello.vrchat.com/legal) を実装前に再確認する。認証情報・セッション情報の要求や保存に関する制約を尊重する。暗号化保存やプロセス分離だけではその制約は解消しない。認証方式が適合することを確認できるまで、実アカウントへの書き込みは実施しない。

## 認証方式の候補

| 方式 | 検討事項 |
| --- | --- |
| 実行時認証・メモリ保持 | 再実行時の利便性とガイドライン適合性 |
| 公式サイトのログイン活用 | 正規の連携手段の有無、CLI からの利用可能性 |
| OS の資格情報保護機構 | 技術的には候補だが保存に関する規約上の問題が残る |
| 認証・通信用 CLI の分離 | 他機能から認証を隔離、再利用性と配布の複雑さ |
| VRCX-0 MCP 等 | 機能不足と実行時依存。PoC の比較候補 |

特定ブラウザーへの依存、他アプリからの認証 Cookie 抽出、平文での秘密保存は避ける。認証情報を標準出力、コマンドライン引数、ログ、Git、同期 JSON に流さない。セッション維持・失効・2FA・ログアウトの仕様を調査する。

## 必要な API 候補

ベース URL 候補: https://api.vrchat.cloud/api/1

| HTTP | パス | 用途 |
| --- | --- | --- |
| GET | /auth/user | アカウント・認証状態確認 |
| GET | /auth/user/favoritelimits | 容量取得 |
| GET | /favorite/groups | グループ一覧 |
| GET | /favorites | お気に入りレコード一覧 |
| POST | /favorites | お気に入り追加 |
| DELETE | /favorites/{favoriteId} | お気に入り削除 |
| GET | /worlds/favorites | お気に入りワールド詳細 |
| GET | /worlds/{worldId} | ワールド詳細 |
| PUT | /favorite/group/{type}/{group}/{userId} | グループ設定変更（必要時） |

上記は既存ソースからの調査候補。実機・最新仕様でパラメータと VRC+ 種別を確認する。グループ名更新は初期必須機能としない。

## 通信共通処理

適切な User-Agent、ページネーション、キャッシュ、タイムアウト、キャンセル、低頻度の通信、429 と Retry-After、401 の認証失効、403/404 の取得不可、5xx のバックオフを扱う。書き込みの再送は状態確認を伴う。画像取得先は HTTPS と許可された配信元を検証する。

参照: [VRChat API Community](https://vrchat.community/)、[Go SDK](https://github.com/vrchatapi/vrchatapi-go)、[OpenAPI 仕様](https://github.com/vrchatapi/specification)、[VRCX の favorite.ts](https://github.com/vrcx-team/VRCX/blob/master/src/api/favorite.ts)。

## 公式サイトのページ保存

認証機能が成立した後、既存のお気に入り全件のワールドページ情報を保存する機能を検討する。認証方法と利用条件を確認し、許容された取得手段に限る。公式サイトが動的描画する情報、ページ初期 HTML と実際の表示内容、関連 JSON・画像の取得範囲、認証情報の混入防止、低頻度通信・中断再開を検証する。HTML 保存のみで表示内容が再現できるとは限らない。初期は原本保存を優先し、HTML 解析・専用閲覧は別機能とする。詳細は [データ形式](data-format.md)。

## 未解決事項

ガイドラインに適合する認証経路、CLI を跨ぐセッション再利用、Go SDK の対応状況、実際の VRC+ グループ上限と識別子、非公開ワールドの一覧取得、適切なリクエスト頻度。認証の PoC を早期に行い、成立しない場合もオフライン機能は独立して開発できるようにする。

## D01 再調査（2026-11-29）

- [Creator Guidelines](https://hello.vrchat.com/creator-guidelines)（2026-10-06 更新）の API Usage / Bots: 非公式 API は条件付きで利用可能だが、ログイン情報・ユーザー名・パスワード・認証トークン・セッションデータを要求・保存しないこと。OAuth は提供されていない。適切な User-Agent（アプリ名/版・連絡先）、キャッシュ、レート制限、バックオフ、429 での停止、同時刻ポーリング回避が必要。第三者の代理操作やアセット自動アップロードは禁止。
- [Terms of Service](https://hello.vrchat.com/legal)、[Community Guidelines](https://hello.vrchat.com/community-guidelines) も確認。非公式 API には安定性・公式サポートの保証がない。認証経路が未確定のため、実アカウント認証の実装と実通信を有効化しない。ユーザーの同意だけでは規約適合の代わりにならない。
- 非公式仕様: [グループ](https://next.vrchat.community/reference/get-favorite-groups)、[容量](https://vrchat.community/reference/get-favorite-limits)、[一覧](https://next.vrchat.community/reference/get-favorites)、[追加](https://vrchat.community/reference/add-favorite)。world と vrcPlusWorld を区別。n は 1～100、offset は 0 基準。お気に入り追加はワールド ID、削除は favorite レコード ID。複数タグの扱い、完全取得の判定、アカウントと容量の照合は実機未確認。
- D02 の HTTP クライアントは架空の /mock/ プロトコルのみ。数値ループバック IP に限定し、プロキシ・リダイレクトを禁止する。実 VRChat の API とは互換ではなく、認証情報を入力・保存する機能もない。認証・ページ取得失敗、容量、800 件、429 等を合成データで検証する。実 API の仕様を確定したものではない。


## 公開画像の独立試験

認証を必要としない公開サムネイル URL のみ、明示操作で取得する独立 CLI を追加。ローカル正本上 public のワールドに限り、許可された URL 形式だけを対象にする。規約上の User-Agent、キャッシュ、低頻度通信、429 停止を実装。認証情報・Cookie なし。画像配信の HTTPS リダイレクトは標準的な上限付きで許可し、ローカル接続先を除外する。実通信は利用者の明示操作まで実施しない。公開 URL でも取得可能とは限らない。詳細は operations.md。実認証や同期を有効にしたものではない。

## F02 接続確認（2026-11-29）

公式 Creator Guidelines の API Usage / Bots を再確認した。ログイン情報・ユーザー名・パスワード・トークン・セッション情報を利用者から要求・保存しない方針、OAuth 未提供に変更なし。利用者本人による公式サイトへのログインは、本 CLI への認証委譲を意味しない。認証情報の直接入力・既存アプリからの Cookie 抽出・ブラウザーへの注入は採用しない。

コミュニティ仕様の [GET /auth/user](https://vrchat.community/reference/get-current-user) は認証が必要。本 CLI は固定 URL に対して認証情報なしの単発 GET を行い、HTTP 401 を認証要求として検出する。応答本体やヘッダー、Cookie を保存しない。認証成功・ユーザー情報取得・2FA・同期は未実装。00 または 15 の BAT をクリックした場合に通信する。429・403 等を回避せず停止する。認証済み処理は、VRChat が許容する委譲経路が確認できた場合に進める。現在の実装範囲は接続および認証要求確認であり、実際の認証ではない。

## VRCX 相当の認証目標

[VRCX auth store](https://github.com/vrcx-team/VRCX/blob/master/src/stores/auth.js) と [コミュニティ仕様](https://vrchat.community/reference/get-current-user) を照合。初期の目標は本人アカウントのログイン、メール OTP / TOTP、セッション状態確認、再利用、失効・再認証、ログアウト。複数アカウント管理は後回し。VRCX の現行実装は資格情報・Cookie の保持に対応するが、これ自体は VRChat の認可を示さない。現行ガイドラインの要求・保存禁止と両立する実認証の委譲経路は未確定。秘密を扱わない認証応答判定から進める。

## 認証応答の状態管理

内部 vrchatapi.AuthFlow で認証要求、emailOtp/TOTP/OTP の要求、検証後の再確認、認証成立、失効、403 拒否、429 制限、異常応答を区別する。二段階認証の verified=true のみでログイン済みと判断せず、現在ユーザー応答を再確認する。合成応答でテストし、利用者 ID・秘密・応答本文は保存しない。実際のログイン要求やコード送信はまだ実装せず、利用条件を確認した接続経路から呼び出す前提とする。自己利用を一般配布と区別して検討するが、公式ガイドラインに自己利用の明示的例外は確認できていない。参考: https://vrchat.community/reference/verify2faemail-code 、https://next.vrchat.community/reference/verify2fa 。


## 本人端末の実験的認証クライアント

利用者の指示により VRCX 相当の通信手順を先行実装した。16 - auth-session.bat / 00 は Windows コンソール上で本人アカウントによる実験を選択できる。許容性は確定しておらず、一般配布向け認証の成立・許可を意味しない。本人が利用条件上許容されることを確認した場合のみ対話で y を選ぶ。ユーザー名・パスワード・2FA はコンソールのエコーを停止して読み取り、固定の VRChat HTTPS API 以外には送信しない。Cookie はプロセスのメモリ上のみ、ログ・設定・原本への認証情報保存なし。他アプリのセッションは読み取らない。認証済みセッションで通常/VRC+ のグループ・上限・所属一覧をページ取得し、二回の一致とアカウント再確認後に所属原本を保存する。終了時には自身が作成したセッションからログアウトする。お気に入り追加・削除は未実装。永続セッションは未実装であり、再実行すると再認証が必要。CI は合成 HTTP でログイン/メール 2FA/所属読み取り/ログアウトを確認し、実認証しない。

参考: https://vrchat.community/reference/get-current-user 、https://vrchat.community/reference/verify2faemail-code 、https://next.vrchat.community/reference/get-favorites 、https://vrchat.community/reference/get-favorite-limits 。

実 API 差分実行器用 SyncClient を追加。POST /favorites と DELETE /favorites/{favoriteId} のみ、既存の remote.Client 契約に合わせる。実認証アカウント・書き込み許可・操作前所属確認・容量を照合する。参照: https://vrchat.community/reference/add-favorite 、https://vrchat.community/reference/remove-favorite 。まだ実機書き込みの入口は提供しない。

## 常駐認証（2026-11-30、現行仕様。上記の終了時ログアウト方針を置換）

vrcws-auth.exe が認証と認証済み API 通信を担当する。各ビルドの 16/00 は Windows SID による名前付きパイプへ接続し、存在しない場合だけ同梱の認証 EXE を新しいコンソールで起動する。ACL は当該 SID のみ、リモート接続拒否。入力は常駐側の専用 Windows ダイアログまたはコンソールで行い、Cookie はメモリに保持。クライアントの終了でログアウトしない。セッションが失効した場合は次の認証要求で再認証を案内。429 時は停止し自動再試行しない。GUI の「ログイン管理」または 17 の管理画面で状態確認・再認証・明示ログアウトと終了を選択する。認証プロセスを閉じるとメモリ上の状態は失われる。規約上の許容性は依然未確定。

IPC は 4 バイト big-endian 長さ付き UTF-8 JSON、最大 32 MiB。Protocol=1。hello の Build/PID/Capabilities と状態で通信相手を識別する。ビルド SHA は一致不要。操作名は hello/status/ensure/ensure-window/capture/world-detail/bind/read/world/add/delete/stop に限定。URL・HTTP ヘッダー・認証情報を渡す任意 API プロキシは提供しない。接続を直列化し、同期用のアカウントと書き込み許可は接続内だけで有効。読み取り専用接続の追加・削除要求は IPC と API クライアントの両方で拒否する。再認証要求または bind の再設定時は旧権限を破棄し、bind に失敗した場合も旧クライアントを再利用しない。許可の確認はGUI の確認画面または 16 の対話処理が行う。同一 OS ユーザー内のプロセスは信頼境界内であり、同一ユーザーの悪意あるプログラムからの隔離を保証しない。公式原本の保存・同期計画・ジャーナルはクライアント側。ログは %LOCALAPPDATA%/VRCWorldStorage/auth/data/logs に分離し、秘密や API 応答本文を出さない。通信版不一致時は停止して利用者へ案内し、強制終了しない。CI の自己試験はランダム名のパイプと合成データのみ。

## デスクトップからのログイン

GUI でログインが必要になり、常駐認証がなければ同梱の `vrcws-auth.exe serve-gui` をコンソールなしで起動する。`hello` と `status` で機能を確認する。IPC は版 1 のまま、要求の引数や認証情報の扱いは変えない。

- `ensure-window` があれば認証 EXE に Windows の入力画面を依頼する。`owned-window` は本体を所有者とするダイアログへの対応を示す。旧版が稼働中なら今のセッションを使い、置き換えやログアウトは行わない。
- `world-tags` は読み取り専用の `world-detail` がタグを返せることを示す。
- 所有者は要求ごとに [接続元のプロセス ID](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-getnamedpipeclientprocessid) と本体のウィンドウクラスから特定する。読み取り用の `vrcws-auth-session.exe` 経由では直接の親を確認する。WebView2 や IPC からウィンドウハンドルを受け取らず、前面のアプリや別の本体を推測で選ばない。CLI だけの起動では本体を所有者にしない。
- パスワードと TOTP の各入力直前に所有者を再検証する。閉じられた場合は中止する。[Windows のモーダルダイアログ](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-dialogboxindirectparamw)を本体側モニターの作業領域に配置し、入力中だけ本体の操作を止める。フォームの二重表示を避けるため、その間だけ本体側のフォームを隠す。配色は本体のウィンドウプロパティから読み取る。Windows のハイコントラスト時や配色が不明なときは標準コントロールを使う。

ユーザー名またはメールアドレス、パスワード、TOTP はすべて常駐認証内の Windows の非表示入力欄で扱う。メイン画面の WebView2、起動引数、IPC、ファイルに資格情報を送らない。ワールド詳細を 1 件取得した後の待機は 1 秒、認証や所属の取得・変更後は 2 秒とする。429 で停止する。

## 二段階認証の現行仕様（TOTP のみ）

二段階認証は認証アプリの6桁の TOTP に限定する。方式選択は廃止し、必要時は直接コード入力へ進む。メール認証・リカバリーコードは非対応。TOTP が提示されない場合は停止する。形式誤入力は送信せず再入力、専用画面のキャンセルまたはコンソールの空欄で中止する。IPC Protocol 1 は変更しない。既に旧版の常駐認証が動作している場合、新しい認証画面を使用するには「ログイン管理」または 17 で明示終了してから再起動する。過去の試験記録に記載された他方式は現行仕様ではない。

## 切断時の扱い

要求送信後に接続が切断された場合、操作の成否は未確定として扱い、IPC クライアントによる自動再送は行わない。不正な応答データでも接続を破棄する。新規接続の同期権限は未設定であり、明示的な bind が必要。同期の再開は既存ジャーナルと再取得結果の照合に従う。合成バックエンドで変更実行後の応答喪失、認証再利用、権限の非継承、変更の非再送、常駐側終了時の接続切断を試験する。実際のプロセス強制終了は別途 Windows 実機で確認する。
