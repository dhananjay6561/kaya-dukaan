package com.kayadukaan.app.ui.settings

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Contacts
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.PhoneAndroid
import androidx.compose.material.icons.outlined.RecordVoiceOver
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kayadukaan.app.BuildConfig
import com.kayadukaan.app.R
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.kayadukaan.app.data.contacts.ContactsAccess
import com.kayadukaan.app.data.session.SettingsStore
import com.kayadukaan.app.ui.contacts.rememberAllowContacts
import com.kayadukaan.app.data.api.DeviceSession
import com.kayadukaan.app.ui.brand.GhostButton
import com.kayadukaan.app.ui.brand.KayaButton
import com.kayadukaan.app.ui.brand.ShopMark
import com.kayadukaan.app.ui.brand.Tag
import com.kayadukaan.app.ui.home.SquareIconButton
import com.kayadukaan.app.ui.shops.AddShopDialog
import com.kayadukaan.app.ui.shops.AddShopRow
import com.kayadukaan.app.ui.shops.ShopsEvent
import com.kayadukaan.app.ui.shops.ShopsViewModel
import com.kayadukaan.app.ui.theme.Kaya
import com.kayadukaan.app.ui.theme.Space
import com.kayadukaan.app.ui.theme.SystemBarIcons
import com.kayadukaan.app.ui.theme.inScript
import com.kayadukaan.app.ui.brand.WhatsAppGlyph
import com.kayadukaan.app.ui.login.linkErrorText
import com.kayadukaan.app.ui.theme.KayaBrush
import com.kayadukaan.app.ui.whatsapp.LinkState
import com.kayadukaan.app.ui.whatsapp.WhatsAppPicker
import com.kayadukaan.app.ui.whatsapp.rememberWhatsAppOpener
import com.kayadukaan.app.util.Lang
import com.kayadukaan.app.util.ago
import kotlinx.coroutines.launch

private val CardShape = RoundedCornerShape(16.dp)

@Composable
fun SettingsScreen(
    vm: SettingsViewModel,
    shops: ShopsViewModel,
    settings: SettingsStore,
    onBack: () -> Unit,
    onLoggedOut: () -> Unit,
    onContacts: () -> Unit,
    onOpened: (ShopsEvent.Opened) -> Unit,
) {
    val ui by vm.ui.collectAsStateWithLifecycle()
    val shopsUi by shops.ui.collectAsStateWithLifecycle()
    LaunchedEffect(shops) { shops.events.collect { if (it is ShopsEvent.Opened) onOpened(it) } }
    val context = LocalContext.current
    // Read again whenever the screen comes back, as from the phone's Settings: a revoke shows Off.
    var contactsOn by remember { mutableStateOf(ContactsAccess.granted(context)) }
    LifecycleResumeEffect(Unit) {
        contactsOn = ContactsAccess.granted(context)
        onPauseOrDispose { }
    }
    // Allowed now: match every khata without a number at once, on the list screen.
    val allowContacts = rememberAllowContacts(settings) { ok ->
        contactsOn = ok
        if (ok) onContacts()
    }
    val resources = LocalResources.current
    val snackbar = remember { SnackbarHostState() }
    var confirmLogout by remember { mutableStateOf(false) }
    var confirmUnlink by remember { mutableStateOf(false) }
    val link by vm.link.state.collectAsStateWithLifecycle()
    val opener = rememberWhatsAppOpener()
    LaunchedEffect(vm) { vm.link.opens.collect(opener::open) }
    var licences by remember { mutableStateOf(false) }
    SystemBarIcons(dark = true)

    LaunchedEffect(vm) {
        vm.events.collect { e ->
            when (e) {
                SettingsEvent.LoggedOut -> onLoggedOut()
                SettingsEvent.ServerSaved -> snackbar.showSnackbar(resources.getString(R.string.settings_server_saved))
                SettingsEvent.ServerInvalid -> snackbar.showSnackbar(resources.getString(R.string.settings_server_invalid))
                SettingsEvent.WhatsAppUnlinked -> snackbar.showSnackbar(resources.getString(R.string.settings_wa_unlinked))
                is SettingsEvent.Failed -> snackbar.showSnackbar(
                    resources.getString(if (e.error.isNetwork) R.string.error_network else R.string.error_server),
                )
            }
        }
    }

    Scaffold(
        containerColor = Kaya.Ground,
        contentWindowInsets = WindowInsets(0),
        snackbarHost = { SnackbarHost(snackbar) },
    ) { padding ->
        Column(
            Modifier
                .fillMaxSize()
                .padding(padding)
                .statusBarsPadding()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = Space.m)
                .padding(bottom = Space.l),
        ) {
            Row(Modifier.padding(vertical = Space.s), verticalAlignment = Alignment.CenterVertically) {
                SquareIconButton(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.settings_back), onClick = onBack)
                Spacer(Modifier.width(12.dp))
                Text(stringResource(R.string.settings_title), style = MaterialTheme.typography.headlineMedium, color = Kaya.Text)
            }
            Spacer(Modifier.height(Space.s))
            ShopCard(ui.shopName, ui.shopId, ui.role)
            if (!ui.mocked) {
                Spacer(Modifier.height(Space.s))
                Card { AddShopRow(onClick = shops::startAdding) }
            }

            if (ui.role != "helper") {
                Label(stringResource(R.string.contacts_title))
                ContactsRow(contactsOn, onAllow = allowContacts, onOpen = onContacts)
            }

            if (ui.role == "owner" && !ui.mocked) {
                Label(stringResource(R.string.settings_whatsapp))
                WhatsAppCard(
                    linked = ui.whatsappLinked,
                    link = link,
                    noApp = opener.failed,
                    unlinking = ui.unlinking,
                    onChat = vm.link::load,
                    onUnlink = { confirmUnlink = true },
                )
            }

            Label(stringResource(R.string.settings_voice_title))
            val voiceOn by settings.kayaVoice.collectAsStateWithLifecycle(initialValue = true)
            val scope = rememberCoroutineScope()
            VoiceRow(voiceOn) { on -> scope.launch { settings.setKayaVoice(on) } }

            Label(stringResource(R.string.settings_language))
            LanguageGrid(Lang.current()) { if (it != Lang.current()) vm.setLanguage(it) }

            Label(stringResource(R.string.settings_devices))
            Card {
                if (ui.mocked) {
                    Text(
                        stringResource(R.string.settings_devices_mock),
                        style = MaterialTheme.typography.bodySmall,
                        color = Kaya.Muted,
                        modifier = Modifier.padding(start = Space.m, end = Space.m, top = Space.m),
                    )
                }
                when {
                    ui.loadingDevices -> Box(Modifier.fillMaxWidth().padding(Space.l), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(Modifier.size(24.dp), color = Kaya.Brand, strokeWidth = 2.5.dp)
                    }
                    ui.devicesFailed -> TextButton(onClick = vm::loadDevices, modifier = Modifier.padding(Space.s)) {
                        Text(stringResource(R.string.settings_devices_failed), color = Kaya.Udhaar)
                    }
                    else -> ui.devices.forEachIndexed { i, d ->
                        if (i > 0) Box(Modifier.padding(start = 72.dp).fillMaxWidth().height(1.dp).background(Kaya.Rule))
                        DeviceRow(d, onRemove = { vm.removeDevice(d) })
                    }
                }
            }

            Spacer(Modifier.height(Space.l))
            GhostButton(
                stringResource(R.string.settings_logout),
                onClick = { confirmLogout = true },
                color = Kaya.UdhaarInk,
                icon = Icons.AutoMirrored.Filled.Logout,
            )

            if (BuildConfig.DEBUG) {
                Label(stringResource(R.string.settings_server))
                ServerSection(ui.serverUrl, vm::saveServer)
            }

            Spacer(Modifier.height(Space.l))
            Row(
                Modifier
                    .fillMaxWidth()
                    .heightIn(min = 48.dp)
                    .clip(MaterialTheme.shapes.small)
                    .clickable(role = Role.Button) { licences = true }
                    .padding(horizontal = Space.s),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.Center,
            ) {
                Icon(Icons.Outlined.Description, contentDescription = null, tint = Kaya.Muted, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(Space.s))
                Text(stringResource(R.string.settings_licences), style = MaterialTheme.typography.bodyMedium, color = Kaya.Ink2)
            }
            Text(
                stringResource(R.string.settings_version, BuildConfig.VERSION_NAME),
                style = MaterialTheme.typography.bodySmall,
                color = Kaya.Muted,
                modifier = Modifier.align(Alignment.CenterHorizontally),
            )
        }
    }

    if (confirmLogout) {
        LogoutDialog(
            onConfirm = {
                confirmLogout = false
                vm.logout()
            },
            onDismiss = { confirmLogout = false },
        )
    }
    if (confirmUnlink) {
        UnlinkDialog(
            onConfirm = {
                confirmUnlink = false
                vm.unlinkWhatsApp()
            },
            onDismiss = { confirmUnlink = false },
        )
    }
    WhatsAppPicker(opener)
    AddShopDialog(shopsUi, onName = shops::setName, onAdd = shops::add, onCancel = shops::cancelAdding)
    if (licences) LicencesDialog(onDismiss = { licences = false })
}

/** "Let Kaya see contacts", On or Off, with Allow while it is Off. */
@Composable
private fun ContactsRow(on: Boolean, onAllow: () -> Unit, onOpen: () -> Unit) {
    Card {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 56.dp)
                .clickable(enabled = on, role = Role.Button, onClick = onOpen)
                .padding(horizontal = Space.m, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            DeviceIcon(Icons.Outlined.Contacts, current = on)
            Spacer(Modifier.width(Space.m))
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.contacts_setting), style = MaterialTheme.typography.titleMedium, color = Kaya.Text)
                Text(stringResource(R.string.contacts_setting_sub), style = MaterialTheme.typography.bodySmall, color = Kaya.Muted)
            }
            Spacer(Modifier.width(Space.s))
            if (on) {
                Text(stringResource(R.string.contacts_on), style = MaterialTheme.typography.titleSmall, color = Kaya.Brand)
            } else {
                Column(horizontalAlignment = Alignment.End) {
                    Text(stringResource(R.string.contacts_off), style = MaterialTheme.typography.titleSmall, color = Kaya.Muted)
                    TextButton(onClick = onAllow, modifier = Modifier.heightIn(min = 48.dp)) {
                        Text(stringResource(R.string.contacts_allow), style = MaterialTheme.typography.titleSmall, color = Kaya.Brand)
                    }
                }
            }
        }
    }
}

/** "Kaya's voice", On or Off: whether she speaks her replies by herself. */
@Composable
private fun VoiceRow(on: Boolean, onChange: (Boolean) -> Unit) {
    Card {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 56.dp)
                .toggleable(value = on, role = Role.Switch, onValueChange = onChange)
                .padding(horizontal = Space.m, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            DeviceIcon(Icons.Outlined.RecordVoiceOver, current = on)
            Spacer(Modifier.width(Space.m))
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.settings_voice), style = MaterialTheme.typography.titleMedium, color = Kaya.Text)
                Text(stringResource(R.string.settings_voice_sub), style = MaterialTheme.typography.bodySmall, color = Kaya.Muted)
            }
            Spacer(Modifier.width(Space.s))
            Switch(
                checked = on,
                onCheckedChange = null,
                colors = SwitchDefaults.colors(checkedTrackColor = Kaya.Brand),
            )
        }
    }
}

@Composable
private fun Label(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.titleSmall,
        color = Kaya.Muted,
        modifier = Modifier.padding(start = Space.xs, top = Space.l, bottom = Space.s),
    )
}

@Composable
private fun Card(content: @Composable ColumnScope.() -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .clip(CardShape)
            .background(Kaya.Surface)
            .border(1.dp, Kaya.Border, CardShape),
        content = content,
    )
}

@Composable
private fun ShopCard(name: String, shopId: Long, role: String) {
    val helper = role == "helper"
    Card {
        Row(Modifier.padding(Space.m), verticalAlignment = Alignment.CenterVertically) {
            ShopMark(48.dp)
            Spacer(Modifier.width(Space.m))
            Column(Modifier.weight(1f)) {
                Text(
                    name.ifBlank { stringResource(R.string.settings_shop, shopId) },
                    style = MaterialTheme.typography.titleLarge,
                    color = Kaya.Text,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(Space.xs))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Tag(
                        stringResource(if (helper) R.string.role_helper else R.string.role_owner),
                        fill = if (helper) Kaya.HaldiSoft else Kaya.BrandSoft,
                        ink = if (helper) Kaya.HaldiInk else Kaya.BrandInk,
                    )
                    if (name.isNotBlank()) {
                        Spacer(Modifier.width(Space.s))
                        Text(stringResource(R.string.settings_shop, shopId), style = MaterialTheme.typography.bodySmall, color = Kaya.Muted)
                    }
                }
            }
        }
    }
}

@Composable
private fun LanguageGrid(current: String, onPick: (String) -> Unit) {
    Column(Modifier.selectableGroup(), verticalArrangement = Arrangement.spacedBy(Space.s)) {
        Lang.all.chunked(2).forEach { pair ->
            Row(horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                pair.forEach { code ->
                    val on = current == code
                    val fill by animateColorAsState(if (on) Kaya.BrandSoft else Kaya.Surface, tween(180), label = "fill")
                    Row(
                        Modifier
                            .weight(1f)
                            .heightIn(min = 56.dp)
                            .clip(MaterialTheme.shapes.medium)
                            .background(fill)
                            .border(if (on) 2.dp else 1.dp, if (on) Kaya.Brand else Kaya.Border, MaterialTheme.shapes.medium)
                            .selectable(selected = on, role = Role.RadioButton, onClick = { onPick(code) })
                            .padding(horizontal = Space.m),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            stringResource(Lang.nameRes(code)),
                            style = MaterialTheme.typography.titleMedium.inScript(code),
                            color = if (on) Kaya.BrandInk else Kaya.Text,
                            modifier = Modifier.weight(1f),
                        )
                        if (on) {
                            Box(
                                Modifier
                                    .size(22.dp)
                                    .clip(CircleShape)
                                    .background(Kaya.Brand),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(Icons.Filled.Check, contentDescription = null, tint = Color.White, modifier = Modifier.size(14.dp))
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun DeviceRow(d: DeviceSession, onRemove: () -> Unit) {
    val web = d.client == "web"
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = Space.m, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        DeviceIcon(if (web) Icons.Outlined.Computer else Icons.Outlined.PhoneAndroid, d.current)
        Spacer(Modifier.width(Space.m))
        Column(Modifier.weight(1f)) {
            Text(
                d.device.ifBlank { stringResource(if (web) R.string.settings_device_web else R.string.settings_device_app) },
                style = MaterialTheme.typography.titleMedium,
                color = Kaya.Text,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                stringResource(if (web) R.string.settings_device_web else R.string.settings_device_app) +
                    if (d.current) "" else " · " + stringResource(R.string.settings_last_seen, ago(d.lastSeen)),
                style = MaterialTheme.typography.bodySmall,
                color = Kaya.Muted,
            )
            if (d.current || d.role == "helper") {
                Row(Modifier.padding(top = Space.xs), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (d.current) Tag(stringResource(R.string.settings_this_device), fill = Kaya.BrandSoft, ink = Kaya.BrandInk)
                    if (d.role == "helper") Tag(stringResource(R.string.role_helper), fill = Kaya.HaldiSoft, ink = Kaya.HaldiInk)
                }
            }
        }
        if (!d.current) {
            Spacer(Modifier.width(Space.s))
            Text(
                stringResource(R.string.settings_logout),
                style = MaterialTheme.typography.titleSmall,
                color = Kaya.UdhaarInk,
                modifier = Modifier
                    .heightIn(min = 48.dp)
                    .clip(MaterialTheme.shapes.extraSmall)
                    .clickable(role = Role.Button, onClickLabel = stringResource(R.string.settings_remove_device), onClick = onRemove)
                    .padding(vertical = 4.dp)
                    .border(1.dp, Kaya.Border, MaterialTheme.shapes.extraSmall)
                    .padding(horizontal = 12.dp, vertical = 8.dp),
            )
        }
    }
}

@Composable
private fun DeviceIcon(icon: ImageVector, current: Boolean) {
    Box(
        Modifier
            .size(40.dp)
            .clip(CircleShape)
            .background(if (current) Kaya.BrandSoft else Kaya.Raised),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = null, tint = if (current) Kaya.Brand else Kaya.Ink2, modifier = Modifier.size(20.dp))
    }
}

@Composable
private fun LogoutDialog(onConfirm: () -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = Kaya.Surface,
        shape = CardShape,
        icon = {
            Box(
                Modifier
                    .size(48.dp)
                    .clip(CircleShape)
                    .background(Kaya.UdhaarSoft),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.AutoMirrored.Filled.Logout, contentDescription = null, tint = Kaya.Udhaar)
            }
        },
        title = {
            Text(
                stringResource(R.string.settings_logout_confirm),
                style = MaterialTheme.typography.titleLarge,
                color = Kaya.Text,
            )
        },
        text = {
            Text(
                stringResource(R.string.settings_logout_body),
                style = MaterialTheme.typography.bodyMedium,
                color = Kaya.Muted,
            )
        },
        confirmButton = {
            KayaButton(
                stringResource(R.string.settings_logout),
                onClick = onConfirm,
                brush = SolidColor(Kaya.Udhaar),
                glow = Kaya.Udhaar,
                modifier = Modifier.widthIn(min = 120.dp),
            )
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp)) {
                Text(stringResource(R.string.settings_cancel), style = MaterialTheme.typography.titleSmall, color = Kaya.Ink2)
            }
        },
    )
}

@Composable
private fun LicencesDialog(onDismiss: () -> Unit) {
    val resources = LocalResources.current
    val text = remember { resources.openRawResource(R.raw.anek_ofl).bufferedReader().use { it.readText() } }
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = Kaya.Surface,
        shape = CardShape,
        title = { Text(stringResource(R.string.settings_licences), style = MaterialTheme.typography.titleLarge) },
        text = {
            Column(Modifier.heightIn(max = 420.dp).verticalScroll(rememberScrollState())) {
                Text(stringResource(R.string.settings_licences_body), style = MaterialTheme.typography.bodyMedium, color = Kaya.Ink2)
                Spacer(Modifier.height(Space.m))
                Text(text, style = MaterialTheme.typography.bodySmall.inScript(Lang.EN), color = Kaya.Muted)
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp)) {
                Text(stringResource(R.string.settings_close), style = MaterialTheme.typography.titleSmall, color = Kaya.Brand)
            }
        },
    )
}

@Composable
private fun ServerSection(current: String, onSave: (String) -> Unit) {
    var url by rememberSaveable(current) { mutableStateOf(current) }
    Card {
        Column(Modifier.padding(Space.m)) {
            OutlinedTextField(
                value = url,
                onValueChange = { url = it },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                shape = MaterialTheme.shapes.medium,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(Space.s))
            Text(stringResource(R.string.settings_server_note), style = MaterialTheme.typography.bodySmall, color = Kaya.Muted)
            Spacer(Modifier.height(Space.m))
            GhostButton(stringResource(R.string.settings_server_save), onClick = { onSave(url) }, enabled = url != current, color = Kaya.Brand)
        }
    }
}

/** The owner's WhatsApp for Kaya: the linked number with Unlink, and Kaya's chat with a link code. */
@Composable
private fun WhatsAppCard(
    linked: String,
    link: LinkState,
    noApp: Boolean,
    unlinking: Boolean,
    onChat: () -> Unit,
    onUnlink: () -> Unit,
) {
    Card {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = Space.m, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier
                    .size(40.dp)
                    .clip(CircleShape)
                    .background(Kaya.WhatsApp),
                contentAlignment = Alignment.Center,
            ) {
                Icon(WhatsAppGlyph, contentDescription = null, tint = Color.White, modifier = Modifier.size(22.dp))
            }
            Spacer(Modifier.width(Space.m))
            Text(
                if (linked.isNotEmpty()) stringResource(R.string.settings_wa_linked, linked) else stringResource(R.string.settings_wa_none),
                style = if (linked.isNotEmpty()) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyMedium,
                color = if (linked.isNotEmpty()) Kaya.Text else Kaya.Muted,
                modifier = Modifier.weight(1f),
            )
            if (linked.isNotEmpty()) {
                Spacer(Modifier.width(Space.s))
                Text(
                    stringResource(R.string.settings_wa_unlink),
                    style = MaterialTheme.typography.titleSmall,
                    color = if (unlinking) Kaya.Muted else Kaya.UdhaarInk,
                    modifier = Modifier
                        .heightIn(min = 48.dp)
                        .clip(MaterialTheme.shapes.extraSmall)
                        .clickable(enabled = !unlinking, role = Role.Button, onClick = onUnlink)
                        .padding(vertical = 4.dp)
                        .border(1.dp, Kaya.Border, MaterialTheme.shapes.extraSmall)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                )
            }
        }
        Column(Modifier.padding(start = Space.m, end = Space.m, bottom = Space.m)) {
            KayaButton(
                text = stringResource(R.string.link_title),
                onClick = onChat,
                loading = link == LinkState.Loading,
                icon = WhatsAppGlyph,
                brush = KayaBrush.WhatsApp,
                glow = Kaya.WhatsAppDeep,
            )
            if (link is LinkState.Failed) {
                Spacer(Modifier.height(Space.s))
                Text(linkErrorText(link.error), style = MaterialTheme.typography.bodyMedium, color = Kaya.Udhaar)
            }
            if (noApp) {
                Spacer(Modifier.height(Space.s))
                Text(stringResource(R.string.link_no_app), style = MaterialTheme.typography.bodyMedium, color = Kaya.Udhaar)
            }
        }
    }
}

@Composable
private fun UnlinkDialog(onConfirm: () -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = Kaya.Surface,
        shape = CardShape,
        text = {
            Text(stringResource(R.string.settings_wa_unlink_confirm), style = MaterialTheme.typography.titleMedium, color = Kaya.Text)
        },
        confirmButton = {
            KayaButton(
                stringResource(R.string.settings_wa_unlink),
                onClick = onConfirm,
                brush = SolidColor(Kaya.Udhaar),
                glow = Kaya.Udhaar,
                modifier = Modifier.widthIn(min = 120.dp),
            )
        },
        dismissButton = {
            TextButton(onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp)) {
                Text(stringResource(R.string.settings_cancel), style = MaterialTheme.typography.titleSmall, color = Kaya.Ink2)
            }
        },
    )
}
