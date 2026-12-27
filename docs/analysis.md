# 分析: cluster-pilot

- 更新日: 2026-12-27
- 対象: `2273f17`
- 結論: Job の採番と再試行にはテストがあり、CI も緑。一番の弱点は、失敗後と不正な cron で処理が止まらないことと、CRD が無く導入できないこと。

このファイルは、改修の前に読む指針と問題点の一覧です。数字の推移は [metrics.csv](metrics.csv)、リポの概要と現状は [README](../README.md) にあります。クラスタでは動かしていません。不具合の説明は、コードを読んで処理の順を追ったものです。

## 指針

- Job の名前は `internal/controller/datapipeline_controller.go` の `jobNameForRun` と `currentJobName` だけで決める。`Status.Runs` を増やすのは `createJob` だけにする。別の場所で名前を組み立てたり、数えたりしない。
- 再試行はコントローラーが数える。`desiredJob` の `BackoffLimit` は 0 のまま変えない。Job を消すときは `DeletePropagationBackground` を付ける。
- 1 回の `Reconcile` で、`Status` を違う値に何度も書かない。書くと DataPipeline の更新が知らされ、また `Reconcile` が動く。値が変わったときだけ書く。
- 動きを直すときは、先に `Reconcile` を通す失敗テストを書く。`datapipeline_controller_test.go` の `newTestReconciler` と `reconcileOnce` を使う。`checkTimeout` などを直接呼ぶテストだけで済ませない(R1 は、それでは見つからない)。
- `api/v1/types.go` を変えたら、`api/v1/zz_generated.deepcopy.go` と `docs/data-model.md` も同じ PR で直す。R3 が済むまで、生成する手順はリポに無い。
- PR で動く検査は `go build`・`go vet`・`go test -race` と gitleaks。`gofmt` は見ていないので、手元で通す。
- 受け箱の #17 から作業を拾うときは、先に今のコードを見る。10 項目のうち 3 つ(メトリクスの登録、`desiredJob` と `syncStatus` のテスト、再試行後の上書き)は、#18・#21・#19 で済んでいるのにチェックが付いていない。

## 観点別の評価

| 観点 | 評価 | 根拠 |
|---|---|---|
| 目的と構成 | 注意 | DataPipeline から Kubernetes の Job を作る小さな Operator。追跡 23 ファイル、Go は本体 610 行・テスト 644 行で、処理は 1 ファイルにまとまる。CRD と RBAC の YAML、`Makefile` が無く、このリポだけでは導入できない(R3) |
| 正しさとテスト | 注意 | テスト関数は 19 個で、2026-11-30 の master の CI で成功。採番・再試行・2 回目以降の定期実行を見ている。一方、時間切れの後(R1)、不正な cron(R2)、`Status` の更新失敗(R4)、cron の変更(R5)に不具合があり、どれもテストが無い |
| 運用と監視 | 注意 | メトリクス 2 つを controller-runtime のレジストリに登録し、`healthz` と `readyz` もある。トレースは計装だけで、送り先の設定が無い(R7) |
| 進み方 | 注意 | 2026-11-30 に PR 7 本をマージし、その後 12-27 までコミットは無い。open の PR は 0 本、open の Issue は受け箱の #17 だけ。#17 の各項目は本文が途中で切れていて、着手するには調べ直しが要る |
| 文書 | 注意 | 仕様・データモデル・ADR 2 本がある。ただし `docs/data-model.md` の型は今のコードと違い、手順書の `make` は動かない(R3・R7) |

補足: 最後の失敗のメッセージは「failed after N attempt(s)」だが、N は最後の Job の失敗 Pod の数で、試行の回数ではない(`datapipeline_controller.go:223`)。`job_spec_test.go` の `TestSyncStatus_Failed` が今の動きを固定しているので、直すならテストも変える。

## 改善点

### R1 失敗で終わった DataPipeline が、Job を作り直さないようにする

- 優先: 高
- 観点: 正しさとテスト
- 状態: 未着手
- 根拠: `internal/controller/datapipeline_controller.go:64` で処理を終えるのは `Succeeded` だけ。`checkTimeout`(174〜188 行)は、時間切れの Job を消して `Failed` にする。次の `Reconcile` は Job が見つからないので、81〜83 行で `createJob` を呼ぶ。ここでは `Retries` を見ないので、`retries: 0` でも次の Job が動き、時間切れのたびに繰り返しうる。失敗した Job を人が消したときも同じ。対象は `schedule` の無い DataPipeline。Job 側の `ActiveDeadlineSeconds` が先に効くこともあり、実際に起きる頻度は未確認
- 直し方: 64 行の条件に `Failed` を足し、`schedule` が無ければそこで終える。`Failed` が書かれるのは、再試行を使い切った後か時間切れのときだけなので、途中の再試行は止まらない。64 行の上の「Failed may have retries」というコメントも直す
- 完了条件: 時間切れの Job がある状態で `Reconcile` を 3 回通し、`Failed` のまま Job が 0 個であるテストが通る。`TestReconcile_RetryCreatesNewJobAndKeepsRunning` も通る
- Issue: なし

### R2 不正な cron は、Job を作る前に止める

- 優先: 高
- 観点: 正しさとテスト
- 状態: 未着手
- 根拠: cron 式を読むのは、Job が終わった後の `scheduleNext`(230〜237 行)だけ。不正な式でも 1 回は Job が動く。その後は `syncStatus` が「completed successfully」、`scheduleNext` が「invalid cron expression」と、`Status` を交互に書く。`SetupWithManager`(336 行)は `Status` の変更でも `Reconcile` を呼ぶので、待ち時間なしで書き込みが続く
- 直し方: `Reconcile` の初め、Job を作る前に式を読む。不正なら `Phase` を `Failed` にして理由を書き、値が変わったときだけ更新して終える。R1 とは同じ関数を触るので、順に出す
- 完了条件: 不正な式で `Reconcile` を 3 回通し、Job が 0 個、2 回目以降は `ResourceVersion` が変わらないテストが通る。式を直すと Job が 1 個できるテストもある
- Issue: #17(「Spec の境界値」と「scheduleNext の不正 cron」の項目)

### R3 CRD と RBAC の YAML を生成して同梱する

- 優先: 高
- 観点: 目的と構成
- 状態: 未着手
- 根拠: `docs/spec.md:50` は「CRD を kind クラスタに適用できる」を Phase 1 の完成条件にしているが、CRD の YAML が無い。`docs/implementation-guide.md:8` と `docs/tech-stack.md:40` は `make generate && make manifests` を案内するが、`Makefile` も無い。`api/v1/` には、生成に使う `+groupName` と `+kubebuilder:object:generate=true` の印が無い。`zz_generated.deepcopy.go` には生成ツールの見出しが無く、手で書いたものに見える(推測)
- 直し方: `api/v1/groupversion_info.go` に 2 つの印を足す。版を固定した controller-gen を呼ぶ `generate` と `manifests` を `Makefile` に書き、出力を `config/crd/` と `config/rbac/` に置く。`.github/workflows/ci.yml` で生成し直し、差分があれば落とす
- 完了条件: `config/crd/` に `datapipelines.clusterpilot.dev` があり、`status` のサブリソースが有効。`types.go` だけを変えた PR で CI が赤になる。README 19 行目の「未同梱」を書き換えてある
- Issue: なし

### R4 Job を作った直後に Status の更新が失敗しても、続きから進める

- 優先: 中
- 観点: 正しさとテスト
- 状態: 未着手
- 根拠: `createJob`(155〜172 行)は、Job を作ってから `Status.Runs` を増やす。再試行で `run-2` を作った後に更新が失敗すると、`Runs` は 1 のまま残る。次の `Reconcile` は、消した `run-1` を探して見つからず、`run-2` をまた作ろうとして `AlreadyExists` で失敗する。`run-2` が消えるまでこれを繰り返し、結果は `Status` に載らない。`AlreadyExists` を受けるのは `startScheduledRun`(147 行)だけ
- 直し方: `createJob` で `AlreadyExists` が出たら、その Job を読む。この DataPipeline のもので、削除中でなければ、作成できたものとして `Status` の更新へ進む。削除中なら、今と同じように少し待つ
- 完了条件: `Status` の更新を 1 回だけ失敗させるテスト(`job_policy_test.go` と同じ interceptor を使う)で、次の `Reconcile` の後に `Runs` が 2、Job が 1 個になる
- Issue: #17(「createJob の Status 更新失敗後に AlreadyExists で止まる」の項目)

### R5 待っている間に変えた cron を、すぐ反映する

- 優先: 中
- 観点: 正しさとテスト
- 状態: 未着手
- 根拠: 次の実行を待つ間は、70〜73 行が保存済みの `NextRunTime` だけを見て待ち直す。`spec.schedule` を月 1 回から毎時に変えても、前に決めた時刻までは動かない
- 直し方: 待つ前に、今の式で次の時刻を計算する。`NextRunTime` と違えば書き換えて、その時刻まで待つ。式が同じなら計算結果も同じなので、余分な書き込みは出ない
- 完了条件: 待機中に式を変えて `Reconcile` を通すと `NextRunTime` が新しい時刻になるテストと、式が同じなら `ResourceVersion` が変わらないテスト(既存の `TestSchedule_BeforeNextRunTimeDoesNothing`。式と `NextRunTime` が合う値に直す)が通る
- Issue: なし

### R6 本物の API サーバーを使うテストを 1 本足す

- 優先: 中
- 観点: 正しさとテスト
- 状態: 未着手
- 根拠: 今のテストは、すべて偽のクライアントか関数の直接呼び出し。更新の知らせで `Reconcile` が動く流れを通らないので、R1 と R2 のような繰り返しに気づけない。`scheduleNext` を通るテストも無い。`schedule_test.go:77` は、新しい Job の `UID` が古いものと「同じ」ことを求めていて、狙いと逆。偽のクライアントでは通っている
- 直し方: R3 の後に、controller-runtime の envtest で `config/crd/` を読み込み、マネージャーごと動かす。成功・再試行・時間切れの 3 つに絞る。Job の状態はテストから書き込む。77 行の `UID` の条件は消す
- 完了条件: CI のログに envtest のテストの成功が出る。R1 の修正を戻すと、時間切れのテストが落ちる
- Issue: #17(「envtest を用いた統合テスト」の項目)

### R7 README とデータモデルを、今のコードに合わせる

- 優先: 低
- 観点: 文書
- 状態: 未着手
- 根拠: README の 9 行目は「テストは未整備」と書くが、テスト関数は 19 個ある。18 行目はトレースを「実装済み」とするが、`TracerProvider` を設定する場所がコードに無く、どこにも送られない。`docs/data-model.md` の `Env`・`RunCount`・`LastRunAt`・`LastResult`・`Conditions` は `api/v1/types.go` に無く、Job の名前の形も違う。`Runs` は「実行の合計」と説明されているが、定期実行では毎回 0 に戻る(243 行)
- 直し方: README の状態の欄を書き換え、トレースは「計装のみ」とする。`docs/data-model.md` の型の写しは消し、`types.go` へのリンクと状態の移り変わりだけを残す。`types.go` の `Runs` の説明を「今の周期の試行回数」に直す
- 完了条件: `docs/data-model.md` に `RunCount` と `LastResult` が無い。README の状態の欄に、テストとトレースの今の姿が書いてある
- Issue: #17(「メトリクス・トレースの出力確認と README の実態合わせ」の項目)
