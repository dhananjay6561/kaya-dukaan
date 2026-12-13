package com.kayadukaan.app.data.api

import okhttp3.MultipartBody
import okhttp3.RequestBody
import okhttp3.ResponseBody
import retrofit2.Response
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.Multipart
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Part
import retrofit2.http.Path
import retrofit2.http.Query

interface KayaApi {
    @POST("api/auth/otp/start")
    suspend fun otpStart(@Body body: OtpStartRequest): OtpStartResponse

    @POST("api/auth/otp/verify")
    suspend fun otpVerify(@Body body: OtpVerifyRequest): SignedIn

    // The account calls name the shop open on the phone; without one the server uses the shop the
    // phone signed in to.
    @POST("api/auth/whatsapp/link-code")
    suspend fun linkCode(@Query("shop") shop: Long? = null): LinkCode

    @DELETE("api/auth/whatsapp/link")
    suspend fun unlinkWhatsApp(@Query("shop") shop: Long? = null): Response<Unit>

    @GET("api/me")
    suspend fun me(@Query("shop") shop: Long? = null): Me

    @GET("api/auth/sessions")
    suspend fun sessions(@Query("shop") shop: Long? = null): List<DeviceSession>

    @DELETE("api/auth/sessions/{id}")
    suspend fun removeSession(@Path("id") id: String, @Query("shop") shop: Long? = null): Response<Unit>

    /** Every shop the signed-in number is in. */
    @GET("api/auth/shops")
    suspend fun myShops(): MyShops

    /** Makes a shop the signed-in number owns, named only; the rest comes from its other shop. */
    @POST("api/auth/shops")
    suspend fun addShop(@Body body: AddShopRequest): MyShop

    @POST("api/auth/logout")
    suspend fun logout(): Response<Unit>

    @GET("api/config")
    suspend fun config(): ServerConfig

    @GET("api/shops/{id}/state")
    suspend fun state(@Path("id") shopId: Long): ShopState

    @POST("api/shops/{id}/say")
    suspend fun say(@Path("id") shopId: Long, @Body body: SayRequest): SayResponse

    @Multipart
    @POST("api/shops/{id}/voice")
    suspend fun voice(
        @Path("id") shopId: Long,
        @Part audio: MultipartBody.Part,
        @Part("lang") lang: RequestBody,
    ): SayResponse

    /** Kaya's own voice for a reply's spoken line: MP3, or 204 when there is none. */
    @POST("api/tts")
    suspend fun tts(@Body body: TtsRequest): Response<ResponseBody>

    @POST("api/push/token")
    suspend fun registerPush(@Body body: PushTokenRequest): Response<Unit>

    @DELETE("api/push/token")
    suspend fun unregisterPush(): Response<Unit>

    @POST("api/shops/{id}/lang")
    suspend fun setLang(@Path("id") shopId: Long, @Body body: LangRequest): Response<Unit>

    @PUT("api/shops/{id}/customers/{customerId}/phone")
    suspend fun setCustomerPhone(
        @Path("id") shopId: Long,
        @Path("customerId") customerId: Long,
        @Body body: PhoneRequest,
    ): PhoneResponse

    @POST("api/shops/{id}/goods/{orderId}/came")
    suspend fun goodsCame(@Path("id") shopId: Long, @Path("orderId") orderId: Long): GoodsResponse

    @POST("api/shops/{id}/goods/{orderId}/drop")
    suspend fun dropGoods(@Path("id") shopId: Long, @Path("orderId") orderId: Long): GoodsResponse

    @GET("api/shops/{id}/customers/no-phone")
    suspend fun customersWithoutPhone(@Path("id") shopId: Long): NoPhoneList
}
