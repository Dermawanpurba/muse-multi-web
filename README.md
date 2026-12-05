# Muse Multi Web (`muse-multi-web`)

Web app self-hosted pribadi (Go + SQLite WAL + React 19 Vite) untuk menggabungkan kuota, memantau VM/sesi, dan mengakses workspace `https://muse.ai` lintas banyak akun secara terisolasi dalam satu container siap **Coolify**.

Diadaptasi dari konsep Android [gustitriprayoga/muse-multi](https://github.com/gustitriprayoga/muse-multi).

---

## Fitur Utama

1. **Smart Pool Gabungan:** Mengakumulasi sisa kuota Weekly & Additional Tokens dari seluruh akun aktif dan merekomendasikan akun terbaik secara otomatis (**Buka Akun Terbaik**).
2. **Multi-Mode Session Vault:** Import sesi akun via **Cookie Header**, **JSON Export** (Cookie-Editor/EditThisCookie), atau mode **Proxy Login** opsional. Semua cookie dienkripsi `AES-256-GCM` di SQLite dan nilai mentahnya tidak pernah dikirim balik ke browser.
3. **Isolated Reverse Proxy Workspace:** Membuka `muse.ai` per profil dengan cookie jar server terpisah (`/proxy/{accountId}/`) lengkap dengan tombol fallback **Buka Direct muse.ai** jika proteksi Cloudflare/Meta muncul.
4. **Monitor & Ops:** Ringkasan `MUSE OPS`, status VM & sesi `401`, probe latensi HTTPS `https://muse.ai`, grafik aktivitas 7 hari, dan riwayat log sinkronisasi.
5. **Single-Owner Security:** Login pemilik dilindungi Argon2id, brute-force rate limit (5x/15 menit), cookie `HttpOnly`, proteksi CSRF, dan validasi host allowlist `muse.ai` anti-SSRF.

---

## Cara Deploy ke Coolify

1. **Buat Resource Baru → Dockerfile atau Docker Compose** dari repositori proyek ini.
2. **Port & Healthcheck:**
   - **Ports Exposes:** `8080` (Coolify merutekan traffic melalui jaringan internal Docker ke `expose: "8080"`, tanpa bentrok port host `8080`).
   - **Healthcheck Path:** `/api/health`
3. **Persistent Storage (Wajib):**
   - Mount Volume ke container path: `/app/data` (menyimpan database `muse-multi.db` SQLite WAL).
4. **Environment Variables di Coolify:**
   - `APP_ENV=production`
   - `APP_PORT=8080`
   - `DATA_DIR=/app/data`
   - `COOKIE_SECURE=true` (gunakan `true` di balik domain HTTPS Coolify)
   - `ADMIN_USERNAME=admin`
   - `ADMIN_PASSWORD_HASH=<hasil dari -hash-password-b64>` *(sangat disarankan memakai format Base64 agar simbol `$` pada `$argon2id$...` tidak di-interpolate oleh Docker Compose; atau centang **"Is Literal?"** di Coolify)*
   - `VAULT_ENCRYPTION_KEY=<64 karakter hex acak>`
   - `SESSION_SECRET=<64 karakter hex acak>`
   - `SYNC_INTERVAL_SECONDS=300`

### Membuat Hash Password & Secret Key

Di lokal atau terminal server:

```bash
# Generate Argon2id hash terbungkus Base64 (aman untuk Coolify / Docker Compose)
go run ./cmd/server -hash-password-b64 "PasswordKuatKamu"

# Generate 64-char hex random untuk VAULT_ENCRYPTION_KEY & SESSION_SECRET (Linux/macOS)
openssl rand -hex 32
```

---

## Pengembangan Lokal

```bash
# 1. Build frontend ke internal/web/dist
cd frontend
npm install
npm run build
cd ..

# 2. Siapkan .env dari .env.example (set COOKIE_SECURE=false untuk http://127.0.0.1:8080)
# 3. Jalankan backend Go
go run ./cmd/server
```

Atau jalankan test Go:

```bash
go vet ./...
go test -v ./...
```
