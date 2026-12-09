# Premier Nazorat Operator (Android)

Kotlin + Jetpack Compose. Server manzili APK ichiga quriladi (REJA.md 14.1):

```
gradlew assembleDebug                                   # emulyator (http://10.0.2.2:8080)
gradlew assembleRelease -Pmes.serverUrl=http://192.168.1.10:8080
```

Android Studio bilan kelgan JDK (`jbr`) va SDK 35 yetarli (`local.properties` da `sdk.dir`).
Cleartext (oddiy HTTP) faqat shu server IP uchun ruxsat etiladi (`network_security_config.xml` avtomatik yaratiladi).
