# DESIGN.md — Muse Multi Web (v3: iPhone 13 + 9Router Gateway + Chat & Agent Studio)

## 1. Identitas & Tujuan Proyek

- **Nama Proyek:** Muse Multi Web (`muse-multi-web`)
- **Lokasi Lokal:** `c:\xampp\htdocs\muse-multi-web`
- **Tujuan:** Private self-hosted multi-account hub untuk `https://muse.ai` dengan:
  1. **Isolated Multi-Profile Chromium + noVNC (`Workspace`):** Login normal tanpa copy-paste cookie, termasuk toggle **Desktop / iPhone 13 (`390×844`)** via CDP Emulation.
  2. **9Router-Compatible AI Gateway (`/v1/*`):** Endpoint OpenAI (`/v1/models`, `/v1/chat/completions`) dan Anthropic (`/v1/messages`) dengan API key `muse_sk_...`, strategi Smart Quota / Round-Robin / Fill-First, dan **Auto-Failover** otomatis antar akun Muse.
  3. **Chat & Agent Studio (`/api/chat/*`):** Prompting langsung & Agent Multi-Step (`Rencana → Eksekusi → Sintesis`) langsung dari web app maupun iPhone 13 dengan SSE streaming.

---

## 2. Arsitektur Tech Stack & Deployment (Coolify)

- **Backend (`Go 1.26`):** `net/http`, `gorilla/websocket` (CDP + VNC WS), pure-Go SQLite WAL (`modernc.org/sqlite`), Argon2id owner auth, SHA-256 hashed Router API Keys (`muse_sk_...`), constant-time verification.
- **Browser Engine:** `Chromium` + `Xvfb` + `x11vnc` + `openbox` + `noVNC` + CDP (`Runtime.evaluate` / `Emulation.setDeviceMetricsOverride`).
- **Frontend (`React 19 + Vite + Tailwind + Lucide + Boneyard`):** Mobile-first & iPhone 13 ready (`viewport-fit=cover`, `100dvh`, `env(safe-area-inset-*)`, input `16px` anti-zoom iOS Safari, 5-tab mobile bottom dock).
- **Persistent Volume:** `/app/data` (SQLite WAL + `/app/data/profiles/<id>`).

---

## 3. Sistem Desain & Palet Warna (Neo-Bento Editorial + Obsidian Workspace)

- **Light Dashboard Canvas:** `#FAF4DF` (Canvas Cream), `#FFFFFF` (Surface White), `#EFE7CB` (Surface Sand), `#1B1B1F` (Ink), `#2A7566` (Teal primer).
- **Dark Obsidian Workspace:** `#060A07`, `#141816`, `#7BF1A8` (Mint primary), `#27312B` (border solid 1px).
- **Maintenance v2 Elevation Shadow System:** `box-shadow: 0 8px 16px -2px rgba(15, 23, 42, 0.28), 0 4px 6px -2px rgba(15, 23, 42, 0.18); border: 1px solid #cbd5e1;`.
- **Tipografi:** `Fira Sans` + `Fira Code` (`tabular-nums`), format lokal Indonesia.
