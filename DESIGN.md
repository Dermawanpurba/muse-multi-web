# DESIGN.md — Muse Multi Web (v2 Remote Isolated Chromium)

## 1. Identitas & Tujuan Proyek

- **Nama Proyek:** Muse Multi Web (`muse-multi-web`)
- **Lokasi Lokal:** `c:\xampp\htdocs\muse-multi-web`
- **Tujuan:** Private self-hosted multi-account hub, penggabung kuota (Smart Pool), monitor operasional, dan workspace browser Chromium terisolasi untuk `https://muse.ai`. Mengadopsi mekanisme profil terisolasi dari `gustitriprayoga/muse-multi` (Android) ke container **Coolify** sehingga pengguna cukup **login normal satu kali per akun** (tanpa copy-paste cookie) dan kuota mingguan, status VM, approvals, serta pesan masuk otomatis tersinkron.

---

## 2. Arsitektur Tech Stack & Deployment (Coolify)

### Backend (`Go`) + Remote Browser Engine (`Chromium + Xvfb + x11vnc + noVNC + CDP`)
- **Runtime:** Go `1.26`, `net/http` + `github.com/gorilla/websocket` untuk bridge CDP dan VNC WebSocket.
- **Isolasi Profil:** Setiap akun memiliki direktori profil Chromium terpisah di `/app/data/profiles/<account_id>`.
- **Workspace Interaktif (noVNC):** Satu sesi Chromium interaktif aktif dirender ke virtual display `Xvfb` + `openbox` + `x11vnc` (`127.0.0.1:5900`) dan di-stream ke `WorkspacePage` via `/vnc-static/vnc.html` melalui WebSocket proxy terautentikasi `GET /api/workspace/vnc`. Dilengkapi fitur **Auto-Sleep Idle** dan tombol **Tidurkan Browser** untuk menghemat RAM VPS.
- **Sinkronisasi Kuota & Ops via CDP:** DevTools Protocol (`127.0.0.1:9222` / `9223`) menyuntikkan `USAGE_OBSERVER_JS` (`Page.addScriptToEvaluateOnNewDocument` + `Runtime.addBinding("MuseWebBridge")`) untuk menangkap `fetchSubscriptionAction`, `/api/session`, identitas akun (`detectedName`), `pendingApprovalsCount`, `scheduledTasks`, dan pesan masuk secara native dari browser asli.
- **Database:** Pure-Go SQLite 3 WAL (`modernc.org/sqlite`, `busy_timeout=5000`).
- **Keamanan:** Single-owner Argon2id login, AES-256-GCM cookie vault opsional, CSRF protection, dan path traversal validation pada `ProfileDir`.

### Frontend (`React 19 + TypeScript + Vite`)
- **Stack:** React 19 + TypeScript + Vite + Tailwind CSS + Lucide React SVG icons + `boneyard-js` (`<Skeleton>`), ter-embed ke binary Go via `//go:embed`.

### Deployment Coolify
- **Docker Multi-Stage:**
  - Stage 1 (`node:22-alpine`): build React Vite frontend.
  - Stage 2 (`golang:1.26-alpine`): compile static binary Go.
  - Stage 3 (`debian:bookworm-slim`): memasang `chromium`, `xvfb`, `x11vnc`, `openbox`, `novnc`, `curl`, `gosu`, `ca-certificates`, `tzdata`.
- **Rekomendasi RAM VPS:** ≥ 2–4 GB (`shm_size: 512m`), 1 Persistent Volume di `/app/data` (menyimpan SQLite + folder `/app/data/profiles`).

---

## 3. Sistem Desain & Palet Warna (Neo-Bento Editorial + Obsidian Workspace)

Mengikuti standar visual `ui_ux_anti_slop.md` dan palet asli `muse-multi`:
- **Light Dashboard Canvas:** `#FAF4DF` (Canvas Cream), `#FFFFFF` (Surface White), `#EFE7CB` (Surface Sand), `#1B1B1F` (Ink), `#2A7566` (Teal primer), plus aksen Yellow/Pink/Lavender/Orange/Sky/Danger.
- **Dark Obsidian Workspace:** `#060A07` (Obsidian), `#141816` (Elevated bar), `#7BF1A8` (Mint primary), `#27312B` (Solid border 1px).
- **Maintenance v2 Elevation Shadow System:** `box-shadow: 0 8px 16px -2px rgba(15, 23, 42, 0.28), 0 4px 6px -2px rgba(15, 23, 42, 0.18); border: 1px solid #cbd5e1;` (tanpa glassmorphism blur, tanpa AI neon gradient, ikon SVG `lucide-react` saja).
- **Tipografi:** `Fira Sans` (UI & display) + `Fira Code` (`tabular-nums` untuk angka kuota, ukuran profil, dan latensi). Format tanggal & angka lokal Indonesia.

---

## 4. Alur Utama Pengguna (1-Click Login, Zero Copy-Cookie)

1. **Tambah Akun (`AccountModal`):** Isi nama profil + pilih aksen → klik **"Buat & Login di Workspace"**.
2. **Workspace Live (`WorkspacePage`):** Chromium dengan profil terisolasi langsung terbuka di dalam iframe noVNC → pengguna login normal ke `https://muse.ai` (Google / Meta / email). Sesi tersimpan permanen di `/app/data/profiles/<id>`.
3. **Auto Quota & Ops Sync:** Skrip observer di dalam Chromium langsung mengirim kuota mingguan, Additional Tokens, status VM, dan nama akun ke SQLite. Smart Pool merekomendasikan akun sisa kuota terbanyak.
4. **Quick-Bar & Hemat RAM:** Tombol pintas **Chats**, **Search**, **Settings**, **Sync Kuota** bekerja langsung lewat CDP, dan tombol **Tidurkan Browser** / auto-sleep menghentikan Chromium saat tidak dipakai agar RAM VPS tetap lega.
