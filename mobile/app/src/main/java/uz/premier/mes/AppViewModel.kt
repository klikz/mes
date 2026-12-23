package uz.premier.mes

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.File
import java.io.IOException
import java.time.OffsetDateTime
import java.util.UUID

data class UiState(
    val token: String? = null,
    val userName: String = "",
    val lineId: Long = 0,
    val lineName: String = "",
    val snap: Snapshot? = null,
    val pub: PublicState? = null,
    val online: Boolean = true,
    val busy: Boolean = false,
    val message: String? = null,
    val planChanged: String? = null,
    val job: PrintJob? = null,
    val reasons: List<Reason> = emptyList(),
    val copies: Int = 1,
    val bindingId: Long = 0,
    val clockOffsetMs: Long = 0,
    // Yuz bilan kirish/qabul oqimi
    val faceUploading: Boolean = false,
    val faceError: String? = null,
)

fun isoMs(iso: String): Long = try {
    OffsetDateTime.parse(iso).toInstant().toEpochMilli()
} catch (_: Exception) {
    0L
}

class AppViewModel(app: Application) : AndroidViewModel(app) {
    companion object {
        /** Yuz uchun rasm hajmi chegarasi: 10 MB. */
        const val MAX_FACE_IMAGE_BYTES = 10L * 1024 * 1024
    }

    private val store = Store(app)
    private val api = Api({ store.serverUrl.ifBlank { BuildConfig.SERVER_URL } }) { store.token }
    private val _ui = MutableStateFlow(
        UiState(
            token = store.token, userName = store.userName, lineId = store.lineId, lineName = store.lineName,
            copies = store.copies, bindingId = store.bindingId,
        ),
    )
    val ui: StateFlow<UiState> = _ui.asStateFlow()
    private var jobTracker: Job? = null

    init {
        viewModelScope.launch {
            while (true) {
                refresh()
                delay(3000)
            }
        }
    }

    private fun key() = UUID.randomUUID().toString()

    // ---------- holatni yangilash ----------

    private suspend fun refresh() {
        val s = _ui.value
        if (s.lineId == 0L) return
        try {
            if (s.token != null) {
                val snap = api.state(s.lineId)
                applySnapshot(snap)
                if (_ui.value.reasons.isEmpty()) {
                    runCatching { api.reasons() }.onSuccess { r -> _ui.update { it.copy(reasons = r) } }
                }
            } else {
                val pub = api.publicState(s.lineId)
                _ui.update { it.copy(pub = pub, online = true, snap = null, clockOffsetMs = isoMs(pub.server_time) - System.currentTimeMillis()) }
            }
        } catch (e: ApiException) {
            if (e.status == 401 && s.token != null) {
                localLogout("Sessiya tugagan, qayta kiring")
            } else {
                _ui.update { it.copy(online = true, message = if (s.token != null) e.message else it.message) }
            }
        } catch (_: IOException) {
            _ui.update { it.copy(online = false) }
        }
    }

    private fun applySnapshot(snap: Snapshot) {
        // Liniya boshqa operator nomida (yoki seans yopilgan): bu telefonda kirish talab qilinadi
        if (!snap.mine) {
            store.token = null
            _ui.update { it.copy(token = null, snap = null, online = true, message = if (snap.state == "no_operator") "Seans yakunlangan" else it.message) }
            return
        }
        var binding = _ui.value.bindingId
        if (snap.printers.none { it.id == binding }) binding = snap.printers.firstOrNull()?.id ?: 0
        store.bindingId = binding
        _ui.update { it.copy(snap = snap, online = true, bindingId = binding, clockOffsetMs = isoMs(snap.server_time) - System.currentTimeMillis()) }
        val job = snap.job
        if (job != null && !job.finished && jobTracker?.isActive != true) trackJob(job)
    }

    private fun localLogout(message: String? = null) {
        store.token = null
        jobTracker?.cancel()
        _ui.update { it.copy(token = null, snap = null, job = null, message = message ?: it.message) }
    }

    // ---------- amallar ----------

    private fun act(block: suspend () -> Unit) {
        viewModelScope.launch {
            _ui.update { it.copy(busy = true) }
            try {
                block()
            } catch (e: ApiException) {
                if (e.code == "PLAN_CHANGED") _ui.update { it.copy(planChanged = e.message) }
                else _ui.update { it.copy(message = e.message) }
            } catch (_: IOException) {
                _ui.update { it.copy(message = "Serverga ulanib bo'lmadi", online = false) }
            } finally {
                _ui.update { it.copy(busy = false) }
            }
            refresh()
        }
    }

    private fun setToken(r: LoginResp) {
        store.token = r.token
        store.userName = r.user.display_name
        _ui.update { it.copy(token = r.token, userName = r.user.display_name, message = null, faceError = null) }
    }

    fun login(login: String, password: String) = act {
        setToken(api.login(login, password))
        try {
            api.sessionStart(_ui.value.lineId, key())
        } catch (e: Exception) {
            localLogout()
            throw e
        }
    }

    /** Qabul qilish dialogi: login/parol bilan liniyani qabul qiladi (topshirish yoki smena almashinuvi). */
    fun accept(login: String, password: String) = act {
        setToken(api.accept(_ui.value.lineId, login, password))
    }

    // ---------- yuz bilan kirish / qabul qilish ----------

    /** Kamera faylini o'qiydi: 10 MB dan katta bo'lmasligini tekshiradi. */
    private fun readFaceImage(file: File): ByteArray {
        if (!file.exists() || file.length() == 0L) throw ApiException(0, "", "Rasm o'qilmadi")
        if (file.length() > MAX_FACE_IMAGE_BYTES) throw ApiException(0, "", "Rasm juda katta")
        return file.readBytes()
    }

    /** Yuz bilan kirish: parol bilan kirish kabi seansni ham boshlaydi. */
    fun faceLogin(file: File) {
        viewModelScope.launch {
            _ui.update { it.copy(faceUploading = true, faceError = null) }
            try {
                val bytes = readFaceImage(file)
                setToken(api.faceLogin(bytes))
                try {
                    api.sessionStart(_ui.value.lineId, key())
                } catch (e: Exception) {
                    localLogout()
                    throw e
                }
            } catch (e: Exception) {
                _ui.update { it.copy(faceError = ioMessage(e)) }
            } finally {
                _ui.update { it.copy(faceUploading = false) }
                runCatching { file.delete() }
            }
            refresh()
        }
    }

    /** Yuz bilan qabul qilish: muvaffaqiyatda token saqlanadi va qabul oynasi yopiladi. */
    fun faceAccept(file: File) {
        viewModelScope.launch {
            _ui.update { it.copy(faceUploading = true, faceError = null) }
            try {
                val bytes = readFaceImage(file)
                setToken(api.faceAccept(_ui.value.lineId, bytes))
            } catch (e: Exception) {
                _ui.update { it.copy(faceError = ioMessage(e)) }
            } finally {
                _ui.update { it.copy(faceUploading = false) }
                runCatching { file.delete() }
            }
            refresh()
        }
    }

    fun dismissFaceError() = _ui.update { it.copy(faceError = null) }

    fun reject(login: String, password: String, note: String) = act {
        api.reject(_ui.value.lineId, login, password, note)
        _ui.update { it.copy(message = "Topshirish rad etildi. Izoh yuborildi.") }
    }

    /** Chiquvchi operator topshirishni bekor qiladi (telefondan chiqarilgan bo'lsa, qayta kirib). */
    fun cancelOwnHandover(login: String, password: String) = act {
        setToken(api.login(login, password))
        try {
            api.sessionStart(_ui.value.lineId, key())
            api.handoverCancel(_ui.value.lineId, key())
        } catch (e: Exception) {
            localLogout()
            throw e
        }
    }

    fun startRun(item: PlanItem, resolution: String = "") = act { api.runStart(_ui.value.lineId, item.plan_item_id, item.version, resolution, key()) }
    fun finishRun(reason: Reason, note: String, fault: FaultChoice?) = act { api.runFinish(_ui.value.lineId, reason.id, note, fault, key()) }
    fun stop(reason: Reason, note: String, fault: FaultChoice?) = act { api.downtimeStart(_ui.value.lineId, reason.id, note, fault, key()) }
    fun changeReason(reason: Reason, note: String, fault: FaultChoice?, resolution: String) =
        act { api.downtimeReason(_ui.value.lineId, reason.id, note, fault, resolution, key()) }
    fun resume(resolution: String) = act { api.downtimeResume(_ui.value.lineId, resolution, key()) }

    /** Tanlangan sabab uchun oldin kiritilgan nosozliklar (yechim tavsiyalari bilan). Tarmoq xatosida bo'sh ro'yxat. */
    suspend fun faultsFor(reasonId: Long): List<FaultInfo> = runCatching { api.faults(reasonId) }.getOrDefault(emptyList())

    fun finishSession() = act {
        api.sessionFinish(_ui.value.lineId, key())
        localLogout()
    }

    fun handoverStart(equipment: String, problemNote: String, note: String) = act {
        api.handoverStart(_ui.value.lineId, equipment, problemNote, note, key())
        localLogout() // chiquvchi operator shu telefonda tizimdan chiqariladi (5.7)
    }

    fun handoverCancel() = act { api.handoverCancel(_ui.value.lineId, key()) }
    fun handoverEquipment(equipment: String, note: String) = act { api.handoverEquipment(_ui.value.lineId, equipment, note, key()) }

    fun reprint(label: RecentLabel, reason: String) = act {
        val s = _ui.value
        api.reprint(s.lineId, label.id, s.bindingId, reason, key())
        _ui.update { it.copy(message = "Qayta chop etildi: ${label.serial}") }
    }

    fun print() = act {
        val s = _ui.value
        val item = s.snap?.run?.item ?: return@act
        if (s.bindingId == 0L) throw ApiException(0, "", "Printer sozlanmagan")
        trackJob(api.print(s.lineId, s.bindingId, s.copies, item.version, key()))
    }

    private fun trackJob(first: PrintJob) {
        jobTracker?.cancel()
        _ui.update { it.copy(job = first) }
        jobTracker = viewModelScope.launch {
            var j = first
            while (!j.finished) {
                delay(600)
                try {
                    j = api.printJob(j.job_id)
                    _ui.update { it.copy(job = j) }
                } catch (e: ApiException) {
                    if (e.status == 404) break
                } catch (_: IOException) {
                }
            }
            refresh()
        }
    }

    fun closeJob() = _ui.update { it.copy(job = null) }
    fun dismissMessage() = _ui.update { it.copy(message = null) }
    fun dismissPlanChanged() = _ui.update { it.copy(planChanged = null) }

    // ---------- sozlamalar ----------

    fun setCopies(n: Int) {
        val max = _ui.value.snap?.print_batch_max ?: 50
        val v = n.coerceIn(1, max)
        store.copies = v
        _ui.update { it.copy(copies = v) }
    }

    fun setBinding(id: Long) {
        store.bindingId = id
        _ui.update { it.copy(bindingId = id) }
    }

    fun currentServerUrl(): String = store.serverUrl.ifBlank { BuildConfig.SERVER_URL }

    /** Kiritilgan manzilni tartibga keltiradi: bo'shliqlar olib tashlanadi, sxema bo'lmasa http:// qo'shiladi. */
    fun normalizeUrl(raw: String): String {
        val t = raw.trim().trimEnd('/')
        return if (t.isEmpty() || t.startsWith("http://") || t.startsWith("https://")) t else "http://$t"
    }

    /** Kiritilgan serverdagi liniyalar ro'yxati (parolsiz). */
    fun loadLines(url: String, onResult: (Result<List<LineRef>>) -> Unit) {
        viewModelScope.launch {
            onResult(runCatching { Api({ url }) { null }.lines() }.recoverCatching { throw Exception(ioMessage(it)) })
        }
    }

    /** Saqlash: parol oxirgi kiritilgan manzil orqali tekshiriladi; to'g'ri bo'lsagina manzil va liniya saqlanadi. */
    fun saveSettings(url: String, password: String, line: LineRef, onResult: (Result<Unit>) -> Unit) {
        viewModelScope.launch {
            val r = runCatching { Api({ url }) { null }.settingsLines(password) }
            if (r.isFailure) {
                onResult(Result.failure(Exception(ioMessage(r.exceptionOrNull()!!))))
                return@launch
            }
            store.serverUrl = url
            selectLine(line)
            onResult(Result.success(Unit))
        }
    }

    fun selectLine(line: LineRef) {
        store.lineId = line.id
        store.lineName = line.name
        store.token = null
        jobTracker?.cancel()
        _ui.update { UiState(lineId = line.id, lineName = line.name, copies = it.copies, bindingId = 0) }
    }
}
