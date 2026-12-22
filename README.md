# グラフ鬼ごっこ（仮）

グラフ理論（ノードとエッジ）をベースにしたリアルタイムオンライン対戦ゲームです。

## 技術スタックと役割分担

- **フロントエンド (`frontend/`)**:
  - **Astro + UnoCSS（静）**: トップページ（`/`）、対戦ページ枠（`/play`）、過去ラウンドのアーカイブ詳細（`/archive/[id]`）を軽量なSSR HTMLとして構築。
  - **PixiJS（動）**: ゲーム画面内のすべて（グラフの線・ノード・プレイヤー・体力ゲージ・エッジ生成ゲージ・撃破エフェクト・寿命による線の劣化表現・HUD）をCanvas内で60fps描画。
- **バックエンド (`backend/`)**:
  - **Go + chi + WebSocket**: グラフ構造・プレイヤー座標・衝突判定・背面撃破・Bot挙動・ラウンド進行をメモリ上で権威的に管理し、WebSocket（`/ws`）で双方向同期。REST API（`/api/rounds`, `/api/rounds/{id}`）も提供。
  - **PostgreSQL**: ラウンド終了時の「最終盤面（JSONB）」と「戦績ランキング」を永続化。

## ローカル起動（Docker Compose）

```bash
docker compose up --build
```

起動後、ブラウザで `http://localhost:4321` を開きます。

## Railway デプロイ

1. Railway プロジェクトに **PostgreSQL** プラグインを追加します。
2. **`backend` サービス**（Root Directory: `backend`）を作成し、環境変数を設定します：
   - `DATABASE_URL`: Railway の PostgreSQL 参照変数 `${{Postgres.DATABASE_URL}}`
   - `ALLOWED_ORIGINS`: フロントエンドの公開URL（例: `https://your-frontend.up.railway.app`）
3. **`frontend` サービス**（Root Directory: `frontend`）を作成し、環境変数を設定します：
   - `PUBLIC_API_URL`: バックエンドの公開URL（例: `https://your-backend.up.railway.app`）
   - `PUBLIC_WS_URL`: バックエンドのWebSocket URL（例: `wss://your-backend.up.railway.app/ws`）
   - `INTERNAL_API_URL`: バックエンドのURL（Private Networking URL または `PUBLIC_API_URL`）
