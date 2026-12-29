# 初期開発 ZIP の操作手順

通常は ZIP をすべて展開して `VRCWorldStorage.exe` を開く。アプリの手順は同梱の `GUI.md` に記載する。起動だけで公式への接続は行わない。ローカルの設定・分類・個人メモは同じ展開先のファイルに保存する。

展開先のフォルダごとにデータを独立保存する。BAT はすべて引数なしでクリック実行する。00・14・15 のクリックは実通信を伴う読み取り専用操作。00 の認証は対話で選択し、実同期は行わない。16 は実験的認証・読み取り・明示承認付き同期の入口、17 は常駐認証の管理用入口。実同期は本人が利用条件を確認し、対象と操作に明示的に同意した場合に限る。詳細 CLI は展開先の _app/vrcws.exe に指定する。

全 BAT は処理終了時に `ERRORLEVEL=0`（成功）または非 0 の終了コードを表示し、キー入力まで `pause` する。終了コード表示と待機メッセージは stderr に出力するため、stdout の JSON はそのまま利用できる。自動実行で待機を省略する場合は `set VRCWS_NO_PAUSE=1` を設定する。BAT は元の終了コードを返す。

| BAT | 操作 |
| --- | --- |
| 00 - check-all.bat | 全番号付き BAT 相当の一括確認（独立した作業領域・結果一覧） |
| 03 - config-ui.bat | 表示されたループバック URL をブラウザーで開く |
| 12 - prepare-local.bat | 実データからローカル分類・キャッシュ画像・ICO を一括準備 |
| 13 - open-favorites.bat | 通常の favorites フォルダを Explorer で開く |
| 14 - fetch-thumbnails.bat | 公開サムネイル取得（最大 20 件） |
| 15 - api-probe.bat | 未認証 API 接続確認（単発通信） |
| 16 - auth-session.bat | 本人アカウントの実験的認証・所属取得・同期計画（実変更は別途明示承認） |
| 17 - auth-control.bat | 常駐認証の状態確認・認証・明示ログアウトと終了 |

```bat
_app\vrcws.exe vrcx-export --db "D:\VRCX\VRCX.sqlite3"
_app\vrcws.exe vrcx-export --data-dir "D:\VRCX"
_app\vrcws.exe vrcx0-export --db "D:\VRCX-0\VRCX-0.sqlite3"
_app\vrcws.exe raw-reuse --source vrcx0
_app\vrcws.exe raw verify "data\raw\vrcx\<snapshot-id>"
_app\vrcws.exe archive-import "data\raw\vrcx\<snapshot-id>"
```

取得・再利用は原本フォルダのパスを stdout に JSON で返す。検証・取り込みにはそのパスを指定する。ファイルは data/worlds/<world-id>/world.json に保存する。お気に入り分類と画像の操作は以下を参照。これらのコマンドに公式の認証は不要。

診断は stderr と data/logs/<run-id>/ に保存する。設定でレベルを個別に変更可能。成功は 0、失敗は非 0。異常終了で .lock が残った場合は他の実行がないことを確認してから該当ロックを手動削除し、再実行する。.staging-* は原本候補にならない。保存済み原本・world.json は削除しない。Windows の新規確定は置換禁止の MoveFile を使用する。既存ファイルの置換では直前の再検証を行うが、非協調の外部編集との競合を完全には排除できない。作業中に外部ツールで同じファイルを変更しない。

設定 UI の import.vrcxPath / import.vrcx0Path に DB の絶対パスを保存できる。CLI の明示指定を優先する。両方の初期値は現在のユーザーの絶対パス（VRCX: `%APPDATA%\VRCX\VRCX.sqlite3`、VRCX-0: `%APPDATA%\VRCX-0\VRCX-0.sqlite3`）で、空欄も標準配置として扱う。標準配置に DB がなければ独自配置を設定する。外部アプリの独自配置を自動探索しない。正本のスキーマは 2。以前のスキーマの正本を自動移行せず、新しい作業ルートに原本から再取り込みする。旧正本・個人メモを消去しない。

VRCX/VRCX-0 はローカル DB 内の登録情報のみを取得する。空グループ・公式お気に入り全件・実機固有の配置は保証しない。個人データ・ログを公開リポジトリへ送信しない。

## 画像のローカル保存（C02）

```bat
_app\vrcws.exe image save WORLD_ID thumbnail "D:\image.png"
_app\vrcws.exe image icon WORLD_ID
```

既存の world.json がある ID に対して PNG/JPEG を実体検証し、data/worlds/<id>/images/<kind>/ に原本と SHA-256・保存日時・形式を記録する。kind は thumbnail または image。最初の正常な画像は変更しない。同一画像の再保存は無操作。ICO は 64×64 の PNG 内包形式で data/cache/icons/<id>.ico に再生成する。模擬 HTTP による取得・中断再開は実装済み。公開サムネイルの実取得と ICO 参照の更新は Windows 実機で確認済み。明示的な最新画像更新は初期後の候補。

## 分類の作成・検証（C03/C04）

```bat
_app\vrcws.exe favorites add "景観/自然" WORLD_ID "ワールド名"
_app\vrcws.exe favorites scan
```

初期化済みの Local/ に新規参照を作成する。ID は既存の world.json と対応し、同一 ID が全領域にない場合だけ生成する。カテゴリは / 区切り、空文字は Local 直下。走査は VRChat/ と Local/ を対象とし、groups.json にない VRChat グループや欠落、リンク、不正 URL、重複を拒否する。通常ファイルは変更しない。生成時に ICO が存在する場合は絶対パスを記録する。復元は以下を参照。実サービスへの同期は無効。

## VRChat のフォルダーと ZIP 保存

`favorites/VRChat` の直下には `01_景観` のようなフォルダーを置く。通常グループの後に VRC+ が続く。先頭の番号で公式の移動先を決定し、表示名だけでは所属を変更しない。番号を入れ替えたらすべての番号が一つずつ揃った状態で再読み込みし、GUI の「差分を確認」で所属の変更を確認する。初期版の公式反映は 1 ワールドまで。

GUI の「バックアップ」は全体、VRChat の右クリックメニューは VRChat 全体の ZIP を `data/backups` に保存する。通信や差分確認を伴わない。「履歴・復元」で ZIP または分類の復元ポイントを選び、内容を確認して分類を戻す。設定や画像、公式側の所属は変更しない。

## 正常分類の確定と復元（C05）

```bat
_app\vrcws.exe favorites checkpoint
_app\vrcws.exe favorites diff
_app\vrcws.exe favorites checkpoint --allow-large
_app\vrcws.exe favorites restore previous
_app\vrcws.exe favorites restore previous --apply
```

正常分類の current/previous/daily は data/recovery/favorites/generations.json に一括保存する。JST の日付で daily を更新する。50 件以上、10 件以上かつ 25% 以上、全消失、ディレクトリ消失、グループ対応の変更は警告。警告時は diff を確認してから --allow-large を使う。restore は current/previous/daily のプレビューが既定で、--apply 時に分類を変更する。適用前の全参照バイトは before-restore/ に退避する。個人メモを含むディレクトリは残す。欠落した Local/・VRChat/ や分類ディレクトリは正常世代から復元できる。それ以外の不正構造（重複・不正 URL 等）・異なるグループ対応・名前衝突では停止する。復元時には生成可能な現在の ICO を使用する。復元は複数ファイルの一括トランザクションではない。

## 補助原本の分類取り込み（C06）

```bat
_app\vrcws.exe archive-import SNAPSHOT_DIRECTORY
_app\vrcws.exe favorites import-plan SNAPSHOT_DIRECTORY
_app\vrcws.exe favorites import-apply SNAPSHOT_DIRECTORY DIGEST
```

DIGEST は計画 JSON の digest。明示した VRCX/VRCX-0 の原本を Local/Imported/<source>/ 以下に限定して反映する。取得元グループ名は Windows 安全名とハッシュで識別する。同一 ID が VRChat/ にあれば補助分類を作らない。他の Local 分類・別取得元・複数原本グループ間の競合は停止する。対象範囲の既存参照のみ変更する。メモや空ディレクトリは残す。大規模変更は --allow-large が必要。模擬公式原本の取り込みは mock demo で検証済み。実サービスの原本取得・取り込みは無効。

## 模擬同期の一括試験

```bat
_app\vrcws.exe mock demo
```

確認済みの診断 BAT 01・02・04〜11 は配布から除外した。独立 EXE の機能は利用でき、`_app\vrcws.exe check --full` でも確認できる。実アカウント、実 API、現在の管理用分類に触れない。合成データの原本取得・画像・分類・容量満杯の二群交換・応答喪失・失敗注入・再開・復旧を検証し、data/mock-runs/demo-* に結果を残す。実機確認は [real-machine-check.md](real-machine-check.md) を参照。

ルート移動や ICO 生成後は `favorites repair-icons` で変更候補を表示し、`favorites repair-icons --apply` で既存 .url のアイコン欄のみ修復する。URL、ファイル名、その他の項目は維持する。ICO 未生成の参照は対象外。模擬 demo は画像の途中失敗後も確定済み画像を再利用することを検証する。

`favorites unassigned` は正常な全分類走査と正本から、過去にお気に入りだった未所属ワールドを JSON で列挙する。任意の Local 分類への再登録は `favorites add` を使用する。異常な走査結果を過去のお気に入りとして扱わない。

`raw verify` と `archive-import` の原本引数なし操作では現在の作業ルートの VRCX/VRCX-0 原本のみを対象とする。取得日時で選択し、確定済み原本の破損時は停止する。模擬原本や過去ビルドを暗黙に使用しない。原本がなければ失敗となる。

## 一括実機確認

00 - check-all.bat をダブルクリックする。現行の全番号付き BAT（03・12・13・14・15・16・17）を順に確認し、失敗しても後続の独立項目を続行する。コンソールの一覧と data/check-runs/check-*/summary.txt、summary.json、各処理の stdout/stderr/終了コードを確認する。PASS は自動確認範囲の合格、FAIL は異常、SKIP は依存入力不足。FAIL または SKIP があれば終了コード 1。子プロセスの終了コードは個別ファイルに保存する。03 は HTTP で保存・再起動・既定値復元・終了・不正 Origin/CSRF 拒否を確認する。UI の一時 URL は結果に保存しない。

`_app\vrcws.exe check --full` では退役した診断 01・02・04〜11 も実行する。04/05 は実 DB 取得、06 は原本再利用、07/08 は原本検証・統合、09/10 は合成データ、11 は模擬 API。通常の 00 では 12 に必要な DB 取得のみ自動で行う。VRCX が存在しない場合は VRCX-0 を利用する。既存の設定・正本・分類には書き込まず、専用の作業領域にだけ生成する。12 は取得済み原本から report/library に実データ操作用分類を生成（VRCX 優先、未取得なら VRCX-0）。13 はその favorites を Explorer で開く。14 は同じ分類の取得候補を集計する。00 のクリックで公開画像取得と未認証 API 接続確認も実行する。00 の既定の取得上限は 3 件（個別の 14 は 20 件）。取得済み ICO と参照を確認し、レポート直下の icon-preview に参照を複製して Explorer で開く。詳細 CLI の --limit と --no-explorer は EXE に直接指定する。実 DB の存在・取得内容の目視照合、実際の旧ビルドの自動探索、実ブラウザーの操作、Explorer のアイコン表示・ドラッグ操作、実サービスの確認は別途必要。個人情報を含み得るため詳細ログや原本は公開しない。


## 実用フォルダを準備する

新規展開後、12 - prepare-local.bat をダブルクリックする。VRCX の設定済み DB を読み取り専用で取得し、原本・ワールド正本・画像・ICO・ショートカットを順に準備する。13 - open-favorites.bat で favorites を開く。分類先は Local/Imported/vrcx/<取得元グループ名とハッシュ>/。VRCX-0 を使う場合は `_app\vrcws.exe prepare-local --source vrcx0`。既存原本を使用する場合は `--snapshot "原本フォルダ"` を追加し、取得元を一致させる。

新規ショートカットはワールド名のみを基本とし、同一フォルダで名前が衝突する場合だけ短い ID、さらに衝突する場合は完全な ID を付ける。識別には URL の ID を使用する。既に分類されている ID は移動・改名・削除しない。新規に追加する ID が複数の取得元グループに属する場合は競合として停止する。追加前に正常分類を退避する。既存分類に大規模変更がある場合は暗黙に承認しない。この操作は取得原本に含まれる未分類 ID の追加を明示するものなので、意図して削除した ID も再実行で再追加され得る。削除状態を維持したい場合は再実行しない。

画像は設定済み VRCX/VRCX-0 DB の親ディレクトリの ImageCache/<file-id>/<version>.png を読み取り専用で参照する。URL 内の file ID・版を検証し、PNG/JPEG の実体を検証する。既存の初回画像は保持する。画像 URL をネットワークで取得しない。キャッシュにない画像は MissingImages として報告し、標準アイコンのショートカットを生成する。実画像はキャッシュ内に存在する分のみ。ImageErrors があれば終了コード 1 として報告する（分類の準備は可能な範囲で実行する）。画像・認証情報の外部送信は行わない。

結果の Worlds、Shortcuts.Added、Shortcuts.AlreadyClassified、Icons、MissingImages、ImageErrors、FavoritesDirectory を確認する。元 DB、原本、キャッシュを変更しない。実アカウントへの同期は引き続き無効。


## 公開画像の取得試験

新しい ZIP の展開先には以前のビルドの分類は自動継承されない。必ず同じ展開先で 12 を実行してから 14 を起動する。未準備の場合は 12 を案内して停止し、分類を暗黙に生成しない。12 の後で 14 - fetch-thumbnails.bat をクリックすると、保存済み正本の releaseStatus が public のワールドの許可済み HTTPS サムネイル URL に GET する。既存画像は再取得しない。認証情報、Cookie、プロキシ、任意の初期 URL は使用しない。画像配信先の HTTPS リダイレクトは最大 9 回許可し、認証・参照元情報を転送せず、ローカルネットワークへの接続を拒否する。1 回の既定上限は 20 リクエスト、明示 --limit 1〜400、一括処理内では次の画像の取得開始まで前の開始から最低 1 秒空け、並列取得しない。遅い場合は応答を待つ。404 は未取得として継続、その他の異常 HTTP や通信エラーは再送せず停止する。特に 429 時は再実行を急がない。User-Agent は製品名・版・問い合わせ先の公開 Issue URL。公開画像でも認証が必要な場合は取得しない。取得済み画像を保存し、ICO と既存参照のアイコン欄を更新する。分類の移動・削除は行わない。非公開・公開状態不明、未対応 URL は除外する。プレビューの Eligible、SkippedNonPublic、UnsupportedURL、実行時の Requests、Downloaded、NotFound、Deferred、Stopped を確認する。この操作は公式アカウントへ変更を加えない。

GUI では確認した対象の ID のみを表示順に処理し、アイコン修復もその範囲に限定する。HTTP 404 の場合は `data/cache/thumbnail-404` にワールド ID と取得先 URL の組み合わせを SHA-256 で識別した空のファイルを作成する。GUI の一括取得では同じ組み合わせを除外し、詳細の「再試行」や取得先変更後の一括取得は可能。明示的な CLI 実行では 404 の履歴があっても再確認する。

詳細画面の「画像を取得」では分類済みの 1 件に限定する。CLI は `_app\vrcws.exe fetch-thumbnails --world-id WORLD_ID` で候補を確認し、取得するときだけ `--apply` を付ける。選択した ID が不正または未分類なら中止し、ほかのワールドの画像やアイコンは変更しない。

一括確認の 12〜14 は通常の favorites ではなく、summary.txt に表示される Library を使用する。00 のクリックで実通信を実施する。14 のプレビュー合格は画像取得成功を意味しない。配布 BAT の追加時は一括確認登録も必須とし、CI が番号の不一致を拒否する。

## VRChat API 接続・認証要求確認

00 または 15 - api-probe.bat のクリックで固定 HTTPS エンドポイント GET https://api.vrchat.cloud/api/1/auth/user に単発で接続する。認証情報・Cookie・トークンは入力、保存、送信しない。User-Agent を明示し、プロキシ・リダイレクト・再送なし、25 秒タイムアウト。HTTP 401 は認証要求の検出成功（AuthenticationRequired=true、Authenticated=false）とする。200 を含む想定外応答は失敗。応答本体、ヘッダー、Cookie は保存しない。画像取得異常時は 00 の後続通信を行わず 15 の実通信は SKIP。401/403/429 の回避や実アカウントへのログインではない。認証経路は [authentication.md](authentication.md) を参照。

CI は VRCWS_CI_OFFLINE=1 を内部設定し、BAT に引数を渡さず通信なしで試験する。利用者はこの環境変数を設定する必要はない。

## 実験的な認証と所属取得

16 または 00 をクリックし、許容性を確認済みの本人利用に限り確認画面で y を選ぶ。入力は当該端末のみで行い、会話やログへ秘密を貼らない。認証に成功したら通常/VRC+ お気に入りグループ、容量、所属を取得して data/raw/vrchat/<snapshot-id>/membership.json に保存する。常駐認証のメモリ上でセッションを再利用し、通常終了時はログアウトしない。OS 再起動を跨ぐ永続セッションは実装しない。認証情報・Cookie はファイルへ保存しない。00 の読み取り専用操作ではお気に入りを変更しない。00 の結果に件数を表示し、原本を再検証する。実認証を選ばなければ SKIP、CI はオフラインで実認証しない。利用条件上の許容性は未確定であり、認証試験は一般利用可能という保証ではない。

GUI では「ログイン管理」でログインと終了を操作できる。GUI からの公式読み取りには `vrcws-auth-session --apply --read-only --window` を使用する。取り込みと比較ではさらに `--compare-only` を指定し、初回の所属準備以降は既存の比較基準を維持し、変更計画を作らずに差分を返す。GUI の「VRChat に反映」では最新の計画を作成し、別の確認操作を経て適用する。これらのフラグのうち `--window` と `--compare-only` は `--apply --read-only` との併用が必要。

「条件で分類」からタグ取得を選ぶと、分類済みかつ公開されているワールドのうち、タグ未取得の ID だけを常駐認証に送る。表示中または選択中から最大 400 件。既存の比較基準がある場合はアカウントを照合する。1 件ごとに保存し、中止しても保存済みのタグは残す。

16 は公式所属に加えてワールド詳細を取得し、membership.json と worlds.json を同一原本に保存する。403/404 は取得不可と記録し、他の通信異常で停止。正本を統合する。00 の隔離ライブラリでは公式グループを作り、公式に属する ID を VRChat 側へ配置し、その他の Local 分類を保持する。取得元の件数は一致する必要がない。初期同期差分ゼロを検証する。実アカウントの所属は変更しない。

16 は初回のみ公式所属を優先してローカル分類と data/sync/verified-baseline.json を初期化する（開始確認でこの操作を案内）。次回以降はローカルの移動・追加・解除を保持し、最新公式原本と同期基準を照合して data/sync/plan-<snapshot-id>.json を生成する。変更対象は取得済み詳細または実 API の詳細読み取りで可否確認する。公式側の競合・容量超過・アカウント不一致で停止。まだ公式側に適用しない。00 は隔離領域の初回計画がゼロ件であることを検証する。通常操作は 12→16→13→Explorer 編集→16 の順に各 BAT をクリックする。

## 実同期の初期試験（G2）

16 を通常の操作フォルダでクリックすると、初回は公式分類・同期基準を準備する。13 で開いた Explorer で一つのテストワールドだけを移動または追加・解除し、16 を再実行する。計画で対象 ID、操作、グループが表示される。許容性を確認し、その範囲を実際に変更することを承認する場合だけ y を選ぶ。初期試験は一ワールド・最大二操作、警告対象は計画のみ。00 は内部で --read-only を指定し、実書き込みを行わない。失敗時は data/sync/active-journal.json を保持し、16 の次回起動で明示再開・元所属復元を選択する。結果確認後に基準を更新して completed-*.json に退避。復元は所属を戻すもので登録 ID・登録順は保証しない。復元後は Explorer 上の意図と公式所属を確認してから次の同期を行う。本人端末での 1 件移動と元の所属への再移動を確認済み。新しい GUI 経由の書き込みと実サービスでの障害復旧は未確認。

00 の 16 では実 API 読み取りの前に合成一件の同期・障害・再開・復元も検証する。実同期を行うのは 00 ではなく通常操作の 16 であり、承認しない限り公式側を変更しない。

## 常駐認証（現行仕様）

00 または16をクリックすると常駐認証 EXE を探し、未起動なら別の認証ウィンドウを開く。初回のみそのウィンドウでログイン・2FA を行う。コンソール版の認証ウィンドウは開いたままにする。GUI から開始した場合は入力完了後に専用画面が閉じ、認証プロセスは残る。次の配布ビルドの00/16は同じ通信版の常駐プロセスを使う。通常の機能終了ではログアウトしない。17 - auth-control.bat は状態・認証・明示ログアウトと終了の管理用入口（引数不要）。00 の17は合成通信試験と認証維持の確認のみで、終了操作を実行しない。認証 EXE は利用中の古い ZIP 展開先に残るため、更新・削除する場合は「ログイン管理」または 17 で明示終了してから行う。その他のデータ・同期基準は従来どおり各ビルドの作業ルートに保存する。

## 二段階認証の現行仕様（TOTP のみ）

二段階認証は認証アプリの6桁の TOTP に限定する。方式選択は廃止し、必要時は直接コード入力へ進む。メール認証・リカバリーコードは非対応。TOTP が提示されない場合は停止する。形式誤入力は送信せず再入力、空欄で中止する。IPC Protocol 1 は変更しない。既に旧版の常駐認証が動作している場合、新しい認証画面を使用するには17で明示終了してから再起動する。過去の試験記録に記載された他方式は現行仕様ではない。

## 公式ページ取得対象の確認（オフライン）

`_app\\vrcws.exe raw page-plan "data\\raw\\vrchat\\<snapshot-id>"` は既存原本のハッシュ・内容を検証して、公式ページ取得対象を標準出力の JSON に出力する。通信・ブラウザー起動・ファイル更新は行わない（通常の診断ログを除く）。取得済み API 詳細と取得不可を別集計する。HTML の取得・保存は未実装であり、pageCaptureImplemented は false。出力にはワールド ID が含まれるため共有時はマスクする。

`_app\\vrcws.exe raw page-self-test` は data/mock-runs/page-check-* に専用領域を生成し、合成3ワールドの原本保存、中断、再開、全件再利用を検証する。実通信なし。JSON の Verified、InitialSaved=1、ResumedSaved=2、ResumedReused=1、FinalReused=3、FixtureRequests=4 が期待値。試験領域を残し、通常の原本・分類を変更しない。00 の16でも自動実行する。

00 の12では取得元グループ対応と実データ参照一件の移動・復元（classification-recovery の隔離コピー）も検証する。元の library は変更しない。対象ゼロ件の場合はその旨を表示する。

00 の終了時に `share-report.txt` を生成する。通常はこのファイルの手動確認欄を記入して共有する。個人情報を含む可能性のある summary.txt / stdout / stderr はローカル診断用とし、必要箇所のみマスクして共有する。

16 の公式読み取りは各実行の開始時に本人確認を要求する。常駐セッションが再利用可能でも y 以外なら接続・取得を開始せず終了する。認証情報の再入力はセッション再利用時には不要。利用条件未確定の場合の G1 は `_app\\vrcws.exe check`（通信なし・Explorer 起動あり）を利用する。

00 の16は14の画像取得試験と15の未認証 API の前段確認が正常な場合のみ実認証へ進む。429・その他の予期しない応答・通信異常・前段検証失敗では実認証を SKIP し、合成試験は継続する。実認証の確認入力を拒否した場合も SKIP（終了コード1は一括確認が未完了であることを示す）。通信なしで確認する場合は `check` を使う。

F04 の保存済み計画を実通信なしで検証するには `_app\\vrcws.exe auth-session --verify-plan "data\\sync\\plan-<snapshot-id>.json"` を実行する。計画の再計算、同期基準、現在の公式同期用分類、未完了ジャーナルの不存在を確認する。Verified=true はローカルの検証成功、SmallPlan=true は初期実同期範囲内、RemoteVerified=false は現在の公式状態が未確認であることを示す。実行権限は与えず、計画・正本・分類・ジャーナルを変更しない。実同期時にも再検証する。

公式サイトの HTML 原本取得: `_app\\vrcws.exe raw page-fetch "data\\raw\\vrchat\\<snapshot-id>"`。認証なしの通常 GET を行い、HTML を保存する。再実行は同一原本の未取得分を取得する。`raw page-verify PAGE_DIRECTORY` でハッシュ検証できる。利用条件に従うこと。

描画済みページと関連ファイル: `_app\\vrcws.exe raw page-render "data\\raw\\vrchat\\<snapshot-id>"`。Edge/Chrome を自動検出し、一時プロファイルで JavaScript を実行。必要なら末尾にブラウザー EXE の絶対パスを指定する。rendered-bundle/page.zip に MHTML、DOM、関連応答の実体、一覧を保存する。未取得の応答は一覧に記録する。通常 HTML の page-fetch と独立して再実行できる。実サイト未検証。

動画・音声本体は保存対象外とし、YouTube 等の参照 URL を描画済み ZIP 内の media-references.json に保存する。既知の配信先・メディア URL は読み込みを省略する。
