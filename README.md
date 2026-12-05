# Tugas 4 IF4020 - Toko Daring dengan CKKS

Aplikasi toko daring sederhana yang semua nilai sensitifnya (saldo, nominal topup, kuantitas, tagihan, dan metadata transaksi) dienkripsi di klien memakai skema CKKS. Server menghitung tagihan dan memperbarui saldo langsung pada ciphertext tanpa pernah mendekripsi. Secret key hanya ada di klien.

Klien dan server adalah dua proses terpisah yang berkomunikasi lewat REST API (JSON). Klien menyediakan GUI web untuk kelima layanan: Activate, CheckBalance, Topup, Transact, dan GetTransact.

Dokumentasi API: https://bevindav.github.io/Tugas4_IF4020_17/ (sumber: `docs/openapi.yaml`)

## Tech stack dan dependensi

| Komponen | Versi |
|---|---|
| Bahasa | Go 1.23 atau lebih baru (diuji dengan Go 1.27.4) |
| Library CKKS | [Lattigo v5.0.7](https://github.com/tuneinsight/lattigo/tree/v5.0.7), paket `he/hefloat` ([dokumentasi](https://pkg.go.dev/github.com/tuneinsight/lattigo/v5@v5.0.7/he/hefloat)) |
| Database | PostgreSQL (diuji dengan PostgreSQL 18) |
| Driver database | [pgx v5.7.2](https://github.com/jackc/pgx) |
| GUI | HTML, CSS, dan JavaScript tanpa framework, di-embed ke binary klien |

Semua dependensi Go tercatat di `go.mod`. Jalankan `go mod download` sebelum build.

## Parameter CKKS

Parameter profil disimpan di `internal/crypto/profiles.json`, terpisah dari logika aplikasi. Ada dua profil, dan keduanya mendukung dua perkalian ciphertext beruntun tanpa bootstrapping.

| Parameter | `compact` | `standard` |
|---|---|---|
| Ring degree N | 2^14 (LogN = 14) | 2^15 (LogN = 15) |
| Jumlah slot | 8192 | 16384 |
| Modulus chain Q (bit) | 55, 45, 45, 45, 45 | 55, 45, 45, 45, 45 |
| Modulus P (bit) | 61 | 61 |
| Total log2(QP) | 296 | 296 |
| Scale default | 2^45 | 2^45 |
| Level maksimum | 4 | 4 |

Secret key memakai distribusi ternary seragam dan error memakai Gaussian diskrit dengan sigma 3.2 (default Lattigo). Dengan asumsi itu, total log2(QP) = 296 bit masih di bawah batas HomomorphicEncryption.org Security Standard untuk keamanan 128 bit (438 bit untuk N = 2^14 dan 881 bit untuk N = 2^15). Pemeriksaan bawaan Lattigo di `hefloat.NewParametersFromLiteral` tetap aktif: ukuran parameter, modulus prima yang cocok untuk NTT, dan distribusi secret serta error. Lattigo tidak menghitung tingkat keamanan secara otomatis, jadi kepatuhan 128 bit di atas dicek manual terhadap tabel standar tersebut.

Profil default server dipilih dengan variabel `CKKS_PROFILE`. Klien memilih profil per akun saat aktivasi, dan server memverifikasi bahwa parameter yang dikirim sama persis dengan profil tersebut.

Rumus tagihan: `t = (p x q x (1 - d)) - k`. Server mengenkripsi harga `p`, faktor `(1 - d)`, dan potongan `k` dengan public key pengguna, lalu menghitung `(Enc(p) x Enc(q))` dan `x Enc(1 - d)`. Setiap perkalian diikuti relinearization dan rescaling. Harga dan faktor dienkode dengan scale yang sama dengan modulus yang dibuang saat rescale, sehingga hasilnya kembali tepat ke scale 2^45 dan bisa dikurangkan dari saldo tanpa penyesuaian scale.

## Struktur repo

```
cmd/server        server REST API
cmd/client        klien lokal + GUI web
cmd/bench         benchmark evaluasi server, end-to-end, dan SIMD
cmd/clientbench   benchmark keygen, kripto klien, dan ukuran artefak
internal/api      handler dan tipe JSON REST API
internal/crypto   parameter, validasi, dan evaluasi homomorfik (server)
internal/client   keygen, enkripsi, dekripsi, penyimpanan kunci (klien)
internal/store    skema, data awal, dan akses PostgreSQL
web               file GUI
tests             skrip uji U01-U10, akurasi, SIMD, dan hasilnya
scripts           skrip setup database (Windows, macOS, Linux)
```

## Menjalankan aplikasi

### 1. Database

Siapkan database PostgreSQL kosong, lalu buat file `.env` di root repo:

```
DATABASE_URL=postgres://user:password@127.0.0.1:5432/tugas4?sslmode=disable
CKKS_PROFILE=standard
```

Di Windows, `scripts/setup.ps1` bisa membuat role, database, dan `.env` sekaligus:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\setup.ps1
```

Di macOS dan Linux, `scripts/setup.sh` melakukan hal yang sama:

```
bash scripts/setup.sh
```

Skrip menanyakan host, port, user admin, dan password admin PostgreSQL. Password admin boleh dikosongkan jika server tidak memintanya. Setiap kali dijalankan, skrip membuat password baru untuk role `tugas4_app` dan menimpa `.env`.

Saat start, server membuat tabel dari `internal/store/schema.sql` dan mengisi katalog serta aturan diskon dari `internal/store/seed.sql` jika belum ada.

### 2. Server

```
go run ./cmd/server
```

| Variabel | Default | Keterangan |
|---|---|---|
| `SERVER_ADDRESS` | `:8080` | alamat listen server |
| `DATABASE_URL` | (wajib) | koneksi PostgreSQL |
| `CKKS_PROFILE` | `standard` | profil default jika request aktivasi tidak menyebut profil |

### 3. Klien dan GUI

```
go run ./cmd/client
```

Buka `http://127.0.0.1:3000` di browser.

| Variabel | Default | Keterangan |
|---|---|---|
| `CLIENT_ADDRESS` | `127.0.0.1:3000` | alamat GUI |
| `SERVER_URL` | `http://localhost:8080` | alamat server |
| `KEYS_DIR` | `./keys` | folder penyimpanan kunci lokal |

## Cara pakai GUI

| Tab | Fungsi |
|---|---|
| Aktivasi | Isi `user_id` dan pilih profil. Klien membuat sk, pk, dan relin key, mengenkripsi saldo awal 0, lalu mengirim pk, relin key, parameter, dan Enc(0) ke server. |
| Saldo | Mengambil ciphertext saldo dari server lalu mendekripsinya. |
| Topup | Nominal dienkripsi di klien sebelum dikirim. |
| Belanja | Pilih produk, kuantitas, dan diskon. Kuantitas dan metadata `[product_id, qty, discount_id]` dienkripsi di klien. Tagihan dan saldo baru didekripsi dari respons server. Saldo negatif ditandai. |
| Riwayat | Menampilkan semua transaksi. Metadata didekripsi lalu ID produk dan diskon dipulihkan dari nilai aproksimasi. |
| Batch SIMD | Menghitung 1 sampai 8 tagihan sekaligus dalam satu ciphertext (bonus). |
| Kunci | Ekspor dan impor akun dalam bentuk zip, serta dekripsi silang (membuka saldo akun lain dengan sk akun aktif untuk membuktikan isolasi kunci). |

Setiap hasil menampilkan potongan Base64 ciphertext yang dikirim dan diterima, berdampingan dengan nilai hasil dekripsi. Ciphertext lengkap bisa dibuka dengan tombol Lihat penuh atau disalin dengan tombol Salin.

## Kunci dan format file

Kunci tiap akun disimpan di `KEYS_DIR/<user_id>/`:

| File | Isi | Dikirim ke server |
|---|---|---|
| `params.bin` | parameter CKKS (biner Lattigo) | ya |
| `public.key` | public key (biner Lattigo) | ya |
| `relin.key` | relinearization key (biner Lattigo) | ya |
| `secret.key` | secret key (biner Lattigo) | tidak pernah |
| `account.json` | `user_id`, profil, URL server, versi library, waktu dibuat | tidak |
| `idmap.json` | pemetaan ID produk dan diskon (string) ke bilangan bulat | tidak |

Tab Kunci mengekspor keenam file ini sebagai `<user_id>-keys.zip`. Impor zip yang sama setelah restart klien atau di mesin lain untuk memakai akun lama tanpa keygen ulang. Saat impor, klien memastikan parameternya sama dengan profil di server.

File biner memakai format serialisasi Lattigo v5.0.7 sehingga perlu versi library yang sama untuk memuatnya. Di dalam JSON, semua objek biner dikirim sebagai Base64 standar (RFC 4648). Di database disimpan sebagai `BYTEA`.

ID produk dan diskon dipetakan ke bilangan bulat mulai dari 1 (diskon kosong = 0) dan disimpan di `idmap.json`. Saat memulihkan ID dari hasil dekripsi, nilai dibulatkan ke bilangan bulat terdekat dan hanya diterima jika selisihnya paling besar 0.1.

Folder `keys/` ada di `.gitignore`. Jangan commit kunci pribadi.

## Kontrak REST API

Versi lengkap dengan tipe data dan contoh pemakaian ada di [dokumentasi API](https://bevindav.github.io/Tugas4_IF4020_17/).

Base URL lokal: `http://localhost:8080`. Semua endpoint memakai prefix `/api/v1`, menerima dan mengembalikan JSON (`Content-Type: application/json`). Field JSON yang tidak dikenal ditolak dan ukuran body dibatasi 64 MiB.

| Layanan | Method dan path | Sukses |
|---|---|---|
| Daftar profil | `GET /api/v1/profiles` | 200 |
| Katalog | `GET /api/v1/catalog` | 200 |
| Activate | `POST /api/v1/users` | 201 |
| CheckBalance | `GET /api/v1/users/{userID}/balance` | 200 |
| Topup | `POST /api/v1/users/{userID}/topups` | 200 |
| Transact | `POST /api/v1/users/{userID}/transactions` | 201 |
| GetTransact | `GET /api/v1/users/{userID}/transactions` | 200 |
| Batch SIMD (bonus) | `POST /api/v1/users/{userID}/quotes/batch` | 200 |

### `GET /api/v1/profiles`

Mengembalikan profil CKKS beserta parameternya (Base64). Klien memakai parameter ini untuk keygen.

```json
{
  "library": "Lattigo",
  "version": "v5.0.7",
  "profiles": [
    {"name": "compact", "parameters": "<base64>", "log_n": 14, "log_default_scale": 45, "max_slots": 8192},
    {"name": "standard", "parameters": "<base64>", "log_n": 15, "log_default_scale": 45, "max_slots": 16384}
  ]
}
```

### `GET /api/v1/catalog`

Produk dan aturan diskon. `price` dalam rupiah, `rate` adalah diskon persen dari 0 sampai 1, dan `fixed_amount` adalah potongan tetap.

```json
{
  "products": [{"product_id": "demo-12500", "name": "Demo item", "price": 12500, "active": true}],
  "discounts": [{"discount_id": "DEMO10-500", "rate": 0.1, "fixed_amount": 500, "active": true}]
}
```

### `POST /api/v1/users` - Activate

`profile` boleh dikosongkan, server lalu memakai `CKKS_PROFILE`.

```json
{
  "user_id": "user-001",
  "profile": "standard",
  "parameters": "<base64 parameter>",
  "public_key": "<base64 public key>",
  "relinearization_key": "<base64 relin key>",
  "balance_ciphertext": "<base64 Enc(0)>"
}
```

Respons `201 Created`:

```json
{"user_id": "user-001", "balance_ciphertext": "<base64 Enc(0)>"}
```

### `GET /api/v1/users/{userID}/balance` - CheckBalance

```json
{"user_id": "user-001", "balance_ciphertext": "<base64>"}
```

### `POST /api/v1/users/{userID}/topups` - Topup

Request:

```json
{"amount_ciphertext": "<base64 Enc(nominal)>"}
```

Respons `200 OK` berformat sama dengan CheckBalance dan berisi saldo baru.

### `POST /api/v1/users/{userID}/transactions` - Transact

`discount_id` boleh dihilangkan untuk transaksi tanpa diskon. Metadata adalah vektor terenkripsi `[product_id, qty, discount_id]` dalam bentuk bilangan bulat.

```json
{
  "product_id": "demo-12500",
  "discount_id": "DEMO10-500",
  "quantity_ciphertext": "<base64 Enc(q)>",
  "metadata_ciphertext": "<base64 Enc([product, q, discount])>"
}
```

Respons `201 Created`:

```json
{
  "transaction_id": "<uuid>",
  "total_ciphertext": "<base64 Enc(tagihan)>",
  "balance_ciphertext": "<base64 Enc(saldo baru)>"
}
```

Update saldo dan penambahan riwayat dilakukan dalam satu transaksi database. Server tidak memeriksa kecukupan saldo, sehingga saldo boleh negatif dan baru terlihat setelah klien mendekripsi.

### `GET /api/v1/users/{userID}/transactions` - GetTransact

Riwayat terbaru lebih dulu. Jika belum ada transaksi, `transactions` berupa array kosong.

```json
{
  "user_id": "user-001",
  "transactions": [
    {
      "transaction_id": "<uuid>",
      "metadata_ciphertext": "<base64>",
      "total_ciphertext": "<base64>",
      "created_at": "2026-11-27T12:00:00Z"
    }
  ]
}
```

### `POST /api/v1/users/{userID}/quotes/batch` - Batch SIMD (bonus)

Menghitung 1 sampai 8 tagihan dalam satu ciphertext tanpa mengubah saldo maupun riwayat. Klien mengemas kuantitas ke 8 slot sesuai urutan `items`, dan slot yang tidak dipakai diisi 0. Slot ke-i hasil berisi tagihan item ke-i, sedangkan slot sisanya bernilai mendekati 0. Batch lebih dari 8 item ditolak dengan 400.

```json
{
  "items": [
    {"product_id": "demo-12500", "discount_id": "DEMO10-500"},
    {"product_id": "coffee-250g", "discount_id": "HEMAT10"}
  ],
  "quantities_ciphertext": "<base64 Enc([q1, q2, 0, 0, 0, 0, 0, 0])>"
}
```

Respons `200 OK`:

```json
{"total_ciphertext": "<base64 Enc([t1, t2, 0, ...])>", "count": 2}
```

### Error

```json
{"error": {"code": "not_found", "message": "account not found"}}
```

| Status | Kapan |
|---|---|
| `400 Bad Request` | JSON, tipe field, Base64, ciphertext, kunci, atau parameter tidak valid; batch di luar 1 sampai 8 item |
| `404 Not Found` | akun belum aktif, atau produk dan diskon tidak ditemukan atau tidak aktif |
| `409 Conflict` | `user_id` sudah diaktivasi |
| `500 Internal Server Error` | kegagalan database atau operasi internal |

Request yang ditolak tidak mengubah saldo maupun riwayat.

## Pengujian

Semua hasil ada di `tests/results/`. Toleransi galat ditetapkan sebelum pengujian: nilai uang `abs(hasil - acuan) <= 0.05`, dan pemulihan ID atau kuantitas `abs(hasil - round(hasil)) <= 0.1`. Acuan dihitung dengan `math/big.Rat` (pecahan eksak).

### Uji fungsional U01-U10, akurasi, dan SIMD

Tes menjalankan router server asli terhadap PostgreSQL dan memakai kode kripto klien asli. Pakai database terpisah karena tes meninggalkan akun uji.

```
TEST_DATABASE_URL="postgres://user:password@127.0.0.1:5432/tugas4_test?sslmode=disable" TEST_PROFILE=compact go test ./tests/ -count=1 -v
TEST_DATABASE_URL="postgres://user:password@127.0.0.1:5432/tugas4_test?sslmode=disable" TEST_PROFILE=standard go test ./tests/ -count=1 -v
```

Hasil per profil ditulis ke `tests/results/<profil>/`:

| File | Isi |
|---|---|
| `summary.md` | ringkasan semua skenario, lingkungan uji, dan toleransi |
| `U01.json` sampai `U10.json` | masukan, langkah, contoh request dan respons (ciphertext dipotong), ekspektasi, hasil aktual, nilai dekripsi sebelum pembulatan, galat |
| `AKURASI.json`, `accuracy.csv` | 5 rangkaian x 4 operasi (1 topup, 1 transaksi tanpa diskon, 2 transaksi dengan diskon), galat absolut dan relatif di setiap perubahan saldo |
| `SIMD.json` | batch 2 dan 8 tagihan dengan diskon berbeda per slot, slot padding, dan batch 9 item |

Unit test (tanpa database):

```
go test ./internal/...
```

### Benchmark

Benchmark memakai 5 pemanasan dan 30 pengukuran per metrik, timer monotonik, dan P95 nearest-rank (posisi ceil(0.95 x n) pada data terurut).

```
go run ./cmd/clientbench -out tests/results/clientbench.csv
go run ./cmd/bench -server http://localhost:8080 -out tests/results/bench
```

`cmd/bench` membutuhkan server yang sedang berjalan untuk metrik end-to-end. Tanpa flag `-server`, hanya evaluasi server yang diukur.

| File | Isi |
|---|---|
| `clientbench.csv` | keygen, enkripsi dan dekripsi di klien, ukuran parameter, kunci, dan ciphertext |
| `bench.csv` | data mentah evaluasi server (Add, Sub, Mult, relin, rescale, Topup, Transact), end-to-end Topup dan Transact, serta SIMD vs satu per satu |
| `bench.md` | ringkasan median, P95, ukuran (biner dan Base64), dan lingkungan uji |
