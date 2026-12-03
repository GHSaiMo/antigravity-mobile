package com.antigravity.mobile.ui.viewmodel

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.InternalCoroutinesApi
import kotlinx.coroutines.MainCoroutineDispatcher
import kotlinx.coroutines.Runnable
import kotlinx.coroutines.internal.MainDispatcherFactory
import kotlin.coroutines.CoroutineContext

/**
 * JVM unit-test MainDispatcherFactory so ViewModel constructors using `viewModelScope`
 * (`Dispatchers.Main.immediate`) can run deterministically on the JVM without Robolectric.
 */
@OptIn(InternalCoroutinesApi::class)
class TestMainDispatcherFactory : MainDispatcherFactory {
    override val loadPriority: Int = Int.MAX_VALUE

    override fun createDispatcher(allFactories: List<MainDispatcherFactory>): MainCoroutineDispatcher {
        return ImmediateUnconfinedMainDispatcher
    }

    private object ImmediateUnconfinedMainDispatcher : MainCoroutineDispatcher() {
        private val delegate: CoroutineDispatcher = Dispatchers.Unconfined
        override val immediate: MainCoroutineDispatcher get() = this
        override fun isDispatchNeeded(context: CoroutineContext): Boolean = false
        override fun dispatch(context: CoroutineContext, block: Runnable) {
            delegate.dispatch(context, block)
        }
    }
}
