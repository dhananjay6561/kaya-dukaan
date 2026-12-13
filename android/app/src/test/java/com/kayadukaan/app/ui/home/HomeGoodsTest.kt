package com.kayadukaan.app.ui.home

import com.kayadukaan.app.data.api.AuthInterceptor
import com.kayadukaan.app.data.api.EventsClient
import com.kayadukaan.app.data.api.baseClient
import com.kayadukaan.app.data.api.kayaApi
import com.kayadukaan.app.data.session.FakeSessionStore
import com.kayadukaan.app.data.session.MockSessionRepository
import com.kayadukaan.app.data.session.Session
import com.kayadukaan.app.data.shop.ShopRepository
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.withTimeout
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

/** "Came" and "Remove" on an awaited order call the website's goods routes, and the list reloads. */
@OptIn(ExperimentalCoroutinesApi::class)
class HomeGoodsTest {
    private val server = MockWebServer()
    private val main = Executors.newSingleThreadExecutor().asCoroutineDispatcher()
    private val loads = AtomicInteger()
    private val posts: MutableList<String> = Collections.synchronizedList(mutableListOf())
    private val awaited = AtomicInteger(2)

    @Volatile private var goodsCode = 200

    @Volatile private var goodsBody = """{"reply":{"text":"Aata ki 10 bori stock mein jod di."}}"""

    @Volatile private var hold: CountDownLatch? = null

    private fun state(): String {
        val list = listOf(
            """{"id":9,"product":"Aata","distributor":"Gupta Traders","qty":10,"unit":"bori","created_at":"2026-12-13T10:00:00Z"}""",
            """{"id":11,"product":"Cheeni","distributor":"Gupta Traders","qty":2,"unit":"bori","created_at":"2026-12-13T10:05:00Z"}""",
        ).takeLast(awaited.get())
        return """{"shop":{"id":12},"products":[{"id":1,"name":"Aata","unit":"kilo","stock":40,"reorder_level":50}],"awaited":[${list.joinToString(",")}]}"""
    }

    @Before
    fun setUp() {
        Dispatchers.setMain(main)
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                val path = request.path.orEmpty()
                return when {
                    path == "/api/shops/12/state" -> {
                        loads.incrementAndGet()
                        MockResponse().setHeader("Content-Type", "application/json").setBody(state())
                    }
                    path.startsWith("/api/shops/12/goods/") && request.method == "POST" -> {
                        posts += path
                        hold?.await(5, TimeUnit.SECONDS)
                        if (goodsCode == 200) awaited.decrementAndGet()
                        MockResponse().setResponseCode(goodsCode).setHeader("Content-Type", "application/json").setBody(goodsBody)
                    }
                    else -> MockResponse().setResponseCode(404)
                }
            }
        }
        server.start()
    }

    @After
    fun tearDown() {
        hold?.countDown()
        server.shutdown()
        Dispatchers.resetMain()
        main.close()
    }

    private suspend fun until(what: () -> Boolean) = withTimeout(5_000) {
        while (!what()) delay(20)
    }

    private suspend fun home(role: String = "owner"): HomeViewModel {
        val store = FakeSessionStore()
        store.save(Session("t", 12, 34, role, "Pixel 7", 0L, mock = true))
        val client = baseClient(AuthInterceptor({ "t" }, {}))
        val url = server.url("/").toString()
        val vm = HomeViewModel(ShopRepository { kayaApi(url, client) }, MockSessionRepository(store, device = "Pixel 7"), EventsClient(client, baseUrl = { url }))
        until { vm.ui.value.data != null }
        return vm
    }

    @Test
    fun cameCallsTheCameRouteShowsKayasReplyAndReloads() = runBlocking {
        val vm = home()
        val order = vm.ui.value.data!!.awaited.first()
        assertEquals(9L, order.id)
        vm.goodsCame(order)
        until { vm.ui.value.data!!.awaited.size == 1 && vm.ui.value.goodsBusy.isEmpty() }
        assertEquals(listOf("/api/shops/12/goods/9/came"), posts.toList())
        assertEquals("Aata ki 10 bori stock mein jod di.", vm.ui.value.reply?.text)
        assertEquals(2, loads.get())
    }

    @Test
    fun removeWaitsForTheConfirmAndCancelSendsNothing() = runBlocking {
        val vm = home()
        val order = vm.ui.value.data!!.awaited.first()
        vm.askDrop(order)
        until { vm.ui.value.askDrop == order }
        vm.cancelDrop()
        until { vm.ui.value.askDrop == null }
        delay(200)
        assertTrue(posts.isEmpty())

        vm.askDrop(order)
        until { vm.ui.value.askDrop == order }
        vm.confirmDrop()
        until { vm.ui.value.data!!.awaited.size == 1 && vm.ui.value.goodsBusy.isEmpty() }
        assertNull(vm.ui.value.askDrop)
        assertEquals(listOf("/api/shops/12/goods/9/drop"), posts.toList())
    }

    @Test
    fun aHelperCanUseThemToo() = runBlocking {
        val vm = home(role = "helper")
        vm.goodsCame(vm.ui.value.data!!.awaited.first())
        until { posts.size == 1 && vm.ui.value.goodsBusy.isEmpty() }
        assertEquals("/api/shops/12/goods/9/came", posts.single())
    }

    @Test
    fun anOrderIsBusyWhileSendingAndTapsMeanwhileSendNothing() = runBlocking {
        val vm = home()
        val order = vm.ui.value.data!!.awaited.first()
        val latch = CountDownLatch(1)
        hold = latch
        vm.goodsCame(order)
        until { 9L in vm.ui.value.goodsBusy && posts.size == 1 }
        vm.goodsCame(order)
        vm.askDrop(order)
        vm.confirmDrop()
        delay(200)
        assertEquals(1, posts.size)
        latch.countDown()
        until { vm.ui.value.goodsBusy.isEmpty() && vm.ui.value.data!!.awaited.size == 1 }
        assertEquals(1, posts.size)
    }

    @Test
    fun anOrderNoLongerAwaitedSaysSoAndReloads() = runBlocking {
        goodsCode = 404
        goodsBody = """{"error":"no_order","message":"no goods awaited for that order in this shop"}"""
        val vm = home()
        val notice = async { vm.notices.first() }
        vm.goodsCame(vm.ui.value.data!!.awaited.first())
        assertEquals(HomeNotice.GoodsGone, withTimeout(5_000) { notice.await() })
        until { loads.get() == 2 && vm.ui.value.goodsBusy.isEmpty() }
    }

    @Test
    fun aServerErrorIsShownAndTheButtonsComeBack() = runBlocking {
        goodsCode = 500
        goodsBody = """{"error":"agent","message":"boom"}"""
        val vm = home()
        val notice = async { vm.notices.first() }
        vm.goodsCame(vm.ui.value.data!!.awaited.first())
        assertEquals(HomeNotice.Server, withTimeout(5_000) { notice.await() })
        until { vm.ui.value.goodsBusy.isEmpty() }
        assertEquals(2, vm.ui.value.data!!.awaited.size)
    }

    @Test
    fun aSuspendedShopShowsKayasLine() = runBlocking {
        goodsCode = 403
        goodsBody = """{"error":"suspended","message":"Kaya band hai, payment ke baad chalu hogi."}"""
        val vm = home()
        vm.goodsCame(vm.ui.value.data!!.awaited.first())
        until { vm.ui.value.reply != null && vm.ui.value.goodsBusy.isEmpty() }
        assertEquals("Kaya band hai, payment ke baad chalu hogi.", vm.ui.value.reply?.text)
    }
}
