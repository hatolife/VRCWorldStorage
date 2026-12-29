# 開発資料の構成

開発エージェント向けの入口はリポジトリ直下の [AGENTS.md](../AGENTS.md)。現在の開発段階と適用ルールは同ファイルで明示する。

| 区分 | 適用範囲 |
| --- | --- |
| [philosophy](philosophy/README.md) | 長期的な設計思想。実装段階に依存しない |
| [common/requirements.md](common/requirements.md) | 全体要求・各段階の要件を識別する共通索引 |
| [common/roadmap.md](common/roadmap.md) | 開発全体の段階と順序 |
| [initial/policy.md](initial/policy.md) | 初期実装に限定する方針 |
| [initial/desktop.md](initial/desktop.md) | Windows デスクトップ版の使い方、設計、動作確認 |
| [initial/progress.md](initial/progress.md) | 機能ごとの確認範囲と残作業 |
| [initial/logging.md](initial/logging.md) | 初期からの詳細ログ・診断方針 |
| [initial/development-rules.md](initial/development-rules.md) | 初期限定の開発ルール・必須事項と推奨原則 |
| [initial/implementation-plan.md](initial/implementation-plan.md) | 現在の実装作業・依存関係・確認ゲート |
| [future](future/README.md) | 初期以降の方向性・拡張候補 |
| [research](research/related-projects.md) | 調査・PoC の根拠。確定仕様ではない |

思想は各段階の方針を判断する基準とする。共通要求は製品全体を見渡すために初期・将来の両方の要件を記載できるが、適用時期を明示する。詳細設計は適用段階のフォルダに置く。初期資料内の将来機能への言及は、設計上必要な拡張点・比較のためのものとし、初期の完成条件にしない。将来の具体的な実装方針は future/ で管理する。調査結果は検証日と未確認事項を区別し、要求や思想として扱わない。

仕様変更時は思想の変更か段階別方針の変更かを区別し、関連資料への参照を更新する。段階が変わっても思想を複製しない。必要に応じて新しい段階のフォルダを追加する。
