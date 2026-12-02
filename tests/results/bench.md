# Hasil benchmark server, end-to-end, dan SIMD

- Waktu: 2026-12-02T23:27:09+07:00
- Mesin: darwin/amd64, 8 CPU
- Runtime: go1.27.4
- Library: Lattigo v5.0.7
- Pengukuran: 5 pemanasan + 30 run, timer monotonik (time.Since), P95 nearest-rank
- End-to-end: server http://127.0.0.1:18080 (HTTP + PostgreSQL)

## Waktu

| Profil | Metrik | Median (ms) | P95 (ms) |
|---|---|---|---|
| compact | server_add | 0.837 | 1.160 |
| compact | server_sub | 0.295 | 0.369 |
| compact | server_mul | 1.482 | 9.836 |
| compact | server_relin | 19.380 | 20.924 |
| compact | server_rescale | 3.043 | 3.505 |
| compact | server_topup | 2.975 | 4.801 |
| compact | server_transact | 104.893 | 157.307 |
| compact | server_simd_batch_2 | 93.223 | 129.628 |
| compact | server_single_x2 | 179.904 | 187.145 |
| compact | server_simd_batch_8 | 88.850 | 90.871 |
| compact | server_single_x8 | 755.892 | 916.293 |
| compact | e2e_topup | 139.795 | 146.806 |
| compact | e2e_transact | 337.664 | 450.592 |
| compact | e2e_simd_batch_2 | 199.654 | 294.748 |
| compact | e2e_single_x2 | 424.754 | 525.000 |
| compact | e2e_simd_batch_8 | 215.735 | 267.349 |
| compact | e2e_single_x8 | 1681.592 | 1849.283 |
| standard | server_add | 1.108 | 3.246 |
| standard | server_sub | 0.723 | 1.581 |
| standard | server_mul | 2.587 | 4.337 |
| standard | server_relin | 46.347 | 60.550 |
| standard | server_rescale | 9.657 | 18.394 |
| standard | server_topup | 5.947 | 8.782 |
| standard | server_transact | 213.241 | 228.468 |
| standard | server_simd_batch_2 | 231.764 | 320.428 |
| standard | server_single_x2 | 422.223 | 465.758 |
| standard | server_simd_batch_8 | 213.624 | 228.565 |
| standard | server_single_x8 | 1667.278 | 1916.405 |
| standard | e2e_topup | 307.433 | 339.623 |
| standard | e2e_transact | 731.403 | 813.555 |
| standard | e2e_simd_batch_2 | 407.981 | 442.879 |
| standard | e2e_single_x2 | 823.246 | 1107.609 |
| standard | e2e_simd_batch_8 | 411.911 | 440.960 |
| standard | e2e_single_x8 | 3262.919 | 3479.678 |

## Ukuran

| Profil | Artefak | Byte | KiB | Base64 (byte) | Base64 (KiB) |
|---|---|---|---|---|---|
| compact | ct_quantity | 1311083 | 1280.4 | 1748112 | 1707.1 |
| compact | ct_metadata | 1311083 | 1280.4 | 1748112 | 1707.1 |
| compact | ct_balance_fresh | 1311083 | 1280.4 | 1748112 | 1707.1 |
| compact | ct_balance_after_tx | 786763 | 768.3 | 1049020 | 1024.4 |
| compact | ct_total | 786763 | 768.3 | 1049020 | 1024.4 |
| compact | ct_simd_total | 786763 | 768.3 | 1049020 | 1024.4 |
| compact | simd_batch_2_request_response | 2097846 | 2048.7 | 2797128 | 2731.6 |
| compact | single_x2_request_response | 4195692 | 4097.4 | 5594256 | 5463.1 |
| compact | simd_batch_8_request_response | 2097846 | 2048.7 | 2797128 | 2731.6 |
| compact | single_x8_request_response | 16782768 | 16389.4 | 22377024 | 21852.6 |
| standard | ct_quantity | 2621803 | 2560.4 | 3495740 | 3413.8 |
| standard | ct_metadata | 2621803 | 2560.4 | 3495740 | 3413.8 |
| standard | ct_balance_fresh | 2621803 | 2560.4 | 3495740 | 3413.8 |
| standard | ct_balance_after_tx | 1573195 | 1536.3 | 2097596 | 2048.4 |
| standard | ct_total | 1573195 | 1536.3 | 2097596 | 2048.4 |
| standard | ct_simd_total | 1573195 | 1536.3 | 2097596 | 2048.4 |
| standard | simd_batch_2_request_response | 4194998 | 4096.7 | 5593332 | 5462.2 |
| standard | single_x2_request_response | 8389996 | 8193.4 | 11186664 | 10924.5 |
| standard | simd_batch_8_request_response | 4194998 | 4096.7 | 5593332 | 5462.2 |
| standard | single_x8_request_response | 33559984 | 32773.4 | 44746648 | 43697.9 |
