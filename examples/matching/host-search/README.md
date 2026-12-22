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
- ほかのユーザーは、条件に合う部屋の一覧を受け取り、その中から部屋を選びます。
- ホストが抜けて部屋が空になると、部屋はマッチングから削除されます。

### Ticket との違い

ほかのマッチングのサンプル (`simple`、`custom-criteria`、`team`、`secure-matching`) は **Ticket** を使っています。

|                  | Host/Search                                | Ticket                                         |
| ---------------- | ------------------------------------------ | ---------------------------------------------- |
| マッチのしかた   | ユーザーが一覧から部屋を選ぶ               | 条件に合うユーザー同士を自動でマッチさせる     |
| 向いている使い方 | ロビーやルーム一覧から入る部屋を選ぶゲーム | ランクマッチなど、すぐに対戦相手を決めるゲーム |

## プロファイルとプロパティ

どちらも `map[string]int` で書きますが、数字の意味が違います。

|              | 意味                     | 例                                         | 書く場所                                             |
| ------------ | ------------------------ | ------------------------------------------ | ---------------------------------------------------- |
| プロファイル | 検索のルール (刻み幅)    | `{"level": 10}` = level を 10 刻みに分ける | HTTP サーバー (`matching.Define`)                    |
| プロパティ   | 部屋や検索条件の実際の値 | `{"level": 15}` = この部屋は level 15      | UDP サーバー (`HostMatchmaking` / `ListMatchmaking`) |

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

| `-mode` | 動き                                                                              |
| ------- | --------------------------------------------------------------------------------- |
| `host`  | 部屋を作ります。部屋を残すため、接続したままになります。`Ctrl+C` で終了できます。 |
| `list`  | 部屋を検索し、結果を表示して終了します。                                          |

| オプション    | 使う `-mode` | 内容                                                        |
| ------------- | ------------ | ----------------------------------------------------------- |
| `-uid`        | 両方         | ユーザー ID                                                 |
| `-profile`    | 両方         | プロファイル (`LevelMatch` / `LevelMatchExact`)             |
| `-userLevel`  | 両方         | `host`: 部屋の level / `list`: 検索の中心の level           |
| `-tag`        | 両方         | タグ。複数回指定できます。                                  |
| `-maxMembers` | `host`       | 部屋の最大人数                                              |
| `-range`      | `list`       | `userLevel - range` から `userLevel + range` まで検索します |
| `-howMany`    | `list`       | 結果の最大件数                                              |

## シナリオ 1: 部屋を作って検索 (`LevelMatch`)

**1. user-1 が level 15 の部屋を作る**

```sh
# user-1 (Terminal 1)
> ./remote_bin/cli -uid user-1 -mode host -userLevel 15
HOST profile:LevelMatch level:15 maxMembers:2 tags:[]
UDP onPush ver:1 cmd:200 payload:"a6f15ec086d76f407f0000011fa5000000000000000000000000"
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
