# Make Dev Hotkeys

`make` yoki `make dev` ishga tushirilganda root `package.json` ichidagi `node scripts/dev.mjs` skripti ishlaydi.

## Key Press

- `R` — backend (`backend/cmd/server`) restart
- `M` — mobile debug APK build + install + launch (emulator, `10.0.2.2`)
- `B` — telefon uchun mobile **release** APK build (server manzili default `192.168.5.15` + `PORT`) + `adb install` USB'dagi haqiqiy telefonga + launch. IP'ni qo'lda berish: `MES_SERVER_URL=http://192.168.1.10:8080`
- `O` — mobile release APK build
- `S` — `Pixel_8` emulator cold boot
- `Ctrl+C` — hammasini to'xtatish

## To'xtatish

Boshqa terminaldan `make stop` — shu loyihaning backend va web processlarini to'xtatadi (`make dev`, `make run`, `make ui-dev` bilan ishga tushirilganlar). Emulator va o'rnatilgan server xizmatiga tegmaydi.

## Release Build

`O` bosilganda:

1. `mobile/app/build.gradle.kts` ichidagi `versionCode` avtomatik `+1` bo'ladi
2. `versionName` patch qismi ham avtomatik oshadi (`1.1.2` -> `1.1.3`)
3. `mobile/app` uchun `assembleRelease` ishlaydi
4. hosil bo'lgan APK `mobile_release/` papkaga ko'chiriladi
5. quyidagi fayllar yangilanadi:

- `mobile_release/Premier-Nazorat-v<version>-release.apk`
- `mobile_release/Premier-Nazorat-release.apk`

APK nomidagi version `mobile/app/build.gradle.kts` ichidagi yangilangan `versionName` dan olinadi.
