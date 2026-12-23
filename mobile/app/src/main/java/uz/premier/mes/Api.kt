package uz.premier.mes

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

// ---------- serverdan keladigan modellar (backend/internal/opflow) ----------

@Serializable data class LineRef(val id: Long, val code: String = "", val name: String = "")
@Serializable data class UserMe(val id: Long, val login: String, val display_name: String = "")
@Serializable data class LoginResp(val token: String, val user: UserMe)

@Serializable
data class PlanItem(
    val plan_item_id: Long,
    val plan_date: String = "",
    val shift_no: Int = 0,
    val product_id: Long = 0,
    val prefix: String = "",
    val name: String = "",
    val planned: Int = 0,
    val fact: Int = 0,
    val remaining: Int = 0,
    val allow_overplan: Boolean = false,
    val version: Int = 0,
)

@Serializable data class RunInfo(val id: Long, val item: PlanItem? = null, val started_at: String = "")

@Serializable
data class DowntimeInfo(
    val id: Long,
    val reason_id: Long,
    val reason: String,
    val category: String = "",
    val kind: String = "",
    val source: String = "",
    val note: String = "",
    val started_at: String,
    val requires_fault: Boolean = false,
    val fault_id: Long? = null,
    val fault: String = "",
    val solutions: List<Solution> = emptyList(),
)

@Serializable data class Solution(val text: String, val count: Int = 1, val last_at: String = "")
@Serializable data class FaultInfo(val id: Long, val name: String, val uses: Int = 0, val solutions: List<Solution> = emptyList())

/** To'xtatishda tanlangan nosozlik: mavjudi (id) yoki yangi nom. */
data class FaultChoice(val id: Long? = null, val name: String = "")

@Serializable data class ShiftInfo(val shift_no: Int, val name: String, val plan_date: String, val start: String = "", val end: String = "")
@Serializable data class PrinterInfo(val id: Long, val printer_name: String, val template_name: String, val print_language: String = "")
@Serializable data class RecentLabel(val id: Long, val serial: String, val product: String = "", val printed_at: String = "", val operator: String = "")
@Serializable data class LabelResult(val id: Long = 0, val serial: String = "", val status: String = "", val error: String? = null)

@Serializable
data class PrintJob(
    val job_id: String,
    val total: Int,
    val done: Int = 0,
    val printed: Int = 0,
    val finished: Boolean = false,
    val error: String? = null,
    val labels: List<LabelResult> = emptyList(),
)

@Serializable data class SessionInfo(val id: Long, val operator_id: Long, val operator_name: String = "", val started_at: String = "")

@Serializable
data class AcceptInfo(
    val kind: String, // handover | shift_end
    val handover_id: Long = 0,
    val from_operator: String = "",
    val since: String = "",
    val equipment_status: String = "",
    val problem_note: String = "",
    val note: String = "",
    val printed_in_session: Int = 0,
    val product: String = "",
    val can_accept: Boolean = true,
    val rejections: List<String> = emptyList(),
)

@Serializable
data class Snapshot(
    val server_time: String,
    val line: LineRef,
    val state: String, // no_operator | waiting | running | stopped | handover | shift_end
    val state_since: String,
    val session: SessionInfo? = null,
    val mine: Boolean = false,
    val run: RunInfo? = null,
    val downtime: DowntimeInfo? = null,
    val shift: ShiftInfo? = null,
    val plan_status: String = "ok", // ok | no_shift | not_locked
    val plan: List<PlanItem> = emptyList(),
    val printers: List<PrinterInfo> = emptyList(),
    val recent_labels: List<RecentLabel> = emptyList(),
    val print_batch_max: Int = 50,
    val job: PrintJob? = null,
    val accept: AcceptInfo? = null,
)

@Serializable
data class PublicState(
    val line: LineRef,
    val state: String,
    val state_since: String = "",
    val accept: AcceptInfo? = null,
    val operator: String? = null,
    val server_time: String = "",
)

@Serializable
data class Reason(
    val id: Long,
    val name: String,
    val kind: String = "",
    val comment_required: Boolean = false,
    val requires_fault: Boolean = false,
    val category_id: Long = 0,
    val category: String = "",
)

// ---------- HTTP mijoz ----------

class ApiException(val status: Int, val code: String, override val message: String, val data: JsonElement? = null) : Exception(message)

val AppJson = Json { ignoreUnknownKeys = true; coerceInputValues = true; isLenient = true }

class Api(private val baseUrl: () -> String, private val token: () -> String?) {
    private val http = OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .writeTimeout(15, TimeUnit.SECONDS)
        .build()
    private val jsonType = "application/json; charset=utf-8".toMediaType()

    /** Xom so'rov. Tarmoq xatosida IOException, server xatosida ApiException. */
    suspend fun request(method: String, path: String, body: JsonObject? = null, idemKey: String? = null, auth: Boolean = true): String =
        withContext(Dispatchers.IO) {
            val b = Request.Builder().url(baseUrl().trimEnd('/') + "/api" + path)
            if (auth) token()?.let { b.header("Authorization", "Bearer $it") }
            if (idemKey != null) b.header("Idempotency-Key", idemKey)
            if (method == "GET") b.get() else b.method(method, (body ?: buildJsonObject { }).toString().toRequestBody(jsonType))
            http.newCall(b.build()).execute().use { r ->
                val text = r.body?.string().orEmpty()
                if (r.isSuccessful) return@use text
                var code = ""
                var msg = "Xatolik (${r.code})"
                var data: JsonElement? = null
                try {
                    val o = AppJson.parseToJsonElement(text).jsonObject
                    o["error"]?.jsonPrimitive?.contentOrNull?.let { msg = it }
                    o["code"]?.jsonPrimitive?.contentOrNull?.let { code = it }
                    data = o["data"]
                } catch (_: Exception) {
                }
                throw ApiException(r.code, code, msg, data)
            }
        }

    /** Multipart so'rov (rasm yuborish). Xato javoblarini request() uslubidagi ApiException ga o'giradi. */
    private suspend fun multipart(path: String, parts: List<MultipartBody.Part>): String =
        withContext(Dispatchers.IO) {
            val body = MultipartBody.Builder().setType(MultipartBody.FORM).apply { parts.forEach { addPart(it) } }.build()
            val b = Request.Builder().url(baseUrl().trimEnd('/') + "/api" + path).post(body)
            http.newCall(b.build()).execute().use { r ->
                val text = r.body?.string().orEmpty()
                if (r.isSuccessful) return@use text
                var code = ""
                var msg = "Xatolik (${r.code})"
                var data: JsonElement? = null
                try {
                    val o = AppJson.parseToJsonElement(text).jsonObject
                    o["error"]?.jsonPrimitive?.contentOrNull?.let { msg = it }
                    o["code"]?.jsonPrimitive?.contentOrNull?.let { code = it }
                    data = o["data"]
                } catch (_: Exception) {
                }
                throw ApiException(r.code, code, msg, data)
            }
        }

    private fun imagePart(bytes: ByteArray): MultipartBody.Part =
        MultipartBody.Part.createFormData("file", "face.jpg", bytes.toRequestBody("image/jpeg".toMediaType()))

    private inline fun <reified T> parse(text: String): T = AppJson.decodeFromString(text)

    private fun obj(vararg p: Pair<String, Any?>): JsonObject = buildJsonObject {
        for ((k, v) in p) when (v) {
            null -> {}
            is Number -> put(k, JsonPrimitive(v))
            is Boolean -> put(k, JsonPrimitive(v))
            else -> put(k, JsonPrimitive(v.toString()))
        }
    }

    suspend fun lines(): List<LineRef> = parse(request("GET", "/mobile/lines", auth = false))

    suspend fun settingsLines(password: String): List<LineRef> =
        parse(request("POST", "/mobile/settings", obj("password" to password), auth = false))

    suspend fun login(login: String, password: String): LoginResp =
        parse(request("POST", "/auth/login", obj("login" to login, "password" to password, "client" to "mobile"), auth = false))

    /** Yuz bilan kirish: JPEG rasm baytlari multipart "file" qismida yuboriladi. */
    suspend fun faceLogin(imageBytes: ByteArray): LoginResp =
        parse(multipart("/auth/face", listOf(imagePart(imageBytes))))

    /** Yuz bilan qabul qilish: rasm + liniya identifikatori. */
    suspend fun faceAccept(lineId: Long, imageBytes: ByteArray): LoginResp =
        parse(
            multipart(
                "/handover/accept-face",
                listOf(
                    imagePart(imageBytes),
                    MultipartBody.Part.createFormData("line_id", null, lineId.toString().toRequestBody(null)),
                ),
            ),
        )

    suspend fun publicState(lineId: Long): PublicState = parse(request("GET", "/mobile/line-state?line_id=$lineId", auth = false))
    suspend fun state(lineId: Long): Snapshot = parse(request("GET", "/operator/state?line_id=$lineId"))
    suspend fun reasons(): List<Reason> = parse(request("GET", "/meta/downtime-reasons"))

    suspend fun accept(lineId: Long, login: String, password: String): LoginResp =
        parse(request("POST", "/handover/accept", obj("line_id" to lineId, "login" to login, "password" to password), auth = false))

    suspend fun reject(lineId: Long, login: String, password: String, note: String) {
        request("POST", "/handover/reject", obj("line_id" to lineId, "login" to login, "password" to password, "note" to note), auth = false)
    }

    suspend fun sessionStart(lineId: Long, key: String) { request("POST", "/operator/session/start", obj("line_id" to lineId), key) }
    suspend fun sessionFinish(lineId: Long, key: String) { request("POST", "/operator/session/finish", obj("line_id" to lineId), key) }
    suspend fun faults(reasonId: Long): List<FaultInfo> = parse(request("GET", "/meta/faults?reason_id=$reasonId"))

    suspend fun runStart(lineId: Long, itemId: Long, version: Int, resolution: String, key: String) {
        request("POST", "/operator/runs/start", obj("line_id" to lineId, "plan_item_id" to itemId, "plan_version" to version, "resolution" to resolution.ifBlank { null }), key)
    }
    suspend fun runFinish(lineId: Long, reasonId: Long, note: String, fault: FaultChoice?, key: String) {
        request("POST", "/operator/runs/finish", obj("line_id" to lineId, "reason_id" to reasonId, "note" to note, "fault_id" to fault?.id, "fault_name" to fault?.name?.ifBlank { null }), key)
    }
    suspend fun downtimeStart(lineId: Long, reasonId: Long, note: String, fault: FaultChoice?, key: String) {
        request("POST", "/operator/downtimes/start", obj("line_id" to lineId, "reason_id" to reasonId, "note" to note, "fault_id" to fault?.id, "fault_name" to fault?.name?.ifBlank { null }), key)
    }
    suspend fun downtimeReason(lineId: Long, reasonId: Long, note: String, fault: FaultChoice?, resolution: String, key: String) {
        request(
            "POST", "/operator/downtimes/reason",
            obj("line_id" to lineId, "reason_id" to reasonId, "note" to note, "fault_id" to fault?.id, "fault_name" to fault?.name?.ifBlank { null }, "resolution" to resolution.ifBlank { null }), key,
        )
    }
    suspend fun downtimeResume(lineId: Long, resolution: String, key: String) {
        request("POST", "/operator/downtimes/resume", obj("line_id" to lineId, "resolution" to resolution.ifBlank { null }), key)
    }

    suspend fun print(lineId: Long, bindingId: Long, copies: Int, version: Int, key: String): PrintJob =
        parse(request("POST", "/operator/print", obj("line_id" to lineId, "binding_id" to bindingId, "copies" to copies, "plan_version" to version), key))

    suspend fun printJob(id: String): PrintJob = parse(request("GET", "/operator/print/jobs/$id"))
    suspend fun reprint(lineId: Long, labelId: Long, bindingId: Long, reason: String, key: String) {
        request("POST", "/operator/reprint", obj("line_id" to lineId, "label_id" to labelId, "binding_id" to bindingId, "reason" to reason), key)
    }

    suspend fun handoverStart(lineId: Long, equipment: String, problemNote: String, note: String, key: String) {
        request("POST", "/operator/handover/start", obj("line_id" to lineId, "equipment_status" to equipment, "problem_note" to problemNote, "note" to note), key)
    }
    suspend fun handoverCancel(lineId: Long, key: String) { request("POST", "/operator/handover/cancel", obj("line_id" to lineId), key) }
    suspend fun handoverEquipment(lineId: Long, equipment: String, note: String, key: String) {
        request("POST", "/operator/handover/equipment", obj("line_id" to lineId, "equipment_status" to equipment, "note" to note), key)
    }
}

fun ioMessage(e: Throwable): String = when (e) {
    is ApiException -> e.message
    is IOException -> "Serverga ulanib bo'lmadi"
    else -> e.message ?: "Xatolik"
}
