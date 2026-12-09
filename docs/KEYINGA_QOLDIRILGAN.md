# Keyinga qoldirilgan masalalar

Bu ro'yxat `REJA.md` muhokamasida **birinchi versiyaga kiritilmagan**, lekin keyin ko'rib chiqilishi mumkin bo'lgan masalalarni yig'adi. Biror masala kerak bo'lib qolsa, `REJA.md` ga qo'shiladi va shu yerdan o'chiriladi.

## Hisobot va tahlil
- [ ] **OEE** (Availability × Performance × Quality) hisoboti. Formula `REJA.md` 11.3 da yozilgan.
- [ ] **Nosozlik (brak) hisobi:** nosozlik turlari (`defect_types`), nosozlik yozuvlari, label bilan bog'lash.
- [ ] **PDF eksport** (hozir faqat XLSX).
- [ ] **Audit log web sahifasi** (yozuvlar bazada saqlanadi, sahifa yo'q).

## Operator jarayoni
- [ ] **Topshirish chek-listi** (`handover_checklist_items`): punktlar mazmuni aniqlanmagan.
- [ ] Smenalar orasida **bo'shliq** va smenadan keyin **qo'shimcha vaqt** (hozir smenalar bir-biriga ulanadi).
- [ ] **3 smenali liniya** (tuzilma tayyor: `shift_schedules`, interfeys 2 ta bilan).
- [ ] `failed` labelni qo'lda `printed` ga o'tkazish (jismonan chiqqan bo'lsa).
- [ ] Reja o'zgarishini WebSocket orqali ilovaga oldindan ko'rsatish (hozir faqat chop etish paytida dialog).

## Foydalanuvchilar va huquqlar
- [ ] **Huquq shablonlari** (tez belgilash uchun).
- [ ] Foydalanuvchining **o'z parolini o'zgartirishi** (hozir faqat admin).
- [ ] Backend xizmati uchun **kam huquqli Windows akkaunti** (hozir admin akkaunt).

## Telegram
- [ ] Qo'shimcha xabar turlari: to'xtalish boshlandi/tugadi, printer xatosi, kunlik xulosa, reja o'zgargani.
- [ ] "Reja bajarilishi" xabarida **bajarilmagan modellar ro'yxati**.
- [ ] **Kanallar** (channel) qo'llab-quvvatlash.
- [ ] **Bot buyruqlari** (masalan `/holat`).
- [ ] Smena tugashi oldidan eslatma va kechikkan topshirish xabari (hozir qaror: yo'q).

## Tizim va infratuzilma
- [ ] **Sozlamalar sahifasi** (UI): kirish xavfsizligi (urinishlar soni, token muddati), soatlik hisobot vaqti, qayta chop etish ro'yxati hajmi. Hozir `.env` yoki kodda.
- [ ] **HTTPS** (ichki sertifikat). Hozir oddiy HTTP, faqat lokal tarmoq.
- [ ] **UPS** (zaxira quvvat): qat'iy tavsiya, hozir yo'q.
- [ ] **Liniya guruhlari** (sex/uchastka) va **qurilmalar reestri** (qaysi telefon qaysi liniyada).
- [ ] **EZPL** (Godex'ning o'z tili): printer Gainscha bo'lgani uchun kerak emas.
- [ ] Serial yil harfi **2049-yildan** (2048 = `Z`): qoida belgilanmagan.

## Label muharriri va chop etish (3-bosqichda qoldirilgan)
- [ ] GDI chop etish tili (drayver orqali, PowerShell worker); hozir faqat TSPL va ZPL
- [ ] Muharrirda jadval elementi (renderer qo'llaydi, UI yo'q), guruhlash, ko'p tanlash, butun maketni surish/masshtablash
- [ ] Spool kuzatuvchisi (uzoq navbatdagi topshiriqni fonda kuzatish) va chop etish worker pool'i; hozir printer boshiga bitta topshiriq va qisqa tekshiruv
- [ ] Render natijasi uchun etalon rasm testlari

## Operator jarayoni (4-bosqichda qoldirilgan)
- [ ] "Ish rejalashtirilmagan" holat davri (`not_planned`): hozircha rejasi yo'q smenada operator "Boshlanmagan" holatida hisoblanadi
- [ ] Chop etish partiyasi server qayta ishga tushganda tiklanmaydi (yarim qolgan labellar xato deb belgilanadi)
- [ ] Web'dan operator seansini majburan yopish (`handover.force`) va to'xtalish sababini keyin tuzatish: topshirish bosqichi bilan birga
- [ ] Qabul qilish dialogida rahbar nomidan qabul qiluvchini ko'rsatish (hozir faqat majburan yopish va bekor qilish)
- [ ] Smena jadvali o'zgarganda (effective_from) chegarani qayta hisoblash: scheduler joriy jadval bo'yicha ishlaydi

## Android ilova (4-bosqichda qoldirilgan)
- [ ] Aloqa uzilganda to'xtatish/davom ettirishni telefonda vaqt belgisi bilan saqlab, keyin yuborish (hozir uzilganda barcha amallar bloklanadi; server vaqt belgisini qabul qilmaydi)
- [ ] Ilova ikonkasi, APK imzolash (release), kiosk rejimi va APK ni server orqali yangilash
- [ ] Tarix ekrani (shu smenadagi labellar va to'xtalishlar), uskuna holatini ilovada o'zgartirish tarixi
- [ ] Qurilmada (haqiqiy telefon) va Gainscha bilan sinov, turli ekran o'lchamlari

## Jonli panel va TV (6-bosqichda qoldirilgan)
- [x] TV uchun uzoq muddatli kirish: bajarildi — har TV uchun alohida kalit (`/tv?key=...`), faqat jonli panelni ko'rsatadi, bekor qilinadi (Jonli panel → TV kalitlari)
- [ ] O'tgan smenada liniya kartochkasida joriy holat o'rniga smena yakuniy holati; "ish rejalashtirilmagan" va "tizim ishlamagan" davrlarini panel kartochkasida ko'rsatish
- [ ] Panelda ko'p liniyali (20+) TV maketini real ekranda sozlash

## Hisobotlar (6-bosqichda qoldirilgan)
- [ ] Drill-down: hisobot qatoridan tafsilotga o'tish (masalan, to'xtalish qatoridan o'sha vaqtdagi holat chizig'iga)
- [ ] To'xtalish davomiyligini keyin tuzatish (rahbar, audit bilan) va tuzatilgan to'xtalishlar belgisi
- [ ] "Ish rejalashtirilmagan" vaqt guruhi smena xulosasida (hozircha "Operator yo'q" ga qo'shiladi)
- [ ] Grafiklar: faqat soatlik dinamika (ustunli) va Pareto (ulush chizig'i) bor; liniyalar taqqoslash grafigi
- [ ] Katta hajmda (yillar) hisobotlar tezligini tekshirish va kerak bo'lsa indekslar

## Telegram (7-bosqichda qoldirilgan)
- [ ] Haqiqiy bot tokeni bilan sinov (guruh, shaxsiy chat, bloklash, supergroup'ga ko'chish): hozircha faqat soxta Bot API bilan tekshirilgan
- [ ] Bajarilmagan modellar ro'yxatini reja bajarilishi xabariga qo'shish (REJA 12.6)
- [ ] Soatlik xabarni faqat ish bo'lgan soatlarda yuborish (hozir har soat, 0 bilan)
- [ ] Bot tokeni va xabar tilini web'dan ko'rish/almashtirish (hozir faqat `.env`)

## Barqarorlik va joriy etish (8-bosqichda qoldirilgan)
- [ ] Xizmatni haqiqiy Windows SCM'da o'rnatib sinash (`server.exe install` administrator huquqini talab qiladi; hozircha `debug` rejimida sinalgan)
- [ ] Kam huquqli alohida xizmat akkaunti (REJA 14.2); hozir `LocalSystem` yoki ko'rsatilgan akkaunt
- [x] Ogohlantirishlarni tashqariga yuborish: bajarildi — Telegram'da 6-hisobot turi "Tizim ogohlantirishlari" (disk <10%/<5%, zaxira eskirgan/olinmagan/xato, printer xatolari, qotgan labellar; paydo bo'lganda, tiklanganda va har 24 soatda eslatma). E-pochta yo'q
- [ ] Vaqt sinxronizatsiyasini tizimning o'zida kuzatish (hozir faqat qo'llanmada `w32tm`)
- [ ] Printer navbati monitoringi (Windows spool): hozir faqat chop etilmoqda/xato labellar soni
- [ ] Kiosk rejimi va APK'ni server orqali yangilash (Android)
- [ ] Haqiqiy printer, qog'oz/lenta tugashi, tarmoq uzilishi va telefon sinovlari (pilotdan oldin)

