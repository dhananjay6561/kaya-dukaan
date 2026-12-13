package com.kayadukaan.app.ui.home

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.speech.RecognizerIntent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material.icons.outlined.Keyboard
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kayadukaan.app.R
import com.kayadukaan.app.data.contacts.ContactsAccess
import com.kayadukaan.app.data.session.SettingsStore
import com.kayadukaan.app.ui.contacts.rememberAllowContacts
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.kayadukaan.app.data.api.DaySummary
import com.kayadukaan.app.data.api.Reply
import com.kayadukaan.app.ui.brand.ShopMark
import com.kayadukaan.app.ui.shops.AddShopDialog
import com.kayadukaan.app.ui.shops.ShopSwitcher
import com.kayadukaan.app.ui.shops.ShopsEvent
import com.kayadukaan.app.ui.shops.ShopsViewModel
import com.kayadukaan.app.ui.theme.Kaya
import com.kayadukaan.app.ui.theme.KayaBrush
import com.kayadukaan.app.ui.theme.Space
import com.kayadukaan.app.ui.theme.SystemBarIcons
import com.kayadukaan.app.util.Lang
import com.kayadukaan.app.util.Recorder
import kotlinx.coroutines.launch

private enum class Tab { Khata, Ledger, Stock, Chat }

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class, ExperimentalLayoutApi::class)
@Composable
fun HomeScreen(
    vm: HomeViewModel,
    shops: ShopsViewModel,
    settings: SettingsStore,
    onSettings: () -> Unit,
    onContacts: () -> Unit,
    onOpened: (ShopsEvent.Opened) -> Unit,
    onLost: () -> Unit,
) {
    val ui by vm.ui.collectAsStateWithLifecycle()
    val voice by vm.voiceState.collectAsStateWithLifecycle()
    val shopsUi by shops.ui.collectAsStateWithLifecycle()
    var switching by remember { mutableStateOf(false) }
    LaunchedEffect(shops) { shops.load() }
    LaunchedEffect(shopsUi.lost) { if (shopsUi.lost) onLost() }
    LaunchedEffect(shops) { shops.events.collect { if (it is ShopsEvent.Opened) onOpened(it) } }
    val context = LocalContext.current
    var contactsOn by remember { mutableStateOf(ContactsAccess.granted(context)) }
    // Back from the phone's Settings with contacts newly allowed: match every khata without a number.
    LifecycleResumeEffect(ui.owner, ui.missingNumbers) {
        val now = ContactsAccess.granted(context)
        if (now && !contactsOn && ui.owner && ui.missingNumbers > 0) onContacts()
        contactsOn = now
        onPauseOrDispose { }
    }
    val allowContacts = rememberAllowContacts(settings) { ok ->
        contactsOn = ok
        if (ok) onContacts()
    }
    val resources = LocalResources.current
    val snackbar = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    var tab by rememberSaveable { mutableStateOf(Tab.Khata) }
    var open by rememberSaveable { mutableLongStateOf(0L) }
    var text by rememberSaveable { mutableStateOf("") }
    val recorder = remember { Recorder(context.applicationContext) }
    var recording by remember { mutableStateOf(false) }
    val listState = rememberLazyListState()

    fun say(msg: Int) = scope.launch { snackbar.showSnackbar(resources.getString(msg)) }

    LaunchedEffect(vm) {
        vm.notices.collect { n ->
            // The number was taken out of this shop: go back to its other shops.
            if (n == HomeNotice.NotYourShop) {
                onLost()
                return@collect
            }
            snackbar.showSnackbar(
                resources.getString(
                    when (n) {
                        HomeNotice.LoadFailed -> R.string.load_failed
                        HomeNotice.VoiceFailed -> R.string.voice_failed
                        HomeNotice.NoVoiceKey -> R.string.voice_no_key
                        HomeNotice.Network -> R.string.error_network
                        HomeNotice.NotYourShop -> R.string.error_not_your_shop
                        HomeNotice.Server -> R.string.error_server
                        HomeNotice.GoodsGone -> R.string.stock_gone
                    },
                ),
            )
        }
    }
    DisposableEffect(Unit) { onDispose { recorder.stop()?.delete() } }
    // Leaving the screen or the app silences Kaya.
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) {
        vm.stopVoice()
        if (recording) {
            recording = false
            recorder.stop()?.delete()
        }
    }
    LifecycleStartEffect(vm) {
        vm.startLive()
        onStopOrDispose { vm.stopLive() }
    }

    fun startRecording() {
        vm.stopVoice()
        recording = recorder.start()
        if (!recording) say(R.string.mic_failed)
    }

    val askMic = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) startRecording() else say(R.string.mic_permission)
    }
    val speech = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
        res.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull()?.let(vm::send)
    }

    fun onMic() {
        if (ui.busy) return
        if (recording) {
            recording = false
            val file = recorder.stop()
            if (file != null) vm.sendVoice(file, Recorder.MIME) else say(R.string.mic_failed)
            return
        }
        if (!ui.serverVoice) {
            val intent = Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
                .putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
                .putExtra(RecognizerIntent.EXTRA_LANGUAGE, Lang.tag(Lang.current()))
            try {
                speech.launch(intent)
            } catch (_: ActivityNotFoundException) {
                say(R.string.mic_unavailable)
            }
            return
        }
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) {
            startRecording()
        } else {
            askMic.launch(Manifest.permission.RECORD_AUDIO)
        }
    }

    val data = ui.data
    LaunchedEffect(tab, data?.messages?.lastOrNull()?.id) {
        if (tab == Tab.Chat && data != null && data.messages.isNotEmpty()) {
            listState.animateScrollToItem(listState.layoutInfo.totalItemsCount.coerceAtLeast(1) - 1)
        }
    }

    SystemBarIcons(dark = true)
    ui.askDrop?.let { DropGoodsDialog(it, onConfirm = vm::confirmDrop, onDismiss = vm::cancelDrop) }
    var typing by rememberSaveable { mutableStateOf(false) }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbar) },
        containerColor = Kaya.Ground,
        contentWindowInsets = WindowInsets(0),
        topBar = { Spacer(Modifier.fillMaxWidth().background(Kaya.Ground).statusBarsPadding()) },
        bottomBar = {
            Column(Modifier.imePadding()) {
                ReplyPanel(
                    ui.busy,
                    ui.pending,
                    ui.reply,
                    onOption = vm::send,
                    onClose = vm::dismissReply,
                    voice = ui.reply?.speak?.takeIf { hasVoice(ui.kayaVoice, it, voice) }?.let { line ->
                        { VoiceButton(line, voice, vm::toggleVoice) }
                    },
                )
                MicDock(
                    text = text,
                    onText = { text = it },
                    onSend = {
                        vm.send(text)
                        text = ""
                    },
                    typing = typing,
                    onTyping = { typing = it },
                    busy = ui.busy,
                    recording = recording,
                    onMic = {
                        typing = false
                        onMic()
                    },
                )
            }
        },
    ) { padding ->
        PullToRefreshBox(
            isRefreshing = ui.refreshing,
            onRefresh = vm::refresh,
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
        ) {
            LazyColumn(state = listState, modifier = Modifier.fillMaxSize()) {
                item(key = "header") {
                    HomeHeader(data?.shop, ui.live, onSettings, onShops = { switching = true }) {
                        ShopSwitcher(switching, shopsUi, onPick = shops::pick, onAdd = shops::startAdding, onDismiss = { switching = false })
                    }
                    ShopNote(data?.shop)
                    KhataPage(
                        data?.today ?: DaySummary(),
                        Modifier.padding(horizontal = Space.m, vertical = Space.s),
                    )
                    Spacer(Modifier.height(Space.s))
                }
                stickyHeader(key = "tabs") {
                    Tabs(tab, low = lowCount(data?.products.orEmpty()), onTab = { tab = it })
                }
                if (data == null) {
                    item(key = "loading") {
                        Box(Modifier.fillMaxWidth().padding(40.dp), contentAlignment = Alignment.Center) {
                            if (ui.loading) CircularProgressIndicator(color = Kaya.Brand) else EmptyNote(stringResource(R.string.load_failed))
                        }
                    }
                    return@LazyColumn
                }
                when (tab) {
                    Tab.Khata -> {
                        item(key = "overdue") { OverdueNote(data.today.overdue.size) }
                        if (ui.owner && !contactsOn && ui.missingNumbers > 0) {
                            item(key = "numbers") { NumbersNote(ui.missingNumbers, onAllow = allowContacts) }
                        }
                        if (data.customers.isEmpty()) item(key = "empty") { EmptyNote(stringResource(R.string.empty_customers)) }
                        val n = data.customers.size
                        itemsIndexed(data.customers, key = { _, c -> "c" + c.id }) { i, c ->
                            CustomerRow(
                                c = c,
                                index = i,
                                count = n,
                                expanded = open == c.id,
                                entries = data.entries.filter { it.customerId == c.id && it.undoneAt == null }.take(5),
                                onClick = { open = if (open == c.id) 0L else c.id },
                            )
                        }
                    }
                    Tab.Ledger -> {
                        if (data.entries.isEmpty()) item(key = "empty") { EmptyNote(stringResource(R.string.empty_ledger)) }
                        val n = data.entries.size
                        itemsIndexed(data.entries, key = { _, e -> "e" + e.id }) { i, e -> EntryRow(e, i, n, flash = e.id == ui.flashEntryId) }
                    }
                    Tab.Stock -> stockItems(data.products, data.awaited, data.orders, ui.goodsBusy, onCame = vm::goodsCame, onDrop = vm::askDrop)
                    Tab.Chat -> {
                        if (data.messages.isEmpty()) {
                            item(key = "empty") {
                                EmptyNote(stringResource(if (data.shop.onboarded) R.string.empty_chat else R.string.empty_setup))
                            }
                        }
                        items(data.messages, key = { "m" + it.id }) { m ->
                            val line = if (m.fromKaya) m.speak else ""
                            MessageBubble(m, voice = if (hasVoice(ui.kayaVoice, line, voice)) ({ VoiceButton(line, voice, vm::toggleVoice) }) else null)
                        }
                    }
                }
                item(key = "end") { Spacer(Modifier.height(Space.l)) }
            }
        }
    }
    AddShopDialog(shopsUi, onName = shops::setName, onAdd = shops::add, onCancel = shops::cancelAdding)
}

/** The website's segmented tabs, on the ground so the list scrolls under them. */
@Composable
private fun Tabs(tab: Tab, low: Int, onTab: (Tab) -> Unit) {
    Box(
        Modifier
            .fillMaxWidth()
            .background(Kaya.Ground)
            .padding(horizontal = Space.m, vertical = Space.s),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(Kaya.Active)
                .padding(4.dp)
                .selectableGroup(),
        ) {
            Tab.entries.forEach { t ->
                val on = tab == t
                val fill by animateColorAsState(if (on) Kaya.Surface else Color.Transparent, tween(180), label = "tab")
                Box(
                    Modifier
                        .weight(1f)
                        .heightIn(min = 44.dp)
                        .clip(RoundedCornerShape(9.dp))
                        .background(fill)
                        .selectable(selected = on, role = Role.Tab, onClick = { onTab(t) }),
                    contentAlignment = Alignment.Center,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            stringResource(
                                when (t) {
                                    Tab.Khata -> R.string.tab_khata
                                    Tab.Ledger -> R.string.tab_ledger
                                    Tab.Stock -> R.string.tab_stock
                                    Tab.Chat -> R.string.tab_chat
                                },
                            ),
                            style = if (on) MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.SemiBold) else MaterialTheme.typography.titleSmall,
                            color = if (on) Kaya.Text else Kaya.Muted,
                            maxLines = 1,
                        )
                        if (t == Tab.Stock) LowBadge(low)
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ReplyPanel(
    busy: Boolean,
    pending: String?,
    reply: Reply?,
    onOption: (String) -> Unit,
    onClose: () -> Unit,
    voice: (@Composable () -> Unit)?,
) {
    AnimatedVisibility(
        visible = busy || reply != null,
        enter = slideInVertically(tween(260)) { it / 2 } + fadeIn(tween(200)),
        exit = slideOutVertically(tween(200)) { it / 2 } + fadeOut(tween(150)),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = Space.s)
                .shadow(12.dp, RoundedCornerShape(16.dp), ambientColor = Kaya.Text, spotColor = Kaya.Text)
                .clip(RoundedCornerShape(16.dp))
                .background(Kaya.Surface)
                .padding(14.dp),
            verticalAlignment = Alignment.Top,
        ) {
            ShopMark(36.dp)
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.kaya_name), style = MaterialTheme.typography.labelLarge, color = Kaya.Brand)
                if (busy) {
                    if (!pending.isNullOrBlank() && pending != "…") {
                        Text("“$pending”", style = MaterialTheme.typography.bodyMedium, color = Kaya.Muted)
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = Space.xs)) {
                        TypingDots()
                        Spacer(Modifier.width(Space.s))
                        Text(stringResource(R.string.mic_busy), style = MaterialTheme.typography.bodyMedium, color = Kaya.Ink2)
                    }
                } else if (reply != null) {
                    Text(reply.text, style = MaterialTheme.typography.bodyLarge, color = Kaya.Text)
                    entryCardOf(reply.card)?.let {
                        Spacer(Modifier.height(Space.s))
                        EntryCardView(it)
                    }
                    if (reply.options.isNotEmpty()) {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(Space.s), modifier = Modifier.padding(top = Space.s)) {
                            reply.options.take(3).forEach { o ->
                                Text(
                                    o,
                                    style = MaterialTheme.typography.titleSmall,
                                    color = Kaya.Text,
                                    modifier = Modifier
                                        .heightIn(min = 44.dp)
                                        .clip(RoundedCornerShape(10.dp))
                                        .border(1.dp, Kaya.Control, RoundedCornerShape(10.dp))
                                        .clickable { onOption(o) }
                                        .padding(horizontal = 14.dp, vertical = 11.dp),
                                )
                            }
                        }
                    }
                }
            }
            if (!busy) {
                voice?.invoke()
                IconButton(onClick = onClose, modifier = Modifier.size(40.dp)) {
                    Icon(Icons.Filled.Close, contentDescription = null, tint = Kaya.Muted, modifier = Modifier.size(20.dp))
                }
            }
        }
    }
}

@Composable
private fun TypingDots() {
    val t = rememberInfiniteTransition(label = "dots")
    Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        repeat(3) { i ->
            val a by t.animateFloat(
                0.25f,
                1f,
                infiniteRepeatable(tween(600, delayMillis = i * 150), RepeatMode.Reverse),
                label = "d$i",
            )
            Box(Modifier.size(6.dp).graphicsLayer { alpha = a }.clip(CircleShape).background(Kaya.Muted))
        }
    }
}

/** The bottom of the khata: a big mic to speak an entry, or a field to type one. */
@Composable
private fun MicDock(
    text: String,
    onText: (String) -> Unit,
    onSend: () -> Unit,
    typing: Boolean,
    onTyping: (Boolean) -> Unit,
    busy: Boolean,
    recording: Boolean,
    onMic: () -> Unit,
) {
    Column(
        Modifier
            .fillMaxWidth()
            .background(Kaya.Surface)
            .drawBehind { drawLine(Kaya.Border, Offset(0f, 0f), Offset(size.width, 0f), 1.dp.toPx()) }
            .navigationBarsPadding()
            .padding(horizontal = Space.m, vertical = 12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            MicButton(recording = recording, busy = busy, small = typing, onClick = onMic)
            Spacer(Modifier.width(Space.m))
            AnimatedContent(
                targetState = typing && !recording,
                transitionSpec = { fadeIn(tween(200)) togetherWith fadeOut(tween(120)) },
                modifier = Modifier.weight(1f),
                label = "dock",
            ) { typeMode ->
                if (typeMode) {
                    TypeField(text, onText, onSend, busy, onLeave = { onTyping(false) })
                } else {
                    Column {
                        Text(
                            stringResource(
                                when {
                                    busy -> R.string.mic_busy
                                    recording -> R.string.mic_stop
                                    else -> R.string.mic_start
                                },
                            ),
                            style = MaterialTheme.typography.titleMedium,
                            color = if (recording) Kaya.Udhaar else Kaya.Text,
                        )
                        if (recording) {
                            SoundBars()
                        } else {
                            Text(
                                stringResource(R.string.home_sub),
                                style = MaterialTheme.typography.bodySmall,
                                color = Kaya.Muted,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
            if (!typing && !recording) {
                Spacer(Modifier.width(Space.s))
                SquareIconButton(Icons.Outlined.Keyboard, stringResource(R.string.input_type), onClick = { onTyping(true) })
            }
        }
    }
}

@Composable
private fun TypeField(text: String, onText: (String) -> Unit, onSend: () -> Unit, busy: Boolean, onLeave: () -> Unit) {
    val focus = remember { FocusRequester() }
    var had by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { focus.requestFocus() }
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 52.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(Kaya.Raised)
            .border(1.dp, Kaya.Border, RoundedCornerShape(12.dp))
            .padding(start = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.weight(1f).padding(vertical = 12.dp)) {
            if (text.isEmpty()) {
                Text(stringResource(R.string.input_hint), style = MaterialTheme.typography.bodyMedium, color = Kaya.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            BasicTextField(
                value = text,
                onValueChange = onText,
                textStyle = MaterialTheme.typography.bodyLarge.copy(color = Kaya.Text),
                cursorBrush = SolidColor(Kaya.Brand),
                maxLines = 3,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                keyboardActions = KeyboardActions(onSend = { if (text.isNotBlank()) onSend() }),
                modifier = Modifier
                    .fillMaxWidth()
                    .focusRequester(focus)
                    .onFocusChanged {
                        if (it.isFocused) had = true else if (had && text.isBlank()) onLeave()
                    },
            )
        }
        IconButton(onClick = onSend, enabled = !busy && text.isNotBlank(), modifier = Modifier.size(48.dp)) {
            Icon(
                Icons.AutoMirrored.Filled.Send,
                contentDescription = stringResource(R.string.input_send),
                tint = if (text.isNotBlank()) Kaya.Brand else Kaya.Control,
            )
        }
    }
}

/** Sound bars while the mic listens, like the scene on the sign-in page. */
@Composable
private fun SoundBars() {
    val t = rememberInfiniteTransition(label = "bars")
    Row(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.CenterVertically, modifier = Modifier.height(22.dp)) {
        listOf(0.45f, 0.8f, 1f, 0.7f, 0.4f, 0.75f, 0.55f).forEachIndexed { i, peak ->
            val s by t.animateFloat(
                0.35f,
                1f,
                infiniteRepeatable(tween(420, delayMillis = i * 70), RepeatMode.Reverse),
                label = "b$i",
            )
            Box(
                Modifier
                    .width(4.dp)
                    .height((22 * peak).dp)
                    .graphicsLayer { scaleY = s }
                    .clip(RoundedCornerShape(2.dp))
                    .background(Kaya.Udhaar.copy(alpha = 0.85f)),
            )
        }
    }
}

@Composable
private fun MicButton(recording: Boolean, busy: Boolean, small: Boolean, onClick: () -> Unit) {
    val size by animateDpAsState(if (small) 52.dp else 68.dp, tween(220), label = "size")
    val source = remember { MutableInteractionSource() }
    val pressed by source.collectIsPressedAsState()
    val press by animateFloatAsState(
        when {
            pressed -> 0.92f
            recording -> 1.06f
            else -> 1f
        },
        spring(dampingRatio = Spring.DampingRatioMediumBouncy, stiffness = Spring.StiffnessMedium),
        label = "press",
    )
    val t = rememberInfiniteTransition(label = "mic")
    val wave by t.animateFloat(0f, 1f, infiniteRepeatable(tween(1600, easing = LinearEasing)), label = "wave")
    val fill = when {
        busy -> Brush.verticalGradient(listOf(Kaya.Ink2, Kaya.Ink2))
        recording -> Brush.verticalGradient(listOf(Color(0xFFC9372E), Kaya.Udhaar))
        else -> KayaBrush.Button
    }
    val glow = if (recording) Kaya.Udhaar else Kaya.Brand
    Box(Modifier.size(size + 16.dp), contentAlignment = Alignment.Center) {
        if (!busy) {
            val rings = if (recording) 3 else 1
            for (i in 0 until rings) {
                val p = ((wave + i / 3f) % 1f)
                Box(
                    Modifier
                        .size(size)
                        .graphicsLayer {
                            val grow = if (recording) 1f + 0.45f * p else 1f + 0.18f * p
                            scaleX = grow
                            scaleY = grow
                            alpha = (if (recording) 0.5f else 0.28f) * (1f - p)
                        }
                        .clip(CircleShape)
                        .background(if (recording) Kaya.UdhaarSoft else Kaya.BrandSoft)
                        .border(2.dp, glow.copy(alpha = 0.35f), CircleShape),
                )
            }
        }
        Box(
            Modifier
                .size(size)
                .graphicsLayer {
                    scaleX = press
                    scaleY = press
                }
                .shadow(10.dp, CircleShape, ambientColor = glow, spotColor = glow)
                .clip(CircleShape)
                .background(fill)
                .clickable(
                    interactionSource = source,
                    indication = ripple(color = Color.White),
                    enabled = !busy,
                    role = Role.Button,
                    onClickLabel = stringResource(if (recording) R.string.mic_stop else R.string.mic_start),
                    onClick = onClick,
                ),
            contentAlignment = Alignment.Center,
        ) {
            if (busy) {
                CircularProgressIndicator(Modifier.size(24.dp), color = Color.White, strokeWidth = 2.5.dp)
            } else {
                Icon(
                    if (recording) Icons.Filled.Stop else Icons.Filled.Mic,
                    contentDescription = stringResource(if (recording) R.string.mic_stop else R.string.mic_start),
                    tint = Color.White,
                    modifier = Modifier.size(if (small) 26.dp else 32.dp),
                )
            }
        }
    }
}
