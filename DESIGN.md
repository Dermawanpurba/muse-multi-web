# DESIGN.md — Muse Multi Web

## 1. Identitas & Tujuan Proyek

- **Nama Proyek:** Muse Multi Web (`muse-multi-web`)
- **Lokasi Lokal:** `c:\xampp\htdocs\muse-multi-web`
- **Tujuan:** Private self-hosted multi-account hub, penggabung kuota (Smart Pool), monitor operasional, dan workspace reverse-proxy terisolasi untuk `https://muse.ai`. Diadaptasi dari konsep Android `gustitriprayoga/muse-multi` agar dapat dijalankan di browser mana saja dan di-deploy sebagai satu container di **Coolify**.

---

## 2. Arsitektur Tech Stack & Deployment (Coolify)

### Backend (`Go`)
- **Runtime:** Go `1.24+` / `1.27`, stdlib `net/http` + `httputil.ReverseProxy` dengan per-account cookie jar terisolasi serta dukungan SSE / WebSocket passthrough.
- **Database:** Pure-Go SQLite 3 WAL (`modernc.org/sqlite`, tanpa CGO, `PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON;`).
- **Autentikasi & Kriptografi:**
  - Single-owner login menggunakan `golang.org/x/crypto/argon2` (atau bcrypt) untuk verifikasi master password dari environment variable.
  - Enkripsi cookie `muse.ai` at-rest menggunakan `AES-256-GCM` dengan 12-byte random nonce per penulisan dan kunci `VAULT_ENCRYPTION_KEY`.

### Frontend (`React + TypeScript + Vite`)
- **Stack:** React 19 + TypeScript + Vite + Tailwind CSS + Lucide React SVG icons + `boneyard-js` (`<Skeleton>`) untuk skeleton loading.
- **Packaging:** Hasil build `dist/` di-embed langsung ke dalam binary Go via `//go:embed` sehingga produksi hanya membutuhkan satu binary tanpa server Node terpisah.

### Deployment Coolify
- **Docker Multi-Stage:**
  - Stage 1 (`node:22-alpine`): build React Vite frontend.
  - Stage 2 (`golang:alpine`): compile static binary Go + embedded frontend.
  - Stage 3 (`alpine:latest` + `ca-certificates` + `tzdata`): image akhir ringan (~25 MB).
- **Persistent Volume:** `/app/data` untuk menyimpan database SQLite WAL.
- **Healthcheck:** `GET /api/health`
- **Environment Variables:**
  - `ADMIN_USERNAME`
  - `ADMIN_PASSWORD_HASH`
  - `VAULT_ENCRYPTION_KEY`
  - `SESSION_SECRET`
  - `SYNC_INTERVAL_SECONDS` (default `300`)
  - `APP_PORT` (default `8080`)

---

## 3. Sistem Desain & Palet Warna (Neo-Bento Editorial + Obsidian Workspace)

Mengikuti standar visual `ui_ux_anti_slop.md` dan palet asli `muse-multi`:

### Light Dashboard Palette
| Token | Hex | Penggunaan |
|---|---|---|
| `--canvas-bg` | `#FAF4DF` | Latar utama dashboard (Canvas Cream) |
| `--surface-white` | `#FFFFFF` | Kartu Bento utama & tabel |
| `--surface-sand` | `#EFE7CB` | Permukaan sekunder, sub-panel, filter chip |
| `--ink` | `#1B1B1F` | Teks utama & border kontras tinggi (WCAG AAA) |
| `--text-secondary` | `#46443C` | Subtitle & deskripsi |
| `--text-muted` | `#5E5A4D` | Metadata & label kecil |
| `--teal` | `#2A7566` | Aksen primer / CTA utama / status aktif |
| `--teal-deep` | `#1F5E52` | Hover state tombol primer |
| `--teal-soft` | `#BFE3D8` | Progress track / highlight |
| `--teal-bg` | `#E6F4EF` | Badge background status sehat |

### Semantic & Account Preset Accents
| Preset / Status | Warna Utama | Tint / Bg | Ink |
|---|---|---|---|
| Yellow / Amber (Baru / Warning) | `#F6B531` | `#FFF6D4` | `#5C3D00` |
| Pink / Coral (Alert) | `#F4768B` | `#FFEDEF` | `#A3203E` |
| Lavender / Violet | `#4F49C4` | `#EEEDFF` | `#4F49C4` |
| Orange | `#F59A5B` | `#FFEBDB` | `#6E3300` |
| Sky / Cyan | `#0284C7` | `#E0F2FE` | `#0369A1` |
| Danger Red (401 Expired / Kuota >= 90%) | `#E5506A` | `#FFE4E8` | `#8F1530` |

### Dark Workspace Surface (Proxy & Live Frame)
| Token | Hex | Penggunaan |
|---|---|---|
| `--obsidian-bg` | `#060A07` | Latar workspace proxy |
| `--surface-elevated` | `#141816` | Header bar & panel kontrol |
| `--mint-primary` | `#7BF1A8` | Indikator aktif & CTA workspace |
| `--ink-on-mint` | `#06110A` | Teks di atas tombol mint |
| `--ws-text-primary` | `#F7F7F5` | Teks utama workspace |
| `--ws-text-secondary` | `#B7C0B9` | Teks sekunder workspace |
| `--ws-border` | `#27312B` | Border solid 1px (tanpa efek glassmorphism blur) |

---

## 4. Sistem Elevasi, Tipografi & Layout

### Maintenance v2 Elevation Shadow System
Setiap KPI card, Bento account card, tabel, dan kontainer grafik wajib memakai shadow tajam (blur <= 16px) agar terpisah tegas dari kanvas:
- **Default:** `box-shadow: 0 8px 16px -2px rgba(15, 23, 42, 0.28), 0 4px 6px -2px rgba(15, 23, 42, 0.18); border: 1px solid #cbd5e1;` (dark: `rgba(51, 65, 85, 0.8)`).
- **Hover:** `box-shadow: 0 12px 20px -3px rgba(15, 23, 42, 0.35), 0 6px 8px -2px rgba(15, 23, 42, 0.24);`
- **Larangan:** Tanpa gradient generik neon/AI, tanpa emoji sebagai ikon UI (hanya ikon SVG `lucide-react`).

### Tipografi
- **UI & Display:** `Fira Sans` (400, 500, 600, 700, 800) — dipilih khusus untuk kejelasan dashboard operasional (bukan `Inter`).
- **Angka, Kuota, Latensi & Kode:** `Fira Code` (400, 500, 600) dengan `font-variant-numeric: tabular-nums`.
- **Hierarki:** Display `32px/36px` (`-0.02em`) -> Section `22px/28px` -> Card Title `16px/22px` -> Body `14px/20px` -> Badge/Caption `11px–12px`.
- **Lokalisasi Indonesia:** Semua tanggal & angka diformat ke lokal Indonesia (contoh: `5 Des 2026, 11:08`, `1.250 token`, `78%`).

### Spacing, Radius & Aksesibilitas
- Grid spacing kelipatan `4/8px` (`8, 16, 24, 32px`).
- Radius kartu Bento `20px–24px`, chip/pill `9999px`, input & tombol `12px`.
- Target sentuh minimum `44x44px` (mobile) / `36x36px` (desktop), `cursor-pointer`, dan seluruh state (`hover`, `active`, `focus-visible`, `disabled`, loading skeleton `boneyard`, serta Empty State dengan ilustrasi SVG + pesan + tombol CTA).
- Menghormati `prefers-reduced-motion: reduce` (transisi normal `180–200ms ease-out`; fallback statis saat reduced motion aktif).

---

## 5. Arsitektur Informasi & Layar Utama

1. **Login Gate (`/login`)**
   - Form login single-owner (Username + Password), indikator lockout saat brute-force rate limit terpicu, kartu Neo-Bento solid di atas `#FAF4DF`, sesi disimpan lewat cookie `HttpOnly`, `SameSite=Lax`, dan `Secure` (saat HTTPS).

2. **App Shell (Desktop Sidebar + Mobile Floating Bottom Nav Dock)**
   - **Akun & Smart Pool (`/`):**
     - **Combined Quota Hero Card:** Ringkasan total sisa kuota Weekly & Additional Tokens gabungan dari semua akun aktif, jumlah akun sehat vs `401 Expired`, dan tombol CTA **"Buka Akun Terbaik"** (otomatis memilih akun aktif dengan sisa kuota terbanyak).
     - **Kontrol Filter & Sort:** Filter (`Semua`, `Aktif`, `Expired`, `Baru`), Sort (`Kuota Terbanyak`, `Terakhir Dibuka`, `Nama`), tombol **Tambah Akun**, dan **Sync Semua**.
     - **Grid Kartu Akun Bento:** Stripe warna aksen profil, nama profil + `detectedName`, `VmStatePill` (`vm_state`/`vm_name`), progress bar **Weekly Quota** (+ tanggal reset) & **Additional Tokens**, badge status (`Cookie Terenkripsi`, `Expired 401`, `Unread/Approvals`), serta aksi cepat (`Buka Workspace`, `Sync`, `Update Cookie`, `Reset Sesi`, `Hapus`).
   - **Workspace Proxy (`/workspace/:id`):**
     - Header bar Obsidian gelap berisi dropdown pengalih akun cepat, tombol **"Switch ke Akun Terbaik"**, indikator kuota aktif, tombol **Sync Kuota**, tombol **Buka Direct (`muse.ai`)** sebagai fallback jika terkena tantangan Cloudflare/Meta, serta akses ke mode **Proxy Login Opsional**.
     - Iframe `/proxy/:id/` dengan banner diagnostik informatif jika upstream `muse.ai` memblokir proxy atau meminta verifikasi ulang.
   - **Monitor & Ops (`/monitor`):**
     - Kartu **MUSE OPS:** Total VM live, jumlah akun aktif, akun expired, jadwal sinkronisasi berikutnya, dan daftar `scheduledTasks` / log sinkronisasi per akun.
     - **Telemetri Server Go & Coolify:** Penggunaan memori runtime Go & jumlah goroutine, ukuran database SQLite WAL, jumlah profil terenkripsi, hasil probe status & latensi HTTPS ke `https://muse.ai`, serta grafik aktivitas harian 7 hari.
   - **Sesi & Pengaturan (`/sessions`):**
     - Pengelolaan Vault Cookie (status enkripsi, rotasi/refresh cookie massal, tes koneksi `/api/session` per akun), pengaturan interval background sync (default 5 menit dengan jitter + auto-pause saat `401`/`429`), dan panduan singkat cara mengambil cookie dari browser.

3. **Modal Tambah / Edit Akun (Multi-Mode Import Cookie)**
   - **Tab 1 — Paste Cookie Header:** Input string `name=value; name2=value2`.
   - **Tab 2 — Paste JSON Cookie Export:** Input array JSON format EditThisCookie / Cookie-Editor.
   - **Tab 3 — Proxy Login (Opsional/Eksperimental):** Akses sesi login lewat jalur proxy terisolasi.
   - **Aksi "Uji & Simpan":** Backend mem-parse cookie, memverifikasi `GET /api/session` + `POST /` (`fetchSubscriptionAction`), lalu mengenkripsi cookie dengan AES-256-GCM sebelum disimpan ke SQLite.

---

## 6. Arsitektur Keamanan

- **Enkripsi Vault at Rest:** Semua cookie akun dienkripsi dengan `AES-256-GCM` (nonce acak 12-byte per simpan). Nilai cookie mentah **tidak pernah** dikirim kembali ke frontend API — endpoint hanya mengembalikan metadata tersamar dan jumlah cookie.
- **Autentikasi Single-Owner:** Password diverifikasi secara constant-time terhadap `ADMIN_PASSWORD_HASH` (Argon2id/bcrypt), dilindungi rate limiter per-IP, sesi `HttpOnly` bertanda tangan HMAC/cookie aman, serta proteksi CSRF (`Origin`/`Referer` + custom header check untuk endpoint mutasi).
- **Reverse Proxy Hardening:**
  - Host allowlist ketat (`muse.ai` dan `*.muse.ai`) untuk mencegah SSRF.
  - Menghapus `X-Frame-Options` dan menulis ulang `CSP frame-ancestors` hanya untuk frame workspace same-origin.
  - Menangkap dan menulis ulang `Set-Cookie` agar cookie upstream tetap tersimpan di SQLite cookie jar per akun di sisi server dan tidak pernah bocor ke cookie jar browser pengguna.
