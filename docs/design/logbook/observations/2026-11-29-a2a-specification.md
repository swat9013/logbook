# A2A の仕様が定める配達の保証 (一次ソース)

- Date: 2026-11-29

## 対象と方法

A2A (Agent2Agent) の仕様 (https://a2a-protocol.org/latest/specification/ と https://github.com/a2aproject/A2A/blob/main/docs/specification.md) を読み、配達の保証に関わる定めを抜き出した。読んだ結果は、repo の外の調査ノート (`Research/2026-11-29-162531-agent-messaging-best-practices.md`) に出典つきで残っている。license と、実装に要る依存は確かめていない。

## 結果

- 版: 公開された最新は 1.0.0
- 構成: Agent Card・Task・Message・Part・Artifact を持つ。Agent Card は agent の身元・能力・endpoint・認証要件を持つ
- 知らせの届け先: push notification は、設定された webhook へ届ける
- acknowledgement: push notification の受け手は 2xx で応える (§4.3)
- 再送: 「Agents MUST attempt delivery at least once for each configured webhook」。retry は MAY
- 重複: 「Clients SHOULD process notifications idempotently, as duplicate deliveries may occur」。SendMessage は「MAY be idempotent. Agents may utilize the messageId to detect duplicate messages」
- exactly-once: 保証する定めは無い
- 出力の載せ方: 「Results SHOULD BE returned using Artifacts associated with a Task」「Messages SHOULD NOT be used to deliver task outputs」
- license: 未確認
- 依存: 未確認 (transport の binding の定めは本観測で読んでいない)
