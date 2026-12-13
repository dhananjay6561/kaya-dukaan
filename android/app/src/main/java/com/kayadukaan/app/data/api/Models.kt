package com.kayadukaan.app.data.api

import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.jsonPrimitive

val KayaJson = Json {
    ignoreUnknownKeys = true
    coerceInputValues = true
    isLenient = true
    explicitNulls = false
    encodeDefaults = true
}

@Serializable
data class ApiErrorBody(
    val error: String = "",
    val message: String? = null,
    val name: String? = null,
    @SerialName("retry_after") val retryAfter: Long? = null,
    @SerialName("tries_left") val triesLeft: Int? = null,
)

@Serializable
data class PushTokenRequest(
    val token: String,
    val platform: String = "android",
    @SerialName("shop_id") val shopId: Long = 0,
)

@Serializable
data class OtpStartRequest(val phone: String, val lang: String)

/** Kaya sent a code to the number on WhatsApp. */
@Serializable
data class OtpStartResponse(
    val sent: Boolean = false,
    val phone: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("resend_after") val resendAfter: Long = 60,
)

@Serializable
data class OtpVerifyRequest(
    val phone: String,
    val code: String,
    val client: String = "app",
    val device: String? = null,
)

/** A right code: who signed in, and the session the app keeps. */
@Serializable
data class SignedIn(
    @SerialName("signed_in") val signedIn: Boolean = false,
    @SerialName("shop_id") val shopId: Long = 0,
    @SerialName("member_id") val memberId: Long = 0,
    val role: String = "",
    val new: Boolean = false,
    /** True only for an owner whose shop has no WhatsApp yet: sign-in then goes on to linking it. */
    @SerialName("link_whatsapp") val linkWhatsApp: Boolean = false,
    val session: String? = null,
)

/** The owner's link code, and the wa.me link that fills in the line carrying it. */
@Serializable
data class LinkCode(
    val code: String = "",
    val message: String = "",
    @SerialName("wa_link") val waLink: String = "",
    @SerialName("kaya_number") val kayaNumber: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
)

@Serializable
data class Me(
    @SerialName("shop_id") val shopId: Long,
    @SerialName("member_id") val memberId: Long = 0,
    val role: String = "",
    @SerialName("shop_name") val shopName: String = "",
    @SerialName("owner_name") val ownerName: String = "",
    val lang: String = "",
    val onboarded: Boolean = false,
    @SerialName("session_id") val sessionId: Long = 0,
    @SerialName("whatsapp_chatted") val whatsappChatted: Boolean = false,
    /** The last four digits of the owner's linked WhatsApp, "" for none (and for helpers). */
    @SerialName("whatsapp_linked") val whatsappLinked: String = "",
)

@Serializable
data class DeviceSession(
    @Serializable(with = IdAsString::class) val id: String,
    val client: String = "",
    val device: String = "",
    val role: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("last_seen") val lastSeen: String = "",
    val current: Boolean = false,
)

/** The server's ids are numbers; the app keeps them as text so the mock can use its own. */
object IdAsString : KSerializer<String> {
    override val descriptor = PrimitiveSerialDescriptor("IdAsString", PrimitiveKind.STRING)

    override fun deserialize(decoder: Decoder): String =
        (decoder as? JsonDecoder)?.decodeJsonElement()?.jsonPrimitive?.content ?: decoder.decodeString()

    override fun serialize(encoder: Encoder, value: String) = encoder.encodeString(value)
}

@Serializable
data class ServerConfig(
    val stt: String = "",
    val nlu: String = "",
    val tts: String = "",
    val keys: Keys = Keys(),
) {
    @Serializable
    data class Keys(val groq: Boolean = false, val elevenlabs: Boolean = false)
}

@Serializable
data class ShopState(
    val shop: Shop,
    val customers: List<Customer> = emptyList(),
    val entries: List<Entry> = emptyList(),
    val messages: List<Message> = emptyList(),
    val today: DaySummary = DaySummary(),
    val products: List<Product> = emptyList(),
    val awaited: List<AwaitedGoods> = emptyList(),
    val orders: List<Order> = emptyList(),
)

/** Only the part of a shop's billing the app shows: a suspended shop is switched off. */
@Serializable
data class Billing(val status: String = "")

/** One shop of the signed-in number, with the number's role there. */
@Serializable
data class MyShop(
    val id: Long,
    val name: String = "",
    val lang: String = "",
    val role: String = "",
    /** The shop this number's WhatsApp messages go to now. */
    @SerialName("whatsapp_active") val whatsappActive: Boolean = false,
    val billing: Billing = Billing(),
) {
    val owner: Boolean get() = role == "owner"
    val switchedOff: Boolean get() = billing.status == "suspended"
}

/** Every shop of the signed-in number, and how many more it may own. */
@Serializable
data class MyShops(
    val shops: List<MyShop> = emptyList(),
    val owned: Int = 0,
    @SerialName("max_owned") val maxOwned: Int = 5,
)

@Serializable
data class AddShopRequest(val name: String)

@Serializable
data class Shop(
    val id: Long,
    val name: String = "",
    val lang: String = "",
    val onboarded: Boolean = false,
    val paused: Boolean = false,
    @SerialName("is_demo") val isDemo: Boolean = false,
    @SerialName("owner_name") val ownerName: String = "",
)

@Serializable
data class Customer(
    val id: Long,
    val name: String,
    val aliases: List<String> = emptyList(),
    /** Only the last four digits, like "…0002"; empty when Kaya has no number for them. */
    val phone: String = "",
    val balance: Long = 0,
    @SerialName("last_payment") val lastPayment: String? = null,
    @SerialName("last_entry") val lastEntry: String? = null,
    val overdue: Boolean = false,
)

@Serializable
data class Writer(
    @SerialName("member_id") val memberId: Long = 0,
    val role: String = "",
    val name: String = "",
)

@Serializable
data class Entry(
    val id: Long,
    @SerialName("customer_id") val customerId: Long,
    @SerialName("customer_name") val customerName: String = "",
    val kind: String,
    val amount: Long,
    val items: String = "",
    val transcript: String = "",
    @SerialName("audio_id") val audioId: Long? = null,
    val source: String = "",
    @SerialName("created_at") val createdAt: String,
    @SerialName("undone_at") val undoneAt: String? = null,
    @SerialName("written_by") val writtenBy: Writer? = null,
) {
    val isCredit get() = kind == "credit"
}

@Serializable
data class Message(
    val id: Long,
    val role: String,
    val text: String = "",
    val speak: String = "",
    val lang: String = "",
    val source: String = "",
    val meta: JsonElement? = null,
    @SerialName("created_at") val createdAt: String,
    val member: Writer? = null,
) {
    val fromKaya get() = role == "kaya"
}

@Serializable
data class DaySummary(
    @SerialName("credit_given") val creditGiven: Long = 0,
    @SerialName("credit_count") val creditCount: Int = 0,
    @SerialName("payments_received") val paymentsReceived: Long = 0,
    @SerialName("payment_count") val paymentCount: Int = 0,
    val outstanding: Long = 0,
    @SerialName("customers_owing") val customersOwing: Int = 0,
    val overdue: List<Customer> = emptyList(),
)

/** A product and its stock, in its stock unit; the texts say it with packs, like "1 bori 48 kilo". */
@Serializable
data class Product(
    val id: Long,
    val name: String = "",
    val unit: String = "",
    val stock: Double = 0.0,
    @SerialName("reorder_level") val reorderLevel: Double = 0.0,
    @SerialName("reorder_qty") val reorderQty: Double = 0.0,
    @SerialName("distributor_name") val distributorName: String = "",
    @SerialName("stock_text") val stockText: String = "",
    @SerialName("reorder_text") val reorderText: String = "",
    @SerialName("reorder_qty_text") val reorderQtyText: String = "",
)

/** An order whose goods have not come yet. */
@Serializable
data class AwaitedGoods(
    val id: Long,
    val product: String = "",
    val distributor: String = "",
    val qty: Double = 0.0,
    val unit: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

/** A recent order to a distributor: status is confirmed, sent or cancelled (undone). */
@Serializable
data class Order(
    val id: Long,
    @SerialName("product_name") val product: String = "",
    @SerialName("distributor_name") val distributor: String = "",
    val qty: Double = 0.0,
    val unit: String = "",
    val status: String = "",
    val goods: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class GoodsResponse(val reply: Reply? = null)

@Serializable
data class SayRequest(
    val text: String,
    val lang: String,
    val source: String = "app",
)

@Serializable
data class SayResponse(
    val transcript: String = "",
    val engine: String = "",
    val reply: Reply? = null,
)

@Serializable
data class Reply(
    val text: String = "",
    val speak: String = "",
    val lang: String = "",
    val card: Card? = null,
    val options: List<String> = emptyList(),
    val saved: Boolean = false,
)

@Serializable
data class Card(val type: String, val data: JsonElement? = null)

@Serializable
data class LangRequest(val lang: String)

@Serializable
data class TtsRequest(val text: String)

/** One number for one khata: the only number the app ever sends. */
@Serializable
data class PhoneRequest(val phone: String)

/** A khata with no number, for the app to look up in the phone's contacts. */
@Serializable
data class NoPhoneCustomer(val id: Long, val name: String, val aliases: List<String> = emptyList())

@Serializable
data class NoPhoneList(val customers: List<NoPhoneCustomer> = emptyList())

@Serializable
data class PhoneResponse(val id: Long = 0, val phone: String = "")

@Serializable
data class ServerEvent(
    val type: String,
    @SerialName("shop_id") val shopId: Long? = null,
)
