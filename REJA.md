# MES tizimi — To'liq reja (3-versiya)

> Holat: **faqat reja**. Kod yozilmaydi. Har bir bo'lim alohida muhokama qilinib, yakunlanadi.
> Har bo'limning oxirida **"Muhokama uchun"** savollari bor.

---

## Bajarilish holati

Belgi: `[x]` bajarildi, `[ ]` bajarilmagan. Bajarilgan har bir vazifa shu yerda belgilanadi. Keyinga qoldirilgan masalalar: [docs/KEYINGA_QOLDIRILGAN.md](docs/KEYINGA_QOLDIRILGAN.md).

### 0-bosqich: Tayyorgarlik
- [x] Reja yozildi va muhokama qilindi (bu hujjat)
- [x] Keyinga qoldirilganlar alohida faylga ajratildi
- [x] Muhit tekshirildi (Go 1.26, Node 24, PostgreSQL 17 lokal)
- [x] Repozitoriy tuzilmasi (`backend/`, `web/`, `mobile/`, `docs/`) va `.env` (`.env.example`, `.gitignore`, `README.md`)
- [x] DB sxemasi: SQL migratsiyalar (`backend/internal/db/migrations/0001_init.sql`, lokal PostgreSQL `mes` bazasida qo'llandi)
- [ ] API shartnomasi
- [ ] Ekran eskizlari
- [ ] Prototip: Gainscha GS-3405T PLUS bilan chop etish

### 1-bosqich: Poydevor
- [x] Backend: sozlamalar (`.env`), DB ulanishi, migratsiyalarni ishga tushirish
- [x] Autentifikatsiya (login, JWT, 5 xatodan keyin 5 daqiqa blok, bloklangan foydalanuvchi tokeni bekor)
- [x] Huquqlar (route middleware, Ko'rish/Boshqarish, amal huquqlari, superadmin `.env` dan)
- [x] Foydalanuvchilar API
- [x] Liniyalar API (arxivlash, band liniyani faolsizlantirmaslik)
- [x] Smenalar API (kuchga kirish sanasi bilan, hisoblash moduli va testlari)
- [x] Modellar API (CRUD, yumshoq o'chirish, prefiks qulfi)
- [x] Modellar Excel import/export (eksport, shablon, import: avval tekshirish, keyin qo'llash; prefiks kaliti; web'da ham)
- [x] To'xtalish sabablari API (tizim sabablari o'zgarmaydi)
- [x] Web: qobiq, kirish sahifasi, menyu, ma'lumotnoma sahifalari (`web/`: React 19 + Vite + Tailwind 4 + TanStack Query; Liniyalar, Smenalar, Modellar, To'xtalish sabablari, Foydalanuvchilar; qorong'i/yorug' rejim; build o'tdi, brauzerda kirish sahifasi tekshirildi, ichki sahifalar qo'lda tekshirilishi kerak)

### 2-bosqich: Reja
- [x] Reja API (oylik jadval, katak saqlash, "oshishi mumkin" belgisi, kun/oy tasdiqlash va bekor qilish, Excel eksport/import; fakt = chop etilgan labellar). Tekshirildi: 32 tekshiruvdan 31 tasi o'tdi, 1 tasi testning noto'g'ri kutilmasi edi (kod to'g'ri)
- [x] Web: oylik reja jadvali (liniya + oy tanlash, katakda tahrirlash, fakt, kun/oy tasdiqlash, Excel eksport/import, model qo'shish; brauzerda qo'lda tekshirilmagan)

### 3-bosqich: Label dizayn va chop etish
- [x] Label shablonlari API va saqlash (CRUD, nusxa, arxivlash, versiyalar, rasm yuklash, o'zgaruvchilar ro'yxati, server preview)
- [x] Server renderer (reference'dan: `backend/internal/labelprint`; matn, shtrix-kod, QR, DataMatrix, rasm, chiziq, ramka; TSPL/ZPL bitmap; fayl-printer `AC-FILE*` bilan qurilmasiz tekshiriladi)
- [x] Web: label muharriri (sudrab joylashtirish, 8 tutqich, strelkalar, Ctrl+D, xossalar paneli, server preview; jadval elementi, guruhlash va ko'p tanlash keyinga qoldirildi)
- [x] Printer bog'lamalari (Windows printerlar ro'yxati, til aniqlash, 'Topilmadi' belgisi, test chop etish; GDI keyinga qoldirildi, faqat TSPL/ZPL)
- [x] Seriya generatori (`backend/internal/serial`, REJA misoli bilan unit test)
- [x] Chop etish xizmati (`backend/internal/printsvc`: ketma-ket chop etish, printer navbati, spool nazorati, `labels`/`print_events`/qayta chop etish; DB integratsiya testi o'tdi. Run/reja tekshiruvlari operator jarayoni bosqichida ulanadi. Gainscha printerda haqiqiy chop etish hali sinalmagan)

### 4-bosqich: Operator ilovasi (Android)
- [x] Operator jarayoni backend'i (`backend/internal/opflow`, `/api/operator/*`): seans, run (boshlash/almashtirish/tugatish), to'xtatish/sabab almashtirish/davom ettirish, eng qisqa to'xtalish (`ignored`), chop etish (fonda, progress, reja chegarasi, `PLAN_CHANGED` dialogi uchun xato va run yopilishi), qayta chop etish (oxirgi 10 ta), holat snapshot'i, `Idempotency-Key`, mobil sozlamalar paroli (`/api/mobile/settings`), server qayta ishga tushganda `pending` labellarni tiklash. Sinov: 52/52 API tekshiruvi
- [x] Kirish, sozlamalar (liniya tanlash): `mobile/` (Kotlin + Compose); sozlamalar paroli serverda tekshiriladi, tanlangan liniya telefonda saqlanadi, kirishdan oldin ham kulrang qabul qilish qoplamasi ko'rinadi. Emulyatorda sinaldi
- [x] Model tanlash va run boshlash/almashtirish (reja ro'yxati, almashtirish dialogi, tugatish + to'xtalish sababi). Emulyatorda sinaldi
- [x] Label chop etish (miqdor +/-, printer radio-tanlovi, progress dialogi "3 / 5", qayta chop etish oxirgi 10 tadan sabab bilan). Emulyatorda fayl-printer bilan sinaldi; Gainscha'da hali yo'q
- [x] To'xtatish / davom ettirish (toifa bo'yicha sabablar, izoh majburiy, sababni almashtirish, taymer). Emulyatorda sinaldi
- [x] Reja o'zgarishi dialogi (`PLAN_CHANGED`: xabar + yangilangan rejadan qayta tanlash). Kod yozilgan va backend sinalgan; ilova ekranida qo'lda sinalmagan

### 5-bosqich: Topshirish va smena almashinuvi
- [x] Topshirish oqimi (uskuna holati, majburan yopish): `opflow/handover.go`, `/api/operator/handover/*`, `/api/supervisor/lines/:id/*` (`handover.force`). Oldingi holat (to'xtagan sabab bilan ham) tiklanadi, muammo bor bo'lsa qabul bloklanadi, 'Uskuna muammosi' to'xtalishi. Sinov: 49/49
- [x] Qabul qilish dialogi API'si (tokensiz `GET /api/mobile/line-state`, `POST /api/handover/accept` va `/reject` login+parol bilan; qabul qilganda yangi operator tokeni qaytadi). Mobil ekran Android ilova bosqichida
- [x] Smena chegarasidagi avtomatik jarayon va tiklash (scheduler): `opflow/scheduler.go` (15 s tick, yurak urishi), chegara vaqti bilan retroaktiv yopish, `system_down` davri. Go testlari o'tdi (3 tiklash holati + chegara + qabul)
- [x] `line_state_events` (holat davrlari): operator oqimidagi barcha o'zgarishlarda bir tranzaksiyada yoziladi, bo'shliqsiz va kesishmaydi (smena chegarasi/topshirish holatlari scheduler va topshirish bilan to'ldiriladi)

### 6-bosqich: Jonli panel va hisobotlar
- [x] Jonli panel (WebSocket) va TV rejim: `backend/internal/live` (o'zgarishda va har `DASHBOARD_REFRESH_SECONDS` da push), `GET /api/dashboard`, `/api/dashboard/lines/:id`, `/api/live?token=`; web: kartochkalar, liniya tafsiloti (vaqt chizig'i, to'xtalishlar, modellar, labellar), sana/smena tanlash, `/tv`. Sinov: 21/21 (WS push, huquqlar, HTTP), brauzerda ko'rildi
- [x] Hisobotlar (8 bo'lim) va XLSX eksport: `backend/internal/reports` (ishlab chiqarish, to'xtalishlar, to'xtalish tahlili/Pareto, smena xulosasi, soatlik dinamika, operatorlar, labellar jurnali, topshirishlar), `/api/reports/:name` va `/export`; filtrlar (davr, smena, liniya, model, operator, toifa/sabab/tur, seriya qidiruvi), smena chegarasida bo'linadigan vaqt hisobi; labellar jurnalidan bekor qilish (`labels.void`) va qayta chop etish (`labels.reprint`). Sinov: 51/51 (hisoblar, filtrlar, Excel formatlari, huquqlar), web sahifa brauzerda ko'rildi

- [x] Nosozlik va yechim: `requires_fault` belgili sabab (masalan Avariya) bilan to'xtatishda nosozlik turi majburiy (ro'yxatdan tanlanadi yoki yangisi yoziladi), davom ettirish / sabab almashtirish / to'xtagan holatdan model boshlashda yechim majburiy (`RESOLUTION_REQUIRED`); oldin kiritilgan yechimlar tavsiya sifatida ko'rsatiladi. Admin: Nosozliklar sahifasi, panel, hisobotlar (Nosozlik va Yechim ustunlari, 'Nosozliklar bo'yicha' jadvali), Android dialoglari. Sinov: 46/46, emulyatorda ko'rildi

### 7-bosqich: Telegram
- [x] Bot, chatlar ro'yxati va tasdiqlash: `backend/internal/telegram` (long polling, `my_chat_member`/`message`, yangi chat `pending`, chiqarilsa `removed`/`blocked`, supergroup ko'chishi, nom yangilanishi), `/api/telegram/*`, web sahifa. Sinov: Go testlari (soxta Bot API) + 17/17 admin API; haqiqiy bot tokeni bilan sinalmagan
- [x] Hisobot turi ruxsatlari, navbat: chatga checkbox bilan turlar, `telegram_outbox` (dedupe, 3800 belgidan bo'lish, chatga daqiqada 18 xabar, 429/403/5xx/400 qayta ishlash, eskirmaydi), test xabar, audit
- [x] 5 ta hisobot turi (kirish/chiqish, soatlik, smena hisoboti, topshirish/qabul/smena almashinuvi, reja bajarilishi): bazadan hodisalarni skanerlash (5 s), obuna vaqtidan oldingi hodisalar yuborilmaydi, qayta ishga tushganda yo'qolmaydi

### 8–10: Sinov, pilot, joriy etish
- [x] Sinov va barqarorlik: Windows xizmati (`server.exe install/start/stop/status/debug`, PostgreSQL'ga bog'liq, avto-qayta ishga tushish, fayl logi aylantiriladi, bazaga qayta ulanish, fon ishchilari qulasa qayta ishga tushadi), avtomatik zaxira (`pg_dump` har 6 soatda + ikkinchi nusxa + tozalash + to'liqlik tekshiruvi) va tiklash (`restore.ps1`, sinaldi), "Tizim holati" sahifasi, chuqur health, yuklama sinovi (`cmd/loadtest`: 50 liniya/100 WS, 0 xato) va server majburan o'chirilgan holatdagi sinov (yaxlitlik saqlandi), joriy etish skriptlari va qo'llanmasi (`deploy/`, `docs/JORIY_ETISH.md`). Regressiya: 283 API tekshiruvi + barcha Go testlari. Kiosk rejimi, xizmatni haqiqiy SCM'da o'rnatish va haqiqiy printer/telefon sinovlari pilotda
- [ ] Pilot (1–2 liniya)
- [ ] To'liq joriy etish

---

## 0. Qisqacha mazmun

Zavodda ishlab chiqarishni nazorat qiladigan tizim. Uch qismdan iborat:

| Qism | Kim ishlatadi | Vazifa |
|---|---|---|
| **Backend (server)** | — | Ma'lumotlar bazasi, biznes qoidalar, label chop etish, hisobotlar, Telegram xabarlari |
| **Web UI** | Admin, rahbar | Ma'lumotnomalar, reja, label dizayni, jonli panel, hisobotlar |
| **Mobil UI (Android)** | Operator | Ishni boshlash, label chop etish, to'xtatish, topshirish |

**Asosiy savollarga javob (tizimning maqsadi):**
1. Har bir liniya qaysi mahsulotdan nechta chiqargan? → *chop etilgan label'lar soni*.
2. To'xtalish bo'lgan bo'lsa, sababi va qancha vaqt? → *to'xtalishlar jurnali*.

**Qabul qilingan qarorlar (oldingi muhokamadan):**

| # | Qaror |
|---|---|
| 1 | Liniyalar dinamik: admin istalgan vaqt qo'shadi/o'chiradi |
| 2 | 2 ta smena, vaqtlari UI orqali o'zgartiriladi |
| 3 | Bir liniyada bir vaqtda **faqat bitta operator**; almashishda topshirish (handover) |
| 4 | Hisob = chop etilgan label. Chop etish majburiy, qo'lda sanash yo'q |
| 5 | Har bir mahsulot (model) uchun **unikal** seriya raqami |
| 6 | Printer: **Gainscha GS-3405T PLUS**, Ethernet (TCP/IP port), **Windows'da o'rnatilgan** (TSPL tilini qo'llaydi); printer bog'lamalari web sahifada (liniya + printer + label), bitta printer bir nechta liniyada bo'lishi mumkin |
| 7 | Label dizayni web UI'da (vizual muharrir) |
| 8 | Bir marta chop etish miqdori operator tomonidan sozlanadi |
| 9 | Label buzilsa/noto'g'ri chiqsa — qayta chop etish imkoniyati |
| 10 | Rejada "oshib ketishi mumkin" belgisi (checkbox) |
| 11 | To'xtalish sabablari: rejali / rejasiz |
| 12 | Topshirish vaqti to'xtalish sifatida hisoblanadi (kodda belgilangan; UI sozlamasi yo'q) |
| 13 | Nosozlik (brak) hisobi — keyingi bosqichga |
| 14 | Tizim zavodning ichki serverida |
| 15 | Til: faqat o'zbek (lotin). Rus tili loyihadan butunlay olib tashlandi (maydonlarda `_ru` yo'q, til almashtirish yo'q) |
| 16 | Mobil: faqat Android, zavod telefonlari |
| 17 | Operator login/parol bilan kiradi, akkauntni admin yaratadi |
| 18 | Hisobotlar web'da, filtrlar bilan; Telegram orqali xabarlar (5 ta hisobot turi, guruh/shaxsiy chat, admin tasdig'i bilan) |
| 19 | Stek: backend **Go**, web **React**, mobil **Kotlin (Android)**; reference loyihadan (`ref-main`) print, render, label muharriri va reja mantig'i olinadi |
| 20 | Server: faqat Windows, lokal PostgreSQL; backend Windows xizmati (Docker yo'q) |
| 21 | Reja: kun tasdiqlanadi (`locked`), faqat rejadagi modeldan chop etiladi, reja o'zgarsa operatorga dialog |
| 22 | Smena oxirida run va seans avtomatik yopiladi; keyingi operator telefondagi dialogda o'z login/paroli bilan qabul qiladi |
| 23 | Operator telefoni liniyaga biriktiriladi (sozlamalarda, parol bilan); bir nechta qurilma tekshiruvi yo'q |
| 24 | Rus tili va audit log sahifasi birinchi versiyada yo'q |

---

## 1. Arxitektura

```
 ┌────────────────┐        ┌────────────────┐
 │ Android (Kotlin)│        │ Web (React)    │
 │ operator       │        │ admin/rahbar   │
 └───────┬────────┘        └───────┬────────┘
         │ HTTP (REST + WebSocket)│
         └────────────┬────────────┘
                      ▼
            ┌───────────────────┐        Windows print  ┌──────────────┐
            │ Backend (Go)      │ ─────────────────────► │ Gainscha GS  │  (Ethernet)  
            │  - API            │                        └──────────────┘
            │  - Print service  │        HTTPS           ┌──────────────┐
            │  - Scheduler      │ ─────────────────────► │ Telegram API │
            └─────────┬─────────┘                        └──────────────┘
                      ▼
               PostgreSQL  (+ kunlik backup)
```

**Texnologiyalar (taklif):**

| Qism | Tanlov | Sabab |
|---|---|---|
| Backend | **Go** (Gin, zerolog, JWT, WebSocket) | Mavjud ishlaydigan loyiha (`ref-main`) dan print va render kodini to'g'ridan-to'g'ri olish uchun; Windows xizmati sifatida oson |
| DB | PostgreSQL (serverda **lokal o'rnatilgan**, Windows'da) | Tranzaksiyalar, qulflar, unikal ketma-ketliklar (seriya uchun muhim). Ulanish ma'lumotlari `.env` dan olinadi |
| Migratsiya / SQL | Oddiy SQL migratsiyalar (`lib/pq` yoki `pgx`), ORM yo'q | Reference loyiha shu tarzda ishlaydi |
| Web | React 19 + Vite + TypeScript + Tailwind 4 + shadcn/ui + TanStack Table + React Router | Reference UI bilan bir xil stek: label muharririni to'g'ridan-to'g'ri olish mumkin |
| Mobil | **Android, Kotlin + Compose (native)** — qaror qilindi | Reference'dagi `mobile_line` (skaner, ovoz, kamera, token) asos bo'ladi |
| Real-time | WebSocket | Jonli panel |
| Deploy | **Faqat Windows server.** Backend Windows xizmati (service) sifatida, Docker'siz (Windows printerlariga kirish uchun). PostgreSQL ham Windows'da | Docker konteyner Windows printerlarini ko'rmaydi |
| Telegram | Bot API (server chiqish internetidan foydalanadi) | Xabarnoma |
| Excel | `excelize` (import/export) | Reference loyihada ishlatilgan |
| Render | `gg` (chizish) + `boombuler/barcode` + loyihaga biriktirilgan shriftlar | Label renderi (6.7) |

**Ma'lumotlar bazasi (lokal PostgreSQL):**
- PostgreSQL serverning o'zida lokal o'rnatilgan; backend unga `localhost` orqali ulanadi. Baza yaratish va migratsiyalarni ishga tushirish loyiha ichida (SQL migratsiyalar) bajariladi.
- Ishlab chiqish muhitida foydalanuvchi `postgres` ishlatiladi; **parol rejada yoki kodda yozilmaydi**, faqat `.env` fayliga qo'yiladi. Ishlab chiqarishga o'tishda alohida cheklangan huquqli baza foydalanuvchisi yaratish tavsiya etiladi.
- Kunlik backup shu lokal bazadan (`pg_dump`), 14-bo'limga qarang.
- `.env` fayli versiya nazoratiga kiritilmaydi (`.gitignore`); o'rniga `.env.example` (qiymatsiz) yoziladi.

**Sozlamalar (`.env`) ro'yxati:**

| O'zgaruvchi | Vazifa |
|---|---|
| `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` | Lokal PostgreSQL'ga ulanish |
| `JWT_SECRET` | Token imzosi |
| `SUPERADMIN_LOGIN`, `SUPERADMIN_PASSWORD` | Birinchi superadminni yaratish |
| `MOBILE_SETTINGS_PASSWORD` | Mobil sozlamalar (liniya tanlash) paroli |
| `TELEGRAM_BOT_TOKEN` | Telegram bot tokeni |
| `PORT` (va ixtiyoriy `TZ`) | Server porti, vaqt zonasi (`Asia/Tashkent`) |
| `DASHBOARD_REFRESH_SECONDS` | Jonli panel yangilanish oralig'i |
| `PRINT_BATCH_MAX` | Bir martalik chop etishning maksimal soni (masalan 50) |
| `ORG_NAME` | Tashkilot nomi: `Premier` (web sarlavhasi, TV rejim, Excel hisobotlar) |

**Muhim joylar:**
- Barcha vaqt UTC'da saqlanadi, ekranda `Asia/Tashkent`.
- Vaqtni har doim **server** belgilaydi (telefon soatiga ishonilmaydi).
- Mobil ilova APK sifatida ichki serverdan tarqatiladi (Play Store shart emas). Ilova serverning ichki manziliga ulanadi.

**Aniqlangan (infratuzilma):**
- Server: **Windows 11**, admin akkaunt bilan ishlaydi; printerlar shu akkaunt uchun ko'rinadigan qilib o'rnatiladi.
- Tarmoq faqat **lokal**; qurilmalar serverga **IP manzil bilan, oddiy HTTP** orqali ulanadi (HTTPS yo'q).
- Zaxira quvvat (UPS) **yo'q**; server uzilganda ishlab chiqarish to'xtatiladi (qo'lda jarayon yo'q).
- Server vaqti Windows vaqt sinxronizatsiyasidan olinadi.

**Internet:** telefonlar serverga faqat lokal tarmoq orqali ulanadi; **serverning o'zi internetga chiqa oladi** (Telegram ishlaydi).

**Wi-Fi:** qoplama barqaror (tasdiqlangan).

---

## 2. Foydalanuvchilar va huquqlar (route asosida)

**Rollar yo'q.** Har bir foydalanuvchiga alohida route huquqlari beriladi.

### 2.1 Foydalanuvchi maydonlari

| Maydon | Majburiy | Izoh |
|---|---|---|
| `login` | ha | Unikal, faqat lotin harf (raqam aralashishi mumkin), katta-kichik harfga e'tiborsiz |
| `password` | ha | Murakkablik talabi yo'q (minimal uzunlik belgilanadi). Bazada faqat xesh |
| `first_name` | yo'q | Ismi |
| `last_name` | yo'q | Familiyasi |
| `phone` | yo'q | Saqlash uchun (Telegram bog'lash alohida muhokama qilinadi) |
| `is_active` | tizim | Bloklash (o'chirilmaydi) |
| `is_superadmin` | tizim | Hamma huquqqa ega, .env orqali yaratiladi |

Ko'rinadigan ism: ism + familiya bo'lsa shu, bo'lmasa `login`.

### 2.2 Route huquqlari

- Kodda **route katalogi** bor. Har bir web sahifa va mobil bo'lim uchun yagona kalit.
- Har bir route uchun ikki daraja: **Ko'rish** (`view`) va **Boshqarish** (`manage`).
- Huquq **backend'da** har bir endpointda tekshiriladi. Menyuni yashirish faqat qulaylik.
- Ruxsatsiz sahifaga havola bilan kirilsa — 403.

| Guruh | Route kalit |
|---|---|
| Panel | `dashboard` |
| Reja | `plans` |
| Ma'lumotnoma | `lines`, `products`, `shifts`, `downtime-reasons`, `printers`, `checklist` |
| Label | `label-templates` |
| Hisobot | `reports` (hamma hisobotlar bitta huquq) |
| Foydalanuvchi | `users` |
| Tizim | `telegram` |
| Mobil | `mobile` (Android ilovaga kirish) |

Alohida amal huquqlari: `labels.void` (label bekor qilish), `labels.reprint` (web'dan eski labelni qayta chop etish), `handover.force` (topshirishni majburan yopish), `plans.lock` (rejani tasdiqlash / tasdiqni bekor qilish).

### 2.3 Liniyaga kirish chegarasi

- Foydalanuvchiga **bir nechta liniya** biriktirilishi mumkin (`user_lines`). Mobil ilovada operator faqat shu liniyalarni ko'radi.
- Bir foydalanuvchida ham web, ham mobil huquqi bo'lishi mumkin (masalan rahbar telefonida ko'rish).

### 2.4 Qoidalar

- Parolni **faqat admin** yaratadi va o'zgartiradi; foydalanuvchi o'zi o'zgartira olmaydi.
- Superadmin `.env` orqali yaratiladi (login/parol). Oxirgi superadminni bloklab bo'lmaydi.
- Foydalanuvchi o'z huquqini o'zgartira olmaydi va o'zida yo'q huquqni boshqaga bera olmaydi.
- Noto'g'ri parolga urinishlar cheklanadi. Bloklangan foydalanuvchi darhol sessiyadan chiqariladi.
- Foydalanuvchi o'chirilmaydi, bloklanadi (tarixiy yozuvlar saqlanadi).
- Hamma o'zgarishlar audit log'ga yoziladi.
- Huquq shablonlari (print label shablonlari bilan adashtirmang) — kerak bo'lsa keyin ko'riladi.

### 2.5 Web: foydalanuvchilar sahifasi

Ro'yxat (qidiruv, filtr, holat), yaratish/tahrirlash formasi, huquqlar paneli (guruhlangan checkbox, har birida Ko'rish/Boshqarish), liniyalarni ko'p tanlash, parolni o'rnatish, bloklash/faollashtirish.

---

## 3. Ma'lumotlar modeli

### 3.1 Ma'lumotnomalar (admin kiritadi)

| Jadval | Asosiy maydonlar |
|---|---|
| `users` | id, login (unique), password_hash, first_name, last_name, phone, is_active, is_superadmin, last_login_at |
| `user_permissions` | user_id, permission_key, daraja (`view`/`manage`) |
| `user_lines` | user_id, line_id |
| `lines` | id, kod (unique; faqat lotin harf, raqam, tire), nom, faol, arxivlangan, tartib, izoh, **min_downtime_seconds** (eng qisqa hisobga olinadigan to'xtalish, 0 = hammasi) |
| `shift_schedules` | id, effective_from (sana), shift_no, start_time, end_time, nom, created_by, created_at. Unique: (effective_from, shift_no). Hozir 2 ta smena, jadval N ta smenaga tayyor |
| `products` (modellar) | id, name (unique), prefix (unique, mahsulot turi kodi), index1, index2, comment (hammasi ixtiyoriy, erkin matn), deleted_at (yumshoq o'chirish), created_at, updated_at. Hajm: ~1000 gacha |
| `downtime_categories` | id, nom |
| `downtime_reasons` | id, category_id, nom, tur (`planned` / `unplanned`), izoh_majburiy, faol |
| `line_printers` (printer bog'lamalari) | id, line_id, windows_printer_name, label_template_id, print_language (`gdi` / `zpl` / `tspl`, Windows drayveridan avtomatik aniqlanadi, qo'lda ham o'zgartiriladi), created_at, updated_at. Bir liniyada **bir nechta** bog'lama bo'lishi mumkin; unique (line_id, windows_printer_name, label_template_id) |
| `handover_checklist_items` | id, matn, majburiy, faol |

### 3.2 Reja

| Jadval | Maydonlar |
|---|---|
| `plan_days` | line_id, sana, holat (`draft` / `locked`), locked_by, locked_at. **Unique:** (line_id, sana). O'tgan kunlar doim `locked` hisoblanadi |
| `plan_items` | id, line_id, sana, shift_no, product_id, reja_miqdor, **overproduction_allowed (bool)**, izoh. **Unique:** (line_id, sana, shift_no, product_id) |

### 3.3 Ish jarayoni (operator yaratadi)

| Jadval | Maydonlar |
|---|---|
| `line_sessions` | id, line_id, operator_id, boshlandi, tugadi, tugash_sababi (`handover` / `finish` / `forced` / `shift_end`). **Unique:** bir liniyada tugamagan bitta |
| `runs` | id, plan_item_id, line_id, session_id (boshlagan), boshlandi, tugadi, holat (`running` / `finished`), yakun (`done` / `not_completed`), yakun_sababi (`operator` / `plan_changed` / `shift_end` / `forced`). **Unique:** bir liniyada faol bitta |
| `labels` | id, run_id, product_id, **serial (global unique)**, **chop etilgan paytdagi nusxa: name, prefix, index1, index2**, operator_id, line_printer_id, printer_name (nusxa), template_id + template_version, chop_vaqti, holat (`pending` / `printed` / `failed` / `voided`), xato_sababi, void_sabab, void_kim |
| `label_reprints` | id, label_id, operator_id, vaqt, sabab (hisobni oshirmaydi) |
| `downtimes` | id, line_id, run_id (ixtiyoriy), session_id, reason_id, boshlandi, tugadi, izoh, manba (`operator` / `handover` / `system`), ignored (qisqa to'xtalish, hisobotga kirmaydi). **Unique:** bir liniyada ochiq bitta |
| `handovers` | id, line_id, from_session, to_session, holat (`pending` / `accepted` / `cancelled` / `forced`), uskuna_holati (`ok` / `problem`), muammo_izohi, checklist (JSON), izoh, boshlandi, yopildi |
| `handover_events` | id, handover_id, vaqt, kim, turi (`problem_set` / `problem_resolved` / `rejected` / `comment`), izoh |
| `line_state_events` | id, line_id, holat, sabab_id, run_id, session_id, boshlandi, tugadi (davrlar kesishmaydi va bo'shliq qoldirmaydi; 4.6) |
| `line_status` | line_id, joriy holat, joriy run, joriy operator, o'zgargan vaqt (jonli panel uchun) |
| `serial_counters` | prefix, sana, oxirgi_raqam (qulf bilan oshiriladi; kalit: prefix + sana) |

### 3.4 Label dizayni

| Jadval | Maydonlar |
|---|---|
| `label_templates` | id, nom, kenglik_mm, balandlik_mm, dpi, burish (0/90), density, speed, gap_mm, printer_sozlamasini_ishlat, faqat_olcham, dizayn_json, versiya, faol |
| `label_template_versions` | shablon tarixi (qaysi label qaysi versiya bilan chop etilgan) |

### 3.5 Boshqa

| Jadval | Vazifa |
|---|---|
| `audit_log` | Kim, qachon, nimani o'zgartirdi (eski/yangi qiymat) |
| `telegram_chats` | id, chat_id (unique), tur (`private` / `group` / `supergroup` / `channel`), nom (guruh yoki chat nomi), username, holat (`pending` / `active` / `blocked` / `removed`), qo'shgan (Telegram foydalanuvchi), created_at, oxirgi_yuborilgan, oxirgi_xato |
| `telegram_chat_types` | chat_id, xabar_turi (kod ichidagi 5 ta hisobot turidan). Liniya bo'yicha filtr yo'q: har bir hisobot turi barcha liniyalarni qamrab oladi |
| `telegram_outbox` | id, chat_id, xabar_turi, matn, holat (`queued` / `sent` / `failed` / `expired`), urinishlar, keyingi_urinish, created_at, sent_at, xato |

**Muhim prinsiplar:**
- Hisob — hech qachon alohida "son" maydoni emas, doim `labels` jadvalidagi `printed` yozuvlar yig'indisi. Bu ikki marta hisoblash xatosini yo'q qiladi.
- Hech narsa jismonan o'chirilmaydi (`voided`, `arxivlangan`).
- Tarixiy hisobotlar o'zgarmasligi uchun: yozuvlarda mahsulot/liniya nomining nusxasi emas, `id` saqlanadi va ma'lumotnoma arxivlanadi (o'chirilmaydi).

---

## 3A. Modellar (mahsulotlar)

### Maydonlar
| Maydon | Majburiy | Qoida |
|---|---|---|
| `name` | ha | Unikal (katta-kichik harfga e'tiborsiz), bitta til |
| `prefix` | ha | Unikal, mahsulot turi kodi, seriya boshiga qo'yiladi. **Birinchi label chop etilgandan keyin o'zgartirib bo'lmaydi** |
| `index1`, `index2` | yo'q | Erkin matn, label'ga qo'yish mumkin |
| `comment` | yo'q | Izoh |

### Yumshoq o'chirish
- O'chirilganda `deleted_at` to'ldiriladi, `name` va `prefix` oxiriga UUID qo'shiladi (unikallik to'qnashmasligi uchun).
- O'chirilgan model reja, operator ilovasi va tanlovlarda ko'rinmaydi; hisobotlarda saqlanadi.
- "O'chirilganlarni ko'rsatish" filtri (faqat ko'rish). **Tiklash yo'q** — kerak bo'lsa model qayta yaratiladi (nom/prefix UUID bilan bo'shatilgani uchun muammo bo'lmaydi).
- Ishlayotgan (`running`) run'i bor modelni o'chirib bo'lmaydi; boshlanmagan reja qatorlari borligida ogohlantirish.
- Yozuvlarda tarix: label chop etilgan paytdagi `name/prefix/index1/index2` nusxasi `labels` da saqlanadi.

### Excel import/export
- **Export:** `.xlsx`, joriy filtr bo'yicha, o'chirilganlarni qo'shish ixtiyoriy. Ustunlar: `name`, `prefix`, `index1`, `index2`, `comment`.
- **Import:** shablon yuklab olinadi; fayl yuklanadi; server avval tekshiradi (yangi / yangilanadi / xato) va natijani ko'rsatadi; foydalanuvchi tasdiqlagandan keyin yoziladi (bitta tranzaksiya).
- Kalit: `prefix`. Prefiks bor bo'lsa — yangilanadi (prefiks o'zi o'zgarmaydi), yo'q bo'lsa — yaratiladi. O'chirilgan modellar import uchun mavjud emas hisoblanadi (yangi yaratiladi).
- Tekshiruvlar: `name`/`prefix` bo'sh emas, fayl ichida va bazada takrorlanish yo'q.
- Natija hisoboti: nechta qo'shildi / yangilandi / xato (qator raqami va sabab bilan).

### Web ro'yxat
Ustunlar: prefix, nom, index1, index2, izoh, holat. Qidiruv: **prefix va nom**. Sahifalash (taxminan 1000 gacha yozuv).

---

## 3B. Ishlab chiqarish rejasi (reference loyiha mantig'i asosida)

Reja mantig'i `D:\premier\ref-main` dan olinadi (`internal/store/r_production_plan*.go`, `r_production_shifts.go`, `ui/src/pages/production_plan*.tsx`, `production_plan_month_grid.tsx`). Liniyaga xos qismlari (eshik/radiator/klapan juftliklari, komponentlar) olinmaydi.

### Reja tuzilishi
- Reja qatori: **liniya + sana + smena + model → reja miqdori + "oshib ketishi mumkin" belgisi**. Bitta model bir smenada bitta qatorda. Qatorlar uchun tartib yo'q; operator rejadagi istalgan modelni tanlaydi.
- **Kun holati** (liniya + sana bo'yicha): `draft` (qoralama) → `locked` (tasdiqlangan). Faqat tasdiqlangan reja bo'yicha ishlab chiqarish mumkin. O'tgan kunlar avtomatik `locked`, ularni o'zgartirib bo'lmaydi. Hali o'tmagan kunning tasdig'ini `plans.lock` huquqi bor foydalanuvchi bekor qila oladi; kunni va butun oyni tasdiqlash mumkin.
- **Fakt** (bajarilgan) alohida hisoblagich emas: smena oynasi ichida chop etilgan labellardan hisoblanadi.

### Chop etishdagi tekshiruv (har safar server tomonida)
1. Joriy smena **server vaqti** bo'yicha aniqlanadi (smena vaqtlari sozlamadan). Smena vaqti bo'lmasa — ishlab chiqarish mumkin emas.
2. Shu liniya va sana uchun reja `locked` bo'lishi shart.
3. Model joriy smena rejasida bo'lishi shart. Rejada kiritilmagan mahsulot operatorga **ko'rinmaydi** (modellar ro'yxatida faqat rejadagilar) va u uchun label chop etib bo'lmaydi.
4. Fakt + chop etiladigan miqdor ≤ reja, agar "oshib ketishi mumkin" belgilanmagan bo'lsa.
5. Aks holda aniq xabar: "Bugungi reja tasdiqlanmagan", "Bu model joriy smena rejasida yo'q", "Smena rejasi bajarildi (reja: N, fakt: M)".

### Reja o'zgarganda operatorga ko'rinadigan dialog

Operator rejani ochgan paytdan chop etish paytigacha reja o'zgarishi mumkin (admin tahrirlagan, tasdiqni bekor qilgan, model olib tashlagan yoki miqdorni o'zgartirgan).

- Ilova har bir chop etish so'rovida o'zi ko'rgan reja qatorining versiyasini (`plan_items.updated_at` / versiya raqami) yuboradi.
- Server so'rov kelganda joriy rejani tekshiradi (yuqoridagi 1–4 tekshiruv) va ilova ko'rgan versiyani joriy versiya bilan solishtiradi.
- Reja o'zgargan bo'lsa **label chop etilmaydi**, hisob oshmaydi, server `PLAN_CHANGED` xatosini va nima o'zgarganini qaytaradi.
- Ilovada **dialog** chiqadi (yopish tugmasi bilan): masalan "Reja o'zgardi: Model X joriy smena rejasida yo'q" yoki "Reja miqdori 500 dan 300 ga o'zgardi" yoki "Bugungi reja tasdiqlanmagan".
- Server shu paytda faol runni yopadi (`not_completed`, "bajarilmadi") va liniyani **"Kutilmoqda"** holatiga o'tkazadi; vaqt "Boshlanmagan" guruhiga kiradi. Operator yangi model tanlab "Boshlash" bosadi. Run reja o'zgarishi sababli yopilgani `runs` yozuvida belgilanadi (`yakun_sababi = plan_changed`).
- Dialog yopilgach, ilova yangilangan rejani yuklab **model tanlash ekraniga qaytaradi**. Operator boshqa modelni (yoki xohlasa o'sha modelni, agar hali rejada bo'lsa) tanlaydi.
- Bundan tashqari, rejadagi o'zgarishlar WebSocket orqali ilovaga yuborilishi mumkin (ixtiyoriy), shunda operator dialogni chop etishni bosmasdan oldin ham ko'radi. Server tekshiruvi baribir har chop etishda ishlaydi.

### Smenalar
Smenalar, ularning vaqti va smena chegarasidagi avtomatik jarayon 3C-bo'limda.

### Web: reja sahifasi
- **Oylik jadval (grid):** qatorlar — modellar, ustunlar — kunlar, har katakda 1- va 2-smena uchun reja va fakt.
- Modelni oylik jadvalga qo'shish (katalogdan), model uchun "oshib ketishi mumkin" belgisi.
- Kunni va oyni tasdiqlash / tasdiqni bekor qilish.
- **Excel:** oylik rejani eksport (ixtiyoriy faktli), import (qiymatlar va "Sozlamalar" varag'ida modellar bo'yicha oshib ketish belgisi), import natijasi va xatolar ro'yxati.
- **Shablondan to'ldirish:** liniya uchun mos modellar ro'yxatini taklif qilish.
- **Reja dashboard / hisobot:** kun va smena bo'yicha reja va fakt, liniyalar bo'yicha.

### Moslashtirish
- Mahsulot bizda `products` (prefix, name...); reference'dagi model/komponent bo'linishi kerak emas.
- Reference loyihada stop/to'xtalish, seans va topshirish (handover) tushunchalari **yo'q**: u reja, model tanlash, chop etish va autentifikatsiyani qoplaydi. To'xtalish, topshirish, liniya holatlari va hisobotlar bizning yangi qismimiz.
- Reference'da "ruxsat etilgan modellar" ro'yxati joriy smena rejasidan olinadi. Bizda ham operator ilovasida faqat shu ro'yxat ko'rinadi.

---

## 3C. Liniyalar va smenalar

### Liniyalar

| Maydon | Qoida |
|---|---|
| `kod` | Unikal; faqat lotin harf, raqam va tire (masalan `L-01`, `RAD1`) |
| `nom` | Bitta nom (o'zbek tilida) |
| `faol` | Faol liniya reja va mobil sozlamalarda ko'rinadi |
| `arxivlangan` | Yumshoq o'chirish; tarix hisobotlarda qoladi |
| `tartib` | Ro'yxatlarda tartib |
| `min_downtime_seconds` | Eng qisqa hisobga olinadigan to'xtalish |

- **Dinamik:** admin istalgan vaqt liniya qo'shadi; u darhol tanlov ro'yxatlarida paydo bo'ladi.
- **Faolsizlantirish:** ochiq seansi yoki ochiq to'xtalishi bor liniyani faolsizlantirib bo'lmaydi ("avval ishni yakunlang").
- **Arxivlash:** o'chirish emas; kod/nom UUID bilan bo'shatiladi (modellar kabi), tiklash yo'q.
- Liniya guruhlari (sex/uchastka) yo'q. Telefonlar ro'yxati (qurilma reestri) yo'q: biriktirish faqat telefonning o'zida (5.6).
- Liniyaga bog'liq narsalar: operator ruxsati (`user_lines`), printer bog'lamalari (`line_printers`), reja (`plan_days`, `plan_items`), holat (`line_status`).
- Hamma o'zgarishlar audit log'ga yoziladi. Route huquqi: `lines` (Ko'rish/Boshqarish).

### Smenalar

- **Hozir 2 ta smena**, lekin tuzilma N ta smenaga tayyor (kelajakda 3 smenali liniya bo'lishi mumkin): jadval `shift_schedules`, interfeys ro'yxat ko'rinishida.
- **Barcha liniyalar uchun umumiy** smena vaqtlari.
- Smena nomi: "1-smena", "2-smena" (raqam bo'yicha). Smena raqami reja kaliti va hisobotlarda ishlatiladi.
- Vaqtlar UI'da o'zgartiriladi; yarim tundan o'tishi mumkin (reja sanasi smena boshlangan kunga tegishli).
- **Tarix:** o'zgarish faqat tanlangan **kuchga kirish sanasidan** (kamida ertangi kun) boshlanadi. O'tgan kunlar eski jadval bo'yicha hisoblanadi, hisobotlar o'zgarmaydi. Kelajakdagi (hali kuchga kirmagan) o'zgarish bekor qilinishi mumkin.
- **Tekshiruvlar:** smenalar kesishmaydi; har biri 24 soatdan qisqa; hozircha smenalar **bir-biriga ulanadi** (bir smena tugagan daqiqada keyingisi boshlanadi, orada bo'shliq va qo'shimcha vaqt yo'q). Kerak bo'lsa keyin yumshatiladi.
- Hodisalarni smenaga bog'lash: label — chop etilgan vaqt bo'yicha; to'xtalish — chegarada hisob paytida bo'linadi; "joriy smena" — faqat server vaqti bo'yicha.
- Route huquqi: `shifts` (Ko'rish/Boshqarish). Web sahifada joriy jadval, "hozirgi smena" indikatori, yangi jadval formasi (vaqtlar + kuchga kirish sanasi), kelajakdagi o'zgarishlar va tarix.

### Smena chegarasida avtomatik jarayon

Smena tugagan daqiqada server o'zi:
1. Faol runni yopadi: `yakun_sababi = shift_end`; reja bajarilgan bo'lsa `done`, bajarilmagan bo'lsa `not_completed` (qoldiq keyingi smenaga o'tmaydi).
2. Ochiq to'xtalish bo'lsa, uni chegarada yopadi.
3. Chiquvchi operatorning seansini yopadi (`tugash_sababi = shift_end`).
4. **Keyingi smena rejasi bor bo'lsa:** liniya **"To'xtagan"** holatiga o'tadi, to'xtalish sababi tizim sababi **"Smena tugadi"** (rejali, "Topshirish" toifasi), izoh: "Smena tugadi". Telefonda **qabul qilish dialogi** chiqadi (5.7).
5. **Keyingi smena rejasi yo'q bo'lsa:** qabul qilish dialogi baribir chiqadi va operator liniyani qabul qila oladi, lekin model tanlash ro'yxati **bo'sh** bo'ladi ("Bu smenaga reja kiritilmagan"), chop etib bo'lmaydi. Bu holatda "Smena tugadi" to'xtalishi **ochilmaydi** va vaqt hisobotda "ish rejalashtirilmagan" bo'ladi (kutilgan ish vaqti yo'q), shunda hech kim kelmagan liniya cheksiz to'xtalish bilan to'lib ketmaydi.

Keyingi smena operatori:
1. Dialogda o'z **login va parolini** kiritib "Qabul qilish" bosadi. Seans ochiladi, "Smena tugadi" to'xtalishi yopiladi, holat *Kutilmoqda*.
2. Yangi smena rejasidan model tanlab "Boshlash" bosadi. Runni avtomatik ochish yo'q.
3. Vaqt hisobi: smena chegarasidan qabul qilguncha — to'xtalish "Smena tugadi" (rejali); qabul qilgandan ishni boshlaguncha — "Boshlanmagan".

Eslatmalar:
- Chop etish smena tugagandan keyin bloklanadi (server vaqti bo'yicha); telefon eski ekranda tursa ham server rad etadi.
- Smena oxirida topshirish formasi (uskuna holati, izoh) **talab qilinmaydi**; operator xohlasa, smena tugashidan oldin odatdagi topshirishni qiladi (8-bo'lim).
- Chegarada kutilayotgan topshirish bo'lsa, u saqlanadi va keyingi operator uni odatdagi tartibda qabul qiladi.
- **Rejasiz ishlab chiqarish yo'q:** rejada kiritilmagan mahsulot operatorga ko'rinmaydi va label chop etib bo'lmaydi. Kutilgan ish vaqti shu smenada tasdiqlangan reja qatori bo'lgan liniyalar uchun hisoblanadi.

---

## 4. Operator jarayoni va liniya holatlari

Liniya holati **serverda** saqlanadi. Telefon buyruq yuboradi va holatni ko'rsatadi; ilova yopilsa yoki telefon o'chsa ham, qayta kirganda operator o'sha ekranga qaytadi.

### 4.1 Tushunchalar va cheklovlar

| Tushuncha | Ma'nosi | Cheklov (bazada unikal indeks) |
|---|---|---|
| Liniya seansi | Operator liniyada mas'ul bo'lgan davr | Bir liniyada bir vaqtda faqat bitta ochiq seans |
| Run | Reja qatori (model) bo'yicha ishlab chiqarish | Bir liniyada faqat bitta faol run |
| To'xtalish | Sababi bor to'xtash intervali | Bir liniyada faqat bitta ochiq to'xtalish |
| Topshirish | Seansdan seansga o'tish | Bir liniyada faqat bitta kutilayotgan topshirish |

### 4.2 Holatlar

| Holat | Chop etish | Vaqt hisobi |
|---|---|---|
| Operatorsiz | ✘ | "Operator yo'q" |
| Kutilmoqda (operator kirgan, hali boshlamagan) | ✘ | **"Boshlanmagan"** (alohida guruh, to'xtalish emas) |
| Ishlayapti | ✔ | Ish vaqti |
| To'xtagan | ✘ | To'xtalish (sabab bilan) |
| Topshirish / smena almashinuvi kutilmoqda | ✘ | To'xtalish: "Topshirish" yoki "Smena tugadi" (rejali); uskunada muammo bo'lsa "Uskuna muammosi" (rejasiz). Telefonda qabul qilish dialogi (5.7) |

Qoida: operator liniyada bo'lsa, liniya doim *Ishlayapti*, *To'xtagan* yoki *Topshirish kutilmoqda* holatida bo'ladi. Sababsiz bo'sh vaqt qolmaydi.

```
Smena vaqti = Ish + Rejali to'xtalish + Rejasiz to'xtalish + Topshirish / Smena tugadi + Boshlanmagan + Operator yo'q + Ish rejalashtirilmagan
```

### 4.3 Kunlik oqim

1. **Kirish:** liniya telefonning **sozlamalarida** tanlangan bo'ladi (5.6). Operator login qiladi → tizim shu liniyaga `user_lines` bo'yicha ruxsatni tekshiradi (ruxsat yo'q bo'lsa kirish rad etiladi). Liniya tanlanmagan bo'lsa: "Avval sozlamalarda liniyani tanlang".
   - Liniya bo'sh → seans ochiladi, holat *Kutilmoqda*.
   - Liniyada boshqa operator seansi ochiq bo'lsa → oddiy xabar "Liniyada X ishlayapti" (bazadagi unikal cheklov hisobiga; qurilmalar bo'yicha maxsus tekshiruv yoki band liniyani bo'shatish logikasi **yo'q**).
   - Topshirish kutilmoqda → topshirish ma'lumotini ko'radi va (shartlar bajarilsa) qabul qiladi (8-bo'lim).
   - Operator o'zi band qilgan liniyaga qayta kirsa (boshqa telefondan ham, o'sha liniya tanlangan bo'lsa), o'z seansiga qaytadi.
2. **Ish boshlash:** bosh ekranda joriy smenaning shu liniya uchun rejasi (model, reja, bajarilgan, qoldiq). Operator rejadagi **istalgan** modelni tanlab "Boshlash" bosadi. Reja tasdiqlanmagan (`draft`), joriy smenada bo'sh yoki hozir smena vaqti bo'lmasa, boshlab bo'lmaydi (3B-bo'lim). Modelni almashtirish uchun maxsus huquq yoki parol **kerak emas**: operator istalgan paytda rejadagi boshqa modelni tanlay oladi.
3. **Chop etish:** printer bog'lamasi (radio-button), miqdor, "Chop etish". Label muvaffaqiyatli chiqqandan keyingina hisob oshadi (6-bo'lim). Reja miqdoriga yetganda: "oshib ketishi mumkin" belgilanmagan bo'lsa chop etish bloklanadi va "Tugatish" taklif qilinadi; belgilangan bo'lsa davom etadi.
4. **To'xtatish / davom ettirish:** 9-bo'lim.
5. **Modelni almashtirish / tugatish:** operator model tanlash ro'yxatidan boshqa modelni tanlasa, joriy run yopiladi va yangi run **darhol** boshlanadi: sabab so'ralmaydi, oraliq to'xtalish yaratilmaydi (modellar orasida vaqt yo'qolmaydi). Run yopilganda `yakun`: reja miqdoriga yetgan bo'lsa `done`, yetmagan bo'lsa `not_completed`. Bitta reja qatori smena ichida bir necha run bilan bajarilishi mumkin (qaytib o'sha modelga o'tilsa); **reja qatorining bajarilgani/bajarilmagani** runlarga emas, smena oxiridagi umumiy faktga (chop etilgan labellar) qarab aniqlanadi. Qoldiq keyingi smenaga **o'tmaydi**, hisobotda "bajarilmadi" bo'lib qoladi. Agar operator keyingi modelni boshlamasdan runni "Tugatish" bilan yopsa, u darhol to'xtatishi (sabab bilan) shart.
6. **Tugatmasdan chiqish:** operator ishni yakunlamay yoki topshirmay ilovadan chiqib ketsa, seans ochiq qoladi; u boshqa qurilmadan kira oladi, rahbar esa seansni yopishi mumkin (`handover.force`).
7. **Ishni yakunlash:** topshiriladigan odam bo'lmasa (kun oxiri): "Ishni yakunlash" → faol run tugatiladi, seans yopiladi, liniya *Operatorsiz*. Faol seansi bor operator oddiy "chiqish" qila olmaydi: avval topshiradi yoki ishni yakunlaydi.

### 4.4 Smena chegarasi
Smena tugaganda run va seans **avtomatik yopiladi**, liniya "To'xtagan" (sabab: "Smena tugadi", rejali) holatiga o'tadi va telefonda qabul qilish dialogi chiqadi; keyingi smena operatori o'z login/paroli bilan liniyani qabul qiladi (3C va 5.7). Keyingi smenada reja bo'lmasa ham dialog chiqadi va operator qabul qila oladi, lekin model ro'yxati bo'sh (to'xtalish ochilmaydi, vaqt "ish rejalashtirilmagan"). Hisobotlarda yozuvlar vaqt bo'yicha smenalarga bo'linadi. Eslatmalar va kechikish xabarlari yo'q (qaror).

### 4.5 Aloqa va ishonchlilik

| Holat | Xatti-harakat |
|---|---|
| Aloqa yo'q | Ekranda aniq belgi. Chop etish, boshlash, topshirish bloklanadi. To'xtatish/davom ettirish vaqt belgisi bilan telefonda saqlanadi va aloqa tiklanganda yuboriladi |
| Server holati o'zgargan | Server amalni rad etadi, ilova joriy holatni qayta yuklaydi |
| Ilova yopildi / telefon o'chdi | Holat serverda saqlanadi, qayta kirganda o'sha ekran, taymer davom etadi |
| Takror bosish | Har amal noyob kalit bilan yuboriladi, ikki marta bajarilmaydi |

### 4.6 Vaqt hisobi: liniya holati davrlari (qabul qilingan)
Vaqt taqsimotini (ish / to'xtalish / topshirish / boshlanmagan / operator yo'q / rejalashtirilmagan) seans, run va to'xtalish jadvallaridan keyin hisoblash xatoga moyil. Shuning uchun **`line_state_events`** jadvali yuritiladi: har bir holat o'zgarishida (`line_id`, `holat`, `sabab`, `run_id`, `session_id`, `boshlandi`, `tugadi`) bitta davr yoziladi, davrlar kesishmaydi va bo'shliq qoldirmaydi. Jonli panel vaqt chizig'i, hisobotlar va soatlik/smena hisobotlari shu jadvaldan olinadi. U seans/run/to'xtalish o'zgarishlari bilan **bir tranzaksiyada** yoziladi.

### 4.7 Server o'chiq bo'lganda (tiklash) (qabul qilingan)
Smena chegarasi, soatlik hisobot va avtomatik yopishlar rejalashtiruvchi (scheduler) orqali bajariladi. Server o'chiq bo'lsa, qayta ishga tushganda u o'tkazib yuborilgan chegaralarni **o'sha chegara vaqti bilan retroaktiv** bajaradi (run/seans yopiladi, "Smena tugadi" to'xtalishi chegara vaqtidan ochiladi). O'chiq turgan vaqt uchun alohida belgi ("tizim ishlamagan") hisobotda ko'rsatiladi.

---

---

## 5. Operator mobil ilovasi (Android)

### 5.1 Ekranlar

1. **Kirish** — login, parol va **sozlamalar (settings) ikonkasi**.
2. **Sozlamalar** — ikonka bosilganda parol so'raladi (`.env` dagi parol, serverda tekshiriladi); to'g'ri bo'lsa **liniya tanlanadi** (5.6).
3. **Model tanlash (bosh ekran)** — joriy smena rejasidagi modellar (faqat rejadagilar): model, reja, bajarilgan, qoldiq. Reja bo'lmasa ro'yxat bo'sh.
4. **Ish ekrani** (asosiy) — quyida.
5. **To'xtatish oynasi** — sabablar toifa bo'yicha, katta tugmalar.
6. **Qabul qilish dialogi** (kulrang qoplama, 5.7) va **topshirish formasi**.
7. **Tarix** — shu smenada chop etilgan labellar, to'xtalishlar.
8. **Chiqish** (faqat topshirgandan yoki ishni yakunlagandan keyin).

### 5.2 Ish ekrani

- Tepada: liniya, mahsulot, smena, taymer.
- Katta ko'rsatkich: **Bajarilgan / Reja** (masalan 342 / 500) va progress.
- Holat chizig'i: ISHLAYAPTI (yashil) / TO'XTAGAN (qizil, sabab va taymer) / TOPSHIRISH (sariq).
- Tugmalar (qo'lqop bilan bosiladigan katta):
  - **BOSHLASH** — tanlangan reja qatori bo'yicha run ochadi.
  - **Label tanlash** (radio-button) — liniyada bir nechta printer/label bog'lamasi bo'lsa (6.2); bitta bo'lsa ko'rsatilmaydi.
  - **CHOP ETISH** — tanlangan bog'lama bo'yicha N dona label (N operator tomonidan sozlanadi, 5.3).
  - **QAYTA CHOP ETISH** — oxirgi label yoki ro'yxatdan tanlangan label.
  - **TO'XTATISH** — sabab tanlanadi (majburiy).
  - **DAVOM ETTIRISH** — to'xtalishni yopadi.
  - **MODELNI ALMASHTIRISH** (ro'yxatdan boshqa modelni tanlash, sababsiz) / **TUGATISH** — joriy run yopiladi.
  - **TOPSHIRISH** — smena o'rtasida boshqa operatorga topshirish.
  - **ISHNI YAKUNLASH** — topshiriladigan odam bo'lmaganda (4.3).

### 5.3 Chop etish miqdori

- Ekranda "Chop etish miqdori" maydoni: `1` (standart), +/- tugmalar yoki son kiritish.
- Yuqori chegara serverdagi `.env` (`PRINT_BATCH_MAX`, masalan 50) orqali belgilanadi, xato kiritishdan himoya.
- Reja chegarasi: agar "oshib ketishi mumkin" belgilanmagan bo'lsa, qoldiqdan ko'p chop etishga ruxsat berilmaydi (ilova "Qoldiq: 12" deb miqdorni qisqartirishni taklif qiladi).
- Miqdor operator tanloviga qarab telefon xotirasida saqlanadi.

### 5.4 Oflayn / aloqa uzilishi

Chop etish majburiy va server orqali bo'lgani uchun, **aloqa yo'q paytda chop etib bo'lmaydi**. Shuning uchun:
- Aloqa uzilsa, ekranda aniq "Aloqa yo'q" belgisi, chop etish tugmasi bloklanadi.
- To'xtatish/davom ettirish tugmalari bosilishi mumkin: ular telefonda vaqt belgisi bilan saqlanadi va aloqa tiklangach yuboriladi. (Server vaqti bilan farq kichik bo'lgani uchun to'g'rilanadi.)
- To'liq oflayn rejim yo'q (chop etish bo'lmagani uchun bunday ish mantiqsiz).

### 5.5 Qurilma

- Zavod telefonlari: tavsiya — kiosk rejimi (faqat shu ilova), ekran uyg'oq turadi, ilova avtomatik yangilanadi (APK server orqali).
- Ekran ruxsati: portret, katta shrift, yorqin va aniq ranglar.

### 5.6 Sozlamalar ekrani va liniyani qurilmaga biriktirish

- Kirish ekranida sozlamalar ikonkasi. Bosilganda parol so'raladi.
- Parol serverning `.env` faylida (masalan `MOBILE_SETTINGS_PASSWORD`) saqlanadi va **server tomonida tekshiriladi**; u faqat sozlamalarga kirish uchun, model almashtirishga tegishli emas: parol APK ichida yozilmaydi, o'zgartirish uchun faqat serverni qayta ishga tushirish kerak.
- Parol to'g'ri bo'lsa **liniya tanlanadi** (faol liniyalar ro'yxati). Tanlov telefonda saqlanadi; liniyani qayta o'zgartirish uchun yana shu parol kerak.
- Sozlamalar ekranida **faqat liniya tanlanadi**, boshqa sozlama yo'q. Telefon aniq bir liniyaga biriktiriladi (zavod telefonlari); operator login qilganda liniya tanlamaydi.
- Parol noto'g'ri bo'lsa, urinishlar cheklanadi (xatolar jurnalga yoziladi).
- Aloqa bo'lmasa sozlamalarni ochib bo'lmaydi (parol serverda tekshirilgani uchun).

### 5.7 Liniyani qabul qilish dialogi (smena tugaganda va topshirishda)

Liniya "Topshirish kutilmoqda" yoki "Smena tugadi" holatiga o'tganda (server holati bo'yicha) telefonda:
- Butun ekran **kulrang** (qoplama) bo'ladi, ishlash tugmalari bloklanadi.
- O'rtada **dialog**: sarlavha ("Smena tugadi" yoki "Topshirish"), oldingi operator ismi, vaqt, **login va parol maydonlari**, **"Qabul qilish"** tugmasi.
- Dialog yopib bo'lmaydi (faqat "Qabul qilish"); sozlamalar ikonkasi (parol bilan) liniyani almashtirish uchun ochiq qoladi.
- Holat serverdan olinadi: ilova yopilsa yoki qayta ochilsa ham dialog qaytadi. Shu liniyaga biriktirilgan har bir telefonda bir xil ko'rinadi.
- Login/parol to'g'ri, lekin foydalanuvchida shu liniyaga ruxsat yo'q bo'lsa — rad etiladi.
- Oldingi operator o'sha telefonda tizimdan chiqarilgan bo'ladi, uning tokeni bu liniyada amal qilmaydi.
- Topshirishda uskuna "Muammo bor" belgilangan bo'lsa, "Qabul qilish" bloklanadi (8.2).

---

## 6. Label chop etish (eng muhim texnik qism)

### 6.1 Oqim

1. Operator "CHOP ETISH" bosadi (N dona).
2. Server tekshiradi:
   - liniya *Ishlayapti*mi, operator shu liniyaning faol operatorimi;
   - reja tekshiruvi (3B: smena vaqti, kun tasdiqlanganmi, model rejadami, reja versiyasi, chegara);
   - liniya uchun printer bog'lamasi borligi (operator tanlagan bog'lama).
3. **Labellar ketma-ket, bittalab chop etiladi** (bitta topshiriqda N ta emas). Har bir label uchun:
   1. Server DB tranzaksiyasida **unikal serial** oladi (prefix + kalendar sanasi bo'yicha hisoblagich, qulf bilan) va `labels` ga `pending` yozuv qo'shadi.
   2. Serverdagi shablon (joriy versiya) serial va model ma'lumotlari bilan to'ldiriladi va rasmga chiziladi.
   3. Windows printeriga alohida chop etish topshirig'i sifatida yuboriladi (tilga qarab: ZPL/TSPL RAW yoki GDI).
   4. Topshiriq xatosiz tugasa yozuv `printed` bo'ladi (hisob oshadi); xato yoki taym-aut bo'lsa `failed` bo'ladi (sabab yoziladi, hisob oshmaydi).
4. Birinchi xatoda qolgan labellar chop etilmaydi. Operator natijani ko'radi: "5 tadan 3 tasi chiqdi, xato: ...". Chop etish davomida progress ko'rsatiladi ("3 / 5").
5. Hisob = `printed` yozuvlar soni. Ekran har label tasdiqlangandan keyin yangilanadi.

### 6.2 Printerlar sahifasi (web) va chop etish

**Sahifa:** "liniya → printer → label" bog'lamalari ro'yxati. Huquq: `printers` (Ko'rish/Boshqarish).

**Qo'shish tartibi:**
1. Liniya tanlanadi.
2. Printer tanlanadi — **server kompyuteriga Windows'da o'rnatilgan printerlar ro'yxati** (Ethernet/TCP-IP port orqali ulangan Gainscha).
3. Label shabloni tanlanadi (label muharririda yaratilgan).
4. **Chop etish tili** tanlanadi: `Avto (aniqlangan: ZPL)` / `ZPL` / `TSPL` / `GDI`. Printer tanlanganda tizim drayverdan tilni aniqlab, shuni oldindan belgilaydi; foydalanuvchi uni o'zgartira oladi. Saqlashdan oldin "Test chop etish" bilan tekshirish mumkin.

**Qoidalar:**
- Bir liniyada **bir nechta** bog'lama bo'lishi mumkin (turli label yoki turli printer). Operator mobil ilovada **radio-button** orqali qaysi biri bilan chop etishni tanlaydi (oxirgi tanlov eslab qolinadi).
- Bitta printer bir nechta liniyaga bog'lanishi mumkin.
- Operator chop etganda printer va shablon shu bog'lamadan aniqlanadi; operator ularni o'zgartira olmaydi.
- Shablonlar ko'p bo'ladi; huquqi (`label-templates` — Boshqarish) bor foydalanuvchi istalgan paytda shablonni o'zgartira oladi. O'zgartirish **keyingi labellar**ga ta'sir qiladi; chop etilgan label qaysi shablon versiyasi bilan chiqqani `labels` da saqlanadi.
- Ro'yxatni yangilash tugmasi (yangi o'rnatilgan printerlarni ko'rish uchun).
- **Test chop etish** tugmasi — tanlangan shablon namuna ma'lumot bilan; hisobga kirmaydi, seriya hisoblagichini oshirmaydi.
- Printer holatini tekshirish yo'q (qaror).
- Windows'dan printer o'chirilsa/nomi o'zgarsa, bog'lama "Topilmadi" bo'ladi va operator shu bog'lama bilan chop eta olmaydi.
- Liniyada bog'lama bo'lmasa — ilovada "Printer sozlanmagan", chop etish bloklanadi.

**Chop etish tili (`print_language`):** reference loyihadagi mexanizm to'liq olinadi.
- Til bog'lama qo'shish/tahrirlash paytida tanlanadi. Windows drayveridan aniqlangan til (Zebra → ZPL, Gprinter/TSC/XPrinter → TSPL, qolganlari → GDI) standart qiymat sifatida taklif qilinadi, foydalanuvchi uni o'zgartira oladi. Til bog'lamada saqlanadi (bir printer turli liniyada turli til bilan bog'lanishi mumkin).
- Label har doim bitta server renderer bilan rasmga chiziladi; ZPL/TSPL uchun qora-oq bitmap sifatida yuboriladi, GDI uchun drayver orqali (6.7).
- **Gainscha GS-3405T PLUS** uchun til **TSPL** (reference loyiha Gainscha/Gprinter/XPrinter drayverlarini avtomatik TSPL deb aniqlaydi); prototipda tasdiqlanadi, kerak bo'lsa GDI ga o'tiladi. EZPL va ZPL kerak emas.

**Navbat:** har bir printer uchun server bitta umumiy navbat yuritadi (bir vaqtda bitta topshiriq); bir printerdagi bir nechta liniya labellari aralashib ketmaydi. Hisob har bir label o'z liniyasiga chiqqandan keyin yoziladi.

**Hisob aniqligi:** label Windows chop etish topshirig'i xatosiz tugagandan keyingina `printed` bo'ladi; xato yoki taym-aut bo'lsa hisob oshmaydi.

### 6.3 Seriya raqamini generatsiya qilish

**Format:** `PREFIX` + `YIL` + `OY` + `KUN` + `00001` + `RANDOM_HARF`

| Qism | Qoida |
|---|---|
| `PREFIX` | Modelning `prefix` maydoni (mahsulot turi kodi) |
| Yil | 1 ta harf, alifbo tartibida: 2026 = `D`, 2027 = `E`, 2028 = `F`, ... 2048 = `Z` |
| Oy | 1–9 raqam, 10 = `A`, 11 = `B`, 12 = `C` |
| Kun | 1–9 raqam, 10 dan boshlab alifbo tartibida: 10 = `A`, 11 = `B`, ... 31 = `V` |
| Tartib raqami | 5 xonali, nol bilan to'ldirilgan (`00001`). **Har kuni har bir prefix uchun qaytadan boshlanadi** (kuniga prefix bo'yicha max 99 999) |
| Tasodifiy harf | Oxirida `A–Z` dan 1 ta tasodifiy harf (mijoz talabi, sababi noma'lum) |

Misol: prefix `AB`, 2026-yil 27-oktyabr, 1-label → `AB` + `D` (2026) + `A` (oktyabr) + `R` (27-kun) + `00001` + `K` (tasodifiy) = `ABDAR00001K`.

**Texnik qoidalar:**
- Serial **global unikal** (`labels.serial` ustunida unique indeks): takrorlanish bazaning o'zida bloklanadi.
- Tartib raqami hisoblagichi `prefix + sana` bo'yicha yuritiladi, qulf bilan oshiriladi (parallel so'rovlarda takrorlanmaydi).
- Yil/oy/kun kodlari kodda alohida almashtiriladigan modul sifatida yoziladi.
- Hisoblagich `prefix` bo'yicha (model ID bo'yicha emas): o'chirib qayta yaratilgan model xuddi shu prefiks bilan shu kuni davom etadi va eski serial bilan to'qnashmaydi. Prefix birinchi labeldan keyin o'zgarmagani uchun bu barqaror.
- Yil harfi 2048 (`Z`) da tugaydi; 2049 uchun qoida keyin belgilanadi (masalan, `A` dan qayta boshlash).
- **Kun kodi va hisoblagich kalendar sanasi bo'yicha** (Asia/Tashkent, chop etilgan kun); tungi smenada yarim tundan keyin kun kodi va hisoblagich yangilanadi. Smena hisobotlari esa chop etish vaqti bo'yicha smenaga bog'lanadi.
- `failed` raqam qayta ishlatilmaydi (jismonan chiqqan bo'lishi mumkin), shuning uchun tartib raqamida bo'shliq qolishi mumkin; bu qabul qilingan. `failed` yozuvlar Labellar jurnalida sabab bilan ko'rinadi, hisobga kirmaydi. Qo'lda tuzatish (`failed` ni `printed` ga o'tkazish) birinchi versiyada yo'q.
- Hisoblagich 99999 dan oshsa (kuniga prefix bo'yicha): tizim xato beradi va chop etishni bloklaydi.

### 6.4 Qayta chop etish (reprint)

- **Mobil (operator):** joriy smenada shu liniyada chop etilgan **oxirgi 10 ta** label ro'yxatidan tanlaydi (kim chop etganidan qat'i nazar; faqat `printed` holatdagilar). Sabab ko'rsatiladi (buzildi, xira chiqdi, yirtildi, boshqa).
- **Web (eski labellar):** Labellar jurnalidan `labels.reprint` huquqi bor foydalanuvchi istalgan labelni qayta chop eta oladi.
- Server **shu seriya raqami bilan** qayta chop etadi (yangi serial olinmaydi).
- Hisob **oshmaydi** (u allaqachon bor).
- `label_reprints` ga yoziladi: kim, qachon, nima uchun, qaysi printerda.

### 6.5 Bekor qilish (void)

- Noto'g'ri mahsulot yoki xato chop etilgan label (ya'ni umuman hisobga olinmasligi kerak) uchun.
- Faqat `labels.void` huquqi bor foydalanuvchi (web "Labellar jurnali" orqali), sabab bilan, audit log'ga yoziladi. Hisob kamayadi.
- Operator reprint qila oladi, void qila olmaydi.

### 6.6 Printer xatosi

- Printer ulanmagan/xato → ilova xato ko'rsatadi, hisob oshmaydi.
- Operator "To'xtatish" bosib, sabab sifatida "Printer nosoz" ni tanlay oladi (tizimda tayyor sabab).

**Printer parametrlari (aniqlangan):**
- Gainscha GS-3405T PLUS, **300 DPI**, **termotransfer** (lenta bilan). Label o'lchami har bir shablonda **web UI'dan sozlanadi** (mm).
- Prototipda tekshiriladi: TSPL orqali chop etish natijasi, density/speed/gap qiymatlari, lenta va material.
- Seriya formati — 6.3 bo'limida yopilgan.

### 6.7 Reference loyihadan (`D:\premier\ref-main`) olinadigan qismlar

Reference loyiha ishlab turibdi, shuning uchun quyidagi mantiq **to'g'ridan-to'g'ri ko'chiriladi** (liniyaga xos biznes qismlari — eshik, klapan, radiator, GS code va h.k. — olinmaydi):

| Qism | Reference fayllar | Izoh |
|---|---|---|
| Render (rasm chizish) | `utils/label_v2_print.go`, `label_font_cache.go`, `label_v2_rotate.go` | Matn, shtrix-kod, QR, DataMatrix, rasm, chiziq, ramka, jadval; shrift keshi; etalon rasm testlari |
| ZPL/TSPL bitmap | `utils/label_v2_raw_print.go` | Monoxrom bitmap, density/speed/gap, burish |
| Til aniqlash | `utils/printer_language.go` | Drayverdan ZPL/TSPL/GDI |
| Windows chop etish | `utils/gdi_print_windows.go`, `raw_print_worker.go`, `print_workers_windows.go`, `print_pool_v2.go`, `local_printers.go`, `*.ps1` | Worker pool, Windows printerlar ro'yxati, RAW spool |
| Spool nazorati va qayta urinish | `docs/PRINT_OPS.md`, `label_v2_print.go` | JobId bo'yicha nazorat; qayta urinish faqat bayt ketmagani aniq bo'lganda; kech xatolikda avtomatik qayta chop etilmaydi |
| Chop etish hodisalari | `internal/store/r_print_v2_events.go` | Har urinish: render/submit vaqti, urinishlar, spool job id |
| Shablon API va saqlash | `internal/api/c_label_templates.go`, `internal/store/r_label_templates.go` | CRUD, nusxalash, preview, rasm yuklash, kesh |
| Printer sahifasi | `ui/src/pages/printers_v2.tsx`, `c_printers_v2.go` | Liniya/printer/shablon bog'lamalari, test chop etish, metrika |
| Label muharriri (UI) | `ui/src/components/label-editor/*`, `ui/src/lib/label-*.ts`, `ui/src/pages/label-template-editor.tsx` | Palitra, canvas, xossalar paneli, preview |
| Operator printer tanlovi | `serial-print-page-v2.tsx`, `mobile_line` | Radio-button bilan printer/shablon tanlash |

**Moslashtirish:**
- Shablon bizda liniyaga emas, mustaqil; liniyaga u `line_printers` orqali ulanadi (reference'da `label_templates.line_id` bor).
- Binding ro'yxati bizning ma'lumotlarga almashtiriladi (7.1).
- Hisob mantiqi (label = hisob) va serial generatsiyasi bizda yangi; reference'da bunday emas.
- Web UI uchun React stek bir xil, shuning uchun komponentlar deyarli o'zgarishsiz ko'chadi.
- Boshqa dasturlarga bog'liq qismlar (kamera, ONVIF, MSSQL) olinmaydi.

---

## 7. Label dizayn muharriri (Web)

### 7.1 Imkoniyatlar (reference muharriri to'liq olinadi)

- Shablon sozlamalari: nom, kenglik/balandlik (mm, UI'dan), DPI (standart **300**), chop etishda burish (0/90°), density, speed, gap, "printer sozlamasini ishlat", "faqat o'lcham".
- Elementlar (hammasi): **matn, shtrix-kod (EAN-13, Code128), DataMatrix, QR-kod, rasm/logo, gorizontal va vertikal chiziq, ramka, jadval** (qator/ustun, ustun kengliklari, har katakka alohida manba).
- Har elementda: joylashuv (mm), o'lcham, aylantirish (0/90/180/270), z-tartib, guruh.
- Matn: shrift (Arial, Segoe UI, Tahoma, Calibri, Consolas), o'lcham, qalinlik, tekislash, prefiks, sana formati.
- Ma'lumot manbai: har element **statik** (qo'lda matn) yoki **backend** (chop etishda serverdan keladigan o'zgaruvchi).
- Muharrir: palitradan sudrab qo'yish, zoom, 8 ta tutqich bilan o'lcham (burchaklar proporsiyani saqlaydi), ko'p tanlash, guruhlash/guruhdan chiqarish, strelkalar bilan surish, butun maketni surish/masshtablash, xossalar paneli, rasm yuklash.
- **Preview:** server haqiqiy chop etish renderini PNG sifatida qaytaradi (ekranda ko'ringan = qog'ozda chiqadigan).
- **Test chop etish:** printer bog'lamasi tanlanadi, hisobga kirmaydi.
- Shablon **versiyalari**: o'zgartirilganda yangi versiya; eski labellar qaysi versiya bilan chop etilganini biladi.
- Shablon mahsulotga emas, **liniya printer bog'lamasiga** biriktiriladi (6.2). Shablonni o'zgartirish huquqi: `label-templates` — Boshqarish.

**O'zgaruvchilar (binding) ro'yxati** (guruhlangan; reference ro'yxati bizning ma'lumotlarga almashtiriladi):

| Guruh | O'zgaruvchi | Ma'nosi |
|---|---|---|
| Model | `product.name`, `product.prefix`, `product.index1`, `product.index2`, `product.comment` | Model maydonlari |
| Mahsulot | `serial` | Unikal seriya |
| Sana | `today` (formatli), `now` (sana + soat), `shift` | Chop etish sanasi/vaqti, smena |
| Ishlab chiqarish | `line.name`, `operator.name`, `plan.no` | Liniya, operator, reja |
| Rasm | `brand_logo` (ixtiyoriy) | Logotip |

Sana formatlari: `DD.MM.YYYY`, `DD.MM.YY`, `DD/MM/YYYY`, `YYYY-MM-DD`, `YYYY-MM-DD HH24:MI`.

### 7.2 Texnik yondashuv

- Dizayn JSON: `{version, elements[]}`; koordinatalar mm'da.
- **Bitta server renderer** preview va chop etish uchun: shu rasm ZPL (`^GFA`), TSPL (`BITMAP`) yoki GDI orqali yuboriladi. Brauzer canvas'i faqat tahrir uchun, haqiqiy natija serverdan olinadi.
- Shriftlar loyiha bilan birga (masalan Consolas), serverga bog'liq emas.
- Render natijasi etalon rasmlar bilan testlanadi.

### 7.3 Til masalasi

- Label matni **faqat lotin harflarida**.

**Muhokama uchun:**
- Label namunasi **yo'q**: dizayn reference'dagi muharrir logikasi bilan admin tomonidan UI'da yaratiladi.
- Shtrix-kod, QR va DataMatrix nimani kodlashi muharrirda element bog'lamasi bilan tanlanadi (qo'shimcha talab yo'q).
- Mijoz (xaridor) talabi bormi (GS1, maxsus format)?

---

## 8. Topshirish (handover) — operator almashinuvi

Bir vaqtda bir liniyada **faqat bitta** faol operator. Topshirish aniq bir operatorga yo'naltirilmaydi: liniyaga ruxsati bor (`user_lines`) **har qanday operator** qabul qila oladi.

### 8.1 Oqim
1. Chiquvchi operator "Topshirish" bosadi.
2. Forma: joriy model, shu seansda chop etilgan soni (avtomatik), **uskuna holati** (`Soz` / `Muammo bor` + izoh), chek-list, erkin izoh.
3. `handover` yaratiladi, liniya *Topshirish kutilmoqda*, "Topshirish" to'xtalishi ochiladi, chop etish bloklanadi.
4. Telefonda qabul qilish dialogi (5.7) chiqadi: qabul qiluvchi ma'lumotni ko'radi, o'z login/parolini kiritadi va "Qabul qilish" bosadi.
5. Qabul qilinganda bir tranzaksiyada: chiquvchining seansi yopiladi, yangisi ochiladi, "Topshirish" to'xtalishi yopiladi, liniya **topshirishdan oldingi holatiga avtomatik qaytadi** (ishlayotgan bo'lsa *Ishlayapti*, to'xtagan bo'lsa o'sha sabab bilan *To'xtagan*).
6. Keyingi labellar va to'xtalishlar yangi operator nomida yoziladi.

### 8.2 Uskunada muammo bo'lganda
- Uskuna holati `Muammo bor` bo'lsa, qabul qiluvchi topshirishni **qabul qila olmaydi** ("Qabul qilish" tugmasi bloklangan, muammo izohi ko'rinadi).
- Muammo hal etilgach, topshirish ma'lumotida holat `Soz` ga o'zgartiriladi (kim o'zgartira olishi: chiquvchi operator yoki `handover.force` huquqi bor rahbar; izoh bilan, `handover_events` ga yoziladi).
- Holat `Soz` bo'lgandan keyingina qabul qilish mumkin.
- Qabul qiluvchi, chek-list yoki holat bo'yicha e'tirozi bo'lsa, izoh qoldirib topshirishni rad eta oladi (`handover_events`); topshirish kutilayotgan holatda qoladi va chiquvchi/rahbarga ko'rinadi.
- Muammo davom etayotgan vaqt "Topshirish" emas, **"Uskuna muammosi" (rejasiz)** to'xtalishi sifatida hisoblanadi (tasdiqlangan).

### 8.3 Boshqa holatlar
| Holat | Yechim |
|---|---|
| Chiquvchi xato bosdi | Topshirishni bekor qiladi, to'xtalish yopiladi, avvalgi holat |
| Hech kim qabul qilmayapti | Topshirish kutilayotgan holatda qoladi; rahbar jonli panelda ko'radi va kerak bo'lsa majburan yopadi |
| Rahbar majburan yopadi | Qabul qiluvchini ko'rsatadi yoki liniyani *Operatorsiz* qiladi; audit log |

### 8.4 Chek-list
Chek-list keyingi bosqichda ko'rib chiqiladi. Birinchi versiyada topshirish formasi: uskuna holati (Soz / Muammo bor), joriy soni (avtomatik) va izoh. Jadval (`handover_checklist_items`) keyin qo'shiladi.

### 8.5 Yagona qabul qilish mexanizmi
Topshirish (ish vaqtida) va smena almashinuvi (smena oxirida) uchun telefonda **bir xil dialog** (5.7) ishlatiladi. Farqi: sabab ("Topshirish" yoki "Smena tugadi"), uskuna holati va izoh faqat topshirishda bo'ladi, smena oxirida talab qilinmaydi.

---

## 9. To'xtalish (downtime)

### 9.1 Oqim
- "To'xtatish" → toifa → sabab (majburiy) → agar sabab "izoh majburiy" bo'lsa izoh → tasdiqlash.
- To'xtalish ochiladi, holat *To'xtagan*, taymer serverda ketadi, chop etish bloklanadi.
- "Davom ettirish" → to'xtalish yopiladi, holat *Ishlayapti*.
- **To'xtalish davomida operator sababni o'zgartira oladi:** avvalgi interval eski sabab bilan yopiladi, yangisi yangi sabab bilan ochiladi (hisobotda vaqt to'g'ri sabab bo'yicha bo'linadi). To'xtalish yopilgandan keyin sababni faqat tegishli huquqli foydalanuvchi (rahbar) tuzatadi, audit log bilan.

### 9.2 Eng qisqa to'xtalish (liniya bo'yicha)
- Har bir liniyada `min_downtime_seconds` sozlanadi (0 = hammasi yoziladi).
- Operator to'xtatib, shu chegaradan tezroq davom ettirsa, yozuv `ignored` deb belgilanadi: hisobotda ko'rinmaydi va vaqt ish vaqtiga qo'shiladi, lekin bazada audit uchun qoladi.
- Chegara faqat operator qo'lda ochgan to'xtalishlarga ta'sir qiladi (topshirish va tizim to'xtalishlariga emas).

### 9.3 Sabablar va toifalar
Admin boshqaradi, har sabab uchun tur (`planned` / `unplanned`) va "izoh majburiy" belgisi.

| Toifa | Misol sabablar | Tur |
|---|---|---|
| Tanaffus | Obed, choyxona | Rejali |
| Texnik xizmat | Rejali ta'mirlash, tozalash | Rejali |
| Topshirish | Topshirish, Smena tugadi (tizim yaratadi) | Rejali |
| Uskuna | Avariya, sozlash, printer nosoz, uskuna muammosi | Rejasiz |
| Material | Xomashyo yo'q, komplektatsiya | Rejasiz |
| Sifat | Sifat tekshiruvi, sozlash | Rejasiz |
| Tashkiliy | Reja yo'q, buyruq kutish | Rejasiz |
| Boshqa | Izoh majburiy | Rejasiz |

Hisobotlarda rejali va rejasiz to'xtalish alohida ko'rsatiladi.

---

## 10. Web UI (admin va rahbar)

### 10.1 Umumiy qoidalar
- Faqat **kompyuter ekrani**. Ekran o'lchami turlicha bo'lishi mumkin, shuning uchun interfeys qat'iy pikselga emas, **moslashuvchan** (fluid) quriladi: 1366×768, 1920×1080 va 2560×1440 da sinab ko'riladi; katta televizor uchun TV rejim.
- Faqat o'zbek (lotin) tili; vaqt zonasi `Asia/Tashkent`; sana `DD.MM.YYYY HH:mm`; davomiylik `1 s 23 daq`.
- **Yorug' / qorong'i** tema.
- Menyu foydalanuvchi huquqlariga qarab filtrlanadi. Ruxsatsiz sahifaga kirilsa "403 Ruxsat yo'q" (server ham rad etadi). Kirgandan keyin birinchi ruxsat etilgan sahifa ochiladi.
- Foydalanuvchi o'z parolini o'zgartira olmaydi, profil sahifasi yo'q; faqat "Chiqish".
- Jadvallarda qidiruv, saralash, sahifalash (yoki virtual ro'yxat), kerak joyda Excel (XLSX) eksport. PDF yo'q.
- Huquqlar **sahifa bo'yicha** (Ko'rish / Boshqarish).

### 10.2 Menyu tuzilmasi

| Bo'lim | Sahifa | Route huquqi |
|---|---|---|
| Boshqaruv | Jonli panel (+ TV rejim) | `dashboard` |
| Ishlab chiqarish | Reja (oylik jadval) | `plans` |
| | Reja bajarilishi (dashboard) | `plans` |
| Hisobotlar | Hisobotlar | `reports` |
| Ma'lumotnomalar | Modellar | `products` |
| | Liniyalar | `lines` |
| | Smenalar | `shifts` |
| | To'xtalish sabablari | `downtime-reasons` |
| Label | Label shablonlari (+ muharrir) | `label-templates` |
| | Printerlar (bog'lamalar, chop etish navbati, metrika) | `printers` |
| Tizim | Foydalanuvchilar | `users` |
| | Telegram | `telegram` |

Audit log **sahifasi** birinchi versiyada yo'q (audit yozuvlari bazada saqlanadi; sahifa keyin qo'shilishi mumkin).

### 10.3 Jonli panel (`dashboard`)
- **Yuqorida:** hozirgi smena (nomi, vaqti), jami chiqarilgan (smena), ishlayotgan / to'xtagan liniyalar soni, jami to'xtalish vaqti.
- **Liniya kartochkalari** (WebSocket orqali jonli):
  - rangli holat: yashil (ishlayapti), qizil (to'xtagan), sariq (topshirish / smena almashinuvi), kulrang (operatorsiz / reja yo'q);
  - joriy model va operator ismi;
  - reja / fakt, progress, foiz;
  - to'xtagan bo'lsa: sabab va ishlayotgan taymer;
  - oxirgi soatda chiqarilgani.
- Kartochka bosilganda **liniya tafsiloti**: smena vaqt chizig'i (ishlagan / to'xtagan / topshirish / boshlanmagan bo'laklar), smenadagi to'xtalishlar ro'yxati (sabab, davomiylik), modellar bo'yicha chiqarilgan son, oxirgi labellar.
- Sana va smena tanlash: o'tgan smena holatini ko'rish.
- **TV rejim:** menyusiz to'liq ekran, katta kartochkalar, avtomatik yangilanish, ekran o'lchamiga moslashadi. Alohida havola (huquq: `dashboard`).

### 10.4 Reja (`plans`)
3B-bo'limga muvofiq: liniya tanlash, oylik jadval (modellar × kunlar, har katakda 2 smena uchun reja/fakt), "oshib ketishi mumkin" belgisi, kun/oy tasdiqlash, Excel import/export, shablondan to'ldirish. Alohida **Reja bajarilishi** sahifasi: kun va smena bo'yicha reja va fakt, liniyalar kesimida.

### 10.5 Ma'lumotnoma sahifalari
- **Modellar:** prefix, nom, index1, index2, izoh; qidiruv prefix va nom bo'yicha; qo'shish / tahrirlash / yumshoq o'chirish; Excel import (oldindan tekshiruv) va export; "o'chirilganlarni ko'rsatish".
- **Liniyalar:** jadval, qo'shish / tahrirlash, faol / arxiv, `min_downtime_seconds`.
- **Smenalar:** joriy jadval, "hozirgi smena" indikatori, yangi jadval (kuchga kirish sanasi bilan), kelajakdagi o'zgarishlar va tarix.
- **To'xtalish sabablari:** toifalar va sabablar, tur (rejali / rejasiz), "izoh majburiy".

### 10.6 Label bo'limi
- **Shablonlar:** ro'yxat (nom, o'lcham, oxirgi o'zgarish), yaratish, nusxalash, muharrir (7-bo'lim), preview.
- **Printerlar:** bog'lamalar (liniya, Windows printer, shablon, til), qo'shish tartibi, til aniqlash, test chop etish, server printerlar ro'yxatini yangilash, Windows chop etish navbati, **chop etish metrikasi** (kunlik muvaffaqiyat / xato, o'rtacha vaqt, xatolar ro'yxati).

### 10.7 Tizim bo'limi
- **Foydalanuvchilar:** ro'yxat, yaratish, tahrirlash, parolni o'rnatish, bloklash, huquqlar paneli, liniyalarni biriktirish.
- **Telegram:** chatlar ro'yxati, tasdiqlash, hisobot turi checkbox'lari, test xabar (12-bo'lim).
- **Sozlamalar sahifasi yo'q** (qaror). Umumiy sozlamalar serverdagi `.env` faylida (quyida) yoki kodda belgilangan qiymat sifatida turadi.

### 10.8 Reference'dan olinadigan qismlar

| Sahifa | Reference |
|---|---|
| Qobiq (sidebar, top nav, jadval, kartochka, toast, tema) | `components/layout/*`, `ui/*`, `theme-provider` |
| Reja grid | `production_plan_month_grid`, `production_plan*.tsx` |
| Smenalar | `production_shifts.tsx` |
| Label muharriri va ro'yxat | `label-editor/*`, `label-template-editor.tsx`, `label-templates.tsx` |
| Printerlar, metrika, navbat | `printers_v2*.tsx`, `printer-v2-queue-panel` |
| Foydalanuvchilar, huquqlar | `users.tsx`, `user_id.tsx` |

Yangi yoziladi: jonli panel va TV rejim, hisobotlar, to'xtalish / topshirish / seans bilan bog'liq hamma narsa, Telegram, liniyalar va to'xtalish sabablari sahifalari.

---

## 11. Hisobotlar (web sahifa, filtrlar bilan)

Zavodda hozir hisobot namunasi yo'q. Birinchi versiyada quyidagi **asosiy to'plam** quriladi; hisobotlarning aniq shakli (ustunlar, grafiklar) tizim ishga tushib, haqiqiy ma'lumot yig'ilgach, ma'lumotlarga qarab sozlanadi. Huquq: bitta `reports`.

### 11.1 Umumiy filtrlar
Davr (bugun / kecha / hafta / oy / ixtiyoriy), **smena**, **liniya** (ko'p tanlash), **mahsulot** (ko'p tanlash), **operator**, to'xtalish **turi / toifasi / sababi**.

### 11.2 Hisobotlar (bitta sahifada bo'limlar)

| # | Bo'lim | Mazmuni |
|---|---|---|
| 1 | **Ishlab chiqarish** | Liniya → mahsulot → reja, chiqarilgan, bajarilish %, reja ustidan |
| 2 | **To'xtalishlar** | Liniya, boshlanish, tugash, **davomiylik**, sabab, toifa, tur, operator, izoh |
| 3 | **To'xtalish tahlili** | Sabab bo'yicha jami vaqt va soni (Pareto), liniya taqqoslash, rejali / rejasiz |
| 4 | **Smena xulosasi** | Tanlangan smena: hamma liniya, mahsulotlar, to'xtalish, vaqt taqsimoti |
| 5 | **Soatlik dinamika** | Soat bo'yicha chiqarilgan (grafik + jadval) |
| 6 | **Operatorlar** | Operator bo'yicha chiqarilgan, ish vaqti, kirish / chiqish |
| 7 | **Labellar jurnali** | Seriya, mahsulot, vaqt, operator, qayta chop etishlar, bekor qilinganlar; seriya bo'yicha qidiruv |
| 8 | **Topshirishlar** | Kim kimga, qachon, uskuna holati, izoh, smena oxiri qabullari |

- Har bir bo'limda: jadval, jami qator, grafik (kerakli joyda), **Excel (XLSX)** eksport, drill-down (masalan, to'xtalish qatoridan tafsilotga). PDF yo'q.
- Label bekor qilish (`labels.void`) faqat "Labellar jurnali" dan, sabab bilan.
- Keyinroq: OEE (Availability × Performance × Quality), nosozlik (brak) hisoboti.

### 11.3 Hisob-kitob qoidalari
- *Chiqarilgan* = `labels` (`printed`); `voided` va qayta chop etish (`reprint`) hisobga olinmaydi.
- *To'xtalish davomiyligi* = tugash − boshlanish; hali ochiq bo'lsa — hozirgacha; smena chegarasida bo'linadi. `ignored` (eng qisqa chegaradan qisqa) to'xtalishlar chiqmaydi.
- *Bajarilish %* = chiqarilgan / reja.
- **Vaqt taqsimoti** (smena kesimida): smena vaqti = ish + rejali to'xtalish + rejasiz to'xtalish + topshirish / smena tugadi + boshlanmagan + operator yo'q + ish rejalashtirilmagan.
- *Availability* (keyin) = (smena vaqti − rejasiz to'xtalish) / (smena vaqti − rejali to'xtalish).

---

## 12. Telegram xabarlari

### 12.1 Umumiy g'oya
- Tizimda **bitta Telegram bot** (token serverning `.env` faylida, masalan `TELEGRAM_BOT_TOKEN`).
- Foydalanuvchi botni o'z **guruhiga** qo'shadi yoki botga **shaxsiy chatda** `/start` yozadi. Kod yoki buyruq kerak emas.
- Chat web UI'da guruh yoki chat **nomi** bilan ro'yxatda paydo bo'ladi.
- Ruxsat **faqat hisobot turiga** beriladi (checkbox). Liniya bo'yicha filtr yo'q: har bir hisobot turi **barcha liniyalarni** qamrab oladi.
- Bot faqat xabar yuboradi (buyruqlarga javob bermaydi).

### 12.2 Chatni ro'yxatga olish va tasdiqlash

| Hodisa | Natija |
|---|---|
| Bot guruhga qo'shildi / shaxsiy chat boshlandi | `telegram_chats` ga yozuv, holat **`pending`** (tasdiqlanmagan) |
| Admin web UI'da chatni faollashtiradi | Holat `active`; tanlangan hisobotlar yuboriladi |
| Bot guruhdan chiqarildi | Holat `removed`, sozlamalar saqlanadi, xabar yuborilmaydi |
| Foydalanuvchi botni bloklagan (shaxsiy chat) | Holat `blocked` |
| Guruh supergroup'ga aylandi (chat id o'zgardi) | Server yangi id'ni avtomatik moslashtiradi |
| Guruh nomi o'zgardi | Nom yangilanadi |

**Xavfsizlik:** botni istalgan odam o'z guruhiga qo'sha oladi, shuning uchun yangi chatga **hech narsa yuborilmaydi**, admin uni tasdiqlamaguncha (`pending`).

### 12.3 Web sahifa: Telegram
- **Chatlar ro'yxati:** nom (guruh yoki chat nomi), tur, holat, qo'shilgan sana, oxirgi yuborilgan xabar, oxirgi xato.
- Chat ochilganda **hisobot turlari** checkbox ro'yxati (12.4). Tanlangan turlar shu chatga yuboriladi.
- Amallar: faollashtirish / to'xtatish, **test xabar yuborish**, chatni ro'yxatdan olib tashlash.
- Route huquqi: `telegram` (Ko'rish / Boshqarish). Barcha o'zgarishlar audit log'ga yoziladi.

### 12.4 Hisobot turlari (5 ta)

| # | Hisobot turi | Qachon yuboriladi | Mazmun |
|---|---|---|---|
| 1 | **Operator liniyaga kirishi va chiqishi** | Seans ochilganda va yopilganda (hodisa) | Liniya, operator ismi, kirdi / chiqdi, vaqt (smena oxirida avtomatik chiqish ham) |
| 2 | **Soatlik chiqarish** | Har soat boshida (10:00, 11:00, ...), smena davomida | Har bir liniya uchun o'tgan soatda chiqarilgan mahsulotning **umumiy soni** (chiqarmagan liniyaga 0) |
| 3 | **Smena hisoboti** | Smena tugagach **darhol** | Har bir liniya bo'yicha qaysi mahsulotdan qancha chiqarilgani |
| 4 | **Smena topshirish va qabul qilish** | Hodisa bo'lganda | Topshirish boshlandi, qabul qilindi (kim kimga), bekor qilindi / majburan yopildi; smena oxirida keyingi operator liniyani qabul qilgani |
| 5 | **Reja bajarilishi** | Smena tugagach | Har bir liniya bo'yicha ko'rsatgich: reja, fakt, foiz, bajarildi / bajarilmadi |

Hamma matnlar o'zbek (lotin) tilida; hodisa xabarlarida **operator ismi** ko'rsatiladi. To'xtalish xabarlari, printer xatosi, kunlik xulosa va reja o'zgargani xabari ro'yxatda yo'q.

### 12.5 Yuborish mexanizmi
- Server Telegram'dan yangilanishlarni **long polling** (`getUpdates`) orqali oladi: zavod serveriga tashqaridan ulanish kerak emas, faqat `api.telegram.org` ga chiqish kerak.
- Xabarlar **`telegram_outbox`** navbatiga yoziladi; alohida worker yuboradi, xatoda qayta urinadi, Telegram cheklovlariga (guruhga daqiqada ~20 xabar) rioya qiladi.
- **Eskirish muddati yo'q:** internet uzilib tiklangandan keyin ham barcha xabarlar yuboriladi (vaqt belgisi xabar matnida ko'rsatiladi).
- Soatlik hisobotlar uchun server rejalashtiruvchisi ishlaydi; smena hisoboti va reja bajarilishi smena chegarasidagi avtomatik jarayon tugashi bilan hosil bo'ladi.
- Bir xil hodisa uchun takror xabar yuborilmaydi. Chop etish, hisob va ishlab chiqarish Telegram xatolariga bog'liq emas.
- Faqat guruh va shaxsiy chat qo'llab-quvvatlanadi (kanallar yo'q).

### 12.6 Ochiq masala
- Reja bajarilishi hisobotida har liniya uchun **bitta ko'rsatgich** (reja, fakt, foiz, bajarildi/bajarilmadi) deb olindi; bajarilmagan modellar ro'yxati kerak bo'lsa, qo'shiladi.

---

## 13. Backend API (guruhlar)

| Guruh | Vazifa |
|---|---|
| `auth` | login, token yangilash, chiqish |
| `users`, `lines`, `shifts`, `products`, `downtime-reasons`, `printers`, `checklist` | admin CRUD |
| `plans` | reja yaratish/o'zgartirish/e'lon qilish, kun bo'yicha ro'yxat |
| `label-templates` | shablon CRUD, versiya, preview, test chop etish |
| `operator/session` | liniyaga kirish/chiqish, joriy holat |
| `operator/runs` | boshlash, tugatish, keyingi modelga o'tish |
| `operator/labels` | chop etish (N dona), qayta chop etish |
| `operator/downtimes` | to'xtatish, davom ettirish |
| `operator/handover` | topshirish, qabul qilish, rad etish |
| `supervisor/*` | majburan yopish, label void, tuzatishlar |
| `reports/*` | hisobotlar + eksport |
| `telegram` | chatlar ro'yxati, tasdiqlash, ruxsatlar (hisobot turi), test xabar; bot long polling worker |
| `live` | WebSocket: liniya holati o'zgarishlari |

**Texnik qoidalar:**
- Bir vaqtda ikkita faol operator/run bo'lishi bazada cheklov (unique) bilan ta'minlanadi.
- Barcha o'zgartiruvchi so'rovlar idempotent (takror bosishdan himoya: so'rov kaliti).
- Barcha tuzatishlar audit log'ga.
- Xato xabarlari o'zbek tilida.

---

## 14. Xavfsizlik, ishonchlilik, zaxira

### 14.1 Tarmoq
- Tizim faqat **lokal tarmoqda** ishlaydi. Web va mobil ilova serverga **IP manzil bilan, oddiy HTTP** orqali ulanadi (HTTPS qaror qilingan emas).
- Server IP manzili **o'zgarmas** bo'lishi shart (statik yoki DHCP rezerv), chunki ilova IP bilan ulanadi. Server manzili Android ilovaning build sozlamasida; manzil o'zgarsa yangi APK kerak.
- Android 9+ oddiy HTTP'ni bloklaydi, shuning uchun ilovada **faqat shu server IP uchun** cleartext ruxsati (network security config) beriladi.
- HTTP'da tokenlar shifrlanmaydi: tarmoq izolyatsiyalangan bo'lishi, Wi-Fi himoyalangan bo'lishi va Windows Firewall faqat lokal tarmoqdan kerakli portlarni ochishi tavsiya etiladi.
- Telegram uchun serverdan `api.telegram.org` ga chiqish kerak: serverda internet **bor** (telefonlar esa faqat lokal tarmoqda).

### 14.2 Server (Windows 11)
- Backend Windows xizmati sifatida admin akkaunt bilan ishlaydi (printerlar shu akkaunt uchun ko'rinishi uchun). Keyinchalik kam huquqli alohida akkaunt tavsiya etiladi.
- Server qayta yoqilganda PostgreSQL va backend **o'zi ishga tushadi**.
- Uyqu (sleep/hibernate) o'chirilgan; Windows Update qayta ishga tushirishi ish soatlaridan tashqarida (faol soatlar sozlanadi), avtomatik qayta yuklash o'chiriladi.
- Server soati yagona vaqt manbai: Windows vaqt sinxronizatsiyasi ishlayotganini nazorat qilish.

### 14.3 Ishonchlilik va zaxira
- UPS **yo'q**: elektr uzilsa server o'chadi va ishlab chiqarish to'xtaydi. UPS (kamida server va tarmoq qurilmalari uchun) qat'iy tavsiya etiladi.
- Qo'lda zaxira jarayoni yo'q: server uzilganda ish to'xtatiladi. Yoqilgach tizim holatini tiklaydi (4.7), o'chiq vaqt hisobotda "tizim ishlamagan" bo'ladi.
- **Backup:** PostgreSQL avtomatik `pg_dump`; UPS yo'qligi sababli kuniga bir martadan **tez-tez** (masalan, har 6 soatda) va boshqa diskka/kompyuterga nusxa; tiklashni sinash.
- Monitoring: server holati, disk, printer navbati. Log fayllari aylantiriladi (rotatsiya), chunki log katta bo'lib ketishi mumkin.
- Parol siyosati, noto'g'ri urinishlarni cheklash (2.4, 5.6).

---

## 15. Bosqichlar (yo'l xaritasi)

| Bosqich | Mazmuni | Natija |
|---|---|---|
| **0. Tayyorgarlik** | Talablarni yakunlash, DB sxemasi, API shartnomasi, ekran eskizlari, **Gainscha GS-3405T PLUS bilan aloqani sinash (prototip)** | Tasdiqlangan hujjatlar |
| **1. Poydevor** | Backend: auth, huquqlar, ma'lumotnomalar, audit yozuvlari; Web: kirish va ma'lumotnoma sahifalari | Admin ma'lumot kirita oladi |
| **2. Reja** | Web: reja jadvali (oshirib chiqarish belgisi bilan), publish | Admin reja tuza oladi |
| **3. Label dizayn + chop etish** | Label muharriri, shablon, seriya generatori, printer xizmati, test chop etish | Label haqiqiy printerda chiqadi |
| **4. Operator ilovasi — asosiy** | Login, reja ko'rish, boshlash, chop etish (N dona), qayta chop etish, to'xtatish/davom | Operator ishlay oladi |
| **5. Topshirish va smena almashinuvi** | Handover oqimi, qabul qilish dialogi, smena chegarasidagi avtomatik jarayon, majburan yopish (chek-list keyin) | Smena almashinuvi |
| **6. Jonli panel + hisobotlar** | Dashboard, hisobotlar (1–8), filtrlar, eksport | Siz kerakli ma'lumotni ko'rasiz |
| **7. Telegram** | Bot, chatlar, hisobot turi ruxsatlari, navbat, 5 ta hisobot | Xabarlar keladi |
| **8. Sinov va barqarorlik** | Yuklama, xato holatlari, backup/tiklash, kiosk sozlash, o'qitish | Pilot uchun tayyor |
| **9. Pilot** | 1–2 liniyada real ishlatish | Fikr-mulohazalar, tuzatishlar |
| **10. Joriy etish** | Hamma liniyalarda | Ishlab chiqarishda |
| **Keyin** | Nosozlik (brak) hisobi, OEE, chek-list, audit log sahifasi, bot buyruqlari | — |

**Eng xavfli (avval tekshiriladigan) joylar:**
1. Gainscha GS-3405T PLUS bilan chop etish (TSPL, kerak bo'lsa GDI), job tugashini aniqlash, label o'lchami va DPI → **0-bosqichda prototip** (reference chop etish kodi bilan).
2. Label dizayni va haqiqiy chop etish natijasi mosligi.
3. Wi-Fi barqarorligi (operator tajribasi).

---

## 16. Testlash

- **Biznes qoidalar (unit):** bitta faol operator, bitta faol run, reja chegarasi, seriya unikalligi (parallel so'rovlarda), vaqt hisobi (smena chegarasi, yarim tun).
- **End-to-end:** reja → ish boshlash → chop etish → to'xtatish → davom → topshirish → hisobot.
- **Printer:** haqiqiy qurilmada ketma-ket chop etish, qog'oz tugashi, tarmoq uzilishi.
- **Telefon:** past tarmoq, ilovani yopib ochish, ekran o'chishi.
- **Pilot:** real operatorlar bilan, qo'lda hisob bilan taqqoslash (haqiqatan sanalgan soni = tizimdagi son?).

---

## 17. Ochiq savollar — umumiy ro'yxat

**A. Hisob va chop etish** — hal qilingan (6.1, 6.3, 6.4): serial kuni = kalendar sanasi; N ta label ketma-ket, bittalab; `failed` raqam qayta ishlatilmaydi (bo'shliq qabul qilindi); operator oxirgi 10 ta labelni qayta chop eta oladi.

**B. Vaqt hisobi** — hal qilingan: model almashtirish sababsiz va oraliq to'xtalishsiz (4.3); `line_state_events` jadvali (4.6); server o'chganda retroaktiv tiklash (4.7).

**C. Infratuzilma** — hal qilingan (14-bo'lim): oddiy HTTP, IP manzil bilan, faqat lokal tarmoq; Windows 11, admin akkaunt; UPS yo'q; vaqt Windows sinxronizatsiyasidan; server uzilsa ish to'xtaydi; printer Gainscha GS-3405T PLUS.

**D. Loyiha** — hal qilingan: bitta repozitoriy (`backend/`, `web/`, `mobile/`, `docs/`); reference kodini ko'chirishda egalik/litsenziya muammosi yo'q.

**Hal qilingan:** serverda internet bor (Telegram ishlaydi); printer 300 DPI termotransfer, label o'lchami UI'dan sozlanadi; label namunasi yo'q, dizayn muharrirda yaratiladi.

**Hal qilingan:** shtrix-kod va DataMatrix/QR elementlari backend ma'lumotlarini (o'zgaruvchilarni) ko'rsatadi; nimani ko'rsatishi label yaratish paytida muharrirda element bog'lamasi (`binding`) orqali tanlanadi (7.1). Wi-Fi qoplamasi barqaror.

**Keyinga qoldirilgan:** topshirish chek-listi, "Reja bajarilishi" hisobotida bajarilmagan modellar ro'yxati, audit log sahifasi, OEE va nosozlik (brak) hisobi.

---

## 18. Keyingi qadam

1. 17-bo'limdagi ochiq savollarga javob berish, shundan keyin bu hujjatni yakunlash.
2. **0-bosqich:** DB sxemasi (SQL migratsiyalar), API shartnomasi, ekran eskizlari (operator ilovasi va asosiy web sahifalar), repozitoriy tuzilmasi, reference kodini ajratib olish rejasi.
3. **Birinchi vertikal kesim (prototip):** bitta liniya uchun reja → model tanlash → label chop etish (haqiqiy Gainscha) → hisob → jonli panel. Shu bilan eng xavfli joy (printer) erta tekshiriladi.
4. Keyin 15-bo'limdagi bosqichlar bo'yicha davom etamiz.
