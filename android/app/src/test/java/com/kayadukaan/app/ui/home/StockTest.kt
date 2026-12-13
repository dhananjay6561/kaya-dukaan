package com.kayadukaan.app.ui.home

import com.kayadukaan.app.data.api.AwaitedGoods
import com.kayadukaan.app.data.api.KayaJson
import com.kayadukaan.app.data.api.Product
import com.kayadukaan.app.data.api.ShopState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class StockTest {
    private fun p(id: Long, name: String, stock: Double, level: Double) = Product(id, name, "kilo", stock, level)

    @Test
    fun lowIsAtOrUnderTheReorderLevelLikeTheWebsite() {
        assertTrue(p(1, "A", 5.0, 5.0).isLow())
        assertTrue(p(1, "A", 4.5, 5.0).isLow())
        assertFalse(p(1, "A", 5.5, 5.0).isLow())
        assertTrue(p(1, "A", 0.0, 0.0).isLow())
        assertFalse(p(1, "A", 3.0, 0.0).isLow())
        assertTrue(p(1, "A", 0.0, 5.0).isOut())
        assertFalse(p(1, "A", 0.5, 5.0).isOut())
    }

    @Test
    fun lowItemsComeFirstAndKeepTheirOrder() {
        val list = listOf(p(1, "Aata", 50.0, 10.0), p(2, "Besan", 2.0, 5.0), p(3, "Cheeni", 30.0, 5.0), p(4, "Dal", 0.0, 5.0))
        assertEquals(listOf(2L, 4L, 1L, 3L), lowFirst(list).map { it.id })
        assertEquals(2, lowCount(list))
        assertEquals(0, lowCount(emptyList()))
    }

    @Test
    fun theBarFillsLikeTheWebsite() {
        assertEquals(50, stockPercent(p(1, "A", 10.0, 10.0)))
        assertEquals(100, stockPercent(p(1, "A", 50.0, 10.0)))
        assertEquals(0, stockPercent(p(1, "A", 0.0, 10.0)))
        assertEquals(100, stockPercent(p(1, "A", 3.0, 0.0)))
        assertEquals(50, stockPercent(p(1, "A", 0.5, 0.0)))
        assertEquals(0, stockPercent(p(1, "A", -2.0, 10.0)))
    }

    @Test
    fun quantitiesReadLikeTheWebsite() {
        assertEquals("10", qty(10.0))
        assertEquals("2.5", qty(2.5))
        assertEquals("0", qty(0.0))
        assertEquals("1 bori 48 kilo", Product(1, "A", "kilo", 98.0, stockText = "1 bori 48 kilo").stockLine())
        assertEquals("98 kilo", Product(1, "A", "kilo", 98.0).stockLine())
        assertEquals("10 bori Aata", AwaitedGoods(7, "Aata", "Gupta Traders", 10.0, "bori").line())
    }

    @Test
    fun stockAwaitedAndOrdersParseFromTheState() {
        val s = KayaJson.decodeFromString(
            ShopState.serializer(),
            """{"shop":{"id":12},
               "products":[{"id":3,"name":"Toor dal","aliases":["dal"],"unit":"kilo","stock":98,"reorder_level":5,"reorder_qty":25,
                 "distributor_id":4,"distributor_name":"Gupta Traders","packs":{"bori":50},"stock_text":"1 bori 48 kilo","reorder_text":"5 kilo","reorder_qty_text":"25 kilo"},
                 {"id":5,"name":"Namak","unit":"packet","stock":0,"reorder_level":2,"reorder_qty":0,"distributor_name":"","packs":{}}],
               "awaited":[{"id":9,"product_id":3,"product":"Toor dal","distributor_id":4,"distributor":"Gupta Traders","qty":2.5,"unit":"bori","status":"sent","created_at":"2026-12-13T10:00:00Z"}],
               "orders":[{"id":9,"distributor_name":"Gupta Traders","product_name":"Toor dal","qty":2.5,"unit":"bori","message":"m","status":"sent","goods":"awaited","created_at":"2026-12-13T10:00:00Z"}]}""",
        )
        val dal = s.products[0]
        assertEquals("1 bori 48 kilo", dal.stockText)
        assertEquals("25 kilo", dal.reorderQtyText)
        assertEquals(25.0, dal.reorderQty, 0.0)
        assertEquals("Gupta Traders", dal.distributorName)
        assertTrue(s.products[1].isOut())
        assertEquals("", s.products[1].distributorName)
        assertEquals(2.5, s.awaited[0].qty, 0.0)
        assertEquals("Toor dal", s.orders[0].product)
        assertEquals("sent", s.orders[0].status)
        assertEquals("awaited", s.orders[0].goods)
    }

    @Test
    fun anOlderServerWithoutStockStillParses() {
        val s = KayaJson.decodeFromString(ShopState.serializer(), """{"shop":{"id":12}}""")
        assertTrue(s.products.isEmpty() && s.awaited.isEmpty() && s.orders.isEmpty())
    }
}
