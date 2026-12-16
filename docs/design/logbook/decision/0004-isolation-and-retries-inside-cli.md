# 0004. 確かめてから書く操作と再試行の安全を、CLI の transaction の中に持たせる

- Status: Accepted
- Date: 2026-12-16

## 決定

- 確かめてから書く操作は、確かめと書き込みを CLI の 1 つの `BEGIN IMMEDIATE` の transaction で行う
- `post` で応える行を書く呼び出し元は、応える先に応える行が既にあれば拒む条件 (`--first-reply`) を付けられる
- 既に acknowledgement が付いた行への `ack` は、行を増やさずに成功にする
- `post`・`record`・`cancel` は冪等の鍵 (`--key`) を持てる。同じ書き手の同じ鍵の行があれば既にある行を返し、中身が違えば拒む
- 宛先が書き手自身の message には、CLI が同じ transaction で acknowledgement を書く

## 根拠

- swat-skills の goal の記録と worklist は logbook を library として読み、確かめと書き込みを同じ transaction で行っていた。CLI に分けると、本当に要るのは原子性ではなく isolation だと分かった ([観測](../observations/2026-12-16-transaction-sites-in-swat-skills.md))
- 書き手をまたぐ順序は保たれないので、後から突き合わせて直せるのは順序に依らない規則 (集合の要素か、鍵を持つ行があるか) だけである
- Python 版は重ねた `ack` を拒み、再試行を壊していた

## 却下した代替案

- 使う側の仕組みが CLI の前に確かめる: 確かめと書き込みの間に別の process が書ける
- 使う側の仕組みが file の lock を取る: lock を取らない呼び出し元が 1 つあれば崩れる
- 鍵を持たず、本文の一致で重複を見分ける: 同じ本文を 2 回送るのが正しい場面と見分けられない
- 返答はどれも acknowledgement を兼ねると読み替える: 扱い手の応える行と、direct message への返事の順序の前提が崩れる

## 見直し条件

条件で拒まれた書き込みの件数 (使う側の仕組みの実行の記録から数える)。使う側の仕組みの実行 10 回で 0 件が 3 か月続いたら、条件を CLI に持たせる決定を見直す
