package uz.premier.mes

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.FileProvider
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.delay
import java.io.File
import java.time.OffsetDateTime
import java.time.format.DateTimeFormatter

val Blue = Color(0xFF1565C0)
val Green = Color(0xFF2E7D32)
val Red = Color(0xFFC62828)
val Amber = Color(0xFFF9A825)
val Grey = Color(0xFF607D8B)
val Light = Color(0xFFF1F4F6)

@Composable
fun MesTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = lightColorScheme(primary = Blue, secondary = Grey, error = Red), content = content)
}

// ---------- umumiy komponentlar ----------

@Composable
fun BigButton(text: String, modifier: Modifier = Modifier, color: Color = Blue, enabled: Boolean = true, onClick: () -> Unit) {
    Button(
        onClick = onClick,
        enabled = enabled,
        shape = RoundedCornerShape(12.dp),
        colors = ButtonDefaults.buttonColors(containerColor = color),
        modifier = modifier.heightIn(min = 64.dp),
    ) { Text(text, fontSize = 18.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center) }
}

@Composable
fun SecondaryButton(text: String, modifier: Modifier = Modifier, enabled: Boolean = true, onClick: () -> Unit) {
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        shape = RoundedCornerShape(12.dp),
        border = BorderStroke(2.dp, if (enabled) Blue else Color.LightGray),
        modifier = modifier.heightIn(min = 56.dp),
    ) { Text(text, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, textAlign = TextAlign.Center) }
}

@Composable
fun rememberNow(offsetMs: Long): Long {
    val now by produceState(initialValue = System.currentTimeMillis()) {
        while (true) {
            value = System.currentTimeMillis()
            delay(1000)
        }
    }
    return now + offsetMs
}

fun fmtDuration(ms: Long): String {
    val s = (ms.coerceAtLeast(0)) / 1000
    return "%d:%02d:%02d".format(s / 3600, (s % 3600) / 60, s % 60)
}

fun fmtTime(iso: String): String = try {
    OffsetDateTime.parse(iso).format(DateTimeFormatter.ofPattern("HH:mm"))
} catch (_: Exception) {
    ""
}

@Composable
fun Banner(text: String, color: Color) {
    Box(Modifier.fillMaxWidth().background(color).padding(10.dp)) {
        Text(text, color = Color.White, fontWeight = FontWeight.SemiBold, fontSize = 15.sp, modifier = Modifier.fillMaxWidth(), textAlign = TextAlign.Center)
    }
}

/**
 * Tizim kamerasi orqali yuz rasmini suratga oladi: fayl cache/faces papkasiga yoziladi,
 * URI FileProvider orqali beriladi. Qaytgan qiymat — kamerani ochuvchi lambda.
 */
@Composable
fun rememberFaceCamera(onPhoto: (File) -> Unit): () -> Unit {
    val context = LocalContext.current
    var pending by remember { mutableStateOf<File?>(null) }
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok ->
        val f = pending
        pending = null
        if (ok && f != null && f.exists() && f.length() > 0) onPhoto(f) else runCatching { f?.delete() }
    }
    return {
        val dir = File(context.cacheDir, "faces").apply { mkdirs() }
        val f = File(dir, "face_${System.currentTimeMillis()}.jpg")
        pending = f
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", f)
        launcher.launch(uri)
    }
}

/** Yuborilmoqda holati va server xatosi (yuz oqimi uchun umumiy qism). */
@Composable
fun FaceStatus(s: UiState, vm: AppViewModel) {
    if (s.faceUploading) {
        Row(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
            CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 3.dp)
            Text("  Yuborilmoqda…", fontSize = 16.sp, color = Grey)
        }
    }
    s.faceError?.let { err ->
        Column(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(err, color = Red, fontSize = 16.sp, textAlign = TextAlign.Center)
            TextButton(onClick = vm::dismissFaceError) { Text("Yopish", fontSize = 15.sp) }
        }
    }
}

// ---------- ildiz ----------

@Composable
fun MesApp(vm: AppViewModel) {
    val s by vm.ui.collectAsStateWithLifecycle()
    Box(Modifier.fillMaxSize().background(Light).systemBarsPadding()) {
        if (s.token == null) LoginScreen(s, vm) else OperatorScreen(s, vm)

        if (s.busy) Box(Modifier.fillMaxSize().background(Color(0x33000000)), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
    }
    s.message?.let {
        AlertDialog(onDismissRequest = vm::dismissMessage, confirmButton = { TextButton(onClick = vm::dismissMessage) { Text("OK", fontSize = 18.sp) } },
            title = { Text("Xabar") }, text = { Text(it, fontSize = 17.sp) })
    }
    s.planChanged?.let {
        AlertDialog(
            onDismissRequest = vm::dismissPlanChanged,
            confirmButton = { TextButton(onClick = vm::dismissPlanChanged) { Text("OK", fontSize = 18.sp) } },
            title = { Text("Reja o'zgardi") },
            text = { Text("$it\n\nIsh to'xtatildi. Yangilangan rejadan modelni qayta tanlang.", fontSize = 17.sp) },
        )
    }
    s.job?.let { PrintJobDialog(it, onClose = vm::closeJob) }
}

// ---------- kirish ----------

@Composable
fun LoginScreen(s: UiState, vm: AppViewModel) {
    var login by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var showSettings by rememberSaveable { mutableStateOf(false) }
    val accept = s.pub?.accept

    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize()) {
            if (!s.online) Banner("Aloqa yo'q", Red)
            Row(Modifier.fillMaxWidth().padding(8.dp), horizontalArrangement = Arrangement.End) {
                TextButton(onClick = { showSettings = true }) { Text("⚙ Sozlamalar", fontSize = 16.sp) }
            }
            Column(Modifier.fillMaxSize().padding(24.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.Center, horizontalAlignment = Alignment.CenterHorizontally) {
                Text("Premier Nazorat", fontSize = 32.sp, fontWeight = FontWeight.Bold, color = Blue)
                Spacer(Modifier.height(8.dp))
                if (s.lineId == 0L) {
                    Text("Avval sozlamalarda liniyani tanlang", color = Red, fontSize = 18.sp, textAlign = TextAlign.Center)
                } else {
                    Text("Liniya: ${s.lineName}", fontSize = 20.sp, color = Grey)
                    Spacer(Modifier.height(24.dp))
                    OutlinedTextField(login, { login = it }, label = { Text("Login") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii))
                    Spacer(Modifier.height(12.dp))
                    OutlinedTextField(password, { password = it }, label = { Text("Parol") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                        visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
                    Spacer(Modifier.height(20.dp))
                    BigButton("KIRISH", Modifier.fillMaxWidth(), enabled = !s.busy && s.online && login.isNotBlank() && password.isNotEmpty()) {
                        vm.login(login.trim(), password)
                    }
                    Spacer(Modifier.height(16.dp))
                    val openFaceCamera = rememberFaceCamera { file -> vm.faceLogin(file) }
                    SecondaryButton("📷 YUZ BILAN KIRISH", Modifier.fillMaxWidth(), enabled = !s.busy && !s.faceUploading && s.online) {
                        openFaceCamera()
                    }
                    FaceStatus(s, vm)
                }
            }
        }
        if (accept != null && s.lineId != 0L) AcceptOverlay(s, accept, vm)
        if (showSettings) SettingsDialog(vm, onClose = { showSettings = false })
    }
}

/** Kulrang qoplama: smena tugaganda yoki topshirishda qabul qilish dialogi (REJA.md 5.7). */
@Composable
fun AcceptOverlay(s: UiState, a: AcceptInfo, vm: AppViewModel) {
    var login by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var rejecting by rememberSaveable { mutableStateOf(false) }
    var note by rememberSaveable { mutableStateOf("") }
    val shiftEnd = a.kind == "shift_end"

    Box(Modifier.fillMaxSize().background(Color(0xE6455A64)).clickable(enabled = false) {}, contentAlignment = Alignment.Center) {
        Card(Modifier.padding(16.dp).fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color.White)) {
            Column(Modifier.padding(20.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(if (shiftEnd) "Smena tugadi" else "Topshirish", fontSize = 26.sp, fontWeight = FontWeight.Bold, color = Amber)
                if (a.from_operator.isNotBlank()) Text("Oldingi operator: ${a.from_operator}", fontSize = 17.sp)
                if (a.since.isNotBlank()) Text("Vaqt: ${fmtTime(a.since)}", fontSize = 17.sp)
                if (!shiftEnd) {
                    if (a.product.isNotBlank()) Text("Model: ${a.product}", fontSize = 17.sp)
                    Text("Shu seansda chop etilgan: ${a.printed_in_session}", fontSize = 17.sp)
                    Text(
                        if (a.equipment_status == "problem") "Uskuna: MUAMMO BOR" else "Uskuna: soz",
                        fontSize = 17.sp, fontWeight = FontWeight.Bold, color = if (a.equipment_status == "problem") Red else Green,
                    )
                    if (a.equipment_status == "problem" && a.problem_note.isNotBlank()) Text(a.problem_note, color = Red, fontSize = 16.sp)
                    if (a.note.isNotBlank()) Text("Izoh: ${a.note}", fontSize = 16.sp)
                    a.rejections.forEach { Text(it, color = Red, fontSize = 15.sp) }
                }
                HorizontalDivider()
                OutlinedTextField(login, { login = it }, label = { Text("Login") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii))
                OutlinedTextField(password, { password = it }, label = { Text("Parol") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                    visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
                val ready = login.isNotBlank() && password.isNotEmpty() && !s.busy && s.online
                BigButton("QABUL QILISH", Modifier.fillMaxWidth(), color = Green, enabled = ready && a.can_accept) { vm.accept(login.trim(), password) }
                val openFaceCamera = rememberFaceCamera { file -> vm.faceAccept(file) }
                SecondaryButton("📷 YUZ BILAN QABUL QILISH", Modifier.fillMaxWidth(), enabled = !s.busy && !s.faceUploading && s.online && a.can_accept) {
                    openFaceCamera()
                }
                FaceStatus(s, vm)
                if (!shiftEnd) {
                    if (rejecting) {
                        OutlinedTextField(note, { note = it }, label = { Text("Rad etish sababi") }, modifier = Modifier.fillMaxWidth())
                        SecondaryButton("RAD ETISHNI YUBORISH", Modifier.fillMaxWidth(), enabled = ready && note.isNotBlank()) {
                            vm.reject(login.trim(), password, note.trim())
                            rejecting = false
                            note = ""
                        }
                    } else {
                        TextButton(onClick = { rejecting = true }, enabled = true) { Text("Rad etish (izoh bilan)", fontSize = 16.sp) }
                    }
                    TextButton(onClick = { vm.cancelOwnHandover(login.trim(), password) }, enabled = ready) {
                        Text("Chiquvchi operator: topshirishni bekor qilish", fontSize = 14.sp)
                    }
                }
            }
        }
    }
}

@Composable
fun SettingsDialog(vm: AppViewModel, onClose: () -> Unit) {
    var url by rememberSaveable { mutableStateOf(vm.currentServerUrl()) }
    var lines by remember { mutableStateOf<List<LineRef>?>(null) }
    var picked by remember { mutableStateOf<LineRef?>(null) }
    var loadError by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }
    var askPassword by remember { mutableStateOf(false) }

    fun load() {
        val u = vm.normalizeUrl(url)
        if (u.isEmpty()) return
        url = u
        loading = true
        loadError = null
        vm.loadLines(u) { r ->
            loading = false
            r.onSuccess { l -> lines = l; picked = l.firstOrNull { it.id == picked?.id } }.onFailure { lines = null; loadError = it.message }
        }
    }
    LaunchedEffect(Unit) { load() }

    AlertDialog(
        onDismissRequest = onClose,
        confirmButton = { TextButton(enabled = picked != null && !loading, onClick = { askPassword = true }) { Text("Saqlash", fontSize = 18.sp) } },
        dismissButton = { TextButton(onClick = onClose) { Text("Bekor qilish", fontSize = 18.sp) } },
        title = { Text("Sozlamalar") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Server manzili", fontSize = 14.sp, color = Grey)
                OutlinedTextField(
                    url, { url = it; lines = null; picked = null },
                    singleLine = true, modifier = Modifier.fillMaxWidth(), placeholder = { Text("http://192.168.1.10:8080") },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                )
                SecondaryButton(if (loading) "Yuklanmoqda…" else "LINIYALARNI YUKLASH", Modifier.fillMaxWidth(), enabled = !loading && url.isNotBlank()) { load() }
                loadError?.let { Text(it, color = Red, fontSize = 15.sp) }
                if (lines != null) {
                    Text("Liniya", fontSize = 14.sp, color = Grey, modifier = Modifier.padding(top = 6.dp))
                    lines!!.forEach { l ->
                        val sel = picked?.id == l.id
                        Box(
                            Modifier.fillMaxWidth().padding(vertical = 3.dp).background(if (sel) Blue else Light, RoundedCornerShape(10.dp)).clickable { picked = l }.padding(14.dp),
                        ) { Text("${l.code} — ${l.name}", fontSize = 18.sp, color = if (sel) Color.White else Color.Black, fontWeight = FontWeight.Medium) }
                    }
                    if (lines!!.isEmpty()) Text("Faol liniyalar yo'q")
                }
            }
        },
    )

    if (askPassword) {
        var password by remember { mutableStateOf("") }
        var error by remember { mutableStateOf<String?>(null) }
        var checking by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { if (!checking) askPassword = false },
            confirmButton = {
                TextButton(enabled = password.isNotEmpty() && !checking, onClick = {
                    checking = true
                    error = null
                    vm.saveSettings(vm.normalizeUrl(url), password, picked!!) { r ->
                        checking = false
                        r.onSuccess { onClose() }.onFailure { error = it.message }
                    }
                }) { Text(if (checking) "Tekshirilmoqda…" else "Tasdiqlash", fontSize = 18.sp) }
            },
            dismissButton = { TextButton(enabled = !checking, onClick = { askPassword = false }) { Text("Orqaga", fontSize = 18.sp) } },
            title = { Text("Sozlamalar paroli") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("Saqlash uchun parolni kiriting. U ${url} serverida tekshiriladi.", fontSize = 15.sp, color = Grey)
                    OutlinedTextField(
                        password, { password = it }, label = { Text("Parol") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                        visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    )
                    error?.let { Text(it, color = Red) }
                }
            },
        )
    }
}

// ---------- operator ekrani ----------

@Composable
fun OperatorScreen(s: UiState, vm: AppViewModel) {
    val snap = s.snap
    if (snap == null) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        return
    }
    val now = rememberNow(s.clockOffsetMs)
    var dialog by rememberSaveable { mutableStateOf("") }
    val canAct = s.online && !s.busy
    // Nosozlikdan chiqishda yechim so'raladi: tasdiqlangach shu amal bajariladi
    var resolve by remember { mutableStateOf<((String) -> Unit)?>(null) }
    val dt = snap.downtime
    val askResolution: ((String) -> Unit) -> Unit = { action -> if (dt?.requires_fault == true) resolve = action else action("") }

    Column(Modifier.fillMaxSize()) {
        if (!s.online) Banner("Aloqa yo'q — amallar bloklangan", Red)
        // sarlavha
        Column(Modifier.fillMaxWidth().background(Color.White).padding(horizontal = 16.dp, vertical = 10.dp)) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                Text(snap.line.name, fontSize = 22.sp, fontWeight = FontWeight.Bold)
                Text(s.userName, fontSize = 16.sp, color = Grey)
            }
            val sh = snap.shift
            Text(if (sh != null) "${sh.name}  ${fmtTime(sh.start)}–${fmtTime(sh.end)}" else "Hozir smena vaqti emas", fontSize = 15.sp, color = Grey)
        }
        StatusStrip(snap, now)

        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            when (snap.plan_status) {
                "not_locked" -> Banner("Reja tasdiqlanmagan: ishlab chiqarish boshlab bo'lmaydi", Amber)
                "no_shift" -> Banner("Hozir smena vaqti emas", Amber)
            }
            when (snap.state) {
                "waiting" -> {
                    SectionTitle("Model tanlang")
                    PlanList(snap.plan, enabled = canAct) { vm.startRun(it) }
                    SecondaryButton("TO'XTATISH", Modifier.fillMaxWidth(), enabled = canAct) { dialog = "stop" }
                }
                "running" -> RunningBody(s, snap, vm, canAct) { dialog = it }
                "stopped" -> StoppedBody(s, snap, vm, canAct, now, askResolution) { dialog = it }
                "handover" -> HandoverPendingBody(snap, vm, canAct)
                else -> Text("Liniya holati: ${snap.state}", fontSize = 18.sp)
            }
            if (snap.state == "waiting" || snap.state == "running" || snap.state == "stopped") {
                HorizontalDivider()
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    SecondaryButton("TOPSHIRISH", Modifier.weight(1f), enabled = canAct) { dialog = "handover" }
                    SecondaryButton("ISHNI YAKUNLASH", Modifier.weight(1f), enabled = canAct) { dialog = "finish" }
                }
            }
        }
    }

    resolve?.let { action ->
        ResolutionDialog(
            fault = dt?.fault.orEmpty(), reason = dt?.reason.orEmpty(), solutions = dt?.solutions.orEmpty(),
            confirmText = "Tasdiqlash", onDismiss = { resolve = null },
        ) { res -> resolve = null; action(res) }
    }

    when (dialog) {
        "stop" -> ReasonDialog("To'xtatish sababi", s.reasons, vm::faultsFor, onDismiss = { dialog = "" }) { r, n, f -> dialog = ""; vm.stop(r, n, f) }
        "reason" -> ReasonDialog("Sababni o'zgartirish", s.reasons, vm::faultsFor, onDismiss = { dialog = "" }) { r, n, f ->
            dialog = ""
            askResolution { res -> vm.changeReason(r, n, f, res) }
        }
        "finishRun" -> ReasonDialog("Tugatgandan keyin to'xtalish sababi", s.reasons, vm::faultsFor, onDismiss = { dialog = "" }) { r, n, f -> dialog = ""; vm.finishRun(r, n, f) }
        "switch" -> ModelDialog(snap.plan, snap.run?.item?.plan_item_id, onDismiss = { dialog = "" }) { dialog = ""; vm.startRun(it) }
        "reprint" -> ReprintDialog(snap.recent_labels, onDismiss = { dialog = "" }) { l, r -> dialog = ""; vm.reprint(l, r) }
        "handover" -> HandoverDialog(onDismiss = { dialog = "" }) { e, p, n -> dialog = ""; vm.handoverStart(e, p, n) }
        "finish" -> AlertDialog(
            onDismissRequest = { dialog = "" },
            confirmButton = { TextButton(onClick = { dialog = ""; vm.finishSession() }) { Text("Ha, yakunlash", fontSize = 18.sp) } },
            dismissButton = { TextButton(onClick = { dialog = "" }) { Text("Bekor qilish", fontSize = 18.sp) } },
            title = { Text("Ishni yakunlash") },
            text = { Text("Faol model tugatiladi, seans yopiladi va liniya operatorsiz qoladi. Boshqa operatorga topshirish uchun 'Topshirish' tugmasidan foydalaning.", fontSize = 16.sp) },
        )
    }
}

@Composable
fun SectionTitle(t: String) = Text(t, fontSize = 20.sp, fontWeight = FontWeight.Bold)

@Composable
fun StatusStrip(snap: Snapshot, now: Long) {
    val (color, text) = when (snap.state) {
        "running" -> Green to "ISHLAYAPTI"
        "stopped" -> Red to "TO'XTAGAN: ${snap.downtime?.reason ?: ""}"
        "handover" -> Amber to "TOPSHIRISH KUTILMOQDA"
        "waiting" -> Grey to "BOSHLANMAGAN"
        else -> Grey to snap.state.uppercase()
    }
    val since = isoMs(snap.state_since)
    Row(Modifier.fillMaxWidth().background(color).padding(horizontal = 16.dp, vertical = 12.dp), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
        Text(text, color = Color.White, fontSize = 20.sp, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
        Text(fmtDuration(now - since), color = Color.White, fontSize = 22.sp, fontWeight = FontWeight.Bold)
    }
}

@Composable
fun PlanList(plan: List<PlanItem>, enabled: Boolean, onPick: (PlanItem) -> Unit) {
    if (plan.isEmpty()) {
        Text("Joriy smena rejasida model yo'q", fontSize = 17.sp, color = Grey)
        return
    }
    plan.forEach { it ->
        val done = it.remaining <= 0 && !it.allow_overplan
        Card(
            Modifier.fillMaxWidth().clickable(enabled = enabled && !done) { onPick(it) },
            colors = CardDefaults.cardColors(containerColor = if (done) Color(0xFFE0E0E0) else Color.White),
        ) {
            Column(Modifier.padding(14.dp)) {
                Text("${it.prefix}  ${it.name}", fontSize = 20.sp, fontWeight = FontWeight.Bold)
                Text("Reja ${it.planned}  ·  Bajarilgan ${it.fact}  ·  Qoldiq ${it.remaining}", fontSize = 16.sp, color = Grey)
                if (done) Text("Reja bajarilgan", color = Green, fontWeight = FontWeight.SemiBold)
                else Text("BOSHLASH uchun bosing", color = Blue, fontWeight = FontWeight.SemiBold)
            }
        }
    }
}

@Composable
fun RunningBody(s: UiState, snap: Snapshot, vm: AppViewModel, canAct: Boolean, open: (String) -> Unit) {
    val item = snap.run?.item
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color.White)) {
        Column(Modifier.padding(16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text("${item?.prefix ?: ""}  ${item?.name ?: ""}", fontSize = 20.sp, fontWeight = FontWeight.Bold)
            Text("${item?.fact ?: 0} / ${item?.planned ?: 0}", fontSize = 56.sp, fontWeight = FontWeight.Bold, color = Blue)
            val planned = (item?.planned ?: 0).coerceAtLeast(1)
            LinearProgressIndicator(progress = { ((item?.fact ?: 0).toFloat() / planned).coerceIn(0f, 1f) }, Modifier.fillMaxWidth().height(10.dp))
            Text("Qoldiq: ${item?.remaining ?: 0}" + if (item?.allow_overplan == true) "  (oshib ketishi mumkin)" else "", fontSize = 16.sp, color = Grey)
        }
    }

    if (snap.printers.isEmpty()) {
        Banner("Printer sozlanmagan: chop etish bloklangan", Red)
    } else if (snap.printers.size > 1) {
        Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color.White)) {
            Column(Modifier.padding(8.dp)) {
                snap.printers.forEach { p ->
                    Row(Modifier.fillMaxWidth().clickable { vm.setBinding(p.id) }, verticalAlignment = Alignment.CenterVertically) {
                        RadioButton(selected = p.id == s.bindingId, onClick = { vm.setBinding(p.id) })
                        Text("${p.template_name} · ${p.printer_name}", fontSize = 16.sp)
                    }
                }
            }
        }
    }

    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Text("Miqdor:", fontSize = 18.sp)
        SecondaryButton("−", Modifier.size(64.dp), enabled = s.copies > 1) { vm.setCopies(s.copies - 1) }
        Text("${s.copies}", fontSize = 32.sp, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f), textAlign = TextAlign.Center)
        SecondaryButton("+", Modifier.size(64.dp), enabled = s.copies < snap.print_batch_max) { vm.setCopies(s.copies + 1) }
    }
    val printing = s.job != null && !(s.job.finished)
    BigButton("CHOP ETISH", Modifier.fillMaxWidth().heightIn(min = 80.dp), color = Green, enabled = canAct && snap.printers.isNotEmpty() && !printing) { vm.print() }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        SecondaryButton("QAYTA CHOP ETISH", Modifier.weight(1f), enabled = canAct && snap.printers.isNotEmpty() && snap.recent_labels.isNotEmpty()) { open("reprint") }
        SecondaryButton("MODELNI ALMASHTIRISH", Modifier.weight(1f), enabled = canAct) { open("switch") }
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        BigButton("TO'XTATISH", Modifier.weight(1f), color = Red, enabled = canAct) { open("stop") }
        SecondaryButton("TUGATISH", Modifier.weight(1f), enabled = canAct) { open("finishRun") }
    }
}

@Composable
fun StoppedBody(s: UiState, snap: Snapshot, vm: AppViewModel, canAct: Boolean, now: Long, askResolution: ((String) -> Unit) -> Unit, open: (String) -> Unit) {
    val d = snap.downtime
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color.White)) {
        Column(Modifier.padding(16.dp)) {
            Text(d?.reason ?: "To'xtagan", fontSize = 24.sp, fontWeight = FontWeight.Bold, color = Red)
            if (!d?.category.isNullOrBlank()) Text(d!!.category, fontSize = 16.sp, color = Grey)
            if (!d?.fault.isNullOrBlank()) {
                Spacer(Modifier.height(6.dp))
                Box(Modifier.fillMaxWidth().background(Color(0xFFFFEBEE), RoundedCornerShape(8.dp)).padding(10.dp)) {
                    Text("⚠ Nosozlik: ${d!!.fault}", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = Red)
                }
                Spacer(Modifier.height(6.dp))
            }
            if (!d?.note.isNullOrBlank()) Text("Izoh: ${d!!.note}", fontSize = 16.sp)
            Text(if (d?.kind == "planned") "Rejali to'xtalish" else "Rejasiz to'xtalish", fontSize = 15.sp, color = Grey)
            if (d != null) Text("Boshlangan: ${fmtTime(d.started_at)}  ·  ${fmtDuration(now - isoMs(d.started_at))}", fontSize = 15.sp, color = Grey)
        }
    }
    if (d?.requires_fault == true && d.solutions.isNotEmpty()) SolutionHints(d.solutions, onPick = null)
    BigButton(if (d?.requires_fault == true) "BARTARAF ETILDI — DAVOM ETTIRISH" else "DAVOM ETTIRISH", Modifier.fillMaxWidth().heightIn(min = 80.dp), color = Green, enabled = canAct) {
        askResolution { res -> vm.resume(res) }
    }
    SecondaryButton("SABABNI O'ZGARTIRISH", Modifier.fillMaxWidth(), enabled = canAct) { open("reason") }
    if (snap.run == null) {
        SectionTitle("Yoki yangi modelni boshlang")
        PlanList(snap.plan, enabled = canAct) { item -> askResolution { res -> vm.startRun(item, res) } }
    }
}

@Composable
fun HandoverPendingBody(snap: Snapshot, vm: AppViewModel, canAct: Boolean) {
    val a = snap.accept
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color.White)) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Topshirish kutilmoqda", fontSize = 22.sp, fontWeight = FontWeight.Bold, color = Amber)
            Text("Qabul qiluvchi shu telefonda login va parol bilan qabul qiladi.", fontSize = 16.sp)
            if (a != null) {
                Text(if (a.equipment_status == "problem") "Uskuna: MUAMMO BOR" else "Uskuna: soz", fontWeight = FontWeight.Bold, color = if (a.equipment_status == "problem") Red else Green)
                if (a.problem_note.isNotBlank()) Text(a.problem_note, color = Red)
            }
        }
    }
    if (a?.equipment_status == "problem") {
        BigButton("MUAMMO HAL ETILDI", Modifier.fillMaxWidth(), color = Green, enabled = canAct) { vm.handoverEquipment("ok", "Muammo hal etildi") }
    }
    SecondaryButton("TOPSHIRISHNI BEKOR QILISH", Modifier.fillMaxWidth(), enabled = canAct) { vm.handoverCancel() }
}

// ---------- dialoglar ----------

@Composable
fun ReasonDialog(
    title: String,
    reasons: List<Reason>,
    loadFaults: suspend (Long) -> List<FaultInfo>,
    onDismiss: () -> Unit,
    onPick: (Reason, String, FaultChoice?) -> Unit,
) {
    var picked by remember { mutableStateOf<Reason?>(null) }
    var note by remember { mutableStateOf("") }
    var fault by remember { mutableStateOf<FaultInfo?>(null) }
    var newMode by remember { mutableStateOf(false) }
    var newName by remember { mutableStateOf("") }
    var menu by remember { mutableStateOf(false) }
    val needFault = picked?.requires_fault == true
    val faults by produceState<List<FaultInfo>?>(null, picked?.id) {
        value = null
        fault = null
        newName = ""
        val r = picked
        if (r != null && r.requires_fault) value = loadFaults(r.id).also { newMode = it.isEmpty() }
    }
    val faultOk = !needFault || (!newMode && fault != null) || (newMode && newName.trim().length >= 3)
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = {
            TextButton(
                enabled = picked != null && faultOk && (!picked!!.comment_required || note.isNotBlank()),
                onClick = {
                    val choice = if (!needFault) null else if (newMode) FaultChoice(name = newName.trim()) else FaultChoice(id = fault!!.id)
                    onPick(picked!!, note.trim(), choice)
                },
            ) { Text("Tasdiqlash", fontSize = 18.sp) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Bekor qilish", fontSize = 18.sp) } },
        title = { Text(title) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                if (reasons.isEmpty()) Text("Sabablar yuklanmoqda…")
                reasons.groupBy { it.category }.forEach { (cat, list) ->
                    Text(cat, fontSize = 14.sp, color = Grey, modifier = Modifier.padding(top = 8.dp))
                    list.forEach { r ->
                        val sel = picked?.id == r.id
                        Box(
                            Modifier.fillMaxWidth().padding(vertical = 3.dp).background(if (sel) Blue else Light, RoundedCornerShape(10.dp)).clickable { picked = r }.padding(14.dp),
                        ) { Text(r.name + if (r.comment_required) " *" else "", fontSize = 18.sp, color = if (sel) Color.White else Color.Black, fontWeight = FontWeight.Medium) }
                    }
                }
                if (needFault) {
                    Spacer(Modifier.height(12.dp))
                    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color(0xFFFFEBEE))) {
                        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("Nosozlik turi", fontSize = 17.sp, fontWeight = FontWeight.Bold, color = Red)
                            val list = faults
                            if (list == null) {
                                Text("Yuklanmoqda…", color = Grey)
                            } else {
                                if (list.isNotEmpty()) {
                                    Box {
                                        Row(
                                            Modifier.fillMaxWidth().background(Color.White, RoundedCornerShape(10.dp)).border(BorderStroke(1.dp, Red), RoundedCornerShape(10.dp))
                                                .clickable { menu = true }.padding(14.dp),
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                        ) {
                                            Text(
                                                if (newMode) "＋ Yangi nosozlik" else fault?.name ?: "Ro'yxatdan tanlang",
                                                fontSize = 18.sp, color = if (!newMode && fault == null) Grey else Color.Black, modifier = Modifier.weight(1f),
                                            )
                                            Text("▾", fontSize = 18.sp, color = Red)
                                        }
                                        DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                                            list.forEach { f ->
                                                DropdownMenuItem(
                                                    text = { Text(f.name + if (f.uses > 0) "  ·  ${f.uses} marta" else "", fontSize = 18.sp) },
                                                    onClick = { fault = f; newMode = false; menu = false },
                                                )
                                            }
                                            DropdownMenuItem(
                                                text = { Text("＋ Yangi nosozlik yozish", fontSize = 18.sp, color = Blue, fontWeight = FontWeight.Bold) },
                                                onClick = { newMode = true; fault = null; menu = false },
                                            )
                                        }
                                    }
                                } else {
                                    Text("Hali nosozlik kiritilmagan — birinchisini yozing.", fontSize = 15.sp, color = Grey)
                                }
                                if (newMode) {
                                    OutlinedTextField(
                                        newName, { newName = it }, label = { Text("Nosozlik nomi (kamida 3 belgi)") }, singleLine = true,
                                        modifier = Modifier.fillMaxWidth(),
                                        colors = OutlinedTextFieldDefaults.colors(focusedContainerColor = Color.White, unfocusedContainerColor = Color.White),
                                    )
                                }
                                val f = fault
                                if (!newMode && f != null) SolutionHints(f.solutions, onPick = null)
                            }
                        }
                    }
                }
                if (picked?.comment_required == true || needFault) {
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        note, { note = it },
                        label = { Text(if (picked?.comment_required == true) "Izoh (majburiy)" else "Izoh (ixtiyoriy)") },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        },
    )
}

/** Oldin shu nosozlik qanday bartaraf etilgani. [onPick] berilsa, bosilganda matn maydonga olinadi. */
@Composable
fun SolutionHints(solutions: List<Solution>, onPick: ((String) -> Unit)?) {
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color(0xFFE8F5E9))) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Oldin shunday bartaraf etilgan", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = Green)
            if (solutions.isEmpty()) Text("Hali yechim kiritilmagan", fontSize = 15.sp, color = Grey)
            solutions.take(5).forEach { s ->
                val m = if (onPick != null) Modifier.fillMaxWidth().background(Color.White, RoundedCornerShape(8.dp)).clickable { onPick(s.text) }.padding(10.dp) else Modifier.fillMaxWidth()
                Row(m, horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("✔ ${s.text}", fontSize = 16.sp, modifier = Modifier.weight(1f))
                    if (s.count > 1) Text("  ${s.count}×", fontSize = 14.sp, color = Grey)
                }
            }
            if (onPick != null && solutions.isNotEmpty()) Text("Mos kelsa, bosing — matn pastga ko'chadi", fontSize = 13.sp, color = Grey)
        }
    }
}

/** Davom ettirishda: nosozlik qanday bartaraf etilgani majburiy. */
@Composable
fun ResolutionDialog(fault: String, reason: String, solutions: List<Solution>, confirmText: String, onDismiss: () -> Unit, onConfirm: (String) -> Unit) {
    var text by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = { TextButton(enabled = text.trim().length >= 3, onClick = { onConfirm(text.trim()) }) { Text(confirmText, fontSize = 18.sp) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Bekor qilish", fontSize = 18.sp) } },
        title = { Text("Nosozlik qanday bartaraf etildi?") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = Color(0xFFFFEBEE))) {
                    Column(Modifier.padding(12.dp)) {
                        Text(fault.ifBlank { reason }, fontSize = 19.sp, fontWeight = FontWeight.Bold, color = Red)
                        if (fault.isNotBlank()) Text(reason, fontSize = 14.sp, color = Grey)
                    }
                }
                if (solutions.isNotEmpty()) SolutionHints(solutions) { text = it }
                OutlinedTextField(
                    text, { text = it }, label = { Text("Qanday hal qilindi? (kamida 3 belgi)") },
                    minLines = 3, modifier = Modifier.fillMaxWidth(),
                )
            }
        },
    )
}

@Composable
fun ModelDialog(plan: List<PlanItem>, currentId: Long?, onDismiss: () -> Unit, onPick: (PlanItem) -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = {},
        dismissButton = { TextButton(onClick = onDismiss) { Text("Bekor qilish", fontSize = 18.sp) } },
        title = { Text("Modelni almashtirish") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                PlanList(plan.filter { it.plan_item_id != currentId }, enabled = true, onPick = onPick)
            }
        },
    )
}

@Composable
fun ReprintDialog(labels: List<RecentLabel>, onDismiss: () -> Unit, onConfirm: (RecentLabel, String) -> Unit) {
    var picked by remember { mutableStateOf<RecentLabel?>(null) }
    var reason by remember { mutableStateOf("") }
    val reasons = listOf("Buzildi", "Xira chiqdi", "Yirtildi", "Boshqa")
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = { TextButton(enabled = picked != null && reason.isNotBlank(), onClick = { onConfirm(picked!!, reason) }) { Text("Chop etish", fontSize = 18.sp) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Bekor qilish", fontSize = 18.sp) } },
        title = { Text("Qayta chop etish") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                Text("Oxirgi labellar (shu smena):", fontSize = 14.sp, color = Grey)
                labels.forEach { l ->
                    Row(Modifier.fillMaxWidth().clickable { picked = l }, verticalAlignment = Alignment.CenterVertically) {
                        RadioButton(selected = picked?.id == l.id, onClick = { picked = l })
                        Column {
                            Text(l.serial, fontSize = 17.sp, fontWeight = FontWeight.Bold)
                            Text("${l.product}  ${fmtTime(l.printed_at)}", fontSize = 13.sp, color = Grey)
                        }
                    }
                }
                Text("Sabab:", fontSize = 14.sp, color = Grey, modifier = Modifier.padding(top = 8.dp))
                reasons.forEach { r ->
                    Row(Modifier.fillMaxWidth().clickable { reason = r }, verticalAlignment = Alignment.CenterVertically) {
                        RadioButton(selected = reason == r, onClick = { reason = r })
                        Text(r, fontSize = 17.sp)
                    }
                }
            }
        },
    )
}

@Composable
fun HandoverDialog(onDismiss: () -> Unit, onConfirm: (String, String, String) -> Unit) {
    var equipment by remember { mutableStateOf("ok") }
    var problem by remember { mutableStateOf("") }
    var note by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = { TextButton(enabled = equipment == "ok" || problem.isNotBlank(), onClick = { onConfirm(equipment, problem.trim(), note.trim()) }) { Text("Topshirish", fontSize = 18.sp) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Bekor qilish", fontSize = 18.sp) } },
        title = { Text("Topshirish") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("Uskuna holati:", fontSize = 15.sp, color = Grey)
                Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.clickable { equipment = "ok" }) { RadioButton(equipment == "ok", { equipment = "ok" }); Text("Soz", fontSize = 18.sp) }
                Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.clickable { equipment = "problem" }) { RadioButton(equipment == "problem", { equipment = "problem" }); Text("Muammo bor", fontSize = 18.sp, color = Red) }
                if (equipment == "problem") OutlinedTextField(problem, { problem = it }, label = { Text("Muammo izohi (majburiy)") }, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(note, { note = it }, label = { Text("Izoh (ixtiyoriy)") }, modifier = Modifier.fillMaxWidth())
                Text("Qabul qiluvchi shu telefonda login va parol bilan qabul qiladi. Siz tizimdan chiqarilasiz.", fontSize = 14.sp, color = Grey)
            }
        },
    )
}

@Composable
fun PrintJobDialog(job: PrintJob, onClose: () -> Unit) {
    AlertDialog(
        onDismissRequest = { if (job.finished) onClose() },
        confirmButton = { if (job.finished) TextButton(onClick = onClose) { Text("Yopish", fontSize = 18.sp) } },
        title = { Text(if (!job.finished) "Chop etilmoqda…" else if (job.error.isNullOrBlank()) "Tayyor" else "Xato") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("${job.done} / ${job.total}", fontSize = 36.sp, fontWeight = FontWeight.Bold, color = Blue)
                LinearProgressIndicator(progress = { if (job.total == 0) 0f else job.done.toFloat() / job.total }, Modifier.fillMaxWidth().height(10.dp))
                if (job.finished) Text("${job.total} tadan ${job.printed} tasi chiqdi", fontSize = 18.sp)
                if (!job.error.isNullOrBlank()) Text(job.error, color = Red, fontSize = 16.sp)
            }
        },
    )
}
