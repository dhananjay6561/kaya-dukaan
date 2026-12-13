package com.kayadukaan.app

import android.content.Context
import android.os.Build
import androidx.datastore.preferences.preferencesDataStore
import com.kayadukaan.app.data.api.AuthInterceptor
import com.kayadukaan.app.data.api.EventsClient
import com.kayadukaan.app.data.api.KayaApi
import com.kayadukaan.app.data.api.Outcome
import com.kayadukaan.app.data.api.baseClient
import com.kayadukaan.app.data.api.kayaApi
import com.kayadukaan.app.data.auth.AuthRepository
import com.kayadukaan.app.data.auth.HttpAuthRepository
import com.kayadukaan.app.data.contacts.ContactsAccess
import com.kayadukaan.app.data.contacts.ContactsSource
import com.kayadukaan.app.data.contacts.DeviceContacts
import com.kayadukaan.app.data.contacts.NumberFill
import com.kayadukaan.app.data.contacts.Saved
import com.kayadukaan.app.data.session.DataStoreSessionStore
import com.kayadukaan.app.data.session.HttpSessionRepository
import com.kayadukaan.app.data.session.KeystoreCipher
import com.kayadukaan.app.data.session.MockSessionRepository
import com.kayadukaan.app.data.session.Session
import com.kayadukaan.app.data.session.SessionRepository
import com.kayadukaan.app.data.session.SettingsStore
import com.kayadukaan.app.data.shop.ShopRepository
import com.kayadukaan.app.push.NumberNotifications
import com.kayadukaan.app.push.PushRegistrar
import com.kayadukaan.app.push.PushTarget
import com.kayadukaan.app.push.fcmToken
import com.kayadukaan.app.push.pushAvailable
import com.kayadukaan.app.util.MediaVoiceOut
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

private val Context.sessionData by preferencesDataStore("session")
private val Context.settingsData by preferencesDataStore("settings")

/** Builds the app's pieces once; screens get what they need from here. */
class AppContainer(context: Context) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    val device: String = listOf(Build.MANUFACTURER, Build.MODEL)
        .filter { !it.isNullOrBlank() }
        .joinToString(" ")
        .ifEmpty { "Android" }

    val settings = SettingsStore(context.applicationContext.settingsData, BuildConfig.SERVER_URL)
    private val sessionStore = DataStoreSessionStore(context.applicationContext.sessionData, KeystoreCipher())

    @Volatile
    var serverUrl: String = BuildConfig.SERVER_URL
        private set

    @Volatile
    private var token: String? = null

    private val _loggedOut = MutableSharedFlow<Unit>(extraBufferCapacity = 1)

    /** Fires when the server answers 401 to a call made with the current session. */
    val loggedOut: SharedFlow<Unit> = _loggedOut

    private val http = baseClient(
        AuthInterceptor(token = { token }, onLoggedOut = { sent -> if (sent == token) _loggedOut.tryEmit(Unit) }),
    )

    private var cached: Pair<String, KayaApi>? = null

    fun api(): KayaApi = synchronized(this) {
        val url = serverUrl
        cached?.takeIf { it.first == url }?.second ?: kayaApi(url, http).also { cached = url to it }
    }

    val auth: AuthRepository = HttpAuthRepository(::api, device)

    /** True in a build made with google-services.json; without it the app never asks to notify. */
    val pushOn: Boolean = pushAvailable(context.applicationContext)

    val push = PushRegistrar(::api, sessionStore.session) { fcmToken(context.applicationContext) }

    val sessions: SessionRepository = if (BuildConfig.SESSIONS_API) {
        HttpSessionRepository(::api, sessionStore, device, beforeLogout = { push.unregister() })
    } else {
        MockSessionRepository(sessionStore, device)
    }

    val shop = ShopRepository(::api)

    val voiceOut = MediaVoiceOut(context.applicationContext)

    val contacts: ContactsSource = DeviceContacts(context.applicationContext.contentResolver)

    private val appContext = context.applicationContext

    /** Fills khatas' numbers from the phone's contacts, only while the owner allows it. */
    val numbers = NumberFill(shop, contacts) { ContactsAccess.granted(appContext) }

    /** Set when a number notification was tapped before the app was ready to open the list. */
    @Volatile
    var numbersAsked: Boolean = false

    /**
     * A silent push said a khata of [shopId] has no number. Only the owner's phone signed in to
     * that very shop looks it up: one fitting contact is saved with nothing shown, several make a
     * notification to choose from, none does nothing.
     */
    suspend fun onNeedPhone(shopId: Long, customerId: Long) {
        if (!ownerOf(shopId)) return
        val choice = numbers.one(shopId, customerId) ?: return
        NumberNotifications.show(appContext, shopId, choice)
    }

    /** The owner tapped one contact's number in a notification. */
    suspend fun chooseNumber(shopId: Long, customerId: Long, phone: String): Saved? {
        if (!ownerOf(shopId)) return null
        return numbers.save(shopId, customerId, phone)
    }

    /** True when this phone's number owns [shopId], open here or not: an owner hears all their shops. */
    private suspend fun ownerOf(shopId: Long): Boolean {
        ready()
        val s = sessionStore.session.first() ?: return false
        if (s.mock) return false
        if (s.shopId == shopId) return s.role == "owner"
        val list = sessions.shops() as? Outcome.Ok ?: return false
        return list.value.shops.any { it.id == shopId && it.owner }
    }

    val events = EventsClient(http, baseUrl = { serverUrl })

    private val _openScreen = MutableStateFlow<String?>(null)

    /** The screen a tapped notification asked for, until the app has opened it. */
    val openScreen: StateFlow<String?> = _openScreen

    @Volatile
    private var shopAsked: Long? = null

    fun openFromNotification(screen: String?, shop: String? = null) {
        PushTarget.shop(shop)?.let { shopAsked = it }
        PushTarget.screen(screen)?.let { _openScreen.value = it }
    }

    /**
     * Opens the shop a tapped notification is about, when it is another of the number's shops;
     * true when the open shop changed.
     */
    suspend fun openAskedShop(): Boolean {
        val want = shopAsked ?: return false
        shopAsked = null
        val s = sessions.session.first() ?: return false
        if (s.shopId == want) return false
        val list = sessions.shops() as? Outcome.Ok ?: return false
        val shop = list.value.shops.firstOrNull { it.id == want } ?: return false
        sessions.open(shop)
        return true
    }

    fun screenOpened() {
        _openScreen.value = null
    }

    fun onNewPushToken(token: String) {
        scope.launch { push.register(token) }
    }

    init {
        // The token is set before registering, so the registration carries this very session.
        scope.launch {
            sessionStore.session.collect {
                token = it.bearer()
                if (token != null) launch { push.register() }
            }
        }
        if (BuildConfig.DEBUG) scope.launch { settings.serverUrl.collect { serverUrl = it } }
    }

    /** Waits until the saved server and session are loaded, so the first call uses them. */
    suspend fun ready() {
        if (BuildConfig.DEBUG) serverUrl = settings.serverUrl.first()
        token = sessionStore.session.first().bearer()
    }

    // A mock session's token is made up on the phone; a real server would only answer it with 401.
    private fun Session?.bearer(): String? = this?.takeUnless { it.mock }?.token
}
