package app.pinky.companion

import android.Manifest
import android.accessibilityservice.AccessibilityService
import android.app.KeyguardManager
import android.app.usage.UsageStatsManager
import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipboardManager
import android.content.ContentValues
import android.content.Intent
import android.content.pm.PackageManager
import android.hardware.camera2.CameraCharacteristics
import android.hardware.camera2.CameraManager
import android.location.LocationManager
import android.media.AudioManager
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.BatteryManager
import android.os.Environment
import android.os.PowerManager
import android.os.StatFs
import android.os.SystemClock
import android.provider.AlarmClock
import android.provider.CalendarContract
import android.provider.CallLog
import android.provider.ContactsContract
import android.provider.Settings
import android.provider.Telephony
import android.telephony.SmsManager
import android.view.KeyEvent
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import java.util.TimeZone

/**
 * The phone's own services, reached without a tap on the screen: alarms and
 * timers through the clock app, the calendar and contacts providers, recent
 * texts and notifications, and the phone's volume and settings panels
 * (docs/notes/companion-protocol.md, "Native tools").
 *
 * None of it needs the accessibility tree, so these run on the connection's
 * thread. The providers' permissions are runtime ones that only a screen can
 * ask for, which this app has none of: the person grants them once from the
 * computer (`adb shell pm grant <package> <permission>`), and without them
 * the reply says permission_needed and names the exact command.
 *
 * One-time codes in texts and notifications are masked here, before they
 * leave the phone (Secrets).
 */
class NativeTools(private val service: PinkyAccessibilityService) {

    /** set_alarm: an alarm in the clock app, or a countdown timer. */
    fun alarm(req: JSONObject): String {
        val kind = req.optString("kind", "alarm").lowercase(Locale.ROOT)
        val label = clip(req.optString("label").trim(), MAX_LABEL)
        val t0 = SystemClock.uptimeMillis()
        val j = Json(256)
        j.beginObject()
        when (kind) {
            "timer" -> {
                val seconds = req.optInt("seconds", 0)
                if (seconds !in 1..MAX_TIMER_SECONDS) {
                    throw RequestError("bad_request", "seconds must be 1 to $MAX_TIMER_SECONDS")
                }
                val intent = Intent(AlarmClock.ACTION_SET_TIMER)
                    .putExtra(AlarmClock.EXTRA_LENGTH, seconds)
                    .putExtra(AlarmClock.EXTRA_SKIP_UI, true)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                if (label.isNotEmpty()) intent.putExtra(AlarmClock.EXTRA_MESSAGE, label)
                start(intent, "a timer")
                j.field("kind", "timer")
                j.field("seconds", seconds)
                j.fieldIfNotEmpty("label", label)
            }
            else -> {
                val hour = req.optInt("hour", -1)
                val minute = req.optInt("minute", -1)
                if (hour !in 0..23 || minute !in 0..59) {
                    throw RequestError("bad_request", "hour must be 0-23 and minute 0-59")
                }
                val days = calendarDays(req)
                val intent = Intent(AlarmClock.ACTION_SET_ALARM)
                    .putExtra(AlarmClock.EXTRA_HOUR, hour)
                    .putExtra(AlarmClock.EXTRA_MINUTES, minute)
                    .putExtra(AlarmClock.EXTRA_SKIP_UI, true)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                if (label.isNotEmpty()) intent.putExtra(AlarmClock.EXTRA_MESSAGE, label)
                if (days.isNotEmpty()) intent.putIntegerArrayListExtra(AlarmClock.EXTRA_DAYS, days)
                start(intent, "an alarm")
                j.field("kind", "alarm")
                j.field("hour", hour)
                j.field("minute", minute)
                j.fieldIfNotEmpty("label", label)
                if (days.isNotEmpty()) {
                    j.name("days").beginArray()
                    days.forEach { j.value(isoDay(it)) }
                    j.endArray()
                }
            }
        }
        j.field("took_ms", SystemClock.uptimeMillis() - t0)
        j.endObject()
        return j.toString()
    }

    /**
     * The repeat days of an alarm: ISO day numbers (1 Monday to 7 Sunday) in
     * the request, as java.util.Calendar's own (2 Monday to 1 Sunday) in
     * Android's intent.
     */
    private fun calendarDays(req: JSONObject): ArrayList<Int> {
        val arr = req.optJSONArray("days") ?: return ArrayList()
        val out = LinkedHashSet<Int>()
        for (i in 0 until arr.length()) {
            val iso = arr.optInt(i, 0)
            if (iso !in 1..7) throw RequestError("bad_request", "days are 1 (Monday) to 7 (Sunday)")
            out.add(if (iso == 7) Calendar.SUNDAY else iso + 1)
        }
        return ArrayList(out)
    }

    private fun isoDay(calendarDay: Int): Int = if (calendarDay == Calendar.SUNDAY) 7 else calendarDay - 1

    /** search_contacts: the phone's contacts by name, nickname or number. */
    fun contacts(req: JSONObject): String {
        need(Manifest.permission.READ_CONTACTS, "READ_CONTACTS")
        val query = req.optString("query").trim()
        if (query.isEmpty()) throw RequestError("bad_request", "query is required")
        val limit = req.optInt("limit", 10).coerceIn(1, MAX_CONTACTS)
        val resolver = service.contentResolver
        val uri = Uri.withAppendedPath(ContactsContract.Contacts.CONTENT_FILTER_URI, Uri.encode(query))
        val people = ArrayList<Pair<Long, String>>()
        resolver.query(
            uri,
            arrayOf(ContactsContract.Contacts._ID, ContactsContract.Contacts.DISPLAY_NAME_PRIMARY),
            null,
            null,
            null,
        )?.use { c ->
            val idCol = c.getColumnIndexOrThrow(ContactsContract.Contacts._ID)
            val nameCol = c.getColumnIndexOrThrow(ContactsContract.Contacts.DISPLAY_NAME_PRIMARY)
            while (people.size < limit && c.moveToNext()) {
                val name = c.getString(nameCol) ?: continue
                people.add(c.getLong(idCol) to name)
            }
        }
        val j = Json(2 shl 10)
        j.beginObject()
        j.field("query", query)
        j.name("contacts").beginArray()
        for ((id, name) in people) {
            j.beginObject()
            j.field("name", name)
            j.field("id", id)
            j.name("numbers").beginArray()
            column(
                ContactsContract.CommonDataKinds.Phone.CONTENT_URI,
                ContactsContract.CommonDataKinds.Phone.NUMBER,
                id,
            ).forEach { j.value(it) }
            j.endArray()
            j.name("emails").beginArray()
            column(
                ContactsContract.CommonDataKinds.Email.CONTENT_URI,
                ContactsContract.CommonDataKinds.Email.ADDRESS,
                id,
            ).forEach { j.value(it) }
            j.endArray()
            j.endObject()
        }
        j.endArray()
        j.field("count", people.size)
        j.endObject()
        return j.toString()
    }

    /** One contact's numbers or addresses, without repeats. */
    private fun column(uri: Uri, column: String, contactId: Long): List<String> {
        val out = LinkedHashSet<String>()
        service.contentResolver.query(
            uri,
            arrayOf(column),
            ContactsContract.CommonDataKinds.Phone.CONTACT_ID + " = ?",
            arrayOf(contactId.toString()),
            null,
        )?.use { c ->
            val col = c.getColumnIndexOrThrow(column)
            while (c.moveToNext()) {
                val v = c.getString(col)?.trim().orEmpty()
                if (v.isNotEmpty()) out.add(v)
            }
        }
        return out.toList()
    }

    /** read_sms: recent texts, with one-time codes masked. */
    fun messages(req: JSONObject): String {
        need(Manifest.permission.READ_SMS, "READ_SMS")
        val limit = req.optInt("limit", 20).coerceIn(1, MAX_MESSAGES)
        val since = req.optLong("since_ms", 0L)
        val address = req.optString("address").trim()
        val where = StringBuilder("${Telephony.Sms.DATE} >= ?")
        val args = mutableListOf(since.toString())
        if (address.isNotEmpty()) {
            where.append(" AND ${Telephony.Sms.ADDRESS} LIKE ?")
            args.add("%" + like(address) + "%")
        }
        val rows = ArrayList<Row>()
        service.contentResolver.query(
            Telephony.Sms.CONTENT_URI,
            arrayOf(Telephony.Sms.ADDRESS, Telephony.Sms.BODY, Telephony.Sms.DATE, Telephony.Sms.TYPE),
            where.toString(),
            args.toTypedArray(),
            "${Telephony.Sms.DATE} DESC",
        )?.use { c ->
            while (rows.size < limit && c.moveToNext()) {
                rows.add(
                    Row(
                        address = c.getString(0).orEmpty(),
                        body = c.getString(1).orEmpty(),
                        at = c.getLong(2),
                        incoming = c.getInt(3) == Telephony.Sms.MESSAGE_TYPE_INBOX,
                    ),
                )
            }
        }
        val j = Json(4 shl 10)
        j.beginObject()
        j.name("messages").beginArray()
        var masked = 0
        for (r in rows) {
            val hidden = Secrets.hasCodes(r.body)
            if (hidden) masked++
            j.beginObject()
            j.fieldIfNotEmpty("address", r.address)
            j.field("incoming", r.incoming)
            j.field("at", r.at)
            j.field("time", time(r.at))
            j.field("body", Secrets.maskCodes(r.body))
            j.flag("otp_masked", hidden)
            j.endObject()
        }
        j.endArray()
        j.field("count", rows.size)
        j.field("otp_masked", masked)
        j.endObject()
        return j.toString()
    }

    /** read_notifications: the notifications the phone showed, newest first, with one-time codes masked. */
    fun notifications(req: JSONObject): String {
        if (!PinkyNotificationService.enabled(service)) {
            throw RequestError(
                "permission_needed",
                "Pinky may not read the phone's notifications yet: turn on notification access for Pinky, " +
                    "or run from the computer: adb shell cmd notification allow_listener " +
                    service.packageName + "/" + PinkyNotificationService::class.java.name,
            )
        }
        val limit = req.optInt("limit", 20).coerceIn(1, MAX_MESSAGES)
        val since = req.optLong("since_ms", 0L)
        val from = req.optString("package").trim()
        val rows = NotificationLog.recent(limit, since, from)
        val j = Json(4 shl 10)
        j.beginObject()
        j.name("notifications").beginArray()
        for (n in rows) {
            j.beginObject()
            j.field("package", n.packageName)
            j.fieldIfNotEmpty("app", n.app)
            j.fieldIfNotEmpty("title", n.title)
            j.fieldIfNotEmpty("text", n.text)
            j.field("at", n.at)
            j.field("time", time(n.at))
            j.flag("otp_masked", n.masked)
            j.endObject()
        }
        j.endArray()
        j.field("count", rows.size)
        j.endObject()
        return j.toString()
    }

    /** add_calendar_event: writes an event into a calendar the person owns. */
    fun calendar(req: JSONObject): String {
        need(Manifest.permission.WRITE_CALENDAR, "WRITE_CALENDAR")
        val title = clip(req.optString("title").trim(), MAX_TITLE)
        if (title.isEmpty()) throw RequestError("bad_request", "title is required")
        val allDay = req.optBoolean("all_day")
        val start = req.optLong("start_ms", 0L)
        var end = req.optLong("end_ms", 0L)
        if (start <= 0) throw RequestError("bad_request", "start_ms is required, in milliseconds since the epoch")
        if (end <= 0) end = start + if (allDay) DAY_MS else HOUR_MS
        if (end < start) throw RequestError("bad_request", "end_ms is before start_ms")
        val calendar = req.optLong("calendar_id", 0L).takeIf { it > 0 }?.let { WritableCalendar(it, "") } ?: writableCalendar()
        val values = ContentValues()
        values.put(CalendarContract.Events.CALENDAR_ID, calendar.id)
        values.put(CalendarContract.Events.TITLE, title)
        values.put(CalendarContract.Events.DTSTART, start)
        values.put(CalendarContract.Events.DTEND, end)
        values.put(CalendarContract.Events.EVENT_TIMEZONE, if (allDay) "UTC" else TimeZone.getDefault().id)
        values.put(CalendarContract.Events.ALL_DAY, if (allDay) 1 else 0)
        val place = clip(req.optString("location").trim(), MAX_PLACE)
        if (place.isNotEmpty()) values.put(CalendarContract.Events.EVENT_LOCATION, place)
        val notes = clip(req.optString("description").trim(), MAX_NOTES)
        if (notes.isNotEmpty()) values.put(CalendarContract.Events.DESCRIPTION, notes)
        val reminder = req.optInt("reminder_min", -1)
        if (reminder in 0..MAX_REMINDER_MIN) values.put(CalendarContract.Events.HAS_ALARM, 1)
        val uri = service.contentResolver.insert(CalendarContract.Events.CONTENT_URI, values)
            ?: throw RequestError("action_failed", "the calendar refused the event")
        val id = uri.lastPathSegment?.toLongOrNull() ?: 0L
        if (reminder in 0..MAX_REMINDER_MIN) {
            val minutes = ContentValues()
            minutes.put(CalendarContract.Reminders.EVENT_ID, id)
            minutes.put(CalendarContract.Reminders.MINUTES, reminder)
            minutes.put(CalendarContract.Reminders.METHOD, CalendarContract.Reminders.METHOD_ALERT)
            try {
                service.contentResolver.insert(CalendarContract.Reminders.CONTENT_URI, minutes)
            } catch (e: Exception) {
                // The event is in; only its reminder is missing.
            }
        }
        val j = Json(512)
        j.beginObject()
        j.field("id", id)
        j.field("title", title)
        j.field("calendar", calendar.name)
        j.field("calendar_id", calendar.id)
        j.field("start_ms", start)
        j.field("end_ms", end)
        j.field("all_day", allDay)
        j.field("start", time(start))
        j.field("end", time(end))
        j.fieldIfNotEmpty("location", place)
        j.endObject()
        return j.toString()
    }

    private class WritableCalendar(val id: Long, val name: String)

    /** The person's main calendar that this app may write to. */
    private fun writableCalendar(): WritableCalendar {
        val projection = arrayOf(
            CalendarContract.Calendars._ID,
            CalendarContract.Calendars.CALENDAR_DISPLAY_NAME,
        )
        service.contentResolver.query(
            CalendarContract.Calendars.CONTENT_URI,
            projection,
            "${CalendarContract.Calendars.CALENDAR_ACCESS_LEVEL} >= ?",
            arrayOf(CalendarContract.Calendars.CAL_ACCESS_CONTRIBUTOR.toString()),
            "${CalendarContract.Calendars.IS_PRIMARY} DESC, ${CalendarContract.Calendars._ID} ASC",
        )?.use { c ->
            if (c.moveToFirst()) return WritableCalendar(c.getLong(0), c.getString(1).orEmpty())
        }
        throw RequestError(
            "not_found",
            "no calendar on this phone lets Pinky write events: add an account with a calendar, " +
                "or grant WRITE_CALENDAR to this app",
        )
    }

    /** system: the phone's volume, ringer, torch and media, its state, or a settings panel, without a tap. */
    fun system(req: JSONObject): String {
        val audio = service.getSystemService(AudioManager::class.java)
            ?: throw RequestError("unsupported", "this phone has no audio service")
        return when (req.optString("action", "volume").lowercase(Locale.ROOT)) {
            "volume" -> volume(audio, req)
            "ringer" -> ringer(audio, req)
            "torch" -> torch(req)
            "media" -> media(audio, req)
            "status" -> status(audio)
            "clipboard_read" -> clipboardRead()
            "clipboard_write" -> clipboardWrite(req)
            "panel" -> panel(req)
            else -> throw RequestError("bad_request", "unknown system action: ${req.optString("action")}")
        }
    }

    /** status: the battery, network, storage, screen and volume, read without a permission beyond the network state. */
    private fun status(audio: AudioManager): String {
        val j = Json(1024)
        j.beginObject()
        // The sticky broadcast: a null receiver only reads the last one.
        val sticky = try {
            service.registerReceiver(null, android.content.IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        } catch (e: Exception) {
            null
        }
        if (sticky != null) {
            val level = sticky.getIntExtra(BatteryManager.EXTRA_LEVEL, -1)
            val scale = sticky.getIntExtra(BatteryManager.EXTRA_SCALE, -1)
            if (level >= 0 && scale > 0) j.field("battery", level * 100 / scale)
            val st = sticky.getIntExtra(BatteryManager.EXTRA_STATUS, -1)
            j.field(
                "charging",
                st == BatteryManager.BATTERY_STATUS_CHARGING || st == BatteryManager.BATTERY_STATUS_FULL,
            )
        }
        val cm = service.getSystemService(ConnectivityManager::class.java)
        val net = cm?.activeNetwork
        val caps = net?.let { cm.getNetworkCapabilities(it) }
        j.field(
            "network",
            when {
                caps == null -> "none"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "wifi"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "mobile"
                caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "ethernet"
                else -> "other"
            },
        )
        j.field("online", caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true)
        try {
            val stat = StatFs(Environment.getDataDirectory().path)
            j.field("storage_free_mb", stat.availableBytes / (1 shl 20))
            j.field("storage_total_mb", stat.totalBytes / (1 shl 20))
        } catch (e: Exception) {
            // No storage figures on this phone; the rest still answers.
        }
        val power = service.getSystemService(PowerManager::class.java)
        j.field("screen_on", power?.isInteractive == true)
        val keyguard = service.getSystemService(KeyguardManager::class.java)
        j.field("locked", keyguard?.isKeyguardLocked == true)
        j.name("volumes").beginObject()
        for (name in listOf("media", "ring", "alarm", "notification", "call", "system")) {
            val code = stream(name)
            val max = audio.getStreamMaxVolume(code)
            if (max > 0) j.field(name, Math.round(audio.getStreamVolume(code) * 100.0 / max).toInt())
        }
        j.endObject()
        j.endObject()
        return j.toString()
    }

    /** ringer: the phone's ringer mode, read or set. */
    private fun ringer(audio: AudioManager, req: JSONObject): String {
        val want = req.optString("mode").lowercase(Locale.ROOT)
        if (want.isNotEmpty()) {
            val mode = when (want) {
                "sound", "normal" -> AudioManager.RINGER_MODE_NORMAL
                "vibrate" -> AudioManager.RINGER_MODE_VIBRATE
                "silent", "mute" -> AudioManager.RINGER_MODE_SILENT
                else -> throw RequestError("bad_request", "mode is sound, vibrate or silent")
            }
            try {
                audio.ringerMode = mode
            } catch (e: SecurityException) {
                throw RequestError(
                    "permission_needed",
                    "Android needs Do Not Disturb access to change the ringer: adb shell cmd notification allow_dnd " +
                        service.packageName + ", or allow it in Settings › Notifications › Do Not Disturb access",
                )
            }
        }
        val mode = when (audio.ringerMode) {
            AudioManager.RINGER_MODE_SILENT -> "silent"
            AudioManager.RINGER_MODE_VIBRATE -> "vibrate"
            else -> "sound"
        }
        val j = Json(128)
        j.beginObject()
        j.field("mode", mode)
        j.endObject()
        return j.toString()
    }

    /** torch: the camera's flash, on or off. */
    private fun torch(req: JSONObject): String {
        val on = req.optBoolean("on", true)
        val cameras = service.getSystemService(CameraManager::class.java)
            ?: throw RequestError("unsupported", "this phone has no camera")
        val id = cameras.cameraIdList.firstOrNull { id ->
            val c = cameras.getCameraCharacteristics(id)
            c.get(CameraCharacteristics.FLASH_INFO_AVAILABLE) == true &&
                c.get(CameraCharacteristics.LENS_FACING) == CameraCharacteristics.LENS_FACING_BACK
        } ?: throw RequestError("unsupported", "this phone has no back camera flash")
        try {
            cameras.setTorchMode(id, on)
        } catch (e: Exception) {
            throw RequestError("action_failed", "Android could not turn the torch ${if (on) "on" else "off"}: ${e.message}")
        }
        val j = Json(64)
        j.beginObject()
        j.field("on", on)
        j.endObject()
        return j.toString()
    }

    /** media: play, pause, next, previous or stop the music that is playing. */
    private fun media(audio: AudioManager, req: JSONObject): String {
        val name = req.optString("media", "play_pause").lowercase(Locale.ROOT)
        val key = when (name) {
            "play_pause", "play", "pause", "toggle" -> KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE
            "next" -> KeyEvent.KEYCODE_MEDIA_NEXT
            "previous", "prev" -> KeyEvent.KEYCODE_MEDIA_PREVIOUS
            "stop" -> KeyEvent.KEYCODE_MEDIA_STOP
            else -> throw RequestError("bad_request", "media is play_pause, next, previous or stop, not $name")
        }
        val at = SystemClock.uptimeMillis()
        audio.dispatchMediaKeyEvent(KeyEvent(at, at, KeyEvent.ACTION_DOWN, key, 0))
        audio.dispatchMediaKeyEvent(KeyEvent(at, at, KeyEvent.ACTION_UP, key, 0))
        val j = Json(128)
        j.beginObject()
        j.field("media", name)
        j.field("playing", audio.isMusicActive)
        j.endObject()
        return j.toString()
    }

    /** clipboard_read: the text on the phone's clipboard. */
    private fun clipboardRead(): String {
        val cb = service.getSystemService(ClipboardManager::class.java)
            ?: throw RequestError("unsupported", "this phone has no clipboard")
        val clip = cb.primaryClip
        val text = if (clip != null && clip.itemCount > 0) clip.getItemAt(0).coerceToText(service)?.toString().orEmpty() else ""
        val j = Json(1024)
        j.beginObject()
        j.field("text", clip(text, MAX_CLIPBOARD))
        j.field("empty", text.isEmpty())
        j.field("length", text.length)
        j.endObject()
        return j.toString()
    }

    /** clipboard_write: puts text on the phone's clipboard. */
    private fun clipboardWrite(req: JSONObject): String {
        val cb = service.getSystemService(ClipboardManager::class.java)
            ?: throw RequestError("unsupported", "this phone has no clipboard")
        val text = req.optString("text")
        cb.setPrimaryClip(ClipData.newPlainText("Pinky", text))
        val j = Json(128)
        j.beginObject()
        j.field("written", true)
        j.field("length", text.length)
        j.endObject()
        return j.toString()
    }

    private fun volume(audio: AudioManager, req: JSONObject): String {
        val stream = stream(req.optString("stream", "media"))
        val max = audio.getStreamMaxVolume(stream)
        if (max <= 0) throw RequestError("unsupported", "this phone has no volume for ${req.optString("stream")}")
        val before = audio.getStreamVolume(stream)
        var index = before
        when {
            req.has("level") -> index = Math.round(req.optDouble("level", 0.0) / 100.0 * max).toInt()
            req.has("change") -> index = before + req.optInt("change", 0)
            req.optBoolean("mute") -> index = 0
            else -> throw RequestError("bad_request", "give level (0-100), change (steps) or mute")
        }
        index = index.coerceIn(0, max)
        // Flags 0: no volume panel over what is on the screen.
        audio.setStreamVolume(stream, index, 0)
        val j = Json(256)
        j.beginObject()
        j.field("stream", req.optString("stream", "media"))
        j.field("level", Math.round(index * 100.0 / max).toInt())
        j.field("index", index)
        j.field("max", max)
        j.field("was", Math.round(before * 100.0 / max).toInt())
        j.endObject()
        return j.toString()
    }

    private fun stream(name: String): Int = when (name.lowercase(Locale.ROOT)) {
        "media", "music" -> AudioManager.STREAM_MUSIC
        "ring", "ringer", "ringtone" -> AudioManager.STREAM_RING
        "alarm" -> AudioManager.STREAM_ALARM
        "notification" -> AudioManager.STREAM_NOTIFICATION
        "call", "voice" -> AudioManager.STREAM_VOICE_CALL
        "system" -> AudioManager.STREAM_SYSTEM
        else -> throw RequestError("bad_request", "unknown stream: $name (media, ring, alarm, notification, call, system)")
    }

    private fun panel(req: JSONObject): String {
        val name = req.optString("panel", "").lowercase(Locale.ROOT)
        val t0 = SystemClock.uptimeMillis()
        when (name) {
            "quick_settings" -> global(AccessibilityService.GLOBAL_ACTION_QUICK_SETTINGS)
            "notifications" -> global(AccessibilityService.GLOBAL_ACTION_NOTIFICATIONS)
            "volume" -> start(Intent(Settings.Panel.ACTION_VOLUME), "the volume panel")
            "internet" -> start(Intent(Settings.Panel.ACTION_INTERNET_CONNECTIVITY), "the internet panel")
            "wifi" -> start(Intent(Settings.Panel.ACTION_WIFI), "the Wi-Fi panel")
            "nfc" -> start(Intent(Settings.Panel.ACTION_NFC), "the NFC panel")
            "settings" -> start(Intent(Settings.ACTION_SETTINGS), "the settings app")
            else -> throw RequestError(
                "bad_request",
                "unknown panel: $name (volume, internet, wifi, nfc, quick_settings, notifications, settings)",
            )
        }
        val j = Json(128)
        j.beginObject()
        j.field("panel", name)
        j.field("took_ms", SystemClock.uptimeMillis() - t0)
        j.endObject()
        return j.toString()
    }

    private fun global(action: Int) {
        if (!service.performGlobalAction(action)) {
            throw RequestError("action_failed", "Android refused to open the panel")
        }
    }

    /** Starts an intent from this background service, which Android allows a service bound by the system. */
    private fun start(intent: Intent, what: String) {
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        try {
            service.startActivity(intent)
        } catch (e: ActivityNotFoundException) {
            throw RequestError("not_found", "no app on this phone takes ${what}: ${e.message}")
        } catch (e: SecurityException) {
            throw RequestError("action_failed", "Android refused ${what}: ${e.message}")
        }
    }

    /** read_call_log: recent calls. */
    fun callLog(req: JSONObject): String {
        need(Manifest.permission.READ_CALL_LOG, "READ_CALL_LOG")
        val limit = req.optInt("limit", 20).coerceIn(1, MAX_MESSAGES)
        val since = req.optLong("since_ms", 0L)
        val typeCode = when (req.optString("type").lowercase(Locale.ROOT)) {
            "incoming" -> CallLog.Calls.INCOMING_TYPE
            "outgoing" -> CallLog.Calls.OUTGOING_TYPE
            "missed" -> CallLog.Calls.MISSED_TYPE
            else -> -1
        }
        val where = StringBuilder("${CallLog.Calls.DATE} >= ?")
        val args = mutableListOf(since.toString())
        if (typeCode >= 0) {
            where.append(" AND ${CallLog.Calls.TYPE} = ?")
            args.add(typeCode.toString())
        }
        val j = Json(4 shl 10)
        j.beginObject()
        j.name("calls").beginArray()
        var count = 0
        service.contentResolver.query(
            CallLog.Calls.CONTENT_URI,
            arrayOf(CallLog.Calls.NUMBER, CallLog.Calls.CACHED_NAME, CallLog.Calls.DATE, CallLog.Calls.DURATION, CallLog.Calls.TYPE),
            where.toString(),
            args.toTypedArray(),
            "${CallLog.Calls.DATE} DESC",
        )?.use { c ->
            while (count < limit && c.moveToNext()) {
                val kind = when (c.getInt(4)) {
                    CallLog.Calls.INCOMING_TYPE -> "incoming"
                    CallLog.Calls.OUTGOING_TYPE -> "outgoing"
                    CallLog.Calls.MISSED_TYPE -> "missed"
                    CallLog.Calls.REJECTED_TYPE -> "rejected"
                    CallLog.Calls.BLOCKED_TYPE -> "blocked"
                    else -> "other"
                }
                j.beginObject()
                j.fieldIfNotEmpty("number", c.getString(0).orEmpty())
                j.fieldIfNotEmpty("name", c.getString(1).orEmpty())
                j.field("kind", kind)
                j.field("at", c.getLong(2))
                j.field("time", time(c.getLong(2)))
                j.field("seconds", c.getInt(3))
                j.endObject()
                count++
            }
        }
        j.endArray()
        j.field("count", count)
        j.endObject()
        return j.toString()
    }

    /** location: where the phone is, from its own last fix. */
    fun location(req: JSONObject): String {
        val fine = service.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
        val coarse = service.checkSelfPermission(Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED
        if (!fine && !coarse) {
            throw RequestError(
                "permission_needed",
                "Pinky does not have location yet. Grant it once from the computer: adb shell pm grant " +
                    service.packageName + " android.permission.ACCESS_FINE_LOCATION",
            )
        }
        val lm = service.getSystemService(LocationManager::class.java)
            ?: throw RequestError("unsupported", "this phone has no location service")
        var best: android.location.Location? = null
        for (p in listOf(LocationManager.GPS_PROVIDER, LocationManager.NETWORK_PROVIDER, LocationManager.PASSIVE_PROVIDER)) {
            val l = try {
                lm.getLastKnownLocation(p)
            } catch (e: SecurityException) {
                null
            } catch (e: Exception) {
                null
            }
            if (l != null && (best == null || l.time > best!!.time)) best = l
        }
        val l = best ?: throw RequestError("not_found", "the phone has no location fix yet: open Maps once, then try again")
        val j = Json(256)
        j.beginObject()
        j.field("latitude", l.latitude)
        j.field("longitude", l.longitude)
        j.field("accuracy_m", l.accuracy.toDouble())
        j.fieldIfNotEmpty("provider", l.provider)
        j.field("at", l.time)
        j.field("time", time(l.time))
        j.endObject()
        return j.toString()
    }

    /** read_calendar: the events in a span, from every calendar on the phone. */
    fun calendarList(req: JSONObject): String {
        need(Manifest.permission.READ_CALENDAR, "READ_CALENDAR")
        val start = req.optLong("start_ms", 0L).takeIf { it > 0 } ?: System.currentTimeMillis()
        val end = req.optLong("end_ms", 0L).takeIf { it > 0 } ?: (start + 7 * DAY_MS)
        val limit = req.optInt("limit", 50).coerceIn(1, 200)
        val uri = CalendarContract.Instances.CONTENT_URI.buildUpon()
            .appendPath(start.toString())
            .appendPath(end.toString())
            .build()
        val j = Json(4 shl 10)
        j.beginObject()
        j.name("events").beginArray()
        var count = 0
        service.contentResolver.query(
            uri,
            arrayOf(
                CalendarContract.Instances.TITLE,
                CalendarContract.Instances.BEGIN,
                CalendarContract.Instances.END,
                CalendarContract.Instances.ALL_DAY,
                CalendarContract.Instances.EVENT_LOCATION,
                CalendarContract.Instances.CALENDAR_DISPLAY_NAME,
            ),
            null,
            null,
            "${CalendarContract.Instances.BEGIN} ASC",
        )?.use { c ->
            while (count < limit && c.moveToNext()) {
                j.beginObject()
                j.fieldIfNotEmpty("title", c.getString(0).orEmpty())
                j.field("start_ms", c.getLong(1))
                j.field("end_ms", c.getLong(2))
                j.field("start", time(c.getLong(1)))
                j.field("end", time(c.getLong(2)))
                j.field("all_day", c.getInt(3) != 0)
                j.fieldIfNotEmpty("location", c.getString(4).orEmpty())
                j.fieldIfNotEmpty("calendar", c.getString(5).orEmpty())
                j.endObject()
                count++
            }
        }
        j.endArray()
        j.field("count", count)
        j.endObject()
        return j.toString()
    }

    /** send_sms: sends a text from the phone's own SIM. */
    fun sendSms(req: JSONObject): String {
        need(Manifest.permission.SEND_SMS, "SEND_SMS")
        val to = req.optString("to").trim()
        if (to.isEmpty()) throw RequestError("bad_request", "to is required")
        val body = clip(req.optString("body"), MAX_SMS_BODY)
        if (body.isEmpty()) throw RequestError("bad_request", "body is required")
        val manager = if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.S) {
            service.getSystemService(SmsManager::class.java)
        } else {
            @Suppress("DEPRECATION")
            SmsManager.getDefault()
        } ?: throw RequestError("unsupported", "this phone cannot send texts")
        val parts = manager.divideMessage(body)
        try {
            if (parts.size <= 1) {
                manager.sendTextMessage(to, null, body, null, null)
            } else {
                manager.sendMultipartTextMessage(to, null, parts, null, null)
            }
        } catch (e: SecurityException) {
            throw RequestError("permission_needed", "Android refused to send: ${e.message}")
        }
        val j = Json(256)
        j.beginObject()
        j.field("to", to)
        j.field("parts", parts.size)
        j.field("sent", true)
        j.endObject()
        return j.toString()
    }

    /** app_usage: how long each app was on the screen today. */
    fun appUsage(req: JSONObject): String {
        val usage = service.getSystemService(UsageStatsManager::class.java)
            ?: throw RequestError("unsupported", "this phone has no usage service")
        val cal = Calendar.getInstance()
        cal.set(Calendar.HOUR_OF_DAY, 0)
        cal.set(Calendar.MINUTE, 0)
        cal.set(Calendar.SECOND, 0)
        cal.set(Calendar.MILLISECOND, 0)
        val start = req.optLong("start_ms", 0L).takeIf { it > 0 } ?: cal.timeInMillis
        val end = req.optLong("end_ms", 0L).takeIf { it > 0 } ?: System.currentTimeMillis()
        val limit = req.optInt("limit", 20).coerceIn(1, 100)
        val totals = HashMap<String, Long>()
        val stats = try {
            usage.queryUsageStats(UsageStatsManager.INTERVAL_DAILY, start, end)
        } catch (e: Exception) {
            null
        } ?: throw RequestError(
            "permission_needed",
            "Pinky may not read app usage: allow it in Settings › Special access › Usage access › Pinky.",
        )
        for (s in stats) {
            val t = s.totalTimeInForeground
            if (t > 0) totals[s.packageName] = (totals[s.packageName] ?: 0L) + t
        }
        val ranked = totals.entries.sortedByDescending { it.value }.take(limit)
        if (ranked.isEmpty()) {
            throw RequestError(
                "permission_needed",
                "Pinky may not read app usage: allow it in Settings › Special access › Usage access › Pinky.",
            )
        }
        val j = Json(2 shl 10)
        j.beginObject()
        j.name("apps").beginArray()
        for ((pkg, ms) in ranked) {
            j.beginObject()
            j.field("package", pkg)
            j.fieldIfNotEmpty("app", service.labels.load(pkg))
            j.field("minutes", ms / 60_000)
            j.endObject()
        }
        j.endArray()
        j.field("start_ms", start)
        j.field("end_ms", end)
        j.endObject()
        return j.toString()
    }

    /** A runtime permission, or the exact command that grants it once from the computer. */
    private fun need(permission: String, name: String) {
        if (service.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED) return
        throw RequestError(
            "permission_needed",
            "Pinky does not have $name yet. Grant it once from the computer: " +
                "adb shell pm grant ${service.packageName} android.permission.$name",
        )
    }

    private fun like(s: String) = s.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_")

    private fun time(ms: Long): String {
        val zone = TimeZone.getDefault()
        val fmt = SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.US)
        fmt.timeZone = zone
        return fmt.format(Date(ms))
    }

    private fun clip(s: String, max: Int): String {
        if (s.length <= max) return s
        val end = if (Character.isHighSurrogate(s[max - 1])) max - 1 else max
        return s.substring(0, end)
    }

    private class Row(val address: String, val body: String, val at: Long, val incoming: Boolean)

    companion object {
        private const val MAX_CONTACTS = 50
        private const val MAX_MESSAGES = 100
        private const val MAX_SMS_BODY = 2000
        private const val MAX_CLIPBOARD = 20_000
        private const val MAX_LABEL = 40
        private const val MAX_TITLE = 100
        private const val MAX_PLACE = 200
        private const val MAX_NOTES = 1000
        private const val MAX_TIMER_SECONDS = 86_400
        private const val MAX_REMINDER_MIN = 40_320
        private const val HOUR_MS = 3_600_000L
        private const val DAY_MS = 86_400_000L
    }
}
