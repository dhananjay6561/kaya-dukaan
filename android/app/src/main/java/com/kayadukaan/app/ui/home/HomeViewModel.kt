package com.kayadukaan.app.ui.home

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kayadukaan.app.data.api.ApiError
import com.kayadukaan.app.data.api.AwaitedGoods
import com.kayadukaan.app.data.api.EventsClient
import com.kayadukaan.app.data.api.LiveEvent
import com.kayadukaan.app.data.api.Outcome
import com.kayadukaan.app.data.api.Reply
import com.kayadukaan.app.data.api.SayResponse
import com.kayadukaan.app.data.api.ShopState
import com.kayadukaan.app.data.session.SessionRepository
import com.kayadukaan.app.data.shop.ShopRepository
import com.kayadukaan.app.util.KayaVoice
import com.kayadukaan.app.util.Lang
import com.kayadukaan.app.util.NoVoiceOut
import com.kayadukaan.app.util.VoiceOut
import com.kayadukaan.app.util.VoiceState
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.File

enum class HomeNotice { LoadFailed, VoiceFailed, NoVoiceKey, Network, NotYourShop, Server, GoodsGone }

data class HomeUi(
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val data: ShopState? = null,
    val live: Boolean = false,
    val busy: Boolean = false,
    val pending: String? = null,
    val reply: Reply? = null,
    val serverVoice: Boolean = true,
    /** The server speaks with Kaya's ElevenLabs voice; without it replies stay text only. */
    val kayaVoice: Boolean = false,
    val flashEntryId: Long? = null,
    /** Signed in as the shop's owner, who alone fills numbers from the phone's contacts. */
    val owner: Boolean = false,
    /** Awaited orders whose "came" or "remove" is on its way to the server. */
    val goodsBusy: Set<Long> = emptySet(),
    /** The awaited order whose "remove" waits for the confirm dialog. */
    val askDrop: AwaitedGoods? = null,
) {
    /** Khatas with no number, which the nudge to allow contacts counts. */
    val missingNumbers: Int get() = data?.customers?.count { it.phone.isEmpty() } ?: 0
}

class HomeViewModel(
    private val shop: ShopRepository,
    private val sessions: SessionRepository,
    private val events: EventsClient,
    voiceOut: VoiceOut = NoVoiceOut,
    private val voiceOn: Flow<Boolean> = flowOf(true),
) : ViewModel() {
    private val _ui = MutableStateFlow(HomeUi())
    val ui: StateFlow<HomeUi> = _ui.asStateFlow()

    private val _notices = Channel<HomeNotice>(Channel.BUFFERED)
    val notices = _notices.receiveAsFlow()

    private var shopId = 0L
    private var reloadJob: Job? = null
    private var replyJob: Job? = null
    private var liveJob: Job? = null
    private var streams = 0

    private val voice = KayaVoice(viewModelScope, shop::voiceOf, voiceOut)
    val voiceState: StateFlow<VoiceState> = voice.state

    init {
        viewModelScope.launch {
            val s = sessions.session.first() ?: return@launch
            shopId = s.shopId
            _ui.update { it.copy(owner = s.role == "owner") }
            load()
        }
        // With WEB_LOGIN=open the shop routes answer without a session, so ask /api/me to learn
        // whether this one was signed out elsewhere; a 401 there signs the app out.
        viewModelScope.launch { sessions.me() }
        viewModelScope.launch {
            when (val c = shop.config()) {
                is Outcome.Ok -> _ui.update { it.copy(serverVoice = c.value.keys.groq, kayaVoice = c.value.keys.elevenlabs) }
                is Outcome.Fail -> Unit
            }
        }
    }

    /** Live updates run only while the screen is on, so a phone in a pocket keeps no stream open. */
    fun startLive() {
        if (liveJob?.isActive == true) return
        liveJob = viewModelScope.launch {
            if (shopId == 0L) shopId = sessions.session.first()?.shopId ?: return@launch
            listen()
        }
    }

    fun stopLive() {
        liveJob?.cancel()
        liveJob = null
        _ui.update { it.copy(live = false) }
    }

    private suspend fun listen() {
        events.events().collect { e ->
            when (e) {
                LiveEvent.Hello -> {
                    _ui.update { it.copy(live = true) }
                    if (streams++ > 0) scheduleReload()
                }
                is LiveEvent.ShopChanged -> if (e.shopId == shopId) scheduleReload()
                LiveEvent.Disconnected, LiveEvent.Refused -> _ui.update { it.copy(live = false) }
            }
        }
    }

    private fun scheduleReload() {
        reloadJob?.cancel()
        reloadJob = viewModelScope.launch {
            delay(120)
            load()
        }
    }

    fun refresh() {
        _ui.update { it.copy(refreshing = true) }
        viewModelScope.launch { load() }
    }

    private suspend fun load() {
        if (shopId == 0L) return
        when (val r = shop.state(shopId)) {
            is Outcome.Ok -> _ui.update { it.copy(loading = false, refreshing = false, data = r.value) }
            is Outcome.Fail -> {
                _ui.update { it.copy(loading = false, refreshing = false) }
                notice(r.error, HomeNotice.LoadFailed)
            }
        }
    }

    fun send(text: String) {
        val t = text.trim()
        if (t.isEmpty() || _ui.value.busy || shopId == 0L) return
        submit(t) { shop.say(shopId, t, Lang.current()) }
    }

    fun sendVoice(file: File, mime: String) {
        if (_ui.value.busy || shopId == 0L) return
        submit("…") {
            shop.voice(shopId, file, mime, Lang.current()).also { file.delete() }
        }
    }

    private fun submit(pending: String, call: suspend () -> Outcome<SayResponse>) {
        _ui.update { it.copy(busy = true, pending = pending) }
        viewModelScope.launch {
            when (val r = call()) {
                is Outcome.Ok -> {
                    showReply(r.value.reply)
                    speakUp(r.value.reply)
                    load()
                }
                is Outcome.Fail -> {
                    if (r.error.code == ApiError.KEY_NOT_SET) {
                        _ui.update { it.copy(serverVoice = false) }
                        _notices.send(HomeNotice.NoVoiceKey)
                    } else {
                        notice(r.error, if (r.error.code == "stt_failed") HomeNotice.VoiceFailed else HomeNotice.Server)
                    }
                }
            }
            _ui.update { it.copy(busy = false, pending = null) }
        }
    }

    private fun showReply(reply: Reply?) {
        val entryId = reply?.card?.takeIf { it.type == "entry" }?.let { entryIdOf(it) }
        _ui.update { it.copy(reply = reply, flashEntryId = entryId) }
        replyJob?.cancel()
        replyJob = viewModelScope.launch {
            delay(8_000)
            // Kaya finishes speaking before her words go away.
            voice.state.first { it.loading == null && it.playing == null }
            _ui.update { it.copy(reply = null, flashEntryId = null) }
        }
    }

    // Like the website, a reply to what the owner just said or typed is spoken at once.
    private suspend fun speakUp(reply: Reply?) {
        val line = reply?.speak.orEmpty()
        if (line.isNotBlank() && _ui.value.kayaVoice && voiceOn.first()) voice.play(line)
    }

    /** The speaker button on a reply: plays its line, or stops it while it plays. */
    fun toggleVoice(line: String) {
        if (_ui.value.kayaVoice) voice.toggle(line)
    }

    fun stopVoice() = voice.stop()

    override fun onCleared() = voice.stop()

    fun goodsCame(order: AwaitedGoods) = goods(order, drop = false)

    fun askDrop(order: AwaitedGoods) = _ui.update { it.copy(askDrop = order) }

    fun cancelDrop() = _ui.update { it.copy(askDrop = null) }

    fun confirmDrop() {
        val order = _ui.value.askDrop ?: return
        _ui.update { it.copy(askDrop = null) }
        goods(order, drop = true)
    }

    private fun goods(order: AwaitedGoods, drop: Boolean) {
        if (shopId == 0L || order.id in _ui.value.goodsBusy) return
        _ui.update { it.copy(goodsBusy = it.goodsBusy + order.id) }
        viewModelScope.launch {
            when (val r = shop.goods(shopId, order.id, drop)) {
                is Outcome.Ok -> {
                    r.value?.takeIf { it.text.isNotBlank() }?.let(::showReply)
                    load()
                }
                is Outcome.Fail -> when {
                    r.error.code == "no_order" -> {
                        _notices.send(HomeNotice.GoodsGone)
                        load()
                    }
                    r.error.code == "suspended" && !r.error.message.isNullOrBlank() -> showReply(Reply(text = r.error.message))
                    else -> notice(r.error, HomeNotice.Server)
                }
            }
            _ui.update { it.copy(goodsBusy = it.goodsBusy - order.id) }
        }
    }

    fun dismissReply() {
        replyJob?.cancel()
        voice.stop()
        _ui.update { it.copy(reply = null) }
    }

    private suspend fun notice(e: ApiError, fallback: HomeNotice) {
        _notices.send(
            when {
                e.isNetwork -> HomeNotice.Network
                e.code == ApiError.NOT_YOUR_SHOP -> HomeNotice.NotYourShop
                else -> fallback
            },
        )
    }
}
