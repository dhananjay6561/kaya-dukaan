package com.kayadukaan.app.data.session

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map

/** Plain app settings: none of these are secret. */
class SettingsStore(private val store: DataStore<Preferences>, private val defaultServer: String) {
    private val langChosen = booleanPreferencesKey("lang_chosen")
    private val introSeen = booleanPreferencesKey("intro_seen")
    private val server = stringPreferencesKey("server_url")
    private val contactsShown = booleanPreferencesKey("contacts_explained")
    private val notifyAsked = booleanPreferencesKey("notify_asked")
    private val contactsAskedKey = booleanPreferencesKey("contacts_asked")
    private val voiceKey = booleanPreferencesKey("kaya_voice")

    val languageChosen: Flow<Boolean> = store.data.map { it[langChosen] ?: false }
    val introPlayed: Flow<Boolean> = store.data.map { it[introSeen] ?: false }
    val serverUrl: Flow<String> = store.data.map { it[server] ?: defaultServer }
    val notificationsAsked: Flow<Boolean> = store.data.map { it[notifyAsked] ?: false }

    /** Whether the owner has seen, once after signing in, why Kaya asks for contacts. */
    val contactsExplained: Flow<Boolean> = store.data.map { it[contactsShown] ?: false }

    /** Whether Android's contacts popup was shown at least once, so a later "no" means it is blocked. */
    val contactsAsked: Flow<Boolean> = store.data.map { it[contactsAskedKey] ?: false }

    /** Whether Kaya speaks her replies by herself; on until the owner turns it off. */
    val kayaVoice: Flow<Boolean> = store.data.map { it[voiceKey] ?: true }

    suspend fun setKayaVoice(on: Boolean) = store.edit { it[voiceKey] = on }
    suspend fun setLanguageChosen() = store.edit { it[langChosen] = true }
    suspend fun setIntroPlayed() = store.edit { it[introSeen] = true }
    suspend fun setServerUrl(url: String) = store.edit { it[server] = url }
    suspend fun setContactsExplained() = store.edit { it[contactsShown] = true }
    suspend fun setContactsAsked() = store.edit { it[contactsAskedKey] = true }
    suspend fun setNotificationsAsked() = store.edit { it[notifyAsked] = true }
}
