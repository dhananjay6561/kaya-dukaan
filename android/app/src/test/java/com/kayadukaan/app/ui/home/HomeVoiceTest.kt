package com.kayadukaan.app.ui.home

import com.kayadukaan.app.data.api.AuthInterceptor
import com.kayadukaan.app.data.api.EventsClient
import com.kayadukaan.app.data.api.baseClient
import com.kayadukaan.app.data.api.kayaApi
import com.kayadukaan.app.data.session.FakeSessionStore
import com.kayadukaan.app.data.session.MockSessionRepository
import com.kayadukaan.app.data.session.Session
import com.kayadukaan.app.data.shop.ShopRepository
import com.kayadukaan.app.util.VoiceOut
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.withTimeout
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import okio.Buffer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.Collections
import java.util.concurrent.Executors

@OptIn(ExperimentalCoroutinesApi::class)
class HomeVoiceTest {
    private val server = MockWebServer()
    private val main = Executors.newSingleThreadExecutor().asCoroutineDispatcher()
    private val spoken: MutableList<String> = Collections.synchronizedList(mutableListOf())
    private var elevenlabs = true
    private var configs = 0

    private val out = object : VoiceOut {
        val played: MutableList<String> = Collections.synchronizedList(mutableListOf())
        override fun play(audio: ByteArray, onEnd: () -> Unit): Boolean {
            played += String(audio)
            return true
        }
        override fun stop() = Unit
    }

    private fun json(body: String) = MockResponse().setHeader("Content-Type", "application/json").setBody(body)

    @Before
    fun setUp() {
        Dispatchers.setMain(main)
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse = when (request.path) {
                "/api/config" -> {
                    configs++
                    json("""{"tts":"${if (elevenlabs) "elevenlabs" else "browser"}","keys":{"groq":true,"elevenlabs":$elevenlabs}}""")
                }
                "/api/shops/12/state" -> json("""{"shop":{"id":12}}""")
                "/api/shops/12/say" -> json("""{"reply":{"text":"✅ Ramesh: ₹200 udhaar","speak":"Ramesh ke 200 likh diye","lang":"hi"}}""")
                "/api/tts" -> {
                    spoken += request.body.readUtf8()
                    MockResponse().setHeader("Content-Type", "audio/mpeg").setBody(Buffer().writeUtf8("mp3"))
                }
                else -> MockResponse().setResponseCode(404)
            }
        }
        server.start()
    }

    @After
    fun tearDown() {
        server.shutdown()
        Dispatchers.resetMain()
        main.close()
    }

    private suspend fun until(what: () -> Boolean) = withTimeout(5_000) {
        while (!what()) delay(20)
    }

    private fun home(voiceOn: Boolean): HomeViewModel {
        val store = FakeSessionStore()
        runBlocking { store.save(Session("t", 12, 34, "owner", "Pixel 7", 0L, mock = true)) }
        val client = baseClient(AuthInterceptor({ "t" }, {}))
        val url = server.url("/").toString()
        return HomeViewModel(
            ShopRepository { kayaApi(url, client) },
            MockSessionRepository(store, device = "Pixel 7"),
            EventsClient(client, baseUrl = { url }),
            out,
            flowOf(voiceOn),
        )
    }

    @Test
    fun aReplyIsSpokenInKayasVoiceAtOnce() = runBlocking {
        val vm = home(voiceOn = true)
        until { vm.ui.value.kayaVoice && vm.ui.value.data != null }
        vm.send("Ramesh ne 200 udhaar liya")
        until { out.played.isNotEmpty() }
        assertEquals(listOf("""{"text":"Ramesh ke 200 likh diye"}"""), spoken)
        until { vm.voiceState.value.playing == "Ramesh ke 200 likh diye" }
    }

    @Test
    fun withTheVoiceTurnedOffOnlyTheButtonPlays() = runBlocking {
        val vm = home(voiceOn = false)
        until { vm.ui.value.kayaVoice && vm.ui.value.data != null }
        vm.send("Ramesh ne 200 udhaar liya")
        until { vm.ui.value.reply != null && !vm.ui.value.busy }
        delay(200)
        assertTrue(spoken.isEmpty())

        vm.toggleVoice(vm.ui.value.reply!!.speak)
        until { out.played.size == 1 }
        vm.toggleVoice("Ramesh ke 200 likh diye")
        until { vm.voiceState.value.playing == null }
    }

    @Test
    fun withoutElevenLabsThereIsNoVoiceAtAll() = runBlocking {
        elevenlabs = false
        val vm = home(voiceOn = true)
        until { configs == 1 && vm.ui.value.data != null }
        delay(100)
        assertFalse(vm.ui.value.kayaVoice)
        vm.send("Ramesh ne 200 udhaar liya")
        until { vm.ui.value.reply != null && !vm.ui.value.busy }
        vm.toggleVoice("Ramesh ke 200 likh diye")
        delay(200)
        assertTrue(spoken.isEmpty())
        assertNull(vm.voiceState.value.loading)
    }
}
