package com.kayadukaan.app.util

import com.kayadukaan.app.data.api.ApiError
import com.kayadukaan.app.data.api.Outcome
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private class FakeOut(var starts: Boolean = true) : VoiceOut {
    val played = mutableListOf<String>()
    val ends = mutableListOf<() -> Unit>()
    var stops = 0

    override fun play(audio: ByteArray, onEnd: () -> Unit): Boolean {
        if (!starts) return false
        played += String(audio)
        ends += onEnd
        return true
    }

    override fun stop() {
        stops++
    }
}

@OptIn(ExperimentalCoroutinesApi::class)
class KayaVoiceTest {
    private val asked = mutableListOf<String>()
    private val out = FakeOut()

    private fun TestScope.voice(fetch: suspend (String) -> Outcome<ByteArray?> = { Outcome.Ok(it.toByteArray()) }) =
        KayaVoice(this, { asked += it; fetch(it) }, out)

    @Test
    fun loadsThenPlaysThenGoesQuiet() = runTest {
        val v = voice()
        v.play("likh diya")
        assertEquals("likh diya", v.state.value.loading)
        advanceUntilIdle()
        assertEquals(VoiceState(playing = "likh diya"), v.state.value)
        assertEquals(listOf("likh diya"), out.played)

        out.ends.single()()
        assertEquals(VoiceState(), v.state.value)
    }

    @Test
    fun tappingThePlayingLineStopsIt() = runTest {
        val v = voice()
        v.toggle("likh diya")
        advanceUntilIdle()
        v.toggle("likh diya")
        assertEquals(VoiceState(), v.state.value)
        assertTrue(out.stops > 0)
    }

    @Test
    fun tappingWhileLoadingStopsAndDropsTheAudio() = runTest {
        val gate = CompletableDeferred<Unit>()
        val v = voice { gate.await(); Outcome.Ok(it.toByteArray()) }
        v.toggle("likh diya")
        advanceUntilIdle()
        v.toggle("likh diya")
        gate.complete(Unit)
        advanceUntilIdle()
        assertEquals(VoiceState(), v.state.value)
        assertTrue(out.played.isEmpty())
    }

    @Test
    fun aNewLineReplacesTheOneStillLoading() = runTest {
        val first = CompletableDeferred<Unit>()
        val v = voice { if (it == "pehla") first.await(); Outcome.Ok(it.toByteArray()) }
        v.play("pehla")
        advanceUntilIdle()
        v.play("doosra")
        first.complete(Unit)
        advanceUntilIdle()
        assertEquals(listOf("doosra"), out.played)
        assertEquals("doosra", v.state.value.playing)
    }

    @Test
    fun anOldLinesEndDoesNotStopTheNewOne() = runTest {
        val v = voice()
        v.play("pehla")
        advanceUntilIdle()
        v.play("doosra")
        advanceUntilIdle()
        out.ends.first()()
        assertEquals("doosra", v.state.value.playing)
    }

    @Test
    fun aLineWithNoVoiceLosesItsButtonQuietly() = runTest {
        val v = voice { Outcome.Ok(null) }
        v.play("likh diya")
        advanceUntilIdle()
        assertEquals(setOf("likh diya"), v.state.value.none)
        assertNull(v.state.value.playing)

        v.play("likh diya")
        advanceUntilIdle()
        assertEquals(1, asked.size)
        assertTrue(out.played.isEmpty())
    }

    @Test
    fun aFailedFetchStopsAndCanBeTriedAgain() = runTest {
        val v = voice { Outcome.Fail(ApiError(0, ApiError.NETWORK)) }
        v.play("likh diya")
        advanceUntilIdle()
        assertEquals(VoiceState(), v.state.value)

        v.play("likh diya")
        advanceUntilIdle()
        assertEquals(2, asked.size)
    }

    @Test
    fun aReplayUsesTheAudioAlreadyFetched() = runTest {
        val v = voice()
        v.play("likh diya")
        advanceUntilIdle()
        v.stop()
        v.play("likh diya")
        advanceUntilIdle()
        assertEquals(1, asked.size)
        assertEquals(listOf("likh diya", "likh diya"), out.played)
    }

    @Test
    fun aPlayerThatCannotStartLeavesItQuiet() = runTest {
        out.starts = false
        val v = voice()
        v.play("likh diya")
        advanceUntilIdle()
        assertEquals(VoiceState(), v.state.value)
    }

    @Test
    fun aBlankLineIsNeverFetched() = runTest {
        val v = voice()
        v.play("  ")
        advanceUntilIdle()
        assertTrue(asked.isEmpty())
    }
}
