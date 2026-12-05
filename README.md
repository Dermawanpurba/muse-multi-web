# Muse Multi Web (`muse-multi-web` v2 — Remote Isolated Chromium)

Web app self-hosted pribadi (Go + SQLite WAL + Chromium/noVNC + React 19 Vite) untuk menjalankan banyak akun `https://muse.ai` secara terisolasi di Coolify dengan **login normal satu kali per akun (tanpa copy-paste cookie)**, sinkronisasi kuota otomatis via CDP, dan Smart Pool gabungan.

Diadaptasi dari konsep Android [gustitriprayoga/muse-multi](https://github.com/gustitriprayoga/muse-multi).

---

## Fitur Utama v2

1. **Login 1-Klik Tanpa Copy Cookie:** Setiap profil akun memiliki direktori Chromium terpisah di `/app/data/profiles/<id>`. Cukup klik **Tambah Akun → Buat & Login di Workspace** lalu login normal di browser live noVNC.
2. **Smart Pool Gabungan:** Mengakumulasi sisa kuota Weekly & Additional Tokens dari seluruh akun aktif dan merekomendasikan akun terbaik secara otomatis (**Buka Akun Terbaik**).
3. **Auto-Sync Kuota & Ops via CDP (`USAGE_OBSERVER_JS`):** Menyuntikkan script observer langsung ke halaman `muse.ai` asli untuk membaca kuota mingguan, Additional Tokens, `detectedName`, status VM (`/api/session`), approvals, scheduled tasks, dan pesan masuk.
4. **Hemat RAM VPS (Auto-Sleep + Headless Bergantian):** Hanya 1 browser interaktif yang menyala saat kamu memakai Workspace, otomatis tidur saat idle (`idle_sleep_minutes` default 30 menit) atau lewat tombol **Tidurkan**, dan sinkronisasi latar belakang menjalankan Chromium headless satu per satu lalu langsung menutupnya kembali.
5. **Quick-Bar Workspace:** Tombol pintas **Chats**, **Search**, **Settings**, dan **Sync Kuota** di header Obsidian workspace.

---

## Persyaratan VPS & Cara Deploy ke Coolify

- **Rekomendasi VPS:** RAM minimal **2 GB** (ideal 4 GB) karena menjalankan Chromium + Xvfb saat Workspace aktif.
- **Build Pack:** **`Dockerfile`** (branch `main`).
- **Port & Healthcheck:**
  - **Ports Exposes:** `8080` (**Ports Mappings** dikosongkan)
  - **Healthcheck Path:** `/api/health`
- **Persistent Storage (Wajib):**
  - Mount Volume ke `/app/data` (menyimpan database SQLite WAL dan seluruh profil Chromium `/app/data/profiles/`).
- **Environment Variables di Coolify:**
  - `APP_ENV=production`
  - `APP_PORT=8080`
  - `DATA_DIR=/app/data`
  - `COOKIE_SECURE=true` *(set `false` hanya jika masih akses via `http://` tanpa SSL)*
  - `ADMIN_USERNAME=admin`
  - `ADMIN_PASSWORD_HASH=<hasil dari -hash-password-b64>`
  - `VAULT_ENCRYPTION_KEY=<64 karakter hex acak>`
  - `SESSION_SECRET=<64 karakter hex acak>`
  - `SYNC_INTERVAL_SECONDS=300`

### Membuat Hash Password Base64 (Aman untuk Coolify)

```bash
go run ./cmd/server -hash-password-b64 "PasswordKuatKamu"
```
