package com.antigravity.mobile.data.service

import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import okio.Buffer

/**
 * OkHttp interceptor answering requests aimed at [DemoGateway.BASE_URL] locally in memory
 * while Demo Mode is active. Requests to any other host/port pass through untouched.
 */
class DemoModeInterceptor : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        if (!DemoGateway.isEnabled || !DemoGateway.isDemoUrl(request.url)) {
            return chain.proceed(request)
        }
        val bodyStr = request.body?.let { rb ->
            val buf = Buffer()
            runCatching { rb.writeTo(buf) }
            buf.readUtf8()
        }
        val result = DemoGateway.handle(request.method.uppercase(), request.url, bodyStr)
        return Response.Builder()
            .request(request)
            .protocol(Protocol.HTTP_1_1)
            .code(result.statusCode)
            .message(if (result.statusCode in 200..299) "OK" else "Error")
            .header("Content-Type", result.contentType)
            .body(result.body.toResponseBody(result.contentType.toMediaType()))
            .build()
    }
}
