# Hasil pengujian (profil standard)

- Waktu: 2026-12-02T23:29:33+07:00
- Runtime: go1.27.4 darwin/amd64, 8 CPU
- Library: Lattigo v5.0.7
- Toleransi: uang: abs(hasil - acuan) <= 0.05; ID/kuantitas: abs(hasil - round(hasil)) <= 0.1

| ID | Skenario | Ekspektasi | Hasil | Detail |
|---|---|---|---|---|
| AKURASI | 5 rangkaian berurutan x 4 operasi (1 topup, 1 transaksi tanpa diskon, 2 transaksi dengan diskon) = 20 perubahan saldo pada satu akun | Setiap perubahan saldo dan tagihan berada dalam toleransi terhadap acuan big.Rat | PASS | [AKURASI.json](AKURASI.json) |
| U01 | Aktivasi dengan Enc(0), lalu CheckBalance | Dekripsi saldo mendekati 0 dalam toleransi | PASS | [U01.json](U01.json) |
| U02 | Restart klien dan server, impor kunci dan parameter lama | Saldo dan riwayat tetap terdekripsi tanpa keygen baru | PASS | [U02.json](U02.json) |
| U03 | Dua akun dengan kunci berbeda | Transaksi terpisah; kunci akun 2 tidak memulihkan nilai akun 1 | PASS | [U03.json](U03.json) |
| U04 | Topup berulang (bulat dan desimal) | Saldo mendekati penjumlahan acuan di setiap langkah | PASS | [U04.json](U04.json) |
| U05 | Diskon persen, potongan tetap, dan kombinasi; cek tagihan, saldo, dan GetTransact | Tagihan, saldo, dan riwayat sesuai acuan | PASS | [U05.json](U05.json) |
| U06 | Tagihan lebih besar dari saldo | Server tetap mengurangi, klien mendeteksi saldo negatif | PASS | [U06.json](U06.json) |
| U07 | Perkalian ct x ct beruntun melewati kapasitas level tanpa bootstrapping | Level dan scale tercatat tiap tahap; tahap melewati kapasitas ditolak library atau galat > toleransi | PASS | [U07.json](U07.json) |
| U08 | JSON/tipe salah, Base64 invalid, biner gagal load, ciphertext termodifikasi yang masih valid | Input tidak valid menghasilkan 400 tanpa mengubah data; ciphertext termodifikasi yang formatnya valid diterima karena CKKS tidak mengautentikasi ciphertext | PASS | [U08.json](U08.json) |
| U09 | Relinearization key dari pasangan kunci lain | Library menolak atau hasil dekripsi salah (bisa tanpa error) | PASS | [U09.json](U09.json) |
| U10 | CheckBalance/Topup/Transact/GetTransact untuk akun belum aktif | 404 Not Found (sesuai dokumentasi API) | PASS | [U10.json](U10.json) |
| SIMD | Bonus SIMD: 2 dan 8 tagihan dengan diskon berbeda per slot dalam satu ciphertext (8 slot, sisa slot diisi 0), lalu batch 9 item | Slot ke-i berisi tagihan item ke-i sesuai acuan, slot padding mendekati 0, batch melebihi 8 item ditolak 400 | PASS | [SIMD.json](SIMD.json) |
