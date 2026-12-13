package com.kayadukaan.app.util

import com.kayadukaan.app.data.api.Outcome
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Plays one piece of audio at a time. */
interface VoiceOut {
    /** Starts [audio]; [onEnd] runs once when it finishes, fails or loses the speaker. False if it could not start. */
    fun play(audio: ByteArray, onEnd: () -> Unit): Boolean

    fun stop()
}

object NoVoiceOut : VoiceOut {
    override fun play(audio: ByteArray, onEnd: () -> Unit) = false
    override fun stop() = Unit
}

/** The line being fetched or spoken, and the lines the server had no voice for. */
data class VoiceState(
    val loading: String? = null,
    val playing: String? = null,
    val none: Set<String> = emptySet(),
)

/**
 * Kaya's spoken replies, one at a time like the website: a new line stops the last one, and a line
 * whose audio arrives after another was asked for is dropped. A line with no voice loses its button
 * quietly; a failed fetch just stops, so the owner can tap again.
 */
class KayaVoice(
    private val scope: CoroutineScope,
    private val fetch: suspend (String) -> Outcome<ByteArray?>,
    private val out: VoiceOut,
) {
    private val _state = MutableStateFlow(VoiceState())
    val state: StateFlow<VoiceState> = _state.asStateFlow()

    private val kept = object : LinkedHashMap<String, ByteArray>(8, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, ByteArray>) = size > 8
    }
    private var job: Job? = null
    private var turn = 0

    fun play(text: String) {
        if (text.isBlank() || text in _state.value.none) return
        stop()
        val mine = turn
        _state.update { it.copy(loading = text) }
        job = scope.launch {
            val audio = kept[text] ?: when (val r = fetch(text)) {
                is Outcome.Fail -> null
                is Outcome.Ok -> r.value?.also { kept[text] = it } ?: run {
                    _state.update { it.copy(none = it.none + text) }
                    null
                }
            }
            if (mine != turn) return@launch
            _state.update { it.copy(loading = null, playing = if (audio != null) text else null) }
            if (audio != null && !out.play(audio) { if (mine == turn) _state.update { it.copy(playing = null) } }) {
                _state.update { it.copy(playing = null) }
            }
        }
    }

    /** Plays [text], or stops it when it is the line already loading or playing. */
    fun toggle(text: String) {
        val s = _state.value
        if (s.loading == text || s.playing == text) stop() else play(text)
    }

    fun stop() {
        turn++
        job?.cancel()
        job = null
        out.stop()
        _state.update { it.copy(loading = null, playing = null) }
    }
}
