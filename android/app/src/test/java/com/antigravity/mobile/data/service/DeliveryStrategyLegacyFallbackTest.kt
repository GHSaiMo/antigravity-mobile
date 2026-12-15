package com.antigravity.mobile.data.service

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DeliveryStrategyLegacyFallbackTest {

    @Test
    fun detectsLegacyGatewayUnsupportedErrors() {
        assertTrue(ApiClient.isLegacyDeliveryStrategyUnsupportedError(400, """{"error":"cascadeId is required"}"""))
        assertTrue(ApiClient.isLegacyDeliveryStrategyUnsupportedError(400, """{"error":"invalid mode \"\" (expected merge or sequential)"}"""))
        assertTrue(ApiClient.isLegacyDeliveryStrategyUnsupportedError(404, "404 page not found"))
        assertTrue(ApiClient.isLegacyDeliveryStrategyUnsupportedError(405, "Method not allowed"))
        assertTrue(ApiClient.isLegacyDeliveryStrategyUnsupportedError(501, "Not implemented"))
    }

    @Test
    fun doesNotMisclassifyNonLegacyErrors() {
        assertFalse(ApiClient.isLegacyDeliveryStrategyUnsupportedError(500, "internal server error"))
        assertFalse(ApiClient.isLegacyDeliveryStrategyUnsupportedError(502, "bad gateway"))
        assertFalse(ApiClient.isLegacyDeliveryStrategyUnsupportedError(401, "unauthorized"))
        assertFalse(ApiClient.isLegacyDeliveryStrategyUnsupportedError(400, """{"error":"failed to write config.json"}"""))
    }
}
