package com.kayadukaan.app.ui.home

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.CallMade
import androidx.compose.material.icons.automirrored.filled.CallReceived
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.outlined.Contacts
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.kayadukaan.app.R
import com.kayadukaan.app.data.api.Customer
import com.kayadukaan.app.data.api.DaySummary
import com.kayadukaan.app.data.api.Entry
import com.kayadukaan.app.data.api.Message
import com.kayadukaan.app.data.api.Shop
import com.kayadukaan.app.ui.brand.LiveDot
import com.kayadukaan.app.ui.brand.ShopMark
import com.kayadukaan.app.ui.brand.Tag
import com.kayadukaan.app.ui.theme.Kaya
import com.kayadukaan.app.ui.theme.LocalLedgerColors
import com.kayadukaan.app.ui.theme.Space
import com.kayadukaan.app.util.ago
import com.kayadukaan.app.util.initials
import com.kayadukaan.app.util.rupees

private val PageShape = RoundedCornerShape(16.dp)

@Composable
fun HomeHeader(shop: Shop?, live: Boolean, onSettings: () -> Unit, onShops: () -> Unit = {}, switcher: @Composable () -> Unit = {}) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = Space.m, end = Space.s, top = Space.s, bottom = Space.s),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ShopMark(40.dp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            // The shop name opens the list of the number's shops, to switch or add one.
            val switchLabel = stringResource(R.string.shops_switch)
            Box {
                Row(
                    Modifier
                        .clip(RoundedCornerShape(8.dp))
                        .clickable(role = Role.Button, onClickLabel = switchLabel, onClick = onShops),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = shop?.name?.ifBlank { null } ?: stringResource(R.string.home_new_shop),
                        style = MaterialTheme.typography.titleLarge,
                        color = Kaya.Text,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    Icon(Icons.Filled.ArrowDropDown, contentDescription = switchLabel, tint = Kaya.Muted)
                }
                switcher()
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                LiveDot(Kaya.WhatsApp, on = live, modifier = Modifier.padding(end = 2.dp))
                Text(
                    stringResource(if (live) R.string.home_live else R.string.home_offline),
                    style = MaterialTheme.typography.labelMedium,
                    color = Kaya.Muted,
                )
            }
        }
        SquareIconButton(Icons.Outlined.Settings, stringResource(R.string.home_settings), onClick = onSettings)
    }
}

/** A 48dp touch target with the website's bordered square icon button inside. */
@Composable
fun SquareIconButton(icon: ImageVector, label: String, onClick: () -> Unit) {
    Box(
        Modifier
            .size(48.dp)
            .clickable(onClick = onClick, role = Role.Button, onClickLabel = label, indication = null, interactionSource = null),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .size(44.dp)
                .clip(RoundedCornerShape(10.dp))
                .background(Kaya.Surface)
                .border(1.dp, Kaya.Control, RoundedCornerShape(10.dp)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = label, tint = Kaya.Text)
        }
    }
}

/** A note under the header while the shop is not set up or is paused. */
@Composable
fun ShopNote(shop: Shop?) {
    val note = when {
        shop == null -> null
        !shop.onboarded -> R.string.home_not_onboarded
        shop.paused -> R.string.home_paused
        else -> null
    } ?: return
    Text(
        stringResource(note),
        style = MaterialTheme.typography.bodyMedium,
        color = Kaya.HaldiInk,
        modifier = Modifier
            .padding(horizontal = Space.m, vertical = Space.xs)
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.small)
            .background(Kaya.HaldiSoft)
            .padding(horizontal = 12.dp, vertical = 10.dp),
    )
}

/** Faint ruled lines and a red margin, like a page of a khata book. */
private fun Modifier.ruled(): Modifier = drawBehind {
    val step = 28.dp.toPx()
    var y = step * 2
    while (y < size.height) {
        drawLine(Kaya.Rule, Offset(0f, y), Offset(size.width, y), strokeWidth = 1.dp.toPx())
        y += step
    }
    val x = 14.dp.toPx()
    drawLine(Kaya.Udhaar.copy(alpha = 0.22f), Offset(x, 0f), Offset(x, size.height), strokeWidth = 1.dp.toPx())
    drawLine(Kaya.Udhaar.copy(alpha = 0.22f), Offset(x + 3.dp.toPx(), 0f), Offset(x + 3.dp.toPx(), size.height), strokeWidth = 1.dp.toPx())
}

/** The day at a glance: what the shop is owed, then today's credit and payments. */
@Composable
fun KhataPage(today: DaySummary, modifier: Modifier = Modifier) {
    val c = LocalLedgerColors.current
    Column(
        modifier
            .fillMaxWidth()
            .clip(PageShape)
            .background(Kaya.Surface)
            .border(1.dp, Kaya.Border, PageShape),
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .background(Kaya.Paper)
                .ruled()
                .padding(start = Space.xl, end = Space.m, top = 20.dp, bottom = 20.dp),
        ) {
            Text(stringResource(R.string.home_total), style = MaterialTheme.typography.titleSmall, color = Kaya.Muted)
            BasicText(
                rupees(today.outstanding),
                style = MaterialTheme.typography.displayLarge.copy(color = if (today.outstanding > 0) Kaya.Text else Kaya.Muted),
                maxLines = 1,
                autoSize = TextAutoSize.StepBased(minFontSize = 28.sp, maxFontSize = MaterialTheme.typography.displayLarge.fontSize),
            )
            Text(
                pluralStringResource(R.plurals.home_owe, today.customersOwing, today.customersOwing),
                style = MaterialTheme.typography.bodyMedium,
                color = Kaya.Muted,
            )
        }
        Box(Modifier.fillMaxWidth().height(1.dp).background(Kaya.Border))
        Row(Modifier.height(IntrinsicSize.Min)) {
            TodayCell(
                stringResource(R.string.home_today),
                today.creditGiven,
                pluralStringResource(R.plurals.home_entries, today.creditCount, today.creditCount),
                Icons.AutoMirrored.Filled.CallMade,
                c.credit,
                c.creditSoft,
                Modifier.weight(1f),
            )
            Box(Modifier.width(1.dp).fillMaxHeight().background(Kaya.Rule))
            TodayCell(
                stringResource(R.string.home_paid),
                today.paymentsReceived,
                pluralStringResource(R.plurals.home_payments, today.paymentCount, today.paymentCount),
                Icons.AutoMirrored.Filled.CallReceived,
                c.payment,
                c.paymentSoft,
                Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun TodayCell(label: String, amount: Long, note: String, icon: ImageVector, tint: Color, soft: Color, modifier: Modifier) {
    Column(modifier.padding(Space.m)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier
                    .size(22.dp)
                    .clip(CircleShape)
                    .background(soft),
                contentAlignment = Alignment.Center,
            ) {
                Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(14.dp))
            }
            Spacer(Modifier.width(Space.s))
            Text(label, style = MaterialTheme.typography.labelMedium, color = Kaya.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.height(6.dp))
        BasicText(
            rupees(amount),
            style = MaterialTheme.typography.headlineSmall.copy(color = if (amount > 0) tint else Kaya.Muted),
            maxLines = 1,
            autoSize = TextAutoSize.StepBased(minFontSize = 14.sp, maxFontSize = MaterialTheme.typography.headlineSmall.fontSize),
        )
        Text(note, style = MaterialTheme.typography.bodySmall, color = Kaya.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
fun KindChip(credit: Boolean) {
    val c = LocalLedgerColors.current
    Tag(
        stringResource(if (credit) R.string.chip_credit else R.string.chip_paid),
        fill = if (credit) c.creditSoft else c.paymentSoft,
        ink = if (credit) c.creditInk else c.paymentInk,
    )
}

@Composable
private fun WarnChip() {
    val c = LocalLedgerColors.current
    Tag(stringResource(R.string.chip_overdue), fill = c.warnSoft, ink = c.warnInk)
}

private val avatarTones = listOf(
    Kaya.BrandSoft to Kaya.BrandInk,
    Kaya.HaldiSoft to Kaya.HaldiInk,
    Color(0xFFE6ECF2) to Color(0xFF2C4A63),
    Color(0xFFF5E6DE) to Color(0xFF7A3B1F),
    Kaya.Active to Kaya.Ink2,
)

@Composable
fun Avatar(name: String, id: Long, size: Int = 44) {
    val (fill, ink) = avatarTones[(id % avatarTones.size).toInt()]
    Box(
        Modifier
            .size(size.dp)
            .clip(CircleShape)
            .background(fill),
        contentAlignment = Alignment.Center,
    ) {
        Text(initials(name), style = MaterialTheme.typography.titleSmall, color = ink, maxLines = 1)
    }
}

/** Where a row sits in its white card, so the card's corners round only at its ends. */
fun slotShape(index: Int, count: Int): Shape {
    val r = 16.dp
    val top = if (index == 0) r else 0.dp
    val bottom = if (index == count - 1) r else 0.dp
    return RoundedCornerShape(topStart = top, topEnd = top, bottomStart = bottom, bottomEnd = bottom)
}

private fun Modifier.slot(index: Int, count: Int, color: Color = Kaya.Surface): Modifier =
    padding(horizontal = Space.m)
        .clip(slotShape(index, count))
        .background(color)

@Composable
private fun RowRule(index: Int) {
    if (index > 0) Box(Modifier.padding(start = 72.dp).fillMaxWidth().height(1.dp).background(Kaya.Rule))
}

@Composable
fun CustomerRow(c: Customer, index: Int, count: Int, expanded: Boolean, entries: List<Entry>, onClick: () -> Unit) {
    val colors = LocalLedgerColors.current
    val bg by animateColorAsState(if (expanded) Color(0xFFF8FAF6) else Kaya.Surface, tween(200), label = "bg")
    Column(Modifier.fillMaxWidth().slot(index, count, bg)) {
        RowRule(index)
        Row(
            Modifier
                .fillMaxWidth()
                .clickable(onClick = onClick)
                .heightIn(min = 72.dp)
                .padding(horizontal = Space.m, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Avatar(c.name, c.id)
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Text(c.name, style = MaterialTheme.typography.titleMedium, color = Kaya.Text, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(ago(c.lastEntry), style = MaterialTheme.typography.bodySmall, color = Kaya.Muted, maxLines = 1)
                    if (c.overdue) WarnChip()
                }
            }
            Spacer(Modifier.width(Space.s))
            Column(horizontalAlignment = Alignment.End) {
                when {
                    c.balance > 0 -> {
                        Text(rupees(c.balance), style = MaterialTheme.typography.titleLarge, color = colors.credit)
                        Text(stringResource(R.string.due), style = MaterialTheme.typography.labelSmall, color = Kaya.Muted)
                    }
                    c.balance < 0 -> Text(
                        stringResource(R.string.balance_advance, rupees(-c.balance)),
                        style = MaterialTheme.typography.titleSmall,
                        color = colors.payment,
                    )
                    else -> Text(stringResource(R.string.balance_clear), style = MaterialTheme.typography.titleSmall, color = Kaya.Muted)
                }
            }
        }
        AnimatedVisibility(expanded, enter = expandVertically(tween(220)) + fadeIn(tween(220)), exit = shrinkVertically(tween(180)) + fadeOut(tween(120))) {
            Column(Modifier.padding(start = 72.dp, end = Space.m, bottom = 12.dp)) {
                if (entries.isEmpty()) {
                    Text(stringResource(R.string.customer_no_entries), style = MaterialTheme.typography.bodySmall, color = Kaya.Muted)
                }
                entries.forEach { e ->
                    Row(Modifier.padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                        KindChip(e.isCredit)
                        Spacer(Modifier.width(Space.s))
                        Text(
                            listOf(ago(e.createdAt), e.items).filter { it.isNotBlank() }.joinToString(" · "),
                            style = MaterialTheme.typography.bodySmall,
                            color = Kaya.Ink2,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Text(
                            rupees(e.amount),
                            style = MaterialTheme.typography.titleSmall,
                            color = if (e.isCredit) colors.credit else colors.payment,
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun EntryRow(e: Entry, index: Int, count: Int, flash: Boolean) {
    val colors = LocalLedgerColors.current
    val undone = e.undoneAt != null
    val bg by animateColorAsState(if (flash) Kaya.BrandSoft else Kaya.Surface, tween(600), label = "flash")
    Column(Modifier.fillMaxWidth().slot(index, count, bg)) {
        RowRule(index)
        Row(Modifier.padding(horizontal = Space.m, vertical = 14.dp), verticalAlignment = Alignment.Top) {
            Avatar(e.customerName, e.customerId, size = 40)
            Spacer(Modifier.width(Space.m))
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        e.customerName,
                        style = MaterialTheme.typography.titleMedium,
                        color = if (undone) Kaya.Muted else Kaya.Text,
                        textDecoration = if (undone) TextDecoration.LineThrough else null,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Spacer(Modifier.width(Space.s))
                    Text(
                        rupees(e.amount),
                        style = MaterialTheme.typography.titleLarge,
                        color = if (undone) colors.muted else if (e.isCredit) colors.credit else colors.payment,
                        textDecoration = if (undone) TextDecoration.LineThrough else null,
                    )
                }
                val meta = buildList {
                    add(ago(e.createdAt))
                    if (e.source == "whatsapp") add(stringResource(R.string.via_whatsapp))
                    e.writtenBy?.name?.takeIf { it.isNotBlank() }?.let(::add)
                    if (undone) add(stringResource(R.string.entry_undone))
                }.filter { it.isNotBlank() }.joinToString(" · ")
                Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = 2.dp)) {
                    KindChip(e.isCredit)
                    Spacer(Modifier.width(Space.s))
                    Text(meta, style = MaterialTheme.typography.bodySmall, color = Kaya.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                if (e.transcript.isNotBlank()) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "“${e.transcript}”",
                        style = MaterialTheme.typography.bodyMedium,
                        fontStyle = FontStyle.Italic,
                        color = Kaya.Ink2,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}

@Composable
fun MessageBubble(m: Message, voice: (@Composable () -> Unit)? = null) {
    val kaya = m.fromKaya
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = Space.m, vertical = Space.xs),
        horizontalArrangement = if (kaya) Arrangement.Start else Arrangement.End,
    ) {
        Column(horizontalAlignment = if (kaya) Alignment.Start else Alignment.End) {
            Column(
                Modifier
                    .widthIn(max = 320.dp)
                    .clip(
                        RoundedCornerShape(
                            topStart = 14.dp,
                            topEnd = 14.dp,
                            bottomStart = if (kaya) 4.dp else 14.dp,
                            bottomEnd = if (kaya) 14.dp else 4.dp,
                        ),
                    )
                    .background(if (kaya) Kaya.Surface else Kaya.Text)
                    .then(if (kaya) Modifier.border(1.dp, Kaya.Border, RoundedCornerShape(14.dp, 14.dp, 14.dp, 4.dp)) else Modifier)
                    .padding(horizontal = 14.dp, vertical = 10.dp),
            ) {
                Text(m.text, style = MaterialTheme.typography.bodyLarge, color = if (kaya) Kaya.Text else Color.White)
                entryCardOf(cardOfMeta(m.meta))?.let {
                    Spacer(Modifier.height(Space.s))
                    EntryCardView(it)
                }
            }
            val meta = buildList {
                if (kaya) add(stringResource(R.string.kaya_name))
                if (m.source == "whatsapp") add(stringResource(R.string.via_whatsapp))
                add(ago(m.createdAt))
            }.filter { it.isNotBlank() }.joinToString(" · ")
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(meta, style = MaterialTheme.typography.labelSmall, color = Kaya.Muted, modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp))
                voice?.invoke()
            }
        }
    }
}

/** The receipt Kaya shows after writing an entry, as on the website. */
@Composable
fun EntryCardView(card: EntryCard) {
    val colors = LocalLedgerColors.current
    val credit = card.kind == "credit"
    Column(
        Modifier
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.small)
            .background(Kaya.Surface)
            .border(1.dp, Kaya.Border, MaterialTheme.shapes.small)
            .padding(horizontal = 14.dp, vertical = 12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(card.customer, style = MaterialTheme.typography.titleSmall, color = Kaya.Text, modifier = Modifier.weight(1f))
            KindChip(credit)
        }
        Spacer(Modifier.height(Space.xs))
        Row(verticalAlignment = Alignment.Bottom) {
            Text(
                rupees(card.amount),
                style = MaterialTheme.typography.headlineMedium,
                color = if (credit) colors.credit else colors.payment,
                modifier = Modifier.weight(1f),
            )
            Text(
                stringResource(R.string.due) + " " + rupees(card.balance),
                style = MaterialTheme.typography.labelLarge,
                color = Kaya.Muted,
            )
        }
        if (card.items.isNotBlank()) {
            Text(card.items, style = MaterialTheme.typography.bodySmall, color = Kaya.Muted)
        }
    }
}

@Composable
fun EmptyNote(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.bodyLarge,
        color = Kaya.Muted,
        modifier = Modifier
            .padding(horizontal = Space.m)
            .fillMaxWidth()
            .clip(PageShape)
            .background(Kaya.Surface)
            .padding(horizontal = 20.dp, vertical = Space.l),
    )
}

@Composable
fun OverdueNote(count: Int) {
    if (count <= 0) return
    val c = LocalLedgerColors.current
    Row(
        Modifier
            .padding(horizontal = Space.m)
            .padding(bottom = 12.dp)
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.small)
            .background(c.warnSoft)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Outlined.Schedule, contentDescription = null, tint = c.warn, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(Space.s))
        Text(pluralStringResource(R.plurals.home_unpaid, count, count), style = MaterialTheme.typography.titleSmall, color = c.warnInk)
    }
}

/** The nudge while some khatas have no number and contacts are off: tapping it is Allow. */
@Composable
fun NumbersNote(count: Int, onAllow: () -> Unit) {
    Row(
        Modifier
            .padding(horizontal = Space.m)
            .padding(bottom = 12.dp)
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.small)
            .background(Kaya.BrandSoft)
            .clickable(role = Role.Button, onClick = onAllow)
            .heightIn(min = 48.dp)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Outlined.Contacts, contentDescription = null, tint = Kaya.Brand, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(Space.s))
        Text(pluralStringResource(R.plurals.contacts_banner, count, count), style = MaterialTheme.typography.titleSmall, color = Kaya.BrandInk)
    }
}
