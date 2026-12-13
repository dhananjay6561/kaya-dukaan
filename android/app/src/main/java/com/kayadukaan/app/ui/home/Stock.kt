package com.kayadukaan.app.ui.home

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Inventory2
import androidx.compose.material.icons.outlined.LocalShipping
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.kayadukaan.app.R
import com.kayadukaan.app.data.api.AwaitedGoods
import com.kayadukaan.app.data.api.Order
import com.kayadukaan.app.data.api.Product
import com.kayadukaan.app.ui.brand.KayaButton
import com.kayadukaan.app.ui.brand.Tag
import com.kayadukaan.app.ui.theme.Kaya
import com.kayadukaan.app.ui.theme.LocalLedgerColors
import com.kayadukaan.app.ui.theme.Space
import com.kayadukaan.app.util.ago
import java.math.BigDecimal

/** The website's rule: a product is low at or under its reorder level, and out at zero. */
fun Product.isLow(): Boolean = stock <= reorderLevel

fun Product.isOut(): Boolean = stock == 0.0

fun lowCount(products: List<Product>): Int = products.count { it.isLow() }

/** Low products first, each group keeping the server's order (by name). */
fun lowFirst(products: List<Product>): List<Product> = products.sortedByDescending { it.isLow() }

/** How full the website's bar is, 0 to 100: full at twice the reorder level. */
fun stockPercent(p: Product): Int =
    Math.round(p.stock / maxOf(1.0, p.reorderLevel * 2) * 100).toInt().coerceIn(0, 100)

/** A quantity as the website prints it: 10, 2.5, never 10.0. */
fun qty(x: Double): String = BigDecimal(x.toString()).stripTrailingZeros().toPlainString()

fun Product.stockLine(): String = stockText.ifBlank { "${qty(stock)} $unit".trim() }

fun AwaitedGoods.line(): String = "${qty(qty)} $unit $product".replace(Regex("\\s+"), " ").trim()

/** The stock tab's rows, under the shared header and tabs of Home. */
fun LazyListScope.stockItems(
    products: List<Product>,
    awaited: List<AwaitedGoods>,
    orders: List<Order>,
    busy: Set<Long>,
    onCame: (AwaitedGoods) -> Unit,
    onDrop: (AwaitedGoods) -> Unit,
) {
    val low = lowCount(products)
    if (low > 0) item(key = "low") { LowNote(low) }
    if (products.isEmpty()) {
        item(key = "empty") { EmptyNote(stringResource(R.string.stock_note)) }
    } else {
        item(key = "note") { StockHint() }
        val list = lowFirst(products)
        itemsIndexed(list, key = { _, p -> "p" + p.id }) { i, p -> ProductRow(p, i, list.size) }
    }
    if (awaited.isNotEmpty()) {
        item(key = "awaited") { SectionTitle(stringResource(R.string.stock_awaited)) }
        itemsIndexed(awaited, key = { _, a -> "a" + a.id }) { i, a ->
            AwaitedRow(a, i, awaited.size, busy = a.id in busy, onCame = { onCame(a) }, onDrop = { onDrop(a) })
        }
    }
    if (orders.isNotEmpty()) {
        item(key = "orders") { SectionTitle(stringResource(R.string.stock_orders)) }
        itemsIndexed(orders, key = { _, o -> "o" + o.id }) { i, o -> OrderRow(o, i, orders.size) }
    }
}

/** A recent order. Its status is plain text with a mark, never a box that looks like a button. */
@Composable
fun OrderRow(o: Order, index: Int, count: Int) {
    val goods = when (o.goods) {
        "awaited" -> R.string.goods_awaited
        "received" -> R.string.goods_received
        "dropped" -> R.string.goods_dropped
        else -> null
    }?.takeIf { o.status != "cancelled" }?.let { stringResource(it) }
    val (mark, status, tint) = when (o.status) {
        "sent" -> Triple("✓", stringResource(R.string.order_sent), Kaya.BrandInk)
        "cancelled" -> Triple("✕", stringResource(R.string.order_cancelled), Kaya.Muted)
        else -> Triple("•", stringResource(R.string.order_confirmed), Kaya.HaldiInk)
    }
    val what = "${qty(o.qty)} ${o.unit} ${o.product}".replace(Regex("\\s+"), " ").trim() + " → " + o.distributor
    CardSlot(index, count) {
        Column(
            Modifier
                .fillMaxWidth()
                .semantics(mergeDescendants = true) {}
                .padding(horizontal = Space.m, vertical = 12.dp),
        ) {
            Text(what, style = MaterialTheme.typography.titleSmall, color = Kaya.Text)
            Text(
                listOfNotNull(ago(o.createdAt).ifBlank { null }, goods).joinToString(" · "),
                style = MaterialTheme.typography.bodySmall,
                color = Kaya.Muted,
            )
            Text("$mark $status", style = MaterialTheme.typography.bodySmall, color = tint, modifier = Modifier.padding(top = 2.dp))
        }
    }
}

/** The tab's count, the website's "2 कम" badge. */
@Composable
fun LowBadge(count: Int) {
    if (count <= 0) return
    val c = LocalLedgerColors.current
    val label = pluralStringResource(R.plurals.stock_low_count, count, count)
    Text(
        count.toString(),
        style = MaterialTheme.typography.labelMedium,
        color = c.warnInk,
        maxLines = 1,
        modifier = Modifier
            .padding(start = 6.dp)
            .clip(RoundedCornerShape(4.dp))
            .background(c.warnSoft)
            .padding(horizontal = 6.dp)
            .semantics { contentDescription = label },
    )
}

@Composable
private fun LowNote(count: Int) {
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
        Icon(Icons.Outlined.Inventory2, contentDescription = null, tint = c.warn, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(Space.s))
        Text(pluralStringResource(R.plurals.stock_low_count, count, count), style = MaterialTheme.typography.titleSmall, color = c.warnInk)
    }
}

@Composable
private fun StockHint() {
    Text(
        stringResource(R.string.stock_note),
        style = MaterialTheme.typography.bodySmall,
        color = Kaya.Muted,
        modifier = Modifier.padding(start = Space.m, end = Space.m, bottom = 12.dp),
    )
}

@Composable
private fun SectionTitle(text: String) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = Space.m, end = Space.m, top = Space.l, bottom = Space.s)
            .semantics { heading() },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Outlined.LocalShipping, contentDescription = null, tint = Kaya.Ink2, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(Space.s))
        Text(text, style = MaterialTheme.typography.titleMedium, color = Kaya.Text)
    }
}

@Composable
private fun CardSlot(index: Int, count: Int, content: @Composable () -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = Space.m)
            .clip(slotShape(index, count))
            .background(Kaya.Surface),
    ) {
        if (index > 0) Box(Modifier.padding(start = Space.m).fillMaxWidth().height(1.dp).background(Kaya.Rule))
        content()
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ProductRow(p: Product, index: Int, count: Int) {
    val c = LocalLedgerColors.current
    val low = p.isLow()
    val out = p.isOut()
    val state = when {
        out -> stringResource(R.string.stock_out)
        low -> stringResource(R.string.stock_low)
        else -> ""
    }
    val distributor = p.distributorName.ifBlank { stringResource(R.string.stock_no_distributor) }
    val reorder = buildList {
        if (p.reorderLevel > 0) add(stringResource(R.string.stock_reorder_at, p.reorderText.ifBlank { "${qty(p.reorderLevel)} ${p.unit}" }))
        if (p.reorderQty > 0) add(stringResource(R.string.stock_reorder_qty, p.reorderQtyText.ifBlank { "${qty(p.reorderQty)} ${p.unit}" }))
    }.joinToString(" · ")
    val spoken = listOf(p.name, state, p.stockLine(), distributor, reorder).filter { it.isNotBlank() }.joinToString(", ")
    CardSlot(index, count) {
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 64.dp)
                .clearAndSetSemantics { contentDescription = spoken }
                .padding(horizontal = Space.m, vertical = 12.dp),
        ) {
            Row(verticalAlignment = Alignment.Top) {
                FlowRow(
                    Modifier.weight(1f),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    Text(p.name, style = MaterialTheme.typography.titleMedium, color = Kaya.Text)
                    if (out) {
                        Tag(state, fill = c.creditSoft, ink = c.creditInk, modifier = Modifier.align(Alignment.CenterVertically))
                    } else if (low) {
                        Tag(state, fill = c.warnSoft, ink = c.warnInk, modifier = Modifier.align(Alignment.CenterVertically))
                    }
                }
                Spacer(Modifier.width(Space.s))
                Column(horizontalAlignment = Alignment.End, modifier = Modifier.widthIn(max = 160.dp)) {
                    Text(
                        p.stockLine(),
                        style = MaterialTheme.typography.titleMedium,
                        color = if (out) c.credit else Kaya.Text,
                        maxLines = 2,
                    )
                    Spacer(Modifier.height(6.dp))
                    StockBar(stockPercent(p), low)
                }
            }
            Text(
                distributor,
                style = MaterialTheme.typography.bodySmall,
                color = Kaya.Muted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 2.dp),
            )
            if (reorder.isNotEmpty()) {
                Text(reorder, style = MaterialTheme.typography.bodySmall, color = Kaya.Muted, modifier = Modifier.padding(top = 2.dp))
            }
        }
    }
}

@Composable
private fun StockBar(percent: Int, low: Boolean) {
    Box(
        Modifier
            .width(72.dp)
            .height(4.dp)
            .clip(RoundedCornerShape(2.dp))
            .background(Kaya.Active),
    ) {
        if (percent > 0) {
            Box(
                Modifier
                    .fillMaxWidth(percent / 100f)
                    .height(4.dp)
                    .background(if (low) Kaya.Haldi else Kaya.Brand),
            )
        }
    }
}

@Composable
fun AwaitedRow(a: AwaitedGoods, index: Int, count: Int, busy: Boolean, onCame: () -> Unit, onDrop: () -> Unit) {
    val what = a.line()
    val from = a.distributor
    CardSlot(index, count) {
        Column(Modifier.fillMaxWidth().padding(horizontal = Space.m, vertical = 12.dp)) {
            Column(Modifier.semantics(mergeDescendants = true) {}) {
                Text(what, style = MaterialTheme.typography.titleMedium, color = Kaya.Text)
                Text(
                    listOf(from, ago(a.createdAt)).filter { it.isNotBlank() }.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = Kaya.Muted,
                )
            }
            Spacer(Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(Space.s), verticalAlignment = Alignment.CenterVertically) {
                SmallButton(
                    stringResource(R.string.stock_came),
                    stringResource(R.string.stock_came_for, what),
                    filled = true,
                    enabled = !busy,
                    onClick = onCame,
                )
                SmallButton(
                    stringResource(R.string.stock_drop),
                    stringResource(R.string.stock_drop_for, what),
                    filled = false,
                    enabled = !busy,
                    onClick = onDrop,
                )
                if (busy) {
                    CircularProgressIndicator(Modifier.size(18.dp), color = Kaya.Brand, strokeWidth = 2.dp)
                }
            }
        }
    }
}

/** The website's small goods buttons, with a 48dp touch target. */
@Composable
private fun SmallButton(text: String, label: String, filled: Boolean, enabled: Boolean, onClick: () -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    Box(
        Modifier
            .heightIn(min = 48.dp)
            .alpha(if (enabled) 1f else 0.5f)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text,
            style = MaterialTheme.typography.titleSmall,
            color = if (filled) Kaya.Surface else Kaya.Ink2,
            maxLines = 1,
            modifier = Modifier
                .clip(shape)
                .then(if (filled) Modifier.background(Kaya.Brand) else Modifier.background(Kaya.Surface).border(1.dp, Kaya.Border, shape))
                .heightIn(min = 36.dp)
                .padding(horizontal = 16.dp, vertical = 8.dp),
        )
    }
}

/** Kaya's own confirm before "remove": the order stays, only the wait for its goods ends. */
@Composable
fun DropGoodsDialog(order: AwaitedGoods, onConfirm: () -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = Kaya.Surface,
        shape = RoundedCornerShape(16.dp),
        icon = {
            Box(
                Modifier
                    .size(48.dp)
                    .clip(CircleShape)
                    .background(Kaya.HaldiSoft),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Outlined.LocalShipping, contentDescription = null, tint = Kaya.Haldi)
            }
        },
        title = {
            Text(stringResource(R.string.stock_drop_title, order.line()), style = MaterialTheme.typography.titleLarge, color = Kaya.Text)
        },
        text = {
            Text(stringResource(R.string.stock_drop_body), style = MaterialTheme.typography.bodyMedium, color = Kaya.Muted)
        },
        confirmButton = {
            KayaButton(
                stringResource(R.string.stock_drop),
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
