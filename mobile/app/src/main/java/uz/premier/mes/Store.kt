package uz.premier.mes

import android.content.Context

/** Telefonda saqlanadigan sozlamalar: token, tanlangan liniya, tanlangan printer va chop etish miqdori. */
class Store(context: Context) {
    private val p = context.getSharedPreferences("mes", Context.MODE_PRIVATE)

    var token: String?
        get() = p.getString("token", null)
        set(v) = p.edit().apply { if (v == null) remove("token") else putString("token", v) }.apply()

    var serverUrl: String
        get() = p.getString("server_url", "") ?: ""
        set(v) = p.edit().putString("server_url", v).apply()

    var lineId: Long
        get() = p.getLong("line_id", 0)
        set(v) = p.edit().putLong("line_id", v).apply()

    var lineName: String
        get() = p.getString("line_name", "") ?: ""
        set(v) = p.edit().putString("line_name", v).apply()

    var bindingId: Long
        get() = p.getLong("binding_id", 0)
        set(v) = p.edit().putLong("binding_id", v).apply()

    var copies: Int
        get() = p.getInt("copies", 1)
        set(v) = p.edit().putInt("copies", v).apply()

    var userName: String
        get() = p.getString("user_name", "") ?: ""
        set(v) = p.edit().putString("user_name", v).apply()
}
