package com.kayadukaan.app.data.shop

import com.kayadukaan.app.data.api.ApiError
import com.kayadukaan.app.data.api.AuthInterceptor
import com.kayadukaan.app.data.api.Outcome
import com.kayadukaan.app.data.api.baseClient
import com.kayadukaan.app.data.api.kayaApi
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okio.Buffer
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test

class ShopRepositoryVoiceTest {
    private val server = MockWebServer()
    private lateinit var repo: ShopRepository

    @Before
    fun setUp() {
        server.start()
        val api = kayaApi(server.url("/").toString(), baseClient(AuthInterceptor({ "t" }, {})))
        repo = ShopRepository { api }
    }

    @After
    fun tearDown() = server.shutdown()

    @Test
    fun theSpokenLineComesBackAsKayasVoiceWithTheSession() = runTest {
        val mp3 = byteArrayOf(0x49, 0x44, 0x33, 4, 0, 0)
        server.enqueue(MockResponse().setHeader("Content-Type", "audio/mpeg").setBody(Buffer().write(mp3)))
        val r = repo.voiceOf("Ramesh ke 200 likh diye")
        assertArrayEquals(mp3, (r as Outcome.Ok).value)
        val req = server.takeRequest()
        assertEquals("POST", req.method)
        assertEquals("/api/tts", req.path)
        assertEquals("""{"text":"Ramesh ke 200 likh diye"}""", req.body.readUtf8())
        assertEquals("Bearer t", req.getHeader("Authorization"))
    }

    @Test
    fun noVoiceOnTheServerIsNoAudio() = runTest {
        server.enqueue(MockResponse().setResponseCode(204))
        assertEquals(Outcome.Ok(null), repo.voiceOf("likh diya"))
    }

    @Test
    fun anErrorOrNoNetworkFails() = runTest {
        server.enqueue(MockResponse().setResponseCode(401).setHeader("Content-Type", "application/json").setBody("""{"error":"login"}"""))
        assertEquals(ApiError.LOGIN, (repo.voiceOf("likh diya") as Outcome.Fail).error.code)
        server.shutdown()
        assertEquals(true, (repo.voiceOf("likh diya") as Outcome.Fail).error.isNetwork)
    }
}
