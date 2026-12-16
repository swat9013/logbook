# 設計 doc の置き場

本 repo の仕組みの設計正本を `docs/design/<name>/` に置く。1 つの仕組みに 1 つの dir で、中身は `system.md` (システム関連図)・`usecases.md` (ユースケース)・`domain.puml` と描画結果の `domain.svg` (ドメインモデル図)・`rationale.md` (根拠と退けた案)。書き方は swat-skills の設計 skill (`sud-design`) の `references/artifacts.md` に従う。

| dir | 仕組み |
|---|---|
| [logbook/](logbook/README.md) | agent どうしの受け渡しの記録と、それを読み書きする `logbook` の CLI |
| [worklist/](worklist/README.md) | logbook の上に立つ、人と AI のあいだの messaging (`logbook worklist`) |

- 設計 doc は、境界の内側の担い手を名指さず、役割で書く。CLI の subcommand の名前は、境界の外のアクターが呼ぶ口なので名指してよい
- 設計規則は、設計 doc の README の「設計規則と検査」の表に 1 行に 1 件で書き、`domain.puml` の note に書かない
- `decision/` と `observations/` は記録 doc で、書き換えない。決定を覆すときは新しい番号の file を足し、旧 file の Status を Superseded にする
- 設計 doc の図に出る語のうち、本 repo で意味を絞る語は repo 直下の [`GLOSSARY.md`](../../GLOSSARY.md) に項を立てる
