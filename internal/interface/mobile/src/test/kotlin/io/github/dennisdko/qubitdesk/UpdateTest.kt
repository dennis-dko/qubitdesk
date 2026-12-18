package io.github.dennisdko.qubitdesk

import android.content.pm.PackageInstaller
import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.net.InetSocketAddress

class UpdateTest {

    private val english = Language("en", emptyMap())

    private fun answer(version: String?, download: String?) = JSONObject().apply {
        version?.let { put("version", it) }
        download?.let { put("download", it) }
    }

    private val apk = "https://github.com/dennis-dko/qubitdesk/releases/download/v0.4.24/qubitdesk-mobile_v0.4.24.apk"

    // A release is its three numbers and nothing else, compared as numbers: the
    // tenth patch comes after the ninth, which a comparison of the words would
    // put first.
    @Test
    fun aReleaseIsReadAsItsThreeNumbers() {
        assertEquals(Release(0, 4, 23), releaseOf("v0.4.23"))
        assertTrue(releaseOf("v0.4.10")!! > releaseOf("v0.4.9")!!)
        assertTrue(releaseOf("v0.5.0")!! > releaseOf("v0.4.99")!!)
        assertTrue(releaseOf("v1.0.0")!! > releaseOf("v0.99.99")!!)

        // What a build from a source tree says, a build that is no release's, and
        // numbers too long to be anybody's.
        for (none in listOf("v0.4.23-3-g30c92cb", "v0.4.23-dirty", "dev", "", "0.4.23", "v0.4", "v99999999999.0.0")) {
            assertNull("\"$none\" read as a release", releaseOf(none))
        }
    }

    // The app of the installation's release is offered where it is newer than
    // this one - and nowhere else: not the same release, not an older one, not
    // to an app or from an installation built from source, and not without a
    // file to download.
    @Test
    fun theInstallationsAppIsOfferedWhereItIsNewer() {
        assertEquals(Offer("v0.4.24", apk), offerFor("v0.4.20", answer("v0.4.24", apk)))

        assertNull(offerFor("v0.4.24", answer("v0.4.24", apk)))
        assertNull(offerFor("v0.4.25", answer("v0.4.24", apk)))
        assertNull(offerFor("dev", answer("v0.4.24", apk)))
        assertNull(offerFor("v0.4.20", answer(null, null)))
        assertNull(offerFor("v0.4.20", answer("v0.4.24", null)))
        assertNull(offerFor("v0.4.20", answer("v0.4.24", " ")))
        assertNull(offerFor("v0.4.20", null))
    }

    // From the press until Android has had its last word, the offer is under way
    // and cannot be pressed again: below Android 12 a few seconds pass between the
    // end of the download and Android's question, and the question takes a moment
    // to cover the screen. A press in either would download the app a second
    // time. The question keeps the offer waiting, a no and the installation going
    // ahead let it go, and a refusal says why.
    @Test
    fun theOfferWaitsForAndroidsLastWord() {
        val offered = Update(Offer("v0.4.24", apk), said = "It could not be downloaded: timeout")
        val downloading = offered.copy(loading = 0.5f, said = null)
        val handedOver = downloading.handingOver()

        assertFalse(offered.busy)
        assertTrue(downloading.busy)
        assertTrue("the offer handed to Android could be pressed again", handedOver.busy)
        assertNull(handedOver.loading)
        assertNull(handedOver.said)

        val asked = handedOver.answered(Outcome(PackageInstaller.STATUS_PENDING_USER_ACTION, null), english)

        assertTrue("the offer was let go when Android asked", asked.busy)
        assertTrue(asked.asked)
        assertNull(asked.said)

        for (status in listOf(PackageInstaller.STATUS_SUCCESS, PackageInstaller.STATUS_FAILURE_ABORTED)) {
            val answered = asked.answered(Outcome(status, null), english)

            assertFalse("the offer stayed under way after status $status", answered.busy)
            assertFalse(answered.asked)
            assertNull("the offer said \"${answered.said}\" after status $status", answered.said)
        }

        val refused = asked.answered(Outcome(PackageInstaller.STATUS_FAILURE_CONFLICT, "signatures differ"), english)

        assertFalse(refused.busy)
        assertEquals("Android did not install it: signatures differ", refused.said)

        val givenUp = asked.givenUp()

        assertFalse(givenUp.busy)
        assertFalse(givenUp.asked)
    }

    // Android's question and the app's own step from the download to Android
    // arrive on one thread in no fixed order, and a question that comes first is
    // not forgotten by the step after it.
    @Test
    fun aQuestionThatOvertakesTheHandingOverIsKept() {
        val downloading = Update(Offer("v0.4.24", apk), loading = 1f)
        val overtaken = downloading.answered(Outcome(PackageInstaller.STATUS_PENDING_USER_ACTION, null), english).handingOver()

        assertTrue("the offer was let go when Android's question came first", overtaken.busy)
        assertTrue("handing over forgot that Android had asked", overtaken.asked)
        assertNull(overtaken.loading)
    }

    // The app that replaced this one says so only where it is the app an update
    // this one started was to install. An update that never arrived and an app
    // installed by hand since are not announced, nor is an app nobody updated.
    @Test
    fun onlyTheAppAnUpdateWasStartedForSaysItArrived() {
        assertTrue(announces("v0.4.34", "v0.4.34"))

        assertFalse(announces(null, "v0.4.34"))
        assertFalse(announces("v0.4.34", "v0.4.35"))
        assertFalse(announces("v0.4.34", "v0.4.33"))
    }

    // The installation is asked with the app's own token, and its answer is read
    // out of the data it is wrapped in.
    @Test
    fun theInstallationIsAskedWithTheAppsToken() {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        var asked = ""

        server.createContext("/api/v1/me/android") { exchange ->
            asked = exchange.requestHeaders.getFirst("Authorization").orEmpty()
            val body = """{"data":{"release":"page","download":"$apk","version":"v0.4.24"}}""".toByteArray()

            exchange.sendResponseHeaders(200, body.size.toLong())
            exchange.responseBody.use { it.write(body) }
        }

        server.start()

        try {
            val address = "http://127.0.0.1:${server.address.port}"
            val answered = runBlocking { Installation(address, english).android("qubitdesk_mine") }

            assertEquals("Bearer qubitdesk_mine", asked)
            assertEquals(Offer("v0.4.24", apk), offerFor("v0.4.20", answered))
        } finally {
            server.stop(0)
        }
    }

    // What is downloaded is written whole, and the share written is told each
    // hundredth along the way - up to the whole of it - where the size is known.
    @Test
    fun aDownloadIsWrittenWholeAndToldAsItGoes() {
        val bytes = ByteArray(300_000) { (it % 251).toByte() }
        val written = ByteArrayOutputStream()
        val told = mutableListOf<Float>()

        transfer(ByteArrayInputStream(bytes), written, bytes.size.toLong()) { told += it }

        assertArrayEquals(bytes, written.toByteArray())
        assertEquals(1f, told.last())
        assertTrue("told $told", told.zipWithNext().all { (a, b) -> b > a })

        val unknown = mutableListOf<Float>()
        transfer(ByteArrayInputStream(bytes), ByteArrayOutputStream(), -1) { unknown += it }

        assertTrue("told $unknown for a download of no known size", unknown.isEmpty())
    }
}
