package io.github.dennisdko.timepulse

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.time.LocalDate
import java.time.OffsetDateTime

/**
 * appContract is the contract with an installation this app speaks: the
 * requests it makes itself, outside the web interface it shows, and what it
 * expects back - a session for a token, the account, the stopwatch, the notices
 * and the app on offer. An installation serves a range of contracts and refuses
 * an app outside it, and the app refuses an installation whose range leaves its
 * contract out. Neither half then meets a request the other does not understand.
 *
 * Raised only when one of those requests changes in a way an installation of the
 * previous contract would answer wrongly. The release writes it into its text,
 * read from this very line, for installations of earlier releases to compare
 * with what they serve before they offer this app to their phones.
 */
const val appContract = 1

/**
 * newestServed is the newest contract a sign-in's [answer] says the installation
 * serves. An installation from before contracts says none, and served the first,
 * the only one there was.
 */
fun newestServed(answer: String): Int =
    runCatching { JSONObject(answer).optJSONObject("data")?.optJSONObject("appContracts")?.optInt("newest", 1) }.getOrNull() ?: 1

/**
 * Installation is what the app asks the installation itself, around the web
 * interface it shows: a session for the token it was connected with, whether
 * the session the web interface holds is still one, and - for the reminders it
 * shows while it is closed - what its owner chose to be reminded of.
 *
 * Everything else is the web interface's own business. The app shows the
 * installation's pages rather than a copy of them, decided by the maintainer on
 * 2026-11-03, so that it can do whatever the browser can, in the same design, and
 * goes on doing so with every release without being built a second time.
 */
class Installation(private val address: String, private val words: Language, private val timeout: Int = requestTimeout) {

    /**
     * handOver opens a session for the owner of [token] and answers its cookies,
     * as Set-Cookie headers, for the web interface to be shown with. The token
     * grants nothing the session does not: it already carries its owner's role.
     */
    suspend fun handOver(token: String): List<String> = withContext(Dispatchers.IO) {
        val connection = open("/api/v1/auth/token")

        val (cookies, newest) = try {
            connection.requestMethod = "POST"
            connection.setRequestProperty("Authorization", "Bearer $token")
            connection.setRequestProperty("Accept", "application/json")
            connection.setRequestProperty("X-QubitDesk-App-Contract", appContract.toString())

            val status = connection.responseCode
            if (status == HttpURLConnection.HTTP_UNAUTHORIZED) throw tokenUnknown()

            if (status !in 200..299) {
                val body = (connection.errorStream ?: connection.inputStream)?.use { it.readBytes().toString(Charsets.UTF_8) }.orEmpty()
                throw Refused(words.refused(status, connection.responseMessage.orEmpty(), body))
            }

            val cookies = connection.headerFields.entries
                .filter { (name, _) -> name.equals("Set-Cookie", ignoreCase = true) }
                .flatMap { it.value }

            if (cookies.none { it.startsWith("timepulse_session=") }) throw notThis()

            cookies to newestServed(connection.inputStream.use { it.readBytes().toString(Charsets.UTF_8) })
        } catch (e: IOException) {
            throw unreachable(e)
        } finally {
            connection.disconnect()
        }

        // An installation that knows contracts refuses an app it cannot serve
        // itself; one from before them cannot, so the app does, and ends the
        // session it was given, which it could not use.
        if (appContract > newest) {
            signOut(cookies.joinToString("; ") { it.substringBefore(';') })
            throw Refused(words.installationTooOld())
        }

        cookies
    }

    /** signedIn says whether [cookies] - the web interface's, as the WebView keeps them - still open a session. */
    suspend fun signedIn(cookies: String): Boolean = withContext(Dispatchers.IO) {
        if (cookies.isBlank()) return@withContext false

        val connection = open("/api/v1/me")

        try {
            connection.setRequestProperty("Cookie", cookies)
            connection.setRequestProperty("Accept", "application/json")

            connection.responseCode == HttpURLConnection.HTTP_OK
        } catch (e: IOException) {
            throw unreachable(e)
        } finally {
            connection.disconnect()
        }
    }

    /**
     * signOut ends the session [cookies] hold, as the web interface's own sign-out
     * does. The app does it itself rather than leave it to the page: when the page
     * signs out, the app forgets the cookies and the page with them while the
     * page's request may still be on its way, and either can lose it.
     */
    suspend fun signOut(cookies: String) {
        // The installation asks every change a session makes for this token in a
        // header beside the cookie, and for where the request comes from.
        val csrf = cookieValue(cookies, "timepulse_csrf") ?: return

        withContext(Dispatchers.IO) {
            val connection = open("/api/v1/auth/logout")

            try {
                connection.requestMethod = "POST"
                connection.setRequestProperty("Cookie", cookies)
                connection.setRequestProperty("X-CSRF-Token", csrf)
                connection.setRequestProperty("Referer", address.trimEnd('/') + "/")
                connection.responseCode
            } catch (_: IOException) {
                // Out of reach, the session lasts until it runs out; the phone has
                // forgotten it either way.
            } finally {
                connection.disconnect()
            }
        }
    }

    /**
     * reminders is what the owner of [token] chose to be reminded of and what is
     * true right now: the hours their stopwatch is mentioned after, when the one
     * running started, the last working day with nothing booked on it, and
     * whether they are reminded of such a day at all. A part
     * the token's role may not read is answered as nothing to remind of, as the
     * page's notices are, rather than as a refusal.
     */
    suspend fun reminders(token: String): Reminders = withContext(Dispatchers.IO) {
        val me = read("/api/v1/me", token) ?: throw notThis()
        val timer = read("/api/v1/me/timer", token)
        val notices = read("/api/v1/me/notices", token)

        Reminders(
            alertHours = me.optJSONObject("reminders")?.optInt("timerAlertHours", 0) ?: 0,
            startedAt = timer?.takeIf { it.optBoolean("running") }?.optString("startedAt")
                ?.takeIf { it.isNotBlank() }?.let { OffsetDateTime.parse(it).toInstant() },
            unbookedDay = notices?.optString("unbookedDay")?.takeIf { it.isNotBlank() }?.let { LocalDate.parse(it) },
            unbookedReminder = me.optJSONObject("reminders")?.optBoolean("unbookedDay", false) ?: false,
        )
    }

    /**
     * android is where the app the installation passes on is downloaded - the
     * newest that fits it - and which release that is, as the installation answers
     * the owner of [token]: what [offerFor] reads a newer app out of.
     */
    suspend fun android(token: String): JSONObject? = withContext(Dispatchers.IO) { read("/api/v1/me/android", token) }

    /** read is what [path] answers the owner of [token], unwrapped from its data; null where it is refused or not found. */
    private fun read(path: String, token: String): JSONObject? {
        val connection = open(path)

        try {
            connection.setRequestProperty("Authorization", "Bearer $token")
            connection.setRequestProperty("Accept", "application/json")

            if (connection.responseCode == HttpURLConnection.HTTP_UNAUTHORIZED) throw tokenUnknown()
            if (connection.responseCode != HttpURLConnection.HTTP_OK) return null

            val body = connection.inputStream.use { it.readBytes().toString(Charsets.UTF_8) }

            return runCatching { JSONObject(body).optJSONObject("data") }.getOrNull()
        } catch (e: IOException) {
            throw unreachable(e)
        } finally {
            connection.disconnect()
        }
    }

    private fun open(path: String): HttpURLConnection {
        val url = try {
            URL(address.trimEnd('/') + path)
        } catch (e: java.net.MalformedURLException) {
            throw Refused(words.text("mobile.notAnAddress", "\"{0}\" is not an address this can ask", address))
        }

        return (url.openConnection() as HttpURLConnection).apply {
            instanceFollowRedirects = false
            connectTimeout = timeout
            readTimeout = timeout
        }
    }

    private fun unreachable(e: IOException): Refused =
        Refused(words.text("mobile.unreachable", "could not reach {0}", address) + ": " + e.message)

    private fun tokenUnknown(): TokenRefused = TokenRefused(
        words.text(
            "mobile.connect.tokenUnknown",
            "The installation does not know this token. Make one under My account, API tokens, and scan its code.",
        ),
    )

    private fun notThis(): Refused =
        Refused(words.text("mobile.notThisApplication", "{0} answered with something that is not this application's", address))

    companion object {
        /** requestTimeout bounds one request: a phone waiting on an installation that has gone away should say so. */
        const val requestTimeout = 30_000
    }
}

/**
 * belongsTo says whether a page is the installation's own, which the app shows
 * itself: the same scheme, host and port as its address. Anything else - a link
 * to the source code, a sign-in provider's page - opens in the phone's browser,
 * where its owner's rules for it apply rather than the app's.
 */
fun belongsTo(address: String, url: String): Boolean {
    val home = runCatching { URI(address) }.getOrNull() ?: return false
    val page = runCatching { URI(url) }.getOrNull() ?: return false

    return home.scheme.equals(page.scheme, ignoreCase = true) &&
        home.host.equals(page.host, ignoreCase = true) &&
        portOf(home) == portOf(page)
}

/** cookieValue is one cookie's value out of a Cookie header, as the WebView's cookie store hands them over. */
fun cookieValue(cookies: String, name: String): String? =
    cookies.split(';').map { it.trim() }.firstOrNull { it.startsWith("$name=") }?.substringAfter('=')

private fun portOf(uri: URI): Int = when {
    uri.port >= 0 -> uri.port
    uri.scheme.equals("https", ignoreCase = true) -> 443
    else -> 80
}
