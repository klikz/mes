// make stop: shu loyihaning backend va web (frontend) processlarini to'xtatadi.
// Faqat shu loyihadan ishga tushirilganlar olinadi: o'rnatilgan server xizmati yoki boshqa loyihalarga tegilmaydi.
import { execFileSync } from "child_process"
import { readdirSync, readFileSync, readlinkSync, realpathSync } from "fs"
import path from "path"
import { fileURLToPath } from "url"

const root = realpathSync(path.join(path.dirname(fileURLToPath(import.meta.url)), ".."))
const backendDir = path.join(root, "backend")
const webDir = path.join(root, "web")

function envPort() {
  try {
    const m = readFileSync(path.join(root, ".env"), "utf8").match(/^PORT=(\d+)/m)
    return m ? m[1] : ""
  } catch {
    return ""
  }
}
const API_PORT = process.env.API_PORT || envPort() || "8080"

function listProcesses() {
  const list = []
  for (const name of readdirSync("/proc")) {
    if (!/^\d+$/.test(name)) continue
    try {
      const stat = readFileSync(`/proc/${name}/stat`, "utf8")
      list.push({
        pid: Number(name),
        ppid: Number(stat.slice(stat.lastIndexOf(")") + 2).split(" ")[1]),
        cwd: readlinkSync(`/proc/${name}/cwd`),
        args: readFileSync(`/proc/${name}/cmdline`, "utf8").split("\0").filter(Boolean),
      })
    } catch {
      // process tugagan yoki boshqa foydalanuvchiniki
    }
  }
  return list
}

function isDevScript(p) {
  return p.cwd === root && path.basename(p.args[0] || "") === "node" && p.args.includes("scripts/dev.mjs")
}

function isBackend(p) {
  if (p.cwd !== backendDir || !p.args.length) return false
  const exe = path.basename(p.args[0])
  if (exe === "go") return p.args.includes("run") && p.args.includes("./cmd/server")
  return exe === "server" && p.args[0].includes("go-build") // `go run` yig'gan binar
}

function isWeb(p) {
  if (p.cwd !== webDir) return false
  const cmd = p.args.join(" ")
  return /^npm run (dev|preview)\b/.test(cmd) || /node_modules\/(\.bin\/vite|vite\/bin\/vite\.js)/.test(cmd)
}

// Topilgan processlar va (backend/web uchun) ularning barcha bolalari: `go run` signalni serverga uzatmaydi.
function findTargets() {
  const all = listProcesses()
  const found = new Map()
  const addTree = (p) => {
    if (found.has(p.pid) || p.pid === process.pid) return
    found.set(p.pid, p)
    all.filter((c) => c.ppid === p.pid).forEach(addTree)
  }
  for (const p of all) {
    if (isDevScript(p)) found.set(p.pid, p) // bolalari emas: emulator va gradle ishlayversin
    else if (isBackend(p) || isWeb(p)) addTree(p)
  }
  return [...found.values()]
}

function signal(pid, sig) {
  try {
    process.kill(pid, sig)
    return true
  } catch {
    return false
  }
}

async function stopLinux() {
  const targets = findTargets()
  if (!targets.length) {
    console.log("To'xtatiladigan process topilmadi")
    return
  }
  for (const p of targets) {
    console.log(`to'xtatilmoqda: ${p.pid}  ${p.args.join(" ").slice(0, 100)}`)
    signal(p.pid, "SIGTERM")
  }
  // server chiroyli to'xtashi uchun 12 soniyagacha kutamiz, qolganini majburan o'chiramiz
  const deadline = Date.now() + 12000
  while (targets.some((p) => signal(p.pid, 0)) && Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 200))
  }
  for (const p of targets) {
    if (signal(p.pid, 0)) signal(p.pid, "SIGKILL")
  }
  console.log("Backend va web to'xtatildi")
}

function stopWindows() {
  const quote = (s) => `'${s.replace(/'/g, "''")}'`
  const script = `
    $web = ${quote(webDir)}
    $listen = @(Get-NetTCPConnection -State Listen -LocalPort ${Number(API_PORT)} -ErrorAction SilentlyContinue | ForEach-Object OwningProcess)
    Get-CimInstance Win32_Process | Where-Object {
      ($_.Name -eq 'node.exe' -and ($_.CommandLine -match 'scripts[\\\\/]dev\\.mjs' -or $_.CommandLine -like "*$web*vite*")) -or
      ($_.Name -eq 'go.exe' -and $_.CommandLine -match 'run .*\\./cmd/server') -or
      ($_.Name -eq 'server.exe' -and $_.ExecutablePath -like '*go-build*' -and $listen -contains $_.ProcessId)
    } | ForEach-Object {
      Write-Output "to'xtatilmoqda: $($_.ProcessId)  $($_.Name)"
      Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
    }`
  execFileSync("powershell", ["-NoProfile", "-Command", script], { stdio: "inherit" })
}

if (process.platform === "win32") stopWindows()
else if (process.platform === "linux") await stopLinux()
else {
  console.error("make stop faqat Linux va Windows'da ishlaydi")
  process.exit(1)
}
