# cluster-pilot

Release type: `service`

Kubernetes Operator for automated DataPipeline cluster lifecycle management and self-healing (Go + Kubebuilder).

DataPipeline クラスターのライフサイクル管理と自己修復を自動化する Kubernetes Operator。

> 🟡 **In Development / 開発中** — Core reconciler is implemented; CRD/RBAC manifests and tests are not yet in place / コア Reconciler は実装済み。CRD・RBAC マニフェストとテストは未整備

## Status / ステータス

| Item | State | 状態 |
|------|------|------|
| DataPipeline CRD types / CRD 型 | Implemented | 実装済み |
| Reconcile / Job creation / Status sync | Implemented | 実装済み |
| Timeout / Retry / Cron schedule | Implemented | 実装済み |
| Prometheus metrics / OTel tracing | Implemented | 実装済み |
| CRD / RBAC manifests | Not bundled yet | 未同梱 |
| Tests / テスト | Being added | 整備中 |
| Docs / ドキュメント | Planned | 企画中 |

## Analysis / 分析

- [Analysis](docs/analysis.md) (Japanese): guidelines for changes, assessment, and improvements / 改修の指針・観点別の評価・改善点
- [Metrics](docs/metrics.csv): weekly commits, pull requests, and issues / 週ごとのコミット・PR・Issue など

## Tech Stack / 技術スタック

- **Language / 言語:** Go
- **Framework:** Kubebuilder
- **Target / 対象:** Kubernetes 1.27+

## Roadmap / 実装ロードマップ

1. **Phase 1 (Q3 2026)** — CRD definition + basic reconciler / CRD 定義 + 基本 Reconciler — ✅ Done / 実装済み
2. **Phase 2 (Q4 2026)** — Self-healing logic + status conditions / 自己修復ロジック + ステータス条件
3. **Phase 3 (Q1 2027)** — Scaling policies + health probes / スケーリングポリシー + ヘルスプローブ
4. **Phase 4 (Q2 2027)** — Integration tests + docs / 統合テスト + ドキュメント

## Notes / 注意事項

- **In Development / 開発中**: API/design may change without notice / API・設計は予告なく変更される可能性があります
- **Tests are being added / テスト整備中**: Quality is not guaranteed yet / 現時点では品質保証していません

---

Track progress in [GitHub Issues](https://github.com/flipslidersand-labs/cluster-pilot/issues).
