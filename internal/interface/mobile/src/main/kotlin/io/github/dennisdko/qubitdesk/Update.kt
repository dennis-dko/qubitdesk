package io.github.dennisdko.qubitdesk

import android.Manifest
import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.Locale

/**
 * Release is a version as a release is named - v0.4.23 - and nothing else. A
 * build from a source tree says how far past its last tag it is, and "dev" is a
 * build that is no release's; neither has a release to compare.
 */
data class Release(val major: Int, val minor: Int, val patch: Int) : Comparable<Release> {
    override fun compareTo(other: Release): Int = compareValuesBy(this, other, Release::major, Release::minor, Release::patch)
}

/** releaseOf reads [version] as the release it names, or null where it names none. */
fun releaseOf(version: String): Release? {
    val parts = Regex("""^v(\d+)\.(\d+)\.(\d+)$""").find(version)?.groupValues?.drop(1) ?: return null
    val (major, minor, patch) = parts.map { it.toIntOrNull() ?: return null }

    return Release(major, minor, patch)
}

/** Offer is the app the installation passes on, newer than this one: which release it is, and where it is downloaded. */
data class Offer(val version: String, val download: String)

/**
 * offerFor is the app the installation offers this one, installed as
 * [installed], read from its answer to /api/v1/me/android, where that app is
 * newer.
 *
 * The installation chooses rather than the newest on GitHub: it passes on the
 * newest release whose app speaks a contract it serves, and its own release's
 * app otherwise, as the maintainer chose on 2026-11-26. So an app ahead of its
 * installation never asks for what that installation does not have, and only
 * the installation asks GitHub, not every phone. Nothing where either is no
 * release: an installation built from source has no app of its own, and an app
 * built from source is signed with a key a release's app cannot replace.
 */
fun offerFor(installed: String, answer: JSONObject?): Offer? {
    val mine = releaseOf(installed) ?: return null
    val version = answer?.optString("version").orEmpty()
    val download = answer?.optString("download").orEmpty()
    val theirs = releaseOf(version) ?: return null

    if (theirs <= mine || download.isBlank()) return null

    return Offer(version, download)
}

/**
 * Update is the newer app on offer and how far it has got: [loading] is the share
 * downloaded, while it is being, [said] why the last attempt did not install it,
 * [handedOver] that the download is Android's and Android has not had its last
 * word on it, and [asked] that Android has put its question about it to whoever
 * holds the phone.
 */
data class Update(
    val offer: Offer,
    val loading: Float? = null,
    val said: String? = null,
    val handedOver: Boolean = false,
    val asked: Boolean = false,
) {

    /**
     * busy says the offer is under way and may be neither pressed again nor put
     * away, until Android has had its last word, as the maintainer asked on
     * 2026-12-07: below Android 12 a few seconds pass between the end of the
     * download and Android's question, and the offer pressed again in them
     * downloaded the app a second time.
     */
    val busy: Boolean get() = loading != null || handedOver
}

/**
 * handingOver is the offer once its download is committed, which leaves the rest
 * to Android. Whether Android has asked is left as it is: its question can
 * overtake the app's own step here.
 */
fun Update.handingOver(): Update = copy(loading = null, said = null, handedOver = true)

/** givenUp is the offer once the wait for Android's word has run out: free to be pressed again. */
fun Update.givenUp(): Update = copy(handedOver = false, asked = false)

/**
 * androidPatience is how long an offer handed to Android waits for Android to ask
 * about it or answer: long next to the seconds Android takes to check a download,
 * short next to an offer nobody can press, should Android say nothing.
 */
const val androidPatience = 60_000L

/**
 * answerPatience is how long the offer waits for Android's last word once the app
 * is back from Android's question. A no arrives at once. A yes closes the question
 * and installs behind it, and the app stands on the screen until it is replaced -
 * seconds the offer would otherwise stand free in, for the second download this
 * wait is for. A question left with Home is answered by nobody, and the offer is
 * free again after this.
 */
const val answerPatience = 15_000L

/**
 * answered is the offer once Android has said something about the installation
 * it was handed. Its question leaves the offer waiting: the receiver opens the
 * question on hearing it, and the question takes a moment to cover the screen, in
 * which an offer let go could be pressed again - seen on an Android 11 emulator.
 * The answer to the question is a word of its own: a no comes as aborted and
 * leaves the offer to be pressed again, a yes replaces the app and this with it,
 * and a refusal says why.
 */
fun Update.answered(outcome: Outcome, words: Language): Update = when (outcome.status) {
    PackageInstaller.STATUS_PENDING_USER_ACTION -> copy(said = null, handedOver = true, asked = true)
    PackageInstaller.STATUS_SUCCESS, PackageInstaller.STATUS_FAILURE_ABORTED -> copy(loading = null, said = null).givenUp()
    else -> copy(
        loading = null,
        said = words.text("mobile.update.failed", "Android did not install it: {0}", outcome.message ?: outcome.status.toString()),
    ).givenUp()
}

/** Outcome is what Android said about an installation the app handed it, its question to whoever holds the phone included. */
data class Outcome(val status: Int, val message: String?)

/** outcomes carries each [Outcome] from [UpdateReceiver], which hears it, to the offer on screen. */
val outcomes = MutableSharedFlow<Outcome>(extraBufferCapacity = 4)

/**
 * Updater downloads the app an [Offer] names and hands it to Android to install
 * over this one.
 *
 * Straight into an installation session rather than into a file first, so there
 * is no file left behind and none another app could be handed. Android installs
 * it only where it is signed with the key this app was - every release is signed
 * with one key - and only where it is newer, so the worst an answer naming some
 * other file can do is be refused.
 *
 * From Android 12 on it installs without a question: the session says none is
 * needed, which Android honours for an app replacing itself that declares
 * UPDATE_PACKAGES_WITHOUT_USER_ACTION, as the maintainer asked on 2026-11-26.
 * Below Android 12, or wherever Android asks anyway, its question reaches
 * [UpdateReceiver] as before.
 */
class Updater(private val context: Context, private val timeout: Int = Installation.requestTimeout) {

    /** install downloads [offer], telling [progress] the share it has, and commits it; Android answers [UpdateReceiver]. */
    suspend fun install(offer: Offer, progress: (Float) -> Unit) = withContext(Dispatchers.IO) {
        val installer = context.packageManager.packageInstaller
        val connection = URL(offer.download).openConnection() as HttpURLConnection
        connection.connectTimeout = timeout
        connection.readTimeout = timeout

        var session: Int? = null

        try {
            val status = connection.responseCode
            if (status != HttpURLConnection.HTTP_OK) throw IOException("$status ${connection.responseMessage.orEmpty()}".trim())

            val size = connection.contentLengthLong
            val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
            params.setAppPackageName(context.packageName)
            if (size > 0) params.setSize(size)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                params.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }

            val id = installer.createSession(params)
            session = id

            installer.openSession(id).use { open ->
                open.openWrite(apkName, 0, size).use { out ->
                    connection.inputStream.use { transfer(it, out, size, progress) }
                    open.fsync(out)
                }

                // Remembered before the commit and written at once, because
                // without a question Android ends this process to replace it.
                awaitUpdate(context, offer.version)
                open.commit(answerTo(context, id).intentSender)
            }

            // Committed, it is Android's: abandoning it now would take it back.
            session = null
        } finally {
            session?.let { runCatching { installer.abandonSession(it) } }
            connection.disconnect()
        }
    }
}

/** transfer writes [input] to [output], telling [progress] the share of [size] written each hundredth, where the size is known. */
fun transfer(input: InputStream, output: OutputStream, size: Long, progress: (Float) -> Unit) {
    val buffer = ByteArray(64 * 1024)
    var written = 0L
    var told = -1

    while (true) {
        val read = input.read(buffer)
        if (read < 0) break

        output.write(buffer, 0, read)
        written += read

        if (size <= 0) continue

        val hundredths = (written * 100 / size).toInt().coerceAtMost(100)
        if (hundredths != told) {
            told = hundredths
            progress(hundredths / 100f)
        }
    }
}

/** apkName is what the app is called inside its installation session, where nothing else sees it. */
private const val apkName = "qubitdesk.apk"

/**
 * answerTo is where Android says how the installation of [session] went: the
 * app's own receiver, which no other app can reach. The answer can carry a
 * question for whoever holds the phone, which is a screen the app is to start,
 * and a component other apps could send to would start whatever screen they put
 * there.
 */
private fun answerTo(context: Context, session: Int): PendingIntent {
    // Android fills the answer in, so it has to be mutable; it names the receiver
    // itself, which is what lets it be.
    val mutable = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) PendingIntent.FLAG_MUTABLE else 0

    return PendingIntent.getBroadcast(
        context,
        session,
        Intent(context, UpdateReceiver::class.java),
        mutable or PendingIntent.FLAG_UPDATE_CURRENT,
    )
}

/**
 * UpdateReceiver hears how an installation the app handed Android went. Where
 * Android asks whoever holds the phone to confirm it - below Android 12, and
 * wherever it does not let the app go ahead without - its question is shown.
 * Either way the offer on screen hears of it, which waits for every word.
 */
class UpdateReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)

        if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            question(intent)?.let { context.startActivity(it.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
        }

        outcomes.tryEmit(Outcome(status, intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)))
    }

    /** question is the screen Android asks on whether the installation may go ahead. */
    private fun question(intent: Intent): Intent? =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableExtra(Intent.EXTRA_INTENT, Intent::class.java)
        } else {
            @Suppress("DEPRECATION")
            intent.getParcelableExtra(Intent.EXTRA_INTENT)
        }
}

/**
 * ReplacedReceiver hears from Android that a newer app has replaced this one and,
 * where this app started that update itself, says so in a notification that
 * opens it again.
 *
 * Android ends an app to replace it and starts it again only when somebody does.
 * From Android 10 on, an app in the background may not open a screen of its own,
 * and MY_PACKAGE_REPLACED is not among the exceptions; a notification tapped is.
 * Only after an update the app started, because an app installed by hand or by
 * adb has its own way back, and a notification there would be noise.
 */
class ReplacedReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return

        if (announces(awaited(context), BuildConfig.VERSION_NAME)) showUpdated(context, BuildConfig.VERSION_NAME)
    }
}

/**
 * announces says whether the app now running, [running], is the one an update
 * this app started was to install, [awaited]. An update that never arrived and an
 * app installed some other way since are told apart from it this way.
 */
fun announces(awaited: String?, running: String): Boolean = awaited != null && awaited == running

/**
 * awaitUpdate remembers that this app is handing Android [version] to install,
 * for the app that replaces it. Written before it returns rather than in the
 * background, because the process may be ended the moment the session is
 * committed.
 */
private fun awaitUpdate(context: Context, version: String) {
    context.getSharedPreferences(updateKept, Context.MODE_PRIVATE).edit(commit = true) { putString(awaitedKey, version) }
}

/** awaited is the version an update this app started was to install, answered once: it is forgotten as it is read. */
private fun awaited(context: Context): String? {
    val kept = context.getSharedPreferences(updateKept, Context.MODE_PRIVATE)

    return kept.getString(awaitedKey, null).also { kept.edit { remove(awaitedKey) } }
}

/**
 * mayNotify says whether the phone lets the app show notifications at all:
 * switched on, and from Android 13 on granted. The update says it is done in a
 * notification only where one can be shown, and the offer to install one says
 * which of the two the phone will see.
 */
fun mayNotify(context: Context): Boolean =
    NotificationManagerCompat.from(context).areNotificationsEnabled() &&
        (Build.VERSION.SDK_INT < 33 || ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED)

// The leave to notify is asked for in mayNotify, which lint cannot follow.
@SuppressLint("MissingPermission")
private fun showUpdated(context: Context, version: String) {
    if (!mayNotify(context)) return

    val words = Dictionaries(context.assets).words(Locale.getDefault().language)
    val manager = NotificationManagerCompat.from(context)

    manager.createNotificationChannel(
        NotificationChannelCompat.Builder(updateChannel, NotificationManagerCompat.IMPORTANCE_HIGH)
            .setName(words.text("mobile.update.channel", "Updates"))
            .build(),
    )

    val open = PendingIntent.getActivity(
        context,
        0,
        Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP),
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
    )

    val notification = NotificationCompat.Builder(context, updateChannel)
        .setSmallIcon(R.drawable.ic_notification)
        .setContentTitle(words.text("mobile.update.done", "QubitDesk is updated"))
        .setContentText(words.text("mobile.update.reopen", "Now {0}. Tap to open it again.", version))
        .setContentIntent(open)
        .setAutoCancel(true)
        .build()

    manager.notify(updatedNotification, notification)
}

/** updateKept is where the app keeps the version an update it started is to install. */
private const val updateKept = "update"
private const val awaitedKey = "awaited"

private const val updateChannel = "updates"

/** updatedNotification is the update's notification, the only one the app shows. */
private const val updatedNotification = 3
