package io.github.dennisdko.qubitdesk

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.ContextCompat
import androidx.core.net.toUri

/**
 * App is the whole of what the app shows: the connect form until it is
 * connected, the camera while a token's code is being scanned, the
 * installation's web interface once it has a session for it, and in between what
 * it is waiting for or why it could not.
 */
@Composable
fun App(model: AppModel) {
    val dark = darkByTheClock()
    val tones = if (dark) Tones.dark else Tones.light

    // The bar of the phone's clock and battery over the app, in icons that read
    // on the app's own ground: the activity set them by the phone's dark mode,
    // which the evening's dark backdrop no longer follows.
    val window = androidx.activity.compose.LocalActivity.current?.window
    val host = androidx.compose.ui.platform.LocalView.current

    androidx.compose.runtime.SideEffect {
        if (window != null) {
            androidx.core.view.WindowCompat.getInsetsController(window, host).apply {
                isAppearanceLightStatusBars = !dark
                isAppearanceLightNavigationBars = !dark
            }
        }
    }

    // Material's own pieces - a field's cursor, a progress bar - in the web
    // interface's colours too.
    val colors = (if (dark) darkColorScheme() else lightColorScheme()).copy(
        primary = tones.accent,
        onPrimary = tones.accentText,
        background = tones.bg,
        onBackground = tones.text,
        surface = tones.surface,
        onSurface = tones.text,
        error = tones.danger,
        outline = tones.border,
    )

    // The page's text: 15 pixels on a line and a half, and no spacing between the
    // letters, which Material adds to its own.
    val type = Typography().let {
        it.copy(
            bodyLarge = it.bodyLarge.copy(fontSize = 15.sp, lineHeight = 22.sp, letterSpacing = 0.sp),
            labelLarge = it.labelLarge.copy(letterSpacing = 0.sp),
        )
    }

    var scanning by rememberSaveable { mutableStateOf(false) }

    CompositionLocalProvider(LocalTones provides tones) {
        MaterialTheme(colorScheme = colors, typography = type) {
            Surface(Modifier.fillMaxSize(), color = tones.bg) {
                val state = model.state
                val connection = state.connection

                when {
                    // What a code holds is offered like a code opened from outside
                    // the app: shown in the form, and connected to only once
                    // whoever holds the phone says so.
                    scanning -> ScanScreen(state.words, onFound = { model.offer(it); scanning = false }, onCancel = { scanning = false })
                    connection == null || state.offered != null ->
                        ConnectScreen(state, model::connect, if (connection != null) model::decline else null) { scanning = true }
                    state.ready -> WebScreen(connection.address, state.words, state.shown, model::disconnect, model::sessionEnded)
                    else -> WaitScreen(state, model::retry, model::disconnect)
                }

                state.update?.let { UpdateDialog(it, state.words, model::install, model::postpone) }
            }
        }
    }
}

/**
 * UpdateDialog offers the newer app the installation passes on - the newest that
 * fits it - once each time the app is started: downloaded and installed when
 * somebody presses to, put off until the next start otherwise.
 *
 * Android lets an app install another only once it has been allowed to under
 * "Install unknown apps", so the first press opens that setting, and the
 * installation goes ahead as soon as it comes back allowed.
 *
 * What happens next depends on the phone, and the offer says which. From Android
 * 12 on there is no question: the app closes while it is replaced, and the new
 * one says so in a notification, where notifications are allowed. Below, Android
 * asks to confirm the installation first. Until Android has had its last word,
 * the offer turns a spinner and cannot be pressed: the download is done, and
 * pressed again it would start another.
 */
@Composable
private fun UpdateDialog(update: Update, words: Language, onInstall: () -> Unit, onLater: () -> Unit) {
    val tones = LocalTones.current
    val context = LocalContext.current
    val loading = update.loading
    val busy = update.busy

    var refused by rememberSaveable { mutableStateOf(false) }

    val allow = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        refused = !context.packageManager.canRequestPackageInstalls()
        if (!refused) onInstall()
    }

    val install = {
        if (context.packageManager.canRequestPackageInstalls()) {
            refused = false
            onInstall()
        } else {
            allow.launch(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, ("package:" + context.packageName).toUri()))
        }
    }

    // While it downloads, and until Android has had its last word, the offer
    // stays: nothing else on the screen can be reached, and nothing should stop
    // it halfway.
    Dialog(onDismissRequest = onLater, properties = DialogProperties(dismissOnBackPress = !busy, dismissOnClickOutside = !busy)) {
        Card(words.text("mobile.update.title", "A new version of the app")) {
            val version = update.offer.version
            Text(
                when {
                    Build.VERSION.SDK_INT < Build.VERSION_CODES.S -> words.text(
                        "mobile.update.text",
                        "The app {0} fits your installation, and this app is {1}. It is downloaded, and Android asks you to confirm its installation.",
                        version,
                        BuildConfig.VERSION_NAME,
                    )
                    mayNotify(context) -> words.text(
                        "mobile.update.textQuiet",
                        "The app {0} fits your installation, and this app is {1}. It is downloaded and installed, and QubitDesk closes for it. A notification opens it again once it is done.",
                        version,
                        BuildConfig.VERSION_NAME,
                    )
                    else -> words.text(
                        "mobile.update.textQuietOpen",
                        "The app {0} fits your installation, and this app is {1}. It is downloaded and installed, and QubitDesk closes for it. Open it again once it is done.",
                        version,
                        BuildConfig.VERSION_NAME,
                    )
                },
                color = tones.muted,
                fontSize = 15.sp,
            )

            if (loading != null) {
                if (loading > 0f) {
                    LinearProgressIndicator(progress = { loading }, modifier = Modifier.fillMaxWidth(), color = tones.accent, trackColor = tones.border)
                } else {
                    LinearProgressIndicator(Modifier.fillMaxWidth(), color = tones.accent, trackColor = tones.border)
                }

                Text(words.text("mobile.update.loading", "Downloading … {0}%", (loading * 100).toInt().toString()), color = tones.muted, fontSize = 13.sp)
            }

            if (update.handedOver) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    CircularProgressIndicator(Modifier.size(18.dp), color = tones.accent, strokeWidth = 2.dp, trackColor = tones.border)
                    Text(words.text("mobile.update.handedOver", "Downloaded. Waiting for Android …"), color = tones.muted, fontSize = 13.sp)
                }
            }

            val said = update.said ?: if (refused) {
                words.text(
                    "mobile.update.notAllowed",
                    "QubitDesk may not install apps yet. Allow it under Install unknown apps, then press again.",
                )
            } else {
                null
            }

            said?.let { Text(it, color = tones.danger, fontSize = 14.sp) }

            Action(words.text("mobile.update.install", "Download and install"), primary = true, enabled = !busy, onClick = install)
            Action(words.text("mobile.update.later", "Later"), primary = false, enabled = !busy, onClick = onLater)
        }
    }
}

@Composable
private fun ConnectScreen(state: State, onConnect: (String, String) -> Unit, onCancel: (() -> Unit)?, onScan: () -> Unit) {
    val words = state.words
    val tones = LocalTones.current
    val context = LocalContext.current

    var address by rememberSaveable(state.offered) { mutableStateOf(state.offered?.address ?: state.connection?.address.orEmpty()) }
    var token by rememberSaveable(state.offered) { mutableStateOf(state.offered?.token.orEmpty()) }
    var denied by rememberSaveable { mutableStateOf(false) }

    // The camera is asked for when it is first needed, which is the moment
    // somebody presses to scan - not when the app opens.
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        denied = !granted
        if (granted) onScan()
    }

    val scan = {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            onScan()
        } else {
            ask.launch(Manifest.permission.CAMERA)
        }
    }

    val filled = address.isNotBlank() && token.isNotBlank()

    // What a code offers is decided with Connect, and the offer's warning pushes
    // Connect below the edge of a telephone's screen - on a 1080 by 2340 one it
    // was not on the screen at all. So the card is scrolled to its end, where
    // Connect stands, once the warning has been laid out a frame later; asking
    // for the button to be brought into view scrolled 48 of the 158 pixels it
    // needed there.
    val scroll = rememberScrollState()
    LaunchedEffect(state.offered) {
        if (state.offered != null) {
            withFrameNanos { }
            scroll.animateScrollTo(scroll.maxValue)
        }
    }

    Page(scroll) {
        Card(words.text("mobile.connect.title", "Connect to your installation")) {
            Text(
                words.text(
                    "mobile.connect.text",
                    "Make a token under My account, API tokens, and scan its code - or enter the address and the token yourself.",
                ),
                color = tones.muted,
                fontSize = 15.sp,
            )

            // A code is a link any page can open, so what one asks for is shown and
            // waits for whoever holds the phone, rather than being done for them.
            state.offered?.let {
                Warning(
                    words.text(
                        "mobile.connect.offered",
                        "A code asks to connect this app to {0}. Connect only to an installation you know: it is told everything you do here.",
                        it.address,
                    ),
                )
            }

            // The step that comes next is the one in the accent: scanning, until
            // there is an address and a token to connect with.
            Action(
                words.text("mobile.scan.button", "Scan the code"),
                primary = !filled,
                onClick = scan,
                icon = { ScanIcon(if (filled) tones.text else tones.accentText) },
            )

            if (denied) {
                Text(
                    words.text(
                        "mobile.scan.denied",
                        "The app may not use the camera. Allow it in the phone's settings - or enter the address and the token yourself.",
                    ),
                    color = tones.danger,
                    fontSize = 13.sp,
                )
            }

            Divided(words.text("mobile.connect.or", "or enter them yourself"))

            Field(words.text("mobile.connect.address", "Address"), address, { address = it }, KeyboardType.Uri)
            Field(words.text("mobile.connect.token", "Token"), token, { token = it }, KeyboardType.Password, secret = true)

            Waiting(state)

            Action(
                words.text("mobile.connect.submit", "Connect"),
                primary = filled,
                enabled = state.busy == null && filled,
                onClick = { onConnect(address, token) },
            )

            if (onCancel != null) {
                Action(words.text("action.cancel", "Cancel"), primary = false, onClick = onCancel)
            }
        }
    }
}

/** WaitScreen is the time it takes to reach the installation, and why it could not be, with the two ways on from there. */
@Composable
private fun WaitScreen(state: State, onRetry: () -> Unit, onDisconnect: () -> Unit) {
    val words = state.words

    Page {
        Card(state.connection?.address.orEmpty()) {
            Waiting(state)

            if (state.busy == null) {
                Action(words.text("mobile.connect.retry", "Try again"), primary = true, onClick = onRetry)
                Action(words.text("mobile.disconnect", "Disconnect"), primary = false, onClick = onDisconnect)
            }
        }
    }
}

/**
 * Page is a screen's column, clear of the system's bars and the keyboard, with
 * the card in its middle as the web interface's sign-in has it - and scrolled
 * once the card is taller than the screen. The sign-in's backdrop is behind it,
 * under the bars as well, because it is the screen's ground rather than anything
 * on it.
 */
@Composable
private fun Page(scroll: ScrollState = rememberScrollState(), content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize()) {
        BackdropScreen(Modifier.fillMaxSize())

        BoxWithConstraints(Modifier.fillMaxSize().safeDrawingPadding()) {
            Column(
                Modifier.fillMaxSize().verticalScroll(scroll).heightIn(min = maxHeight).padding(16.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
                content = content,
            )
        }
    }
}

/** Waiting says what the app is waiting for, and why the last attempt failed. */
@Composable
private fun Waiting(state: State) {
    val tones = LocalTones.current

    state.busy?.let {
        LinearProgressIndicator(Modifier.fillMaxWidth(), color = tones.accent, trackColor = tones.border)
        Text(it, color = tones.muted, fontSize = 13.sp)
    }
    state.said?.let {
        Text(it, color = tones.danger, fontSize = 14.sp)
    }
}
