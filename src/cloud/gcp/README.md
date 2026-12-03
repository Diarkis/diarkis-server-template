# Diarkis in GCP

## Overview

GKE で Diarkis を動作させるためのインフラの構築手順及び、Kubernetes manifest を格納しております。

## インフラ構築手順

この手順書においては以下のアーキテクチャ図のような Diarkis クラスタを構築します。

![DiarkisArchitecture](./img/diagram.svg)

下記の手順でインフラの構築手順を述べていきます。

0. 事前準備
1. firewall の作成
2. API の有効化と Artifact Registry の作成
3. GKE クラスタの作成
4. GKE クラスタへの接続
5. Diarkis CLI を使ってイメージをビルド
6. GKE クラスタへのマニフェスト反映
7. Diarkis 起動確認

## インフラ構築手順 0 - 事前準備

### 必要なツール

| ツール                     | 用途                            | 確認コマンド                       |
| -------------------------- | ------------------------------- | ---------------------------------- |
| Google Cloud CLI（gcloud） | GCP の操作                      | `gcloud version`                   |
| kubectl                    | Kubernetes の操作               | `kubectl version --client`         |
| gke-gcloud-auth-plugin     | kubectl から GKE への認証       | `gke-gcloud-auth-plugin --version` |
| Docker                     | コンテナイメージのビルドと push | `docker buildx version`            |

#### 1. gcloud と Docker をインストールする

以下の 2 つは、それぞれの公式サイトからダウンロードしてインストールしてください。

- Google Cloud CLI（gcloud）: [インストール手順](https://cloud.google.com/sdk/docs/install)
- Docker: [Docker Desktop](https://docs.docker.com/desktop/)

#### 2. Google アカウントでログインする

gcloud に、GCP で使用する Google アカウントでログインします。ブラウザが開くので、画面に従ってログインしてください。

```
gcloud auth login
```

#### 3. kubectl と gke-gcloud-auth-plugin を追加する

この 2 つは gcloud のコマンドでインストールします。

```
gcloud components install kubectl gke-gcloud-auth-plugin
```

Homebrew で gcloud をインストールした場合など、環境によっては `gcloud components install` が使えないことがあります。その場合は [公式のコンポーネント管理の説明](https://cloud.google.com/sdk/docs/components) に従ってインストールしてください。kubectl は `brew install kubectl` でもインストールできます。

gke-gcloud-auth-plugin は、手順 2 でログインしたアカウントを使って kubectl を GKE に認証するためのものです。個別の設定は不要で、手順 4 の `get-credentials` 実行時に自動で使われます。

#### 4. インストールを確認する

すべてのコマンドでバージョンが表示されれば OK です。

```
gcloud version
```

```
kubectl version --client
```

```
gke-gcloud-auth-plugin --version
```

```
docker buildx version
```

### 変数の設定

以降の手順では、以下の変数を使用します。
一番上の `PROJECT_ID` のみ、ご自身のプロジェクト ID に置き換えてください。それ以外はデフォルト値のままで構いません。
新しいターミナルを開いた場合は、再度入力してください。

```
export PROJECT_ID=YOUR_AWESOME_PROJECT_ID
export CLUSTER_NAME=diarkis
export TARGET_ZONE_OR_REGION=asia-northeast1-a
export REGION=asia-northeast1
```

> `REGION`を`asia-northeast1` 以外に変更する場合は、手順 5 で使用するプロジェクトの `Makefile` の `GCP_REGION` と、`k8s/gcp/base/kustomization.yaml` のイメージ名（`asia-northeast1-docker.pkg.dev/...`）も同じリージョンに変更してください。

```
gcloud config set project $PROJECT_ID
```

## インフラ構築手順 1 - firewall の作成

Diarkis は、外部と通信する際、

```
TCP: 7000-8000
UDP: 7000-8000
```

のポートレンジを使用しますので、この範囲のアクセスを GCP firewall によって許可する必要があります。

```
gcloud compute firewall-rules create diarkis-ingress-allow --project $PROJECT_ID --direction INGRESS --priority 1000 --network default --action ALLOW --rules tcp:7000-8000,udp:7000-8000 --source-ranges 0.0.0.0/0 --target-tags diarkis
```

このルールは、ネットワークタグ `diarkis` が付いたノードにのみ適用されます。

## インフラ構築手順 2 - API の有効化と Artifact Registry の作成

Artifact Registry を Diarkis のコンテナイメージを配置する場所として利用するために、有効化と Docker の設定を行います。 また CloudDNS は kubernetes クラスターで使用するので、有効化します。

```
gcloud services enable compute.googleapis.com container.googleapis.com artifactregistry.googleapis.com dns.googleapis.com --project $PROJECT_ID
```

Docker から Artifact Registry へ push できるように認証を設定します。

```
gcloud auth configure-docker $REGION-docker.pkg.dev --quiet
```

`diarkis` という名前の Docker リポジトリを作成します。

```
gcloud artifacts repositories create diarkis --repository-format docker --location $REGION --project $PROJECT_ID
```

## インフラ構築手順 3 - GKE クラスタの作成

Diarkis は Node の network を直接使用するため、Autopilot ではなく Standard クラスタを作成します。

### クラスタと Public ノードプールの作成

クラスタを作成します。このとき一緒に作られるノードプール（`default-pool`）を、UDP / TCP の Pod を配置する Public ノードプールとして使います。
クライアントが直接接続できるよう、ノードに外部 IP を持たせ、手順 1 の firewall を適用するためのネットワークタグ `diarkis` を付けます。

```
gcloud container clusters create $CLUSTER_NAME \
  --project $PROJECT_ID --location $TARGET_ZONE_OR_REGION \
  --release-channel regular \
  --machine-type e2-standard-4 --disk-type pd-balanced --disk-size 100 \
  --num-nodes 1 --enable-autoscaling --min-nodes 0 --max-nodes 3 \
  --tags diarkis \
  --enable-ip-alias --enable-dataplane-v2 \
  --addons HttpLoadBalancing,HorizontalPodAutoscaling,NodeLocalDNS \
  --cluster-dns clouddns --cluster-dns-scope cluster \
  --enable-managed-prometheus
```

### Private ノードプールの追加

作成したクラスタに、HTTP / MARS の Pod を配置する Private ノードプール（`diarkis-private`）を追加します。
HTTP へのアクセスは Ingress 経由で行います。

```
gcloud container node-pools create diarkis-private \
  --project $PROJECT_ID --cluster $CLUSTER_NAME --location $TARGET_ZONE_OR_REGION \
  --machine-type e2-standard-4 --disk-type pd-balanced --disk-size 100 \
  --num-nodes 1 --enable-autoscaling --min-nodes 0 --max-nodes 3 \
  --enable-private-nodes
```

### 主な設定

上記のコマンドでは、主に以下の設定を行っています。

- 4 vCPU のマシンと SSD のブートディスクを使用
- クラスタオートスケーラーを有効化
- Public ノードプールにはネットワークタグ `diarkis` を付与し、Private ノードプールは外部 IP なし
- VPC ネイティブ、Dataplane V2、Cloud DNS を使用
- HTTP ロードバランシング、HPA、NodeLocal DNSCache、Managed Service for Prometheus を有効化

> `--addons` に指定しなかったアドオンは無効になります。アドオンを追加・変更する場合も、HPA は必ず含めてください。

各オプションの詳細は、公式ドキュメントを参照してください。

- [gcloud container clusters create](https://cloud.google.com/sdk/gcloud/reference/container/clusters/create)
- [gcloud container node-pools create](https://cloud.google.com/sdk/gcloud/reference/container/node-pools/create)

### マシンタイプについて

`k8s/gcp/overlays/dev0` のマニフェストでは、HTTP / UDP / TCP の各 Pod が CPU を 1 コア要求しています。
e2-medium などの共有コアのマシンでは、Pod に割り当て可能な CPU が 1 コア未満になるため、Pod が Pending のままになります。
そのため、4 vCPU 以上のマシンタイプを推奨します。一般的な使用法では、Diarkis は 4 コアマシンで 1GB ほどまでのメモリ消費で動作します。

小さい VM（e2-medium など）で動かしたい場合は、以下のファイルの `requests` の `cpu` を `"100m"` などに下げて試してみてください。該当箇所には `# EDIT HERE` のコメントを付けています。

- `k8s/gcp/overlays/dev0/http/deploy.yaml`
- `k8s/gcp/overlays/dev0/udp/deploy.yaml`
- `k8s/gcp/overlays/dev0/tcp/deploy.yaml`

## インフラ構築手順 4 - GKE クラスタへの接続

kubectl に認証を通します。

```
gcloud container clusters get-credentials $CLUSTER_NAME --project $PROJECT_ID --location $TARGET_ZONE_OR_REGION
```

ノードプールが正しく作成されているか確認します。`PRIVATE-NODE` が `false` のノード（Public）と `true` のノード（Private）の両方が表示されれば OK です。

```
kubectl get nodes -L cloud.google.com/private-node
```

## インフラ構築手順 5 - Diarkis CLI を使ってイメージをビルド

> 以降の手順は、テンプレートから生成したプロジェクトのディレクトリで実行します。
> プロジェクトの生成（`make init`）にはビルドトークンが必要です。生成方法はテンプレートリポジトリの README を参照してください。

Makefile とマニフェストに GCP のプロジェクト ID を設定します。

```
make setup-gcp
```

`Enter Your GCP ProjectID:` と表示されたら、手順 0 で設定したプロジェクト ID を入力してください。

> このスクリプトは `__GCP_PROJECT_ID__` を入力値に置き換えるため、2 回目以降の実行では値を変更できません。誤った値を入力した場合は、`Makefile` と `k8s/gcp/base/kustomization.yaml` を直接修正してください。

```
make build-container-gcp
make push-container-gcp
```

Kubernetes のノードは、ノードの CPU アーキテクチャに合ったイメージを使います。
arm64 のバイナリは ARMv8.2 以降の CPU で動作します。

push されたイメージは以下で確認できます。http / udp / tcp / mars が表示されれば OK です。

```
gcloud artifacts docker images list $REGION-docker.pkg.dev/$PROJECT_ID/diarkis
```

## インフラ構築手順 6 - GKE クラスタへのマニフェスト反映

kubectl を使用し、GKE クラスタにマニフェストの反映をします。

```
kubectl apply -k k8s/gcp/overlays/dev0
```

Pod の起動を確認します。mars、http、udp、tcp のすべての Pod が `1/1 Running` になれば OK です。ノードの追加待ちで、数分かかることがあります。

```
kubectl get pods -n dev0 -o wide
```

## インフラ構築手順 7 - Diarkis 起動確認

作成したクラスタの稼働を確認するために、Diarkis の認証エンドポイントに HTTP リクエストを送信し、動作の確認をします。
テンプレートのマニフェストでは、http へ同一 VPC 内のサーバーからアクセスすることを想定しているので、`kubectl port-forward` を使ってアクセスを行います。

```
kubectl port-forward -n dev0 svc/http 7000:http
```

別のターミナルで、以下を実行します。

```
curl localhost:7000/endpoint/type/UDP/user/111
```

```
curl localhost:7000/endpoint/type/TCP/user/111
```

下記のような結果がレスポンスされれば正常に起動が完了しております。
(下記の例では xxx 等で伏せ字をしております)

```
{"encryptionIV":"xxxxxxxxxx","encryptionKey":"xxxxxxxxxx","encryptionMacKey":"xxxxxxxxxx","encryptionSuite":0,"serverHost":"xx.xx.xx.xx.bc.googleusercontent.com","serverPort":7100,"serverType":"UDP","sid":"xxxxxxxxxx"}
```

## 付録: Web コンソールで作成する場合

Web コンソールの画面は頻繁に変更されるため、この手順書では画面の操作手順は記載していません。
コンソールで作成する場合は、手順 3 のコマンドと同じ設定になるよう、以下の内容を設定してください。

### 必要な設定

コンソールの初期値から変更が必要な項目は、以下のとおりです。

- クラスタ
  - 作成モード: User-managed node pool
  - 場所: zone, asia-northeast1-a
- Public ノードプール
  - オートスケーラー: 有効
  - マシンタイプ: 用途に合わせて選択してください（初期値の e2-medium では Pod が起動しません。手順 3 のマシンタイプについて を参照）
  - ネットワークタグ: `diarkis`
- Private ノードプール
  - プライベートノード: 有効
  - クラスタオートスケーラー: 有効
  - マシンタイプ: 用途に合わせて選択してください（初期値の e2-medium では Pod が起動しません。手順 3 の マシンタイプについて を参照）
- クラスタのネットワーク設定
  - DNS プロバイダ: Cloud DNS（スコープ: クラスタ）

### 作成後の確認

作成したクラスタが必要な設定になっているかは、コマンドで確認できます。

ノードプールの設定を確認します。

```
gcloud container node-pools list --project $PROJECT_ID --cluster $CLUSTER_NAME --location $TARGET_ZONE_OR_REGION --format="table(name,config.machineType:label=MACHINE_TYPE,config.tags:label=TAGS,networkConfig.enablePrivateNodes:label=PRIVATE_NODES,autoscaling.enabled:label=AUTOSCALING)"
```

以下のようになっていれば OK です。

| ノードプール | TAGS          | PRIVATE_NODES      | AUTOSCALING |
| ------------ | ------------- | ------------------ | ----------- |
| Public       | `['diarkis']` | 空欄または `False` | `True`      |
| Private      | 空欄          | `True`             | `True`      |

クラスタ全体の設定を確認します。

```
gcloud container clusters describe $CLUSTER_NAME --project $PROJECT_ID --location $TARGET_ZONE_OR_REGION
```

出力の中で、以下の値になっていれば OK です

| 項目                           | 確認する値                                                                        |
| ------------------------------ | --------------------------------------------------------------------------------- |
| VPC ネイティブ                 | `ipAllocationPolicy.useIpAliases: true`                                           |
| Dataplane V2                   | `networkConfig.datapathProvider: ADVANCED_DATAPATH`                               |
| Cloud DNS                      | `networkConfig.dnsConfig.clusterDns: CLOUD_DNS`、`clusterDnsScope: CLUSTER_SCOPE` |
| NodeLocal DNSCache             | `addonsConfig.dnsCacheConfig.enabled: true`                                       |
| HTTP ロードバランシング        | `addonsConfig.httpLoadBalancing` に `disabled: true` がないこと                   |
| HPA                            | `addonsConfig.horizontalPodAutoscaling` に `disabled: true` がないこと            |
| Managed Service for Prometheus | `monitoringConfig.managedPrometheusConfig.enabled: true`                          |
