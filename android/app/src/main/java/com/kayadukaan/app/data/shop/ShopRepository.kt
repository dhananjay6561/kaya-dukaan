package com.kayadukaan.app.data.shop

import com.kayadukaan.app.data.api.ApiError
import com.kayadukaan.app.data.api.KayaApi
import com.kayadukaan.app.data.api.LangRequest
import com.kayadukaan.app.data.api.Reply
import com.kayadukaan.app.data.api.NoPhoneCustomer
import com.kayadukaan.app.data.api.Outcome
import com.kayadukaan.app.data.api.PhoneRequest
import com.kayadukaan.app.data.api.SayRequest
import com.kayadukaan.app.data.api.SayResponse
import com.kayadukaan.app.data.api.ServerConfig
import com.kayadukaan.app.data.api.ShopState
import com.kayadukaan.app.data.api.TtsRequest
import com.kayadukaan.app.data.api.apiCall
import com.kayadukaan.app.data.api.apiCallNoContent
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.File

class ShopRepository(private val api: () -> KayaApi) {
    suspend fun state(shopId: Long): Outcome<ShopState> = apiCall { api().state(shopId) }

    suspend fun config(): Outcome<ServerConfig> = apiCall { api().config() }

    suspend fun say(shopId: Long, text: String, lang: String): Outcome<SayResponse> =
        apiCall { api().say(shopId, SayRequest(text = text, lang = lang)) }

    /** Sends a recorded voice note the way the dashboard does: an "audio" file and a "lang" field. */
    suspend fun voice(shopId: Long, file: File, mime: String, lang: String): Outcome<SayResponse> = apiCall {
        val part = MultipartBody.Part.createFormData("audio", file.name, file.asRequestBody(mime.toMediaType()))
        api().voice(shopId, part, lang.toRequestBody("text/plain".toMediaType()))
    }

    /**
     * Kaya's voice for [text], made on the server by the same ElevenLabs voice as her WhatsApp voice
     * notes. Null when the server has no voice for it (no key, or ElevenLabs slow or down).
     */
    suspend fun voiceOf(text: String): Outcome<ByteArray?> = when (val r = apiCall { api().tts(TtsRequest(text)) }) {
        is Outcome.Fail -> r
        // Retrofit has already read the whole answer, so taking its bytes needs no network.
        is Outcome.Ok -> r.value.body().use { body ->
            when {
                !r.value.isSuccessful -> Outcome.Fail(ApiError.from(r.value.code(), r.value.errorBody()?.string()))
                r.value.code() != 200 || body == null -> Outcome.Ok(null)
                else -> Outcome.Ok(body.bytes().takeIf { it.isNotEmpty() })
            }
        }
    }

    suspend fun setLang(shopId: Long, lang: String): Outcome<Unit> =
        apiCallNoContent { api().setLang(shopId, LangRequest(lang)) }

    /**
     * Saves one number, matched on the phone, for one khata; the answer is its last four digits. A
     * number another khata of the shop has fails with phone_saved, naming that khata.
     */
    suspend fun setCustomerPhone(shopId: Long, customerId: Long, phone: String): Outcome<String> =
        apiCall { api().setCustomerPhone(shopId, customerId, PhoneRequest(phone)).phone }

    /** The shop's khatas with no number: names and ids only. */
    suspend fun customersWithoutPhone(shopId: Long): Outcome<List<NoPhoneCustomer>> =
        apiCall { api().customersWithoutPhone(shopId).customers }

    /** Says the goods of an awaited order came (stock goes up) or are not coming (stock stays). */
    suspend fun goods(shopId: Long, orderId: Long, drop: Boolean): Outcome<Reply?> = apiCall {
        (if (drop) api().dropGoods(shopId, orderId) else api().goodsCame(shopId, orderId)).reply
    }
}
