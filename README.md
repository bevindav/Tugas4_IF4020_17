# Tugas 4 IF4020

jangan lupa go mod tidy, makesure psql juga udh ada yak
```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\setup.ps1
```

powershell -ExecutionPolicy Bypass -File .\scripts\setup.ps1
isi script buat:
-role tugas4_app
-database tugas4
-.env


run server:
```powershell
go run ./cmd/server
```

Pas start server create table dan insert seed kalau idnya belum ada. Seed ada di `internal/store/seed.sql`. Server pake profil `standard` on default, bisa ubah `CKKS_PROFILE` di `.env` jadi `compact` kalau perlu


## Base URL dan format umum

Base URL lokal: `http://localhost:8080`. 
Semua endpoint pake prefix `/api/v1` dan receive/return JSON. 

Set body pas hit  `Content-Type: application/json`.

## Endpoint

### `GET /api/v1/profiles`

Ambil nama profil dan parameter CKKS yang dipakai server. 
Pilih salah satu profil, decode `parameters` dari Base64, lalu gunakan parameter yang sama untuk membuat kunci dan ciphertext di klien.

Response Example:

```json
{
  "library": "Lattigo",
  "version": "v5.0.7",
  "profiles": [
    {
      "name": "compact",
      "parameters": "<base64-parameters-compact>",
      "log_n": 14,
      "log_default_scale": 45,
      "max_slots": 8192
    },
    {
      "name": "standard",
      "parameters": "<base64-parameters-standard>",
      "log_n": 15,
      "log_default_scale": 45,
      "max_slots": 16384
    }
  ]
}
```

Dua profilenya pake `LogQ [55,45,45,45,45]`, `LogP [61]`, dan mendukung dua perkalian ct yg urut.

### `GET /api/v1/catalog`

Ambil produk serta aturan diskon yang aktif/nonaktif. `price` pake satuan harga katalog (rupiah), `rate` adalah diskon persentase dari `0` sampai `1`,`fixed_amount` adalah potongan nominal yang tetap.

Response Example:

```json
{
  "products": [
    {"product_id":"demo-12500","name":"Demo item","price":12500,"active":true},
    {"product_id":"pokemon-sv-booster","name":"Pokémon Scarlet & Violet Booster Pack","price":95000,"active":true},
    {"product_id":"pokemon-charizard-ex","name":"Charizard ex Trading Card","price":180000,"active":true}
  ],
  "discounts": [
    {"discount_id":"DEMO10-500","rate":0.1,"fixed_amount":500,"active":true},
    {"discount_id":"POTONGAN1000","rate":0,"fixed_amount":1000,"active":true}
  ]
}
```

### `POST /api/v1/users` - Activate

Buat akun. 
Klien membuat key pair, mengenkripsi saldo awal nol, lalu mengirim parameter, public key, dan relinearization key. `profile` boleh tidak dikirim, server pake nilai `CKKS_PROFILE` sebagai default. `inner_sum_keys` opsional dan hanya diperlukan untuk bonus SIMD.

```json
{
  "user_id": "user-001",
  "profile": "standard",
  "parameters": "<base64-serialized-parameters>",
  "public_key": "<base64-serialized-public-key>",
  "relinearization_key": "<base64-serialized-relinearization-key>",
  "balance_ciphertext": "<base64-encrypted-zero>",
  "inner_sum_keys": ["<base64-serialized-galois-key>"]
}
```

Response `201 Created`:

```json
{"user_id":"user-001","balance_ciphertext":"<base64-encrypted-zero>"}
```

`inner_sum_keys` boleh dihilangkan untuk transaksi biasa. Untuk batch, klien perlu menyertakan Galois keys untuk `GaloisElementsForInnerSum(1, 8)` dari profil yang dipilih.

### `GET /api/v1/users/{userID}/balance` — CheckBalance

Ambil saldo yang terenkripsi. Server tidak mendekripsinya, klien mendekripsi respons.

```json
{"user_id":"user-001","balance_ciphertext":"<base64-ciphertext>"}
```

Status kalau berhasil `200 OK`.

### `POST /api/v1/users/{userID}/topups` — Topup

Klien mengenkripsi nominal topup sebelum mengirim.

Request:

```json
{"amount_ciphertext":"<base64-encrypted-amount>"}
```

Response `200 OK` berisi saldo baru terenkripsi dengan format yang sama seperti CheckBalance.

### `POST /api/v1/users/{userID}/transactions` — Transact

Klien mengirim ID produk/diskon terbuka, ciphertext kuantitas, dan ciphertext metadata. Metadata transaksi dienkripsi di klien, meanwhile server menyimpan ciphertext metadata dan tagihan.

```json
{
  "product_id": "demo-12500",
  "discount_id": "DEMO10-500",
  "quantity_ciphertext": "<base64-encrypted-quantity>",
  "metadata_ciphertext": "<base64-encrypted-metadata-vector>"
}
```

`discount_id` boleh dihilangkan untuk tanpa diskon. Tagihan dihitung sebagai `(harga × kuantitas × (1 − rate)) − fixed_amount` memakai dua perkalian ciphertext dengan relinearization dan rescaling.

Respons `201 Created`:

```json
{
  "transaction_id": "<generated-uuid>",
  "total_ciphertext": "<base64-encrypted-total>",
  "balance_ciphertext": "<base64-encrypted-new-balance>"
}
```

Saldo dan riwayat transaksi disimpan atomik. Saldo boleh negatif, klien menampilkannya setelah dekripsi.

### `GET /api/v1/users/{userID}/transactions` — GetTransact

Mengambil seluruh riwayat akun, terbaru lebih dulu. Ciphertext di respons didekripsi di klien.

```json
{
  "user_id": "user-001",
  "transactions": [
    {
      "transaction_id": "<generated-uuid>",
      "metadata_ciphertext": "<base64-encrypted-metadata>",
      "total_ciphertext": "<base64-encrypted-total>",
      "created_at": "2026-11-27T12:00:00Z"
    }
  ]
}
```

Status sukses `200 OK`. Jika belum ada transaksi, `transactions` berupa array kosong.

### `POST /api/v1/users/{userID}/transactions/batch` — bonus SIMD

Menjalankan 1–8 item dalam satu vektor CKKS. Urutan `items` harus sama dengan urutan kuantitas dan metadata yang dipacking klien ke slot ciphertext. Klien menyiapkan kuantitas/metadata untuk 8 slot, slot yang tidak dipakai diisi nol. `inner_sum_keys` harus sudah dikirim saat aktivasi. Server menghitung tiap item secara SIMD, menjumlahkan tagihan, lalu mengurangi saldo dengan total batch.

```json
{
  "items": [
    {"product_id":"demo-12500","discount_id":"DEMO10-500"},
    {"product_id":"pokemon-sv-booster"}
  ],
  "quantities_ciphertext": "<base64-encrypted-8-slot-quantity-vector>",
  "metadata_ciphertext": "<base64-encrypted-8-slot-metadata-vector>"
}
```

Response `201 Created` pake format Transact, `total_ciphertext` berisi jumlah tagihan batch dan satu batch dicatat sebagai satu riwayat.

## Error response

Error memakai format berikut:

```json
{"error":{"code":"not_found","message":"account not found"}}
```

| Status | Kapan muncul |
|---|---|
| `400 Bad Request` | JSON/field/Base64/ciphertext/parameter tidak valid atau batch di luar 1–8 item |
| `404 Not Found` | Akun, produk, atau diskon tidak ditemukan atau tidak aktif |
| `409 Conflict` | `user_id` sudah diaktivasi |
| `500 Internal Server Error` | Gagal database atau operasi internal |

Field JSON yang tidak dikenal ditolak. 

Body dibatasi hingga 64 MiB. 

Request yang ditolak tidak mengubah saldo maupun riwayat.