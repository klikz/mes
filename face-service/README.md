# MES yuz servisi (face-service)

Mobil ilova (liniya telefoni) yuz rasmini yuboradi; ushbu servis rasmini tahlil qilib:

1. **Yuzni aniqlash** — InsightFace `buffalo_l` (det_10g + w600k_r50, 512 o'lchamli embeding).
2. **Sifat tekshiruvi** — "yuz yaxshi ko'rinayotgani" logikasi:
   - bitta yuz bo'lishi (bir nechta yuz yoki yuz topilmasa — rad etiladi),
   - aniqlash ishonchi >= 0.60,
   - yuz rasm maydonining 4%–85% ini egallashi (juda kichik/juda katta ramka — rad),
   - xiraloqlik (Laplacian dispersiyasi >= 45),
   - yorqinlik (o'rtacha 40–225),
   - bosh burchaklari (|yaw|, |pitch|, |roll| <= 32 gradus).
3. **Anti-spoofing (jonlilik)** — MiniFASNetV2: bosma surat yoki ekran replikasi aniqlanadi.
   Faqat `verify` rejimida (kirish/qabul qilish) majburiy; `enroll` rejimida (admin etalon rasm
   yuklaganda) tekshiriladi, lekin rad etilmaydi.
4. **1:N solishtirish** — rasm embedingi barcha xodimlar embedinglari bilan kosinus o'xshashligi
   bo'yicha solishtiriladi; eng mos kandidat va ball qaytariladi (chegarani Go backend belgilaydi).

## O'rnatish (Ubuntu)

```bash
cd face-service
bash install.sh          # Python 3.10-3.12 tavsiya etiladi
```

`install.sh` virtual muhit yaratadi, paketlarni o'rnatadi, anti-spoofing modelini (~1.7 MB)
yuklaydi va InsightFace `buffalo_l` modelini (~300 MB) birinchi marta oldindan yuklab oladi.

## Ishga tushirish

Qo'lda:

```bash
.venv/bin/uvicorn app:app --host 127.0.0.1 --port 8090
```

systemd servisi sifatida (ishlab chiqarish):

```bash
sudo cp mes-face.service /etc/systemd/system/
# User= va WorkingDirectory= ni o'z serveringizga moslang
sudo systemctl daemon-reload
sudo systemctl enable --now mes-face
journalctl -u mes-face -f
```

## Sozlamalar (env)

| O'zgaruvchi | Standart | Tavsif |
|---|---|---|
| `FACE_HOST` / `FACE_PORT` | `127.0.0.1` / `8090` | tinglash manzili |
| `SPOOF_THRESHOLD` | `0.85` | jonlilik bali chegarasi (oshsa — qat'iyroq) |
| `FACE_MIN_DET_SCORE` | `0.60` | yuz aniqlash ishonchi |
| `FACE_MIN_BLUR` | `45.0` | xiraloqlik chegarasi |
| `FACE_MAX_HEAD_ANGLE` | `32` | gradus, bosh burchagi chegarasi |
| `FACE_MAX_UPLOAD_MB` | `10` | maksimal rasm hajmi |

## API

- `GET /health` → `{"ok": true, "recognition": true, "anti_spoof": true}`
- `POST /analyze` (multipart):
  - `file` — JPEG/PNG rasm,
  - `candidates` — ixtiyoriy JSON: `[{"id": "...", "embedding": [512 son]}]`,
  - `mode` — `verify` (standart) yoki `enroll`.
  - Javob: `{"ok", "quality": {...}, "spoof": {...}, "embedding": [...], "match": {"id", "score"}}`

Go backend buni `FACE_SERVICE_URL` orqali chaqiradi (`.env`).

## Modellar manbasi

- InsightFace buffalo_l: https://github.com/deepinsight/insightface (birinchi ishga tushirishda avtomatik yuklanadi)
- MiniFASNetV2 ONNX: https://huggingface.co/garciafido/minifasnet-v2-anti-spoofing-onnx
  (minivision-ai/Silent-Face-Anti-Spoofing modelining ONNX eksporti, Apache-2.0)