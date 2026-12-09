import { copyFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from "fs"
import { execSync, spawn } from "child_process"
import os from "os"
import path from "path"
import readline from "readline"
import { fileURLToPath } from "url"

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), "..")
const uiDir = path.join(root, "web")
const backendDir = path.join(root, "backend")
const mobileDir = path.join(root, "mobile")
const mobileReleaseDir = path.join(root, "mobile_release")
const isWin = process.platform === "win32"
function envPort() {
  try {
    const m = readFileSync(path.join(root, ".env"), "utf8").match(/^PORT=(\d+)/m)
    return m ? m[1] : ""
  } catch {
    return ""
  }
}
const API_PORT = process.env.API_PORT || envPort() || "8080"
// Telefon (B) uchun APK ichiga quriladigan server IP'si (MES_SERVER_URL bilan almashtirish mumkin)
const DEFAULT_SERVER_IP = "192.168.5.15"
const MOBILE_PACKAGE ="uz.premier.mes"
const MOBILE_ACTIVITY = `${MOBILE_PACKAGE}/.MainActivity`
const EMULATOR_AVD = process.env.ANDROID_AVD || "Pixel_8"

let apiProcess = null
let uiProcess = null
let apiRestarting = false
let mobileRedeploying = false
let emulatorBooting = false
let shuttingDown = false

function log(tag, message) {
  process.stdout.write(`[${tag}] ${message}\n`)
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

function androidSdkRoot() {
  return (
    process.env.ANDROID_HOME ||
    process.env.ANDROID_SDK_ROOT ||
    (isWin
      ? path.join(process.env.LOCALAPPDATA || "", "Android", "Sdk")
      : path.join(process.env.HOME || "", "Android", "Sdk"))
  )
}

function androidStudioJbr() {
  if (process.env.JAVA_HOME) {
    return process.env.JAVA_HOME
  }
  if (!isWin) {
    return ""
  }
  return path.join(process.env["ProgramFiles"] || "C:\\Program Files", "Android", "Android Studio", "jbr")
}

function adbPath() {
  const sdk = androidSdkRoot()
  return isWin ? path.join(sdk, "platform-tools", "adb.exe") : path.join(sdk, "platform-tools", "adb")
}

function emulatorPath() {
  const sdk = androidSdkRoot()
  return isWin ? path.join(sdk, "emulator", "emulator.exe") : path.join(sdk, "emulator", "emulator")
}

function gradlewPath() {
  return isWin ? path.join(mobileDir, "gradlew.bat") : path.join(mobileDir, "gradlew")
}

function mobileGradleFile() {
  return path.join(mobileDir, "app", "build.gradle.kts")
}

function readMobileVersionInfo() {
  const gradleFile = mobileGradleFile()
  const text = readFileSync(gradleFile, "utf8")
  const versionCodeMatch = text.match(/versionCode\s*=\s*(\d+)/)
  const versionNameMatch = text.match(/versionName\s*=\s*"([^"]+)"/)

  if (!versionCodeMatch || !versionNameMatch) {
    throw new Error("versionCode yoki versionName topilmadi")
  }

  return {
    gradleFile,
    text,
    versionCode: Number(versionCodeMatch[1]),
    versionName: versionNameMatch[1],
  }
}

function bumpPatchVersion(versionName) {
  const parts = versionName.split(".").map((part) => Number(part))
  if (parts.length !== 3 || parts.some((part) => !Number.isInteger(part) || part < 0)) {
    throw new Error(`versionName formati noto'g'ri: ${versionName}`)
  }
  parts[2] += 1
  return parts.join(".")
}

function bumpMobileReleaseVersion() {
  const info = readMobileVersionInfo()
  const nextVersionCode = info.versionCode + 1
  const nextVersionName = bumpPatchVersion(info.versionName)

  const updated = info.text
    .replace(/versionCode\s*=\s*\d+/, `versionCode = ${nextVersionCode}`)
    .replace(/versionName\s*=\s*"[^"]+"/, `versionName = "${nextVersionName}"`)

  writeFileSync(info.gradleFile, updated, "utf8")

  return {
    versionCode: nextVersionCode,
    versionName: nextVersionName,
  }
}

function runCommand(command, args = [], options = {}) {
  return new Promise((resolve, reject) => {
    const useShell = options.shell === true
    const child = spawn(command, useShell ? undefined : args, {
      cwd: options.cwd || root,
      env: { ...process.env, ...(options.env || {}) },
      stdio: ["ignore", "pipe", "pipe"],
      shell: useShell,
      windowsHide: true,
    })
    pipeOutput(child, options.tag || "cmd")
    child.on("error", reject)
    child.on("exit", (code) => {
      if (code === 0) {
        resolve()
      } else {
        reject(new Error(`${options.tag || command} exited with code ${code}`))
      }
    })
  })
}

async function redeployMobile() {
  if (shuttingDown || mobileRedeploying) {
    return
  }

  mobileRedeploying = true
  log("mobile", "Build + install + launch...")

  try {
    const javaHome = androidStudioJbr()
    const androidHome = androidSdkRoot()
    const env = {
      ...process.env,
      ANDROID_HOME: androidHome,
      ANDROID_SDK_ROOT: androidHome,
    }
    if (javaHome) {
      env.JAVA_HOME = javaHome
    }

    const gradle = gradlewPath()
    if (isWin) {
      await runCommand(`"${gradle}" :app:assembleDebug --quiet`, [], {
        cwd: mobileDir,
        env,
        tag: "mobile",
        shell: true,
      })
    } else {
      await runCommand(gradle, [":app:assembleDebug", "--quiet"], {
        cwd: mobileDir,
        env,
        tag: "mobile",
      })
    }

    const apk = path.join(mobileDir, "app", "build", "outputs", "apk", "debug", "app-debug.apk")
    const adb = adbPath()
    await runCommand(adb, ["install", "-r", apk], { env, tag: "mobile" })
    await runCommand(adb, ["shell", "am", "start", "-n", MOBILE_ACTIVITY], { env, tag: "mobile" })
    log("mobile", "Tayyor (M — qayta)")
  } catch (err) {
    log("mobile", `Xato: ${err?.message || err}`)
  } finally {
    mobileRedeploying = false
  }
}

function runAdbCapture(args, env) {
  return new Promise((resolve) => {
    const child = spawn(adbPath(), args, { env, stdio: ["ignore", "pipe", "pipe"], windowsHide: true })
    let out = ""
    child.stdout?.on("data", (c) => (out += c.toString()))
    child.on("exit", () => resolve(out))
    child.on("error", () => resolve(""))
  })
}

// Haqiqiy telefonlar (emulator emas): [{ serial, state }]
async function listPhones(env) {
  const out = await runAdbCapture(["devices"], env)
  const phones = []
  for (const line of out.split(/\r?\n/)) {
    const m = line.match(/^(\S+)\s+(device|unauthorized|offline)\b/)
    if (m && !m[1].startsWith("emulator-")) {
      phones.push({ serial: m[1], state: m[2] })
    }
  }
  return phones
}

async function buildMobileForPhone() {
  if (shuttingDown || mobileRedeploying) {
    return
  }

  mobileRedeploying = true
  log("phone", "Telefon uchun build + adb install...")

  try {
    const env = androidEnv()
    const javaHome = androidStudioJbr()
    if (javaHome) {
      env.JAVA_HOME = javaHome
    }

    const phones = await listPhones(env)
    const ready = phones.filter((p) => p.state === "device")
    if (ready.length === 0) {
      const hint = phones.length
        ? `telefon "${phones[0].state}" holatda (USB debugging ruxsatini tasdiqlang)`
        : "telefon topilmadi (USB debugging yoqilganmi? kabel ulanganmi?)"
      throw new Error(hint)
    }
    const serial = ready[0].serial
    if (ready.length > 1) {
      log("phone", `Bir nechta telefon, birinchisi tanlandi: ${serial}`)
    }

    const serverUrl = process.env.MES_SERVER_URL || `http://${DEFAULT_SERVER_IP}:${API_PORT}`
    log("phone", `Server manzili APK ichida: ${serverUrl}`)

    const gradle = gradlewPath()
    const gradleArgs = [":app:assembleRelease", `-Pmes.serverUrl=${serverUrl}`, "--quiet"]
    if (isWin) {
      await runCommand(`"${gradle}" ${gradleArgs.join(" ")}`, [], {
        cwd: mobileDir,
        env,
        tag: "phone",
        shell: true,
      })
    } else {
      await runCommand(gradle, gradleArgs, { cwd: mobileDir, env, tag: "phone" })
    }

    const apk = path.join(mobileDir, "app", "build", "outputs", "apk", "release", "app-release.apk")
    if (!existsSync(apk)) {
      throw new Error("release APK topilmadi")
    }
    const adb = adbPath()
    await runCommand(adb, ["-s", serial, "install", "-r", apk], { env, tag: "phone" })
    await runCommand(adb, ["-s", serial, "shell", "am", "start", "-n", MOBILE_ACTIVITY], { env, tag: "phone" })
    log("phone", `Tayyor: ${serial} (B — qayta)`)
  } catch (err) {
    log("phone", `Xato: ${err?.message || err}`)
  } finally {
    mobileRedeploying = false
  }
}

async function buildMobileRelease() {
  if (shuttingDown || mobileRedeploying) {
    return
  }

  mobileRedeploying = true
  log("mobile-release", "Release build boshlanmoqda...")

  try {
    const bumped = bumpMobileReleaseVersion()
    log("mobile-release", `Version yangilandi: v${bumped.versionName} (${bumped.versionCode})`)

    const javaHome = androidStudioJbr()
    const androidHome = androidSdkRoot()
    const env = {
      ...process.env,
      ANDROID_HOME: androidHome,
      ANDROID_SDK_ROOT: androidHome,
    }
    if (javaHome) {
      env.JAVA_HOME = javaHome
    }

    const gradle = gradlewPath()
    if (isWin) {
      await runCommand(`"${gradle}" :app:assembleRelease --quiet`, [], {
        cwd: mobileDir,
        env,
        tag: "mobile-release",
        shell: true,
      })
    } else {
      await runCommand(gradle, [":app:assembleRelease", "--quiet"], {
        cwd: mobileDir,
        env,
        tag: "mobile-release",
      })
    }

    const apk = path.join(mobileDir, "app", "build", "outputs", "apk", "release", "app-release.apk")
    if (!existsSync(apk)) {
      throw new Error("release APK topilmadi")
    }

    mkdirSync(mobileReleaseDir, { recursive: true })
    const versionName = readMobileVersionInfo().versionName
    const versionedApk = path.join(mobileReleaseDir, `Premier-Nazorat-v${versionName}-release.apk`)
    const latestApk = path.join(mobileReleaseDir, "Premier-Nazorat-release.apk")
    copyFileSync(apk, versionedApk)
    copyFileSync(apk, latestApk)

    log("mobile-release", `Tayyor: ${versionedApk}`)
  } catch (err) {
    log("mobile-release", `Xato: ${err?.message || err}`)
  } finally {
    mobileRedeploying = false
  }
}

function androidEnv() {
  const androidHome = androidSdkRoot()
  return {
    ...process.env,
    ANDROID_HOME: androidHome,
    ANDROID_SDK_ROOT: androidHome,
  }
}

async function listAdbEmulators(env) {
  return new Promise((resolve) => {
    const child = spawn(adbPath(), ["devices"], {
      env,
      stdio: ["ignore", "pipe", "pipe"],
      windowsHide: true,
    })
    let out = ""
    child.stdout?.on("data", (chunk) => {
      out += chunk.toString()
    })
    child.on("exit", () => {
      const ids = []
      for (const line of out.split(/\r?\n/)) {
        const m = line.match(/^(emulator-\d+)\s+device/)
        if (m) {
          ids.push(m[1])
        }
      }
      resolve(ids)
    })
    child.on("error", () => resolve([]))
  })
}

async function waitForBootCompleted(env, timeoutMs = 180000) {
  const adb = adbPath()
  const started = Date.now()
  while (Date.now() - started < timeoutMs) {
    const value = await new Promise((resolve) => {
      const child = spawn(adb, ["shell", "getprop", "sys.boot_completed"], {
        env,
        stdio: ["ignore", "pipe", "pipe"],
        windowsHide: true,
      })
      let out = ""
      child.stdout?.on("data", (chunk) => {
        out += chunk.toString()
      })
      child.on("exit", () => resolve(out.trim()))
      child.on("error", () => resolve(""))
    })
    if (value === "1") {
      return
    }
    await sleep(2000)
  }
  throw new Error("emulator boot timeout")
}

async function coldBootTabletEmulator() {
  if (shuttingDown || emulatorBooting) {
    return
  }

  emulatorBooting = true
  log("emulator", `Cold boot: ${EMULATOR_AVD}...`)

  try {
    const env = androidEnv()
    const adb = adbPath()
    const emulator = emulatorPath()

    const running = await listAdbEmulators(env)
    for (const id of running) {
      log("emulator", `To'xtatilmoqda: ${id}`)
      try {
        await runCommand(adb, ["-s", id, "emu", "kill"], { env, tag: "emulator" })
      } catch {
        // already gone
      }
    }
    if (running.length > 0) {
      await sleep(2500)
    }

    const child = spawn(emulator, ["-avd", EMULATOR_AVD, "-memory", "3072", "-no-snapshot-load"], {
      cwd: root,
      env,
      stdio: ["ignore", "pipe", "pipe"],
      windowsHide: true,
      detached: true,
    })
    pipeOutput(child, "emulator")
    child.unref()

    log("emulator", "Kutilmoqda (adb device + boot)...")
    await runCommand(adb, ["wait-for-device"], { env, tag: "emulator" })
    await waitForBootCompleted(env)
    log("emulator", `Tayyor: ${EMULATOR_AVD} (S — qayta cold boot)`)
  } catch (err) {
    log("emulator", `Xato: ${err?.message || err}`)
  } finally {
    emulatorBooting = false
  }
}

function pipeOutput(child, tag) {
  const write = (chunk) => {
    for (const line of chunk.toString().split(/\r?\n/)) {
      if (line.length > 0) {
        log(tag, line)
      }
    }
  }
  child.stdout?.on("data", write)
  child.stderr?.on("data", write)
}

function killProcessTree(child) {
  if (!child?.pid) {
    return Promise.resolve()
  }

  return new Promise((resolve) => {
    if (isWin) {
      const killer = spawn("taskkill", ["/PID", String(child.pid), "/T", "/F"], {
        stdio: "ignore",
        windowsHide: true,
      })
      killer.on("exit", () => resolve())
      killer.on("error", () => resolve())
      setTimeout(resolve, 3000)
      return
    }

    let settled = false
    const done = () => {
      if (settled) {
        return
      }
      settled = true
      resolve()
    }

    child.once("exit", done)
    child.kill("SIGTERM")
    setTimeout(() => {
      try {
        child.kill("SIGKILL")
      } catch {
        // already dead
      }
      done()
    }, 3000)
  })
}

function killApiPortListeners() {
  if (!isWin) {
    return
  }

  try {
    const output = execSync(`netstat -ano | findstr :${API_PORT}`, {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    })

    const pids = new Set()
    for (const line of output.split(/\r?\n/)) {
      if (!line.includes("LISTENING")) {
        continue
      }
      const parts = line.trim().split(/\s+/)
      const pid = parts[parts.length - 1]
      if (pid && /^\d+$/.test(pid) && pid !== "0") {
        pids.add(pid)
      }
    }

    for (const pid of pids) {
      try {
        execSync(`taskkill /PID ${pid} /T /F`, { stdio: "ignore" })
      } catch {
        // process already gone
      }
    }
  } catch {
    // nothing listening
  }
}

function startApi() {
  apiProcess = spawn("go", ["run", "-v", "./cmd/server"], {
    cwd: backendDir,
    stdio: ["ignore", "pipe", "pipe"],
    env: process.env,
    windowsHide: true,
  })

  pipeOutput(apiProcess, "api")

  apiProcess.on("exit", (code, signal) => {
    if (shuttingDown || apiRestarting) {
      return
    }
    if (signal) {
      log("api", `stopped (${signal})`)
      return
    }
    if (code !== 0 && code !== null) {
      log("api", `exited with code ${code}`)
    }
  })
}

async function stopApi() {
  if (apiProcess) {
    await killProcessTree(apiProcess)
    apiProcess = null
  }
  killApiPortListeners()
  await sleep(400)
}

async function restartApi() {
  if (shuttingDown || apiRestarting) {
    return
  }

  apiRestarting = true
  log("dev", "Restarting backend...")

  try {
    await stopApi()
    if (!shuttingDown) {
      startApi()
      log("dev", "Backend restarted (R — restart again)")
    }
  } finally {
    apiRestarting = false
  }
}

function startUi() {
  // Windows: .cmd files require shell, otherwise spawn throws EINVAL
  if (isWin) {
    uiProcess = spawn("npm run dev", {
      cwd: uiDir,
      shell: true,
      stdio: ["ignore", "pipe", "pipe"],
      env: process.env,
      windowsHide: true,
    })
  } else {
    uiProcess = spawn("npm", ["run", "dev"], {
      cwd: uiDir,
      stdio: ["ignore", "pipe", "pipe"],
      env: process.env,
    })
  }

  pipeOutput(uiProcess, "ui")

  uiProcess.on("exit", (code) => {
    if (!shuttingDown && code !== 0 && code !== null) {
      log("ui", `exited with code ${code}`)
    }
  })
}

async function shutdown() {
  if (shuttingDown) {
    return
  }
  shuttingDown = true
  log("dev", "Stopping...")
  await stopApi()
  if (uiProcess) {
    await killProcessTree(uiProcess)
    uiProcess = null
  }
  process.exit(0)
}

function bindRestartHotkey() {
  if (!process.stdin.isTTY) {
    log("dev", "TTY yo'q — R bilan restart ishlamaydi")
    return
  }

  readline.emitKeypressEvents(process.stdin)
  process.stdin.setRawMode(true)

  process.stdin.on("keypress", (_str, key) => {
    if (!key) {
      return
    }
    if (key.ctrl && key.name === "c") {
      void shutdown()
      return
    }
    if (key.name === "r") {
      void restartApi()
      return
    }
    if (key.name === "m") {
      void redeployMobile()
      return
    }
    if (key.name === "b") {
      void buildMobileForPhone()
      return
    }
    if (key.name === "o") {
      void buildMobileRelease()
      return
    }
    if (key.name === "s") {
      void coldBootTabletEmulator()
    }
  })
}

log("dev", "backend + web ishga tushmoqda...")
log("dev", "R — backend restart, M — mobile APK (emulator), B — release APK -> telefon (adb), O — mobile release APK, S — Pixel_8 cold boot, Ctrl+C — to'xtatish")

startApi()
startUi()
bindRestartHotkey()

process.on("SIGINT", () => void shutdown())
process.on("SIGTERM", () => void shutdown())
