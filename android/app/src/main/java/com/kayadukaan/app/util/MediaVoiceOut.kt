package com.kayadukaan.app.util

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaDataSource
import android.media.MediaPlayer

/** Plays Kaya's voice with the phone's own MediaPlayer, holding audio focus only while she speaks. */
class MediaVoiceOut(context: Context) : VoiceOut {
    private val audio = context.applicationContext.getSystemService(AudioManager::class.java)
    private val attributes = AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_MEDIA)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
        .build()
    private var player: MediaPlayer? = null
    private var focus: AudioFocusRequest? = null
    private var ended: (() -> Unit)? = null

    override fun play(audio: ByteArray, onEnd: () -> Unit): Boolean {
        stop()
        val request = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
            .setAudioAttributes(attributes)
            .setOnAudioFocusChangeListener { if (it < 0) finish() }
            .build()
        if (this.audio?.requestAudioFocus(request) != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) return false
        focus = request
        ended = onEnd
        return try {
            player = MediaPlayer().apply {
                setAudioAttributes(attributes)
                setDataSource(Bytes(audio))
                setOnPreparedListener { it.start() }
                setOnCompletionListener { finish() }
                setOnErrorListener { _, _, _ ->
                    finish()
                    true
                }
                prepareAsync()
            }
            true
        } catch (_: Exception) {
            ended = null
            stop()
            false
        }
    }

    override fun stop() {
        ended = null
        player?.release()
        player = null
        focus?.let { audio?.abandonAudioFocusRequest(it) }
        focus = null
    }

    private fun finish() {
        val done = ended
        stop()
        done?.invoke()
    }

    private class Bytes(private val data: ByteArray) : MediaDataSource() {
        override fun readAt(position: Long, buffer: ByteArray, offset: Int, size: Int): Int {
            if (position >= data.size) return -1
            val n = minOf(size.toLong(), data.size - position).toInt()
            System.arraycopy(data, position.toInt(), buffer, offset, n)
            return n
        }

        override fun getSize() = data.size.toLong()

        override fun close() = Unit
    }
}
