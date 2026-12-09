# MES (Premier) — to'liq ishlash logikasi va bog'liqliklar

> Manba: kod (`backend/`, `web/`, `mobile/`). `REJA.md` bilan farq bo'lsa, **kod haqiqat**. Chizmalar Mermaid formatida (VS Code "Markdown Preview Mermaid", GitHub yoki Obsidian'da ochiladi).

## Mundarija
1. Umumiy ko'rinish
2. Arxitektura
3. Go paketlari bog'liqligi
4. Ishga tushish ketma-ketligi
5. Ma'lumotlar modeli
6. Liniya holatlari (state machine)
7. Biznes oqimlari (A–J)
8. API endpointlar
9. Xato kodlari
10. Muhim qoidalar
11. REJA.md bilan farqlar

---

## 1. Umumiy ko'rinish

MES — ishlab chiqarish liniyalarida **yorliq (label) chop etish orqali** mahsulot sonini hisoblaydigan tizim. Operator telefonda (Android) smena boshlaydi, modelni tanlaydi va yorliq chop etadi; har bitta chop etilgan yorliq = 1 dona mahsulot. Rahbariyat web panel, TV ekran, hisobotlar va Telegram orqali kuzatadi.

| Qism | Texnologiya |
|---|---|
| Backend `backend/` | Go 1.26, Gin, pgx v5 (ORM yo'q, oddiy SQL), JWT, bcrypt, zerolog, gorilla/websocket, excelize |
| Baza | PostgreSQL 17 (`btree_gist`), migratsiyalar `backend/internal/db/migrations/0001..0006`, startda avtomatik |
| Web `web/` | React 19, TypeScript, Vite, Tailwind 4, TanStack Query, react-router |
| Mobil `mobile/` | Kotlin, Jetpack Compose, OkHttp (`uz.premier.mes`) |
| Chop etish | Windows spooler RAW, TSPL/ZPL bitmap (Gainscha GS-3405T) |
| Integratsiya | Telegram Bot API, `pg_dump`/`pg_restore`, Windows service (SCM) |

Barcha vaqt UTC'da saqlanadi, `Asia/Tashkent`da ko'rsatiladi. Til — faqat o'zbekcha.

---

## 2. Arxitektura

```mermaid
flowchart LR
  subgraph Klientlar
    MOB["Mobil (Android)<br/>operator"]
    WEB["Web panel<br/>admin / rahbar"]
    TV["TV ekran<br/>/tv?key="]
  end

  subgraph Backend["Go server (server.exe, Windows service MESServer)"]
    API["httpapi<br/>Gin router + h_*.go"]
    OP["opflow<br/>liniya state machine"]
    PS["printsvc<br/>serial + batch"]
    LP["labelprint<br/>render + TSPL/ZPL + spool"]
    RP["reports<br/>8 hisobot + XLSX"]
    HUB["live.Hub<br/>WebSocket"]
    TG["telegram<br/>poll + outbox + alerts"]
    BK["backup<br/>pg_dump"]
    SCH["scheduler<br/>smena chegarasi"]
  end

  DB[("PostgreSQL 17")]
  SPL["Windows spooler<br/>→ termoprinter"]
  TGA["Telegram Bot API"]
  FS["backups/ papkasi"]

  MOB -- "REST /api (JWT)" --> API
  WEB -- "REST /api (JWT)" --> API
  WEB -- "WS /api/live" --> HUB
  TV -- "WS + tv_ token" --> HUB
  API --> OP
  API --> RP
  API --> LP
  OP --> PS --> LP
  OP & PS & RP & TG & BK & SCH --> DB
  LP --> SPL
  TG <--> TGA
  BK --> FS
  SCH --> OP
  OP -. "Notify" .-> HUB
  OP -. "Notify" .-> TG
  PS -. "Notify" .-> HUB
```

Prodda Go server `web/dist`ni ham o'zi uzatadi (SPA, `serveWeb`). Dev'da Vite (5173) `/api`ni `localhost:8080`ga proksi qiladi.

---

## 3. Go paketlari bog'liqligi

```mermaid
flowchart TD
  main["cmd/server/main.go"]
  config
  db
  auth
  backup
  httpapi
  opflow
  printsvc
  labelprint
  serial
  shift
  reports
  telegram
  live

  main --> config
  main --> db
  main --> auth
  main --> backup
  main --> httpapi
  httpapi --> opflow
  httpapi --> printsvc
  httpapi --> labelprint
  httpapi --> reports
  httpapi --> telegram
  httpapi --> live
  httpapi --> backup
  httpapi --> config
  httpapi --> auth
  httpapi --> shift
  opflow --> printsvc
  opflow --> shift
  printsvc --> labelprint
  printsvc --> serial
  reports --> shift
  telegram --> reports
  telegram --> shift
```

**Callback'lar** (`httpapi.New` ichida ulanadi, shu sababli `opflow` ↔ `live`/`telegram` o'rtasida import sikli yo'q):
- `Op.Notify` va `Print.Notify` → ikkalasi ham `Hub.Poke()` + `Tg.Poke()` ni chaqiradi.
- `Tg.Alerts` → `srv.alerts` (tizim ogohlantirishlari).
- `cmd/loadtest` faqat `config` va `db`ni import qiladi, serverga HTTP/WebSocket orqali ulanadi.

**Web:** `App.tsx` → `pages/*` → `api.ts` (REST) va `live.ts` (WebSocket).
**Mobil:** `Ui.kt` → `AppViewModel` → `Api` (OkHttp) → `/api/...`; `Store` (SharedPreferences).

---

## 4. Ishga tushish ketma-ketligi

`backend/cmd/server/main.go`, funksiya `run`.

```mermaid
sequenceDiagram
  participant M as main.run
  participant C as config
  participant D as PostgreSQL
  participant O as opflow
  participant W as supervise() workerlar
  M->>C: Load() (.env, 4 ta ota papkagacha qidiradi)
  M->>M: logger + time.Local
  M->>D: connectWithRetry (3 daqiqagacha)
  M->>D: db.Migrate (embedded SQL)
  M->>D: ensureSuperadmin (.env dan)
  M->>M: httpapi.New (+backup)
  M->>O: RecoverPending → pending yorliqlar = failed
  M->>O: Recover → o'tkazilgan smena chegaralari, system_down
  M->>W: scheduler (RunScheduler)
  M->>W: jonli panel (Hub.Run)
  M->>W: telegram (Tg.Run)
  M->>W: zaxira nusxa (Backup.Run)
  M->>M: HTTP server
```

Har bir worker panic bo'lsa **5 soniyadan keyin qayta ishga tushadi**. Windowsda `service_windows.go` SCM orqali ishlaydi (PostgreSQL'ga bog'liq, xatodan keyin qayta ishga tushadi). CLI: `server.exe [run|install|uninstall|start|stop|status|debug|version]`.

---

## 5. Ma'lumotlar modeli

```mermaid
erDiagram
  users ||--o{ user_permissions : "ruxsatlar"
  users ||--o{ user_lines : "kira oladigan liniyalar"
  lines ||--o{ user_lines : ""
  lines ||--|| line_status : "jonli holat"
  lines ||--o{ line_state_events : "holat tarixi"
  lines ||--o{ line_printers : "printer biriktirish"
  label_templates ||--o{ line_printers : ""
  label_templates ||--o{ label_template_versions : "snapshot"

  lines ||--o{ plan_days : ""
  plan_days ||--o{ plan_items : "kun/smena/model"
  products ||--o{ plan_items : ""

  lines ||--o{ line_sessions : "operator seansi"
  users ||--o{ line_sessions : ""
  line_sessions ||--o{ runs : ""
  plan_items ||--o{ runs : ""
  runs ||--o{ labels : "yorliqlar"
  labels ||--o{ label_reprints : ""
  labels ||--o{ print_events : "chop urinishlari"

  runs ||--o{ downtimes : ""
  downtime_categories ||--o{ downtime_reasons : ""
  downtime_reasons ||--o{ downtimes : ""
  fault_types ||--o{ downtimes : "nosozlik"
  line_sessions ||--o{ handovers : "from/to"
  handovers ||--o{ handover_events : ""

  telegram_chats ||--o{ telegram_chat_types : "hisobot turlari"
  telegram_chats ||--o{ telegram_outbox : ""
```

Alohida jadvallar: `serial_counters (prefix, counter_date)`, `shift_schedules`, `tv_tokens`, `audit_log`, `idempotency_keys`, `system_heartbeat`, `schema_migrations`.

**Muhim jadvallar:**

| Jadval | Vazifasi |
|---|---|
| `line_status` | Har liniyaga **bitta** jonli qator (`state`, `run_id`, `session_id`, `operator_id`). Barcha operatsiyalarda `SELECT … FOR UPDATE` qulfi shu qatorda. |
| `line_state_events` | Holat davrlari (vaqt kitobi). GiST `EXCLUDE` — bir liniyada davrlar kesishmaydi; bitta ochiq davr. |
| `line_sessions` | Operator seansi; liniyada bitta ochiq. `end_reason`: handover/finish/forced/shift_end. |
| `runs` | Bitta model bo'yicha ish; liniyada bitta `running`. |
| `labels` | `serial` global unikal; mahsulot nomi/prefiksi snapshot qilinadi. `status`: pending/printed/failed/voided. |
| `plan_items` | Reja; `version` har tahrirda oshadi (telefon reja o'zgarganini shu bilan biladi). |
| `downtimes` | To'xtashlar; `source`: operator/handover/system; `ignored`; `fault_id`, `resolution`. |
| `handovers` | Smena topshirish; bitta `pending`; `prev_*` — oldingi holat snapshot'i. |

> **Fakt (ishlab chiqarilgan soni) hech qayerda saqlanmaydi** — har doim `count(labels WHERE status='printed')` (`runs.plan_item_id` orqali).

---

## 6. Liniya holatlari (state machine)

`backend/internal/opflow/state.go` (`transition`), `ops.go`, `handover.go`, `scheduler.go`.

```mermaid
stateDiagram-v2
  [*] --> no_operator
  no_operator --> waiting: StartSession
  waiting --> running: StartRun
  running --> running: StartRun (model almashtirish, to'xtashsiz)
  running --> stopped: StartDowntime / FinishRun(sabab bilan)
  stopped --> running: Resume (run bor)
  stopped --> waiting: Resume (run yo'q)
  stopped --> stopped: ChangeDowntimeReason
  running --> waiting: PLAN_CHANGED (run not_completed)
  waiting --> no_operator: FinishSession
  running --> no_operator: FinishSession
  stopped --> no_operator: FinishSession

  waiting --> handover: StartHandover
  running --> handover: StartHandover
  stopped --> handover: StartHandover
  handover --> waiting: Accept (oldingi holat waiting edi)
  handover --> running: Accept (oldingi holat running edi)
  handover --> stopped: Accept (oldingi holat stopped edi, sabab/nosozlik saqlanadi)
  handover --> waiting: CancelHandover / ForceCancel (restoreAfterHandover: oldingi holatga qaytadi, seans o'zgarmaydi)
  handover --> no_operator: ForceClose (supervisor)
  waiting --> no_operator: ForceClose
  running --> no_operator: ForceClose
  stopped --> no_operator: ForceClose

  waiting --> shift_end: scheduler (smena tugadi)
  running --> shift_end: scheduler
  stopped --> shift_end: scheduler
  shift_end --> waiting: Accept (yangi smena operatori, yangi seans)
```

- Accept va Cancel'da liniya **oldingi holatiga** (`prev_*`) qaytadi — diagrammadagi `waiting` faqat misol; `restoreAfterHandover` running/stopped'ni ham tiklaydi.
- `not_planned` holati sxemada bor, lekin `opflow` uni hosil qilmaydi (keyinga qoldirilgan).
- `system_down` — `line_status` holati emas, faqat **`line_state_events` tarixidagi yopiq davr**. `Recover` server o'chiq turgan oraliqni (`system_heartbeat` oralig'i > 60 s) shu davr bilan belgilaydi (`markSystemDown`), keyin oldingi holat o'sha joydan davom etadi. Agar shu oraliqda smena chegarasi o'tgan bo'lsa, `system_down` chegaragacha yoziladi va `shiftEnd` orqaga sana bilan bajariladi.

---

## 7. Biznes oqimlari

### A. Autentifikatsiya va ruxsatlar
Fayllar: `httpapi/h_auth.go`, `middleware.go`, `h_users.go`, `auth/*`.

```mermaid
sequenceDiagram
  participant K as Klient
  participant A as httpapi
  participant D as DB
  K->>A: POST /api/auth/login {login, password, client}
  A->>A: rate limit (5 xato / login+IP → 5 daqiqa blok)
  A->>D: user (case-insensitive)
  A->>A: bcrypt tekshiruv
  alt client = mobile
    A->>A: "mobile" ruxsati bormi?
  end
  A-->>K: JWT HS256 (12 soat, uid + tv)
  K->>A: har so'rov: Authorization: Bearer
  A->>D: userni qayta yuklash (faol? token_version mos?)
  A->>A: ruxsat tekshiruv (superadmin = hammasi)
```

- Ruxsat kalitlari: marshrutlar (`dashboard, plans, reports, products, lines, shifts, downtime-reasons, label-templates, printers, users, telegram, mobile`) — `view`/`manage`; amallar (`labels.void, labels.reprint, handover.force, plans.lock`) — faqat manage.
- Foydalanuvchi o'zida yo'q ruxsatni boshqaga bera olmaydi. Foydalanuvchi o'chirilmaydi, **bloklanadi**. `token_version` oshsa eski tokenlar yaroqsiz.
- **TV token** (`tv_…`, SHA-256 hash): faqat `GET /dashboard`, `/dashboard/lines/:id`, `/live`, `/meta/config`.
- Superadmin `.env`dan (`SUPERADMIN_LOGIN/PASSWORD`) yaratiladi.

### B. Reja hayot sikli
Fayllar: `httpapi/h_plans*.go`, `opflow/plan.go`.

```mermaid
flowchart LR
  E["Admin: PUT /plans/cell<br/>(applyCell)"] -->|"plan_items.version++"| D{"Kun qulfmi<br/>yoki o'tganmi?"}
  D -- ha --> X["Tahrir rad etiladi"]
  D -- yo'q --> S["Saqlandi"]
  S --> L["POST /plans/lock<br/>(plans.lock, ≤63 kun)"]
  L --> LK["plan_days.status = locked"]
  LK --> OPR["Operator faqat qulflangan<br/>kun rejasi bilan ishlaydi"]
  OVR["dayOver: kunning barcha smenalari tugadi"] --> AUTO["Avtomatik qulf hisoblanadi"]
```

- Miqdor 0 → qator o'chadi (run bo'lsa 0 qilinadi).
- Excel import/eksport: validate → `apply` (`h_plans_xlsx.go`).
- Kechki smena rejasi ertalabgacha ochiq qoladi (`dayOver`).

### C. Operator oqimi
Fayllar: `opflow/ops.go`, `print.go`; mobil `AppViewModel.kt`.

```mermaid
sequenceDiagram
  participant T as Telefon
  participant A as httpapi
  participant O as opflow
  participant D as DB
  T->>A: login (client=mobile)
  T->>A: POST session/start
  A->>O: StartSession
  O->>D: withLine: lock line_status
  alt ochiq seans boshqada
    O-->>T: 409 LINE_BUSY
  else holat handover/shift_end
    O-->>T: 409 ACCEPT_REQUIRED
  else
    O->>D: line_sessions INSERT; state = waiting
  end
  T->>A: POST runs/start {item_id, version}
  A->>O: StartRun → checkPlanItem
  O->>D: closeRun(eski) → runs INSERT; state = running
  loop har 3 s
    T->>A: GET /operator/state
    A-->>T: Snapshot (reja, run, to'xtash, printerlar, oxirgi 10 yorliq)
  end
  T->>A: POST downtimes/start | reason | resume
  T->>A: POST runs/finish
  T->>A: POST session/finish
```

`withLine` (`state.go`): tranzaksiya ochadi → `line_status` qatorini `FOR UPDATE` bilan qulflaydi → funksiyani bajaradi → commit → `Notify`. `transition()` ochiq `line_state_events` davrini yopib, yangisini ochadi.

**StartRun tekshiruvlari** (`checkPlanItem`): smena joriymi, qator shu smenaniki, kun qulflangan, `version` mos. Qoldiq 0 bo'lsa `PLAN_DONE` (overplan ruxsat etilmasa). Model almashtirish to'xtash hosil qilmaydi.

**To'xtash:**
- `StartDowntime` / `FinishRun` → `stopReason`: tizim sabablarini rad etadi; izoh majburiy bo'lsa talab qiladi; `requires_fault` bo'lsa `resolveFault` (mavjud nosozlik yoki yangi nom).
- `Resume` → `closeWithResolution`: nosozlik sababi bo'lsa ≥3 belgili yechim shart (`RESOLUTION_REQUIRED`).
- `closeDowntime`: operator to'xtashi liniyaning `min_downtime_seconds` dan qisqa bo'lsa `ignored` bo'ladi, to'xtash davri o'chiriladi va oldingi davr qayta ochiladi (vaqt ish vaqti sanaladi).

Barcha yozuvchi POST'lar `Idempotency-Key` (UUID) bilan keladi — takroriy so'rov ikki marta bajarilmaydi.

### D. Chop etish konveyeri
Fayllar: `opflow/print.go`, `printsvc/printsvc.go`, `labelprint/*`, `serial/*`.

```mermaid
sequenceDiagram
  participant T as Telefon
  participant O as opflow.StartPrint
  participant P as printsvc.PrintBatch
  participant L as labelprint.Print
  participant D as DB
  participant S as Windows spooler
  T->>O: POST /operator/print {copies}
  O->>O: egasi? state=running? limit? boshqa chop faolmi?
  O->>O: checkPlanItem (reja o'zgargan bo'lsa)
  alt reja o'zgargan
    O->>D: run → not_completed(plan_changed); state=waiting
    O-->>T: 409 PLAN_CHANGED
  else qoldiq yetmaydi
    O-->>T: 409 PLAN_LIMIT
  else
    O-->>T: 202 {job_id}
  end
  O->>P: goroutine
  loop har yorliq uchun
    P->>P: Guard: liniya hamon shu runni bajaryaptimi?
    P->>D: TX: serial_counters++ → serial yasash → labels INSERT (pending)
    P->>L: Print(Job)
    L->>L: PNG render → TSPL/ZPL bitmap
    L->>L: printer qulfi, printer erishiladimi
    L->>S: RAW job
    L->>S: job tiqilib qolmaganini tekshirish
    alt muvaffaqiyat
      P->>D: labels = printed, printed_at; print_events
    else xato
      P->>D: labels = failed, error; print_events
      P->>P: batch to'xtaydi
    end
  end
  loop har 600 ms
    T->>O: GET /operator/print/jobs/:id
  end
```

- **Serial:** `PREFIX + yilHarfi + oyKodi + kunKodi + 5 xonali hisoblagich + tasodifiy harf` (masalan `ABDAR00001K`; yil kodi 2026 = D … 2048 = Z). Hisoblagich `(prefix, sana)` bo'yicha tranzaksiyada oshadi.
- `AC-FILE*` nomli soxta printerlar PNG/TSPL'ni `backend/print_preview/` ga yozadi (haqiqiy printersiz test).
- **Reprint** (`Reprint`): faqat joriy smenadagi oxirgi 10 ta chop etilgan yorliq; **o'sha serial**, `label_reprints` yoziladi, son oshmaydi.
- **Void** (web): `UPDATE … WHERE status='printed'` + audit; son kamayadi.
- **Test chop** (`/printers/test`): hisoblagichga tegmaydi, sonmaydi.

### E. Smena topshirish (handover)
Fayl: `opflow/handover.go`.

```mermaid
sequenceDiagram
  participant A as Chiquvchi operator
  participant O as opflow
  participant B as Kiruvchi operator (telefon, tokensiz)
  participant S as Supervisor
  A->>O: StartHandover {equipment ok|problem, note}
  O->>O: prev_* ga oldingi holatni saqlash
  O->>O: ochiq to'xtashni yopish; tizim to'xtashi (handover | equipment_problem)
  O-->>B: /mobile/line-state → kulrang overlay
  alt B qabul qiladi
    B->>O: POST /handover/accept {login, password}
    alt uskuna muammoli
      O-->>B: 409 EQUIPMENT_PROBLEM
    else o'zi o'ziga
      O-->>B: 409 SELF_HANDOVER
    else
      O->>O: eski seans = handover; yangi seans; handover = accepted
      O->>O: restoreAfterHandover (oldingi holat, sabab, nosozlik)
      O-->>B: yangi token
    end
  else B rad etadi
    B->>O: POST /handover/reject {note}
    O->>O: faqat handover_events yoziladi; pending qoladi
  end
  A->>O: CancelHandover
  S->>O: ForceCancel (forced) / ForceClose / SetEquipment(force)
```

`SetEquipment` ok ↔ problem almashtirganda tizim to'xtash sababi ham almashadi.

### F. Smena chegarasi va tiklanish
Fayl: `opflow/scheduler.go`.

```mermaid
flowchart TD
  T["RunScheduler: har 15 s Tick"] --> HB["system_heartbeat yangilanadi"]
  HB --> Q["Ochiq seanslar → firstBoundary<br/>(keyingi smena tugashi)"]
  Q -->|chegara o'tgan| SE["shiftEnd (kerak bo'lsa orqaga sana bilan)"]
  SE --> a["kutilayotgan handover bekor"]
  a --> b["to'xtash va run yopiladi (shift_end)"]
  b --> c["seans tugaydi"]
  c --> d["tizim to'xtashi 'shift_end'; state = shift_end"]
  d --> N["Keyingi smena operatori: Accept → waiting"]

  R["Startda Recover"] --> G{"heartbeat oralig'i > 60 s?"}
  G -- yo'q --> TK["Tick"]
  G -- ha --> B{"Ochiq seans bo'yicha smena chegarasi o'tganmi?"}
  B -- yo'q --> SD1["markSystemDown(cut → hozir): yopiq system_down davri,<br/>oldingi holat hozirdan davom etadi"]
  B -- ha --> SD2["markSystemDown(cut → chegara) + shiftEnd(chegara)"]
  SD1 --> TK
  SD2 --> TK
```

### G. Jonli panel
Fayllar: `live/hub.go`, `httpapi/h_dashboard.go`, `web/src/live.ts`.

```mermaid
flowchart LR
  CH["Holat/yorliq o'zgardi"] --> NO["Notify"] --> PK["Hub.Poke"]
  PK --> DB300["300 ms yig'ish (debounce)"]
  TK["Ticker: DASHBOARD_REFRESH_SECONDS (5)"] --> BLD
  DB300 --> BLD["liveBuild: joriy smena + dashboardData"]
  BLD --> BC["Barcha WebSocket klientlarga yuborish"]
  NEW["Yangi klient ulandi"] -->|"kesh < 2 s bo'lsa"| BC
  WEBC["Web: socket uzilsa"] --> POLL["Har 5 s GET /dashboard"]
```

`dashboardData`: liniya holati, reja (smena bo'yicha `planned_qty` yig'indisi), fakt (oyna ichidagi `printed`), oxirgi soat, to'xtash soniyalari (`line_state_events`dan). Snapshot **bir marta** quriladi va hammaga tarqatiladi.

### H. Hisobotlar
Fayllar: `reports/*`, `httpapi/h_reports*.go`.

Sakkiz hisobot: `production`, `downtimes`, `downtime-analysis`, `shift-summary`, `hourly`, `operators`, `labels`, `handovers`. Har biri smena oynalarini (`windows()`) massiv sifatida SQLga beradi (`winCTE`), shu sababli vaqt smena chegarasida aniq bo'linadi. Eksport (`/:name/export`) xuddi shu jadvaldan XLSX yasaydi. Filtrlar: `from, to` (≤93 kun), `shift, lines, products, operator, category, reason, kind, status, q, limit, offset`.

### I. Telegram
Fayllar: `telegram/service.go`, `scan.go`, `alerts.go`.

```mermaid
flowchart TD
  P["pollLoop: getUpdates (25 s long poll)"] --> H["HandleUpdate: chat → pending / removed / blocked"]
  H --> ACT["Admin chatni faollashtiradi + hisobot turlari<br/>session, hourly, shift, handover, plan, system"]
  SC["scanLoop: har 5 s yoki Poke"] --> EV["activated_at dan keyingi hodisalar"]
  EV --> ENQ["Enqueue → telegram_outbox (dedupe_key)"]
  AL["CheckAlerts: har 1 daqiqa"] --> ENQ
  ENQ --> SN["senderLoop: har 2 s"]
  SN --> RL["~18 xabar/daqiqa har chatga"]
  RL --> API["sendMessage"]
  API -- 429 --> W["retry_after kutish"]
  API -- 403 --> RM["chat removed/blocked"]
  API -- 4xx --> FL["failed (doimiy)"]
  API -- 5xx/tarmoq --> BO["backoff"]
```

Ogohlantirishlar (`system` turi): disk <10% (ogohlantirish) / <5% (kritik); zaxira yo'q/eski/xato; 15 daqiqada ≥3 printer xatosi; 3 daqiqadan ortiq `pending` yorliq. Holat **xotirada** saqlanadi (2 ketma-ket tekshiruv — tasdiqlash/tozalash; 24 soatda takror). Uzun xabar ~3800 belgida bo'linadi.

### J. Zaxira nusxa
`backup/backup.go`: yuklangandan ~2 daqiqa keyin, so'ng har `BACKUP_INTERVAL_HOURS` (6) soatda `pg_dump -Fc` → `pg_restore --list` bilan tekshirish → `BACKUP_COPY_DIR` ga nusxa → `BACKUP_KEEP_DAYS` (14) dan eskilarni o'chirish (kamida 3 ta qoladi). `POST /api/system/backup` qo'lda ishga tushiradi (faqat superadmin). Tiklash: `deploy/restore.ps1`.

---

## 8. API endpointlar

Router: `backend/internal/httpapi/server.go`.

| Guruh | Endpointlar | Ruxsat |
|---|---|---|
| Ochiq | `GET /api/health`, `POST /auth/login`, `POST /mobile/settings`, `GET /mobile/lines`, `GET /mobile/line-state`, `POST /handover/accept`, `POST /handover/reject` | — (accept/reject login+parol bilan) |
| Auth | `GET /auth/me`, `/meta/{permissions,config,lines,products,downtime-reasons,faults}` | login |
| Foydalanuvchilar | `/users` GET/POST/PUT | `users` |
| Liniyalar | `/lines` GET/POST/PUT, `POST /:id/archive` | `lines` |
| Smenalar | `/shifts`, `/shifts/current`, `POST /schedule`, `DELETE /schedule/:date` | `shifts` |
| Mahsulotlar | `/products` CRUD, `/export`, `/import-template`, `/import` | `products` |
| Reja | `/plans/month`, `/export`, `PUT /cell`, `PUT /overplan`, `POST /import`, `POST /lock` | `plans` (`plans.lock`) |
| To'xtash sabablari | `/downtime/*` (kategoriya, sabab, nosozlik CRUD) | `downtime-reasons` |
| Shablonlar | `/label-templates/*`, `/preview`, `/images`, `/uploads/labels` | `label-templates` |
| Printerlar | `/printers`, `/printers/windows`, `/printers/test`, `/:id/test` | `printers` |
| Panel | `/dashboard`, `/dashboard/lines/:id`, `/dashboard/tv-tokens`, `GET /api/live` (WS) | `dashboard` |
| Hisobotlar | `/reports/options`, `/:name`, `/:name/export`, `POST /labels/:id/void`, `/reprint` | `reports`, `labels.void`, `labels.reprint` |
| Tizim | `/system/status`, `POST /system/backup` | superadmin |
| Telegram | `/telegram/status`, `/chats`, `/outbox`, `PUT/DELETE /chats/:id`, `POST /chats/:id/test` | `telegram` |
| Operator | `GET /operator/state`, `/print/jobs/:id`; POST `session/start|finish`, `runs/start|finish`, `downtimes/start|reason|resume`, `print`, `reprint`, `handover/start|cancel|equipment` | `mobile` + `user_lines` |
| Supervisor | `POST /supervisor/lines/:id/force-close`, `/handover/cancel`, `/handover/equipment` | `handover.force` |

CORS `*`. WebSocket uchun `?token=` so'rov parametri `Authorization` sarlavhasiga ko'chiriladi (`tokenFromQuery`).

---

## 9. Xato kodlari

Operator xatolari JSON'da `{error, code}` bilan qaytadi (`opflow/state.go`: `conflict` = 409, `badReq` = 400, `forbidden` = 403).

| Kod | Qachon |
|---|---|
| `LINE_BUSY` | Liniyada boshqa operator seansi ochiq |
| `ACCEPT_REQUIRED` | Liniya `handover`/`shift_end` — qabul qilish kerak |
| `NO_SESSION`, `NOT_OWNER` | Seans yo'q / liniya boshqa operator nomida |
| `HANDOVER_PENDING` | Topshirish kutilmoqda, amal bloklangan |
| `NOT_PENDING` | Topshirish yoki qabul kutilmayapti |
| `EQUIPMENT_PROBLEM` | Uskuna muammoli — qabul qilib bo'lmaydi |
| `SELF_HANDOVER` | O'ziga topshirish |
| `NO_OPERATOR` | Liniya allaqachon operatorsiz (ForceClose) |
| `PLAN_CHANGED` | Reja versiyasi o'zgargan; run `not_completed`, state `waiting`; telefon dialog ko'rsatadi |
| `PLAN_DONE` | Smena rejasi bajarilgan (qoldiq 0) |
| `PLAN_LIMIT` | So'ralgan nusxa qoldiqdan ko'p |
| `ALREADY_RUNNING` | Bu model allaqachon ishlayapti |
| `NOT_RUNNING` | Ishlayotgan model yo'q |
| `ALREADY_STOPPED`, `NOT_STOPPED` | To'xtash holati mos emas |
| `STOPPED` | Reprint: liniya to'xtagan |
| `PRINT_BUSY` | Oldingi chop tugamagan |
| `PRINT_FAILED` | Qayta chop etilmadi (502) |
| `RESOLUTION_REQUIRED` | Nosozlik yechimi (≥3 belgi) yozilmagan |
| `LINE_NOT_FOUND`, `JOB_NOT_FOUND` | 404 |
| `INTERNAL` | 500 |

---

## 10. Muhim qoidalar

1. **Yagona haqiqat manbai:** ishlab chiqarish soni = `labels.status='printed'`. `voided`, `failed`, `pending` va reprint sonmaydi.
2. **Bir liniya — bir vaqtda bitta operatsiya:** `line_status` qatori `FOR UPDATE` bilan qulflanadi.
3. **Idempotentlik:** yozuvchi operator POST'lari `Idempotency-Key`; kalitlar 2 kundan keyin startda tozalanadi.
4. **Yarim chop:** server qayta ishga tushganda `pending` yorliqlar `failed` bo'ladi, avtomatik qayta chop etilmaydi.
5. **Vaqt:** UTC'da saqlash, `Asia/Tashkent`da ko'rsatish.
6. **Hech narsa o'chirilmaydi:** foydalanuvchi — bloklanadi; mahsulot — soft delete (nom/prefiksga UUID qo'shiladi); liniya — arxivlanadi; shablon — arxivlanadi.
7. **Audit:** muhim o'zgarishlar `audit_log`ga yoziladi.

---

## 11. REJA.md bilan farqlar

| REJA.md | Kod |
|---|---|
| `checklist` ruxsati, `handover_checklist_items` | Yo'q (keyinga qoldirilgan) |
| `telegram_outbox` holati `expired` | Faqat `queued`, `sent`, `failed` |
| `not_planned` holati yoziladi | Sxemada bor, `opflow` hosil qilmaydi |
| — | `system_alerts` jadvali bor, lekin ishlatilmaydi (holat `telegram/alerts.go` xotirasida) |
| — | Nosozliklar katalogi (`fault_types`, `requires_fault`, `resolution`) keyin qo'shilgan (0006) |

Qo'shimcha: `docs/JORIY_ETISH.md` (joriy etish), `docs/KEYINGA_QOLDIRILGAN.md` (OEE, brak hisobi, audit sahifasi, HTTPS).
