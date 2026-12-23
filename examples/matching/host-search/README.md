# 概要

このサンプルは **(3)** つのサーバーと **(1)** つのクライアントで構成されています。

- **MARS** サーバー: サーバー同士をつなぎ、全体をまとめます。
- **HTTP** サーバー: ユーザーの認証を行います。マッチングのルール (プロファイル) を定義し、部屋のマッチングデータを保存します。
- **UDP** サーバー: クライアントの接続を受け、部屋の作成と検索を行います。

このサンプルの目的は、Diarkis Matchmaker の **Host/Search** で、ホストのユーザーが部屋を作って検索できるようにし、ほかのユーザーが部屋を検索して一覧から選び、マッチできるかを確認することです。

## Host/Search とは

Host/Search は、ユーザーが部屋を作り、ほかのユーザーがその部屋を探すマッチングです。

- 部屋を作ったユーザーがホストになります。
- 部屋は、プロファイル・タグ・プロパティの条件で検索できるようになります。
- ほかのユーザーは、条件に合う部屋の一覧を受け取り、その中から部屋を選んで入ります。
- 満員になった部屋は、検索に出なくなります。
- ホストが抜けたとき、ほかにメンバーがいれば、残ったメンバーが新しいホストになります。
- ホストが抜けて部屋が空になると、部屋はマッチングから削除されます。

### Ticket との違い

ほかのマッチングのサンプル (`simple`、`custom-criteria`、`team`、`secure-matching`) は **Ticket** を使っています。

|                  | Host/Search                                | Ticket                                         |
| ---------------- | ------------------------------------------ | ---------------------------------------------- |
| マッチのしかた   | ユーザーが一覧から部屋を選ぶ               | 条件に合うユーザー同士を自動でマッチさせる     |
| 向いている使い方 | ロビーやルーム一覧から入る部屋を選ぶゲーム | ランクマッチなど、すぐに対戦相手を決めるゲーム |

## プロファイル

このサンプルでは、次の **(2)** つのプロファイルを定義しています。

| プロファイル      | ルール                                           |
| ----------------- | ------------------------------------------------ |
| `LevelMatch`      | `level` を 10 刻みで分ける (1 ~ 10、11 ~ 20 ...) |
| `LevelMatchExact` | `level` が完全に一致する部屋だけ                 |

## ビルド方法

付属の Mage スクリプトで、**(3)** つのサーバーとクライアントをまとめてビルドできます。

### Linux / macOS

```sh
./run-mage.sh build:local
```

### Windows

```sh
.\run-mage.bat build:local
```

**MARS**、**HTTP**、**UDP** サーバーとクライアントのバイナリが `remote_bin` ディレクトリに作られます。

## 起動方法

クライアントを使う前に、**(3)** つのサーバーをすべて起動してください。

### 1. MARS サーバーを起動する

```sh
./run-mage.sh server mars
```

### 2. HTTP サーバーを起動する

```sh
./run-mage.sh server http
```

### 3. UDP サーバーを起動する

```sh
./run-mage.sh server udp
```

## クライアントの使い方

クライアントは `-mode` で動きを切り替えます。

| `-mode` | 動き                                                                                                                                                            |
| ------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `host`  | 部屋を作ります。部屋を残すため、接続したままになります。`Ctrl+C` で終了できます。                                                                               |
| `list`  | 部屋を検索し、結果を表示して終了します。                                                                                                                        |
| `join`  | 部屋に入ります。`-roomID` で入る部屋を指定できます。指定しないときは、検索して最初に見つかった部屋に入ります。接続したままになります。`Ctrl+C` で終了できます。 |

| オプション    | 使う `-mode`   | 内容                                                                                       |
| ------------- | -------------- | ------------------------------------------------------------------------------------------ |
| `-uid`        | すべて         | ユーザー ID                                                                                |
| `-profile`    | すべて         | プロファイル (`LevelMatch` / `LevelMatchExact`)                                            |
| `-userLevel`  | すべて         | `host`: 部屋の level / `list`・`join`: 検索の中心の level                                  |
| `-tag`        | すべて         | タグ。複数回指定できます。                                                                 |
| `-maxMembers` | `host`         | 部屋の最大人数                                                                             |
| `-range`      | `list`・`join` | `userLevel - range` から `userLevel + range` まで検索します                                |
| `-howMany`    | `list`・`join` | 結果の最大件数                                                                             |
| `-roomID`     | `join`         | 入る部屋の ID (`list` の結果の `RoomID`)。指定しないときは、最初に見つかった部屋に入ります |

## シナリオ 1: 部屋を作って検索 (`LevelMatch`)

**1. user-1 が level 15 の部屋を作る**

```sh
# user-1 (Terminal 1)
> ./remote_bin/cli -uid user-1 -mode host -userLevel 15
HOST profile:LevelMatch level:15 maxMembers:2 tags:[]
PUSH room ready (CmdMMWait). room:a6f15ec086d76f407f0000011fa5000000000000000000000000
HOST ok. ret0 = "a6f15ec086d76f407f0000011fa5000000000000000000000000"
hosting... press Ctrl+C to quit
```

**2. user-2 が level 13 ± 3 で検索する**

level 10 ~ 16 で検索します。level 15 の部屋が見つかります。

```sh
# user-2 (Terminal 2)
> ./remote_bin/cli -uid user-2 -mode list -userLevel 13 -range 3
LIST profile:LevelMatch level:13 range:3 tags:[] howMany:10
LIST ok. 1 room(s) found
  [0] {
    "CreatedAt": 1797321907,
    "CurrentMembers": 1,
    "HasPassword": false,
    "IsHostBlocked": false,
    "Latency": 0,
    "MaxMembers": 2,
    "Metadata": null,
    "OwnerID": "user-1",
    "RoomID": "a6f15ec086d76f407f0000011fa5000000000000000000000000"
  }
```

## シナリオ 2: level が完全一致する部屋の検索、削除 (`LevelMatchExact`)

シナリオ 1 の後に続ける場合は、user-1 を `Ctrl+C` で終了してから始めてください。

**1. user-1 が level 14 の部屋を作る**

```sh
# user-1 (Terminal 1)
./remote_bin/cli -uid user-1 -mode host -userLevel 14 -profile LevelMatchExact
```

**2. user-2 が level 14 ± 1 で検索する**

level 13、14、15 で検索します。level 14 が含まれるので、部屋が見つかります。

```sh
# user-2 (Terminal 2)
> ./remote_bin/cli -uid user-2 -mode list -userLevel 14 -range 1 -profile LevelMatchExact
LIST ok. 1 room(s) found
```

> `-range 0` で level 13 や 15 だけを検索すると、部屋は見つかりません。

**3. user-1 を終了する**

```sh
# user-1 (Terminal 1)
Ctrl+C
```

> ホストが抜けて部屋が空になると、部屋は削除され、マッチングからも消えます。

**4. user-2 がもう一度検索する**

```sh
# user-2 (Terminal 2)
> ./remote_bin/cli -uid user-2 -mode list -userLevel 14 -range 1 -profile LevelMatchExact
LIST ok. 0 room(s) found
```

## シナリオ 3: 部屋に入る、オーナーの変更を確認する (`-mode join`)

シナリオ 2 の後に続ける場合は、user-1 を `Ctrl+C` で終了してから始めてください。

**1. user-1 が level 15 の部屋を作る**

```sh
# user-1 (Terminal 1)
> ./remote_bin/cli -uid user-1 -mode host -userLevel 15
HOST ok. ret0 = "89f3d2b5a59f9f187f0000011fa5000000000000000000000000"
hosting... press Ctrl+C to quit
```

**2. user-2 が部屋を探して入る**

```sh
# user-2 (Terminal 2)
> ./remote_bin/cli -uid user-2 -mode join -userLevel 13 -range 3
LIST ok. 1 room(s) found
CLAIM room:89f3d2b5a59f9f187f0000011fa5000000000000000000000000
CLAIM ok. room:89f3d2b5a59f9f187f0000011fa5000000000000000000000000 owner:user-1 members:[user-1 user-2]
joined... press Ctrl+C to quit
PUSH member joined (CmdMMClaim). uid:user-2 profile:LevelMatch message:"user-2 joined"
```

```sh
# user-1 (Terminal 1)
PUSH member joined (CmdMMClaim). uid:user-2 profile:LevelMatch message:"user-2 joined"
```

**3. user-3 が検索する**

部屋は満員 (`-maxMembers` は 2) なので、見つかりません。

```sh
# user-3 (Terminal 3)
> ./remote_bin/cli -uid user-3 -mode list -userLevel 13 -range 3
LIST ok. 0 room(s) found
```

**4. user-2 が抜ける**

```sh
# user-2 (Terminal 2)
Ctrl+C
```

```sh
# user-1 (Terminal 1)
PUSH member left (CmdMMLeave). uid:user-2 profile:LevelMatch message:""
```

**5. user-3 がもう一度検索する**

空きができたので、部屋がまた見つかります。

```sh
# user-3 (Terminal 3)
> ./remote_bin/cli -uid user-3 -mode list -userLevel 13 -range 3
LIST ok. 1 room(s) found
```

> 検索結果への反映は、最大 10 秒ほど遅れることがあります。見つからない場合は、少し待ってからもう一度検索してください。

**6. user-2 がもう一度部屋に入る**

```sh
# user-2 (Terminal 2)
> ./remote_bin/cli -uid user-2 -mode join -userLevel 13 -range 3
CLAIM ok. room:89f3d2b5a59f9f187f0000011fa5000000000000000000000000 owner:user-1 members:[user-1 user-2]
```

**7. user-1 (ホスト) が抜ける**

```sh
# user-1 (Terminal 1)
Ctrl+C
```

```sh
# user-2 (Terminal 2)
PUSH member left (CmdMMLeave). uid:user-1 profile:LevelMatch message:""
PUSH host changed (CmdMMHostChange). new host:user-2
```

> 部屋に残ったメンバーがいるので、部屋は削除されず、user-2 が新しいホストになります。

**8. user-3 が検索する**

同じ部屋が、ホストが user-2 に変わって見つかります。

```sh
# user-3 (Terminal 3)
> ./remote_bin/cli -uid user-3 -mode list -userLevel 13 -range 3
LIST ok. 1 room(s) found
  [0] {
    "CurrentMembers": 1,
    "MaxMembers": 2,
    "OwnerID": "user-2",
    "RoomID": "89f3d2b5a59f9f187f0000011fa5000000000000000000000000"
    ...
  }
```

## シナリオ 4: 一覧から部屋を選んで入る (`-roomID`)

シナリオ 3 の後に続ける場合は、全員を `Ctrl+C` で終了してから始めてください。

**1. user-1 と user-3 が、それぞれ level 15 の部屋を作る**

```sh
# user-1 (Terminal 1)
> ./remote_bin/cli -uid user-1 -mode host -userLevel 15
HOST ok. ret0 = "95f3d4fad4744cc07f0000011fa5000000000000000000000000"
```

```sh
# user-3 (Terminal 3)
> ./remote_bin/cli -uid user-3 -mode host -userLevel 15
HOST ok. ret0 = "3cf3d4ff1334b0687f0000011fa5000000000000000000000000"
```

**2. user-2 が部屋の一覧を見る**

2 つの部屋が見つかります。

```sh
# user-2 (Terminal 2)
> ./remote_bin/cli -uid user-2 -mode list -userLevel 13 -range 3
LIST ok. 2 room(s) found
  [0] {
    "CreatedAt": 1798014850,
    "CurrentMembers": 1,
    "MaxMembers": 2,
    "OwnerID": "user-1",
    "RoomID": "95f3d4fad4744cc07f0000011fa5000000000000000000000000"
    ...
  }
  [1] {
    "CreatedAt": 1798014868,
    "CurrentMembers": 1,
    "MaxMembers": 2,
    "OwnerID": "user-3",
    "RoomID": "3cf3d4ff1334b0687f0000011fa5000000000000000000000000"
    ...
  }
```

**3. user-2 が、user-3 の部屋を選んで入る**

一覧の `RoomID` を `-roomID` に指定します。

```sh
# user-2 (Terminal 2)
> ./remote_bin/cli -uid user-2 -mode join -roomID 3cf3d4ff1334b0687f0000011fa5000000000000000000000000
CLAIM room:3cf3d4ff1334b0687f0000011fa5000000000000000000000000
CLAIM ok. room:3cf3d4ff1334b0687f0000011fa5000000000000000000000000 owner:user-3 members:[user-3 user-2]
joined... press Ctrl+C to quit
```

```sh
# user-3 (Terminal 3)
PUSH member joined (CmdMMClaim). uid:user-2 profile:LevelMatch message:"user-2 joined"
```

> 一覧では user-1 の部屋が先に並んでいますが、`-roomID` で指定した user-3 の部屋に入ります。
> `-roomID` を指定しないときは、シナリオ 3 のように一覧の最初の部屋に入ります。
