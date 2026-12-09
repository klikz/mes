# MES: server o'rnatish va ishlatish qo'llanmasi

Windows 11 server kompyuteri uchun. Barcha buyruqlar **administrator** sifatida ishga tushiriladi.

## 1. Tayyorlov (bir marta)

1. **PostgreSQL 17** o'rnatilgan, `mes` bazasi va foydalanuvchisi yaratilgan bo'lishi kerak. PostgreSQL xizmati avtomatik ishga tushadi.
2. **Printerlar** serverda Windows printeri sifatida o'rnatilgan (Ethernet/TCP-IP port). Gainscha GS-3405T PLUS uchun drayver nomi ro'yxatda ko'rinishi kerak.
3. Server **IP manzili o'zgarmas** bo'lishi shart (statik yoki DHCP rezerv): Android ilova IP bilan ulanadi.
4. Release yig'ish (dasturchi kompyuterida): 

   ```powershell
   powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1
   ```

   `release\` papkasi paydo bo'ladi: `server.exe`, `web\dist`, `fonts`, `.env.example`, skriptlar, shu qo'llanma.

## 2. O'rnatish

1. `release\` papkasini serverga ko'chiring, masalan `C:\MES\`.
2. `.env.example` ni `.env` ga nusxalab to'ldiring (pastda sozlamalar jadvali). `JWT_SECRET` kamida 16 belgi, tasodifiy bo'lsin.
3. Server kompyuterini sozlang (firewall, uyqu, Windows Update, vaqt sinxronizatsiyasi):

   ```powershell
   cd C:\MES
   powershell -ExecutionPolicy Bypass -File setup-server.ps1 -Port 8080 -BackupDir D:\mes-backups
   ```

4. Xizmatni o'rnatish va ishga tushirish:

   ```powershell
   .\server.exe install
   .\server.exe start
   .\server.exe status
   ```

   Xizmat avtomatik (kechiktirilgan) ishga tushadi, **PostgreSQL xizmatiga bog'lanadi**, qulasa 5/10/30 soniyadan keyin o'zi qayta ishga tushadi. Baza hali tayyor bo'lmasa, 3 daqiqagacha kutib qayta uriniladi.

   > **Printerlar haqida:** xizmat standart holatda `LocalSystem` akkaunti bilan ishlaydi: u faqat **butun kompyuter uchun** o'rnatilgan printerlarni ko'radi. Printer faqat bitta foydalanuvchi uchun o'rnatilgan bo'lsa, xizmatni shu foydalanuvchi bilan o'rnating: `.\server.exe install -user .\Admin -pass <parol>` (parolni buyruq tarixida qoldirmaslik uchun keyin `services.msc` orqali ham o'zgartirsa bo'ladi).

5. Tekshirish: brauzerda `http://<server-ip>:8080` — kirish sahifasi chiqadi; `http://<server-ip>:8080/api/health` — `{"ok":true,"db":true}`.
6. Superadmin login/paroli `.env` dagi `SUPERADMIN_LOGIN` / `SUPERADMIN_PASSWORD`. Parol o'zgartirilsa, serverni qayta ishga tushirganda yangilanadi.

Dastlabki sozlash tartibi (web'da): **Liniyalar → Smenalar → To'xtalish sabablari → Modellar → Label shablonlari → Printerlar** (liniya bilan bog'lash, "Test chop etish") **→ Foydalanuvchilar → Reja**.

## 2a. TV (jonli panel) ulash

1. Web'da **Jonli panel → TV kalitlari** (huquq: `dashboard` — Boshqarish) → har televizor uchun nom bilan kalit yarating.
2. Chiqqan havolani (`http://<server-ip>:8080/tv?key=...`) **faqat shu paytda** nusxalab, TV brauzerida bir marta oching. Kalit brauzerda saqlanadi va havoladan olib tashlanadi; keyin TV login so'ramasdan, o'zi qayta ulanib ishlayveradi (qayta yuklash va server qayta yoqilganda ham).
3. Kalit faqat jonli panelni ko'rsatadi (boshqa hech narsaga kirmaydi), bazada faqat hash saqlanadi. Yo'qolsa yoki o'g'irlansa — shu sahifadan bekor qiling va yangisini yarating; bekor qilingan TV "TV kaliti yaroqsiz" xabarini ko'rsatadi.

## 2c. Nosozlik va yechim

1. **Ma'lumotnomalar → To'xtalish sabablari**da sababni tahrirlab, **"Nosozlik va yechim kiritiladi"** belgisini qo'ying (boshlang'ich holatda "Uskuna" toifasidagi sabablarda yoqilgan).
2. Operator bunday sabab bilan to'xtatganda nosozlik turini ro'yxatdan tanlaydi yoki yangisini yozadi. Davom ettirishda esa nosozlik qanday bartaraf etilganini yozishi shart; oldin shu nosozlik uchun yozilgan yechimlar tavsiya sifatida chiqadi.
3. **Ma'lumotnomalar → Nosozliklar**da ro'yxat, ishlatilish soni va yechimlar ko'rinadi; nomini o'zgartirish yoki operator ro'yxatidan yashirish mumkin. Hisobotlarda to'xtalishlar jadvaliga "Nosozlik" va "Bartaraf etilgan yechim" ustunlari qo'shilgan.

## 2b. Telegram ogohlantirishlari

Telegram sahifasida chat uchun **"Tizim ogohlantirishlari"** turini belgilang (masalan, IT mas'ul guruhiga). Quyidagilar haqida xabar keladi:

| Ogohlantirish | Qachon |
|---|---|
| Disk to'layapti | Server, zaxira yoki ikkinchi nusxa diskida bo'sh joy < 10% (jiddiy: < 5%) |
| Zaxira nusxa | Birorta ham olinmagan / oxirgisi 2 oralig'idan eski / olishda xato |
| Printer xatolari | Bitta printerda 15 daqiqada 3 va undan ko'p xato (oxirgi xato matni bilan) |
| Qotgan labellar | 3 daqiqadan beri "chop etilmoqda" holatida |

Ogohlantirish 2 ketma-ket tekshiruvda (≈2 daqiqa) tasdiqlangach yuboriladi (bir martalik titrashlarda emas), bartaraf bo'lmasa har 24 soatda eslatiladi, bartaraf bo'lsa "✅ Tiklandi" xabari keladi. Bir xil ogohlantirishlar **Tizim holati** sahifasida ham ko'rinadi.

## 3. `.env` sozlamalari

| Kalit | Ma'nosi | Standart |
|---|---|---|
| `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` | PostgreSQL | localhost, 5432, mes |
| `JWT_SECRET` | Token imzosi (≥16 belgi) | — |
| `SUPERADMIN_LOGIN`, `SUPERADMIN_PASSWORD` | Superadmin | — |
| `MOBILE_SETTINGS_PASSWORD` | Telefonda liniya tanlash paroli | — |
| `TELEGRAM_BOT_TOKEN` | Telegram bot (bo'sh = o'chiq) | — |
| `PORT` | HTTP port | 8080 |
| `TZ` | Vaqt zonasi | Asia/Tashkent |
| `DASHBOARD_REFRESH_SECONDS` | Jonli panel davriy yangilanishi | 5 |
| `PRINT_BATCH_MAX` | Bir martalik chop etish chegarasi | 50 |
| `ORG_NAME` | Tashkilot nomi | Premier |
| `DB_MAX_CONNS` | Baza ulanishlari (PostgreSQL `max_connections`=100 dan kam) | 40 |
| `LOG_DIR` | Log papkasi (aylantiriladi: 20 MB, 10 fayl, 30 kun) | logs |
| `BACKUP_DIR` | Zaxira nusxalar papkasi | backups |
| `BACKUP_COPY_DIR` | **Ikkinchi nusxa**: boshqa disk yoki tarmoq papkasi | bo'sh (ogohlantirish beradi) |
| `BACKUP_INTERVAL_HOURS` | Nusxa olish oralig'i | 6 |
| `BACKUP_KEEP_DAYS` | Saqlash muddati (kamida 3 ta nusxa doim qoladi) | 14 |
| `PG_DUMP_PATH` | `pg_dump` joylashgan papka (topilmasa) | avtomatik |

`.env` o'zgartirilgach: `.\server.exe stop; .\server.exe start`.

## 4. Zaxira nusxa va tiklash

- Server har **6 soatda** `pg_dump` bilan nusxa oladi (`mes_YYYYMMDD_HHMM.dump`), `pg_restore --list` bilan to'liqligini tekshiradi, **ikkinchi joyga nusxalaydi** va eskilarini o'chiradi. Birinchi nusxa serverni ishga tushirgandan 2 daqiqa keyin olinadi.
- **UPS yo'q**, shuning uchun `BACKUP_COPY_DIR` ni **boshqa disk yoki boshqa kompyuter** (tarmoq papkasi) ga ko'rsating: bitta diskdagi nusxa disk buzilganda yordam bermaydi.
- Web'da **Tizim holati** sahifasi (faqat superadmin): oxirgi nusxa, fayllar ro'yxati, "Hozir nusxa olish".
- **Nusxani tekshirish** (mavjud bazaga tegmaydi; alohida bazaga tiklab, sonlarni ko'rsatadi va o'chiradi). Buni **haftada bir marta** bajaring:

  ```powershell
  .\restore.ps1 -File backups\mes_20261027_1200.dump
  ```

- **Haqiqiy tiklash** (joriy bazani almashtiradi; eskisi `mes_old_<vaqt>` nomida qoladi):

  ```powershell
  .\restore.ps1 -File D:\mes-backups\mes_20261027_1200.dump -Replace
  ```

  Tiklangandan keyin server qayta ishga tushganda o'chiq turgan vaqt hisobotda "tizim ishlamagan" bo'lib belgilanadi.

## 5. Yangilash

Yangi `release\` papkasini serverga ko'chirib:

```powershell
.\update.ps1 -Target C:\MES
```

Xizmatni to'xtatadi, eski `server.exe/web/fonts` ni `old\<vaqt>\` ga saqlaydi, yangisini qo'yadi, ishga tushiradi va health tekshiradi. `.env`, `uploads`, `backups`, `logs` tegilmaydi; baza migratsiyalari avtomatik qo'llanadi. Yangilashdan oldin **qo'lda zaxira nusxa oling** (Tizim holati sahifasi).

## 6. Monitoring va nosozliklar

- **Tizim holati** sahifasi: server ishlagan vaqt, baza javob vaqti va ulanishlari, disk bo'sh joyi, chop etilayotgan/xato labellar, Telegram, jonli panel mijozlari va ogohlantirishlar.
- **Loglar:** `logs\mes.log` (JSON qatorlar). Ishga tushmasa: `startup-error.txt` (exe yonida) va `server.exe debug` (konsolda xizmat rejimi).
- `http://<server-ip>:8080/api/health` tashqi nazorat uchun: baza javob bermasa 503.
- **Server o'chib yoqilganda:** PostgreSQL → MES avtomatik ko'tariladi, smena chegaralari retroaktiv bajariladi, yarim qolgan (`pending`) labellar xato deb belgilanadi (chiqqan-chiqmaganini bilib bo'lmaydi: operator kerak bo'lsa qayta chop etadi).
- **Vaqt:** server soati yagona vaqt manbai. `w32tm /query /status` bilan sinxronizatsiyani vaqti-vaqti bilan tekshiring.
- **Windows Update:** `setup-server.ps1` avtomatik qayta yuklashni o'chiradi; qayta yuklashni ish soatlaridan tashqarida qo'lda bajaring.

## 7. Yuklama sinovi (dasturchi uchun)

```powershell
cd backend
go run ./cmd/loadtest -lines 20 -labels 100 -batch 5 -ws 20 -admins 4
```

Test serverga ko'p liniya/operator, jonli panel mijozlari va hisobot so'rovlari bilan yuklama beradi, so'ng bazaning yaxlitligini tekshiradi (seriya unikalligi va hisoblagich, `pending` qolmaganligi, holat davrlarining bo'shliqsizligi, hisobot = baza) va o'z ma'lumotlarini o'chiradi. Fayl-printer (`AC-FILE-*`) ishlatiladi: haqiqiy printerning tezligi (20–30 s/label) sinalmaydi. Test serveri ishlab turgan **sinov bazasida** ishlatilsin, ishlab chiqarishda emas.

Natijalar (shu kompyuterda: PostgreSQL, server va test birga):

| Sinov | Natija |
|---|---|
| 20 liniya x 100 label, 20 WS, 4 hisobotchi | 2000 label, **0 xato**, ~200 label/s, chop etish partiyasi p50 0,4 s |
| 50 liniya x 40 label, 100 WS, 8 hisobotchi | 2000 label, **0 xato**, holat so'rovi p50 46 ms |
| Yuklama paytida serverni majburan o'chirib qayta yoqish | Barcha yaxlitlik tekshiruvlari o'tdi; yarim qolgan labellar `failed` + `print_events` yozuvi bilan belgilandi |

Haqiqiy zavod yuklamasi (10–20 liniya, 10–20 telefon, bir necha web/TV) bundan ancha past.

## 8. Ishga tushirishdan oldingi ro'yxat

- [ ] `.env` to'ldirilgan; `JWT_SECRET` tasodifiy; parollar kuchli
- [ ] `setup-server.ps1` bajarilgan; port faqat lokal tarmoqqa ochiq
- [ ] Xizmat o'rnatilgan, server qayta yoqilganda avtomatik ko'tarilishi sinalgan
- [ ] `BACKUP_COPY_DIR` belgilangan; `restore.ps1` bilan nusxa tekshirilgan
- [ ] Gainscha printerda **haqiqiy** test chop etish: o'lcham, density, speed, gap; paketli chop etish; qog'oz/lenta tugashi; tarmoq uzilishi
- [ ] Telefonlarda: past Wi-Fi signali, ilovani yopib ochish, ekran o'chishi, liniya tanlash
- [ ] Telegram: haqiqiy bot tokeni bilan guruh/shaxsiy chat, tasdiqlash, test xabar
- [ ] Pilot (1–2 liniya): haqiqatan sanalgan soni = tizimdagi son
