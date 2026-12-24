-- name: KunciNomorSBBK :exec
-- Menyerialkan pembuatan SBBK agar nomor urut tidak ganda; kunci dilepas saat transaksi selesai.
SELECT pg_advisory_xact_lock(740201);

-- name: NomorSBBKBerikut :one
SELECT (coalesce(max(urut), 0) + 1)::int AS urut FROM sbbk WHERE tahun = @tahun;

-- name: SimpanSBBK :exec
INSERT INTO sbbk (nomor, tahun, urut, asal, tujuan, dibuat_at, oleh, item)
VALUES (@nomor, @tahun, @urut, @asal, @tujuan, @dibuat_at, @oleh, @item);

-- name: SBBKSejak :many
SELECT nomor, asal, tujuan, dibuat_at, oleh, item FROM sbbk WHERE dibuat_at >= @sejak ORDER BY dibuat_at DESC, id DESC;

-- name: SBBKByNomor :one
SELECT nomor, asal, tujuan, dibuat_at, oleh, item FROM sbbk WHERE nomor = @nomor;

-- name: SimpanPengajuanLPLPO :execrows
-- Mengajukan atau memperbarui pengajuan LPLPO Puskesmas selama statusnya masih DIAJUKAN.
-- Jika sudah DISETUJUI, 0 baris berubah agar tidak menimpa persetujuan GFK.
INSERT INTO lplpo_pengajuan (facility_id, bulan, status, item, catatan_unit, diajukan_oleh, diajukan_at)
VALUES (@facility_id, @bulan, 'DIAJUKAN', @item, @catatan_unit, @diajukan_oleh, @diajukan_at)
ON CONFLICT (facility_id, bulan) DO UPDATE
   SET item = EXCLUDED.item,
       catatan_unit = EXCLUDED.catatan_unit,
       diajukan_oleh = EXCLUDED.diajukan_oleh,
       diajukan_at = EXCLUDED.diajukan_at
 WHERE lplpo_pengajuan.status = 'DIAJUKAN';

-- name: SetujuiPengajuanLPLPO :execrows
-- Persetujuan LPLPO oleh GFK; hanya berlaku untuk pengajuan berstatus DIAJUKAN.
UPDATE lplpo_pengajuan
   SET status = 'DISETUJUI',
       item = @item,
       catatan_gfk = @catatan_gfk,
       disetujui_oleh = @disetujui_oleh,
       disetujui_at = @disetujui_at
 WHERE facility_id = @facility_id AND bulan = @bulan AND status = 'DIAJUKAN';

-- name: PengajuanLPLPOSejak :many
SELECT facility_id, bulan, status, item, catatan_unit, catatan_gfk, diajukan_oleh, diajukan_at, disetujui_oleh, disetujui_at
  FROM lplpo_pengajuan
 WHERE diajukan_at >= @sejak
 ORDER BY diajukan_at DESC, id DESC;

-- name: KunciNomorSBBKKoreksi :exec
-- Menyerialkan pembuatan SBBK koreksi agar nomor urut tidak ganda; kunci dilepas saat transaksi selesai.
SELECT pg_advisory_xact_lock(740203);

-- name: NomorSBBKKoreksiBerikut :one
SELECT (coalesce(max(urut), 0) + 1)::int AS urut FROM sbbk_koreksi WHERE tahun = @tahun;

-- name: SimpanSBBKKoreksi :exec
INSERT INTO sbbk_koreksi (nomor, tahun, urut, sbbk_nomor, asal, tujuan, alasan, dibuat_at, oleh, item)
VALUES (@nomor, @tahun, @urut, @sbbk_nomor, @asal, @tujuan, @alasan, @dibuat_at, @oleh, @item);

-- name: SBBKKoreksiSejak :many
SELECT nomor, sbbk_nomor, asal, tujuan, alasan, dibuat_at, oleh, item
  FROM sbbk_koreksi
 WHERE dibuat_at >= @sejak
 ORDER BY dibuat_at DESC, id DESC;

-- name: SBBKKoreksiBySBBK :one
SELECT nomor, sbbk_nomor, asal, tujuan, alasan, dibuat_at, oleh, item
  FROM sbbk_koreksi
 WHERE sbbk_nomor = @sbbk_nomor;
