package app.pinky.companion

import android.app.Notification
import android.app.NotificationManager
import android.content.Context
import android.content.pm.PackageManager
import android.service.notification.NotificationListenerService
import android.service.notification.StatusBarNotification
import android.util.Log
import java.util.ArrayDeque

/**
 * The notifications the phone posted while Pinky's listener was on, newest
 * first, in memory only: package, app name, title, text and time, with
 * one-time codes masked (Secrets). An agent reads them to find a message it
 * waits for (a delivery, a bank's alert, a code's sender) without opening
 * the app; the history is gone when the process ends, and the phone itself
 * keeps every notification.
 */
object NotificationLog {
    /** How many notifications are kept; older ones fall off. */
    private const val MAX_KEPT = 200

    data class Entry(
        val packageName: String,
        val app: String,
        val title: String,
        val text: String,
        val at: Long,
        val masked: Boolean,
    )

    private val entries = ArrayDeque<Entry>()

    fun add(e: Entry) {
        synchronized(entries) {
            entries.addFirst(e)
            while (entries.size > MAX_KEPT) entries.removeLast()
        }
    }

    /** The kept notifications since [since], newest first, from [pkg] when it is not empty. */
    fun recent(limit: Int, since: Long, pkg: String): List<Entry> = synchronized(entries) {
        entries.filter { it.at >= since && (pkg.isEmpty() || it.packageName == pkg) }.take(limit)
    }

    fun clear() {
        synchronized(entries) { entries.clear() }
    }
}

/**
 * Pinky's notification listener: it hears every notification the phone posts
 * while the person has given Pinky notification access in Android's
 * settings, and keeps it for NotificationLog. Reading them is the
 * read_notifications command (NativeTools).
 *
 * Android binds it only while that access is on; without it the command
 * answers permission_needed with the command that turns it on
 * (`adb shell cmd notification allow_listener <package>/<class>`).
 */
class PinkyNotificationService : NotificationListenerService() {

    private val labels = HashMap<String, String>()

    override fun onListenerConnected() {
        connected = true
    }

    override fun onListenerDisconnected() {
        connected = false
    }

    override fun onNotificationPosted(sbn: StatusBarNotification?) {
        val n = sbn?.notification ?: return
        // Pinky's own notifications (a task's result, an approval) say nothing about the phone's apps.
        if (sbn.packageName == packageName) return
        if (n.flags and Notification.FLAG_GROUP_SUMMARY != 0) return
        if (sbn.isOngoing || n.flags and Notification.FLAG_FOREGROUND_SERVICE != 0) return
        if (n.visibility == Notification.VISIBILITY_SECRET) return
        val extras = n.extras ?: return
        val title = extras.getCharSequence(Notification.EXTRA_TITLE)?.toString()?.trim().orEmpty()
        val text = (extras.getCharSequence(Notification.EXTRA_BIG_TEXT) ?: extras.getCharSequence(Notification.EXTRA_TEXT))
            ?.toString()?.trim().orEmpty()
        if (title.isEmpty() && text.isEmpty()) return
        // A code is judged on the title and the text together, then hidden in both.
        val both = title + "\n" + text
        NotificationLog.add(
            NotificationLog.Entry(
                packageName = sbn.packageName,
                app = label(sbn.packageName),
                title = Secrets.maskCodes(title, both),
                text = Secrets.maskCodes(text, both),
                at = sbn.postTime,
                masked = Secrets.hasCodes(both),
            ),
        )
    }

    private fun label(pkg: String): String = synchronized(labels) {
        labels.getOrPut(pkg) {
            try {
                packageManager.getApplicationLabel(packageManager.getApplicationInfo(pkg, 0)).toString()
            } catch (e: PackageManager.NameNotFoundException) {
                pkg
            } catch (e: Exception) {
                Log.w(TAG, "no label for $pkg", e)
                pkg
            }
        }
    }

    companion object {
        private const val TAG = "PinkyNotifs"

        /** Whether Android has bound the listener, so it is hearing notifications now. */
        @Volatile
        var connected = false
            private set

        /** Whether the person gave Pinky notification access in Android's settings. */
        fun enabled(context: Context): Boolean = try {
            val nm = context.getSystemService(NotificationManager::class.java)
            nm?.isNotificationListenerAccessGranted(
                android.content.ComponentName(context, PinkyNotificationService::class.java),
            ) ?: false
        } catch (e: Exception) {
            false
        }
    }
}
