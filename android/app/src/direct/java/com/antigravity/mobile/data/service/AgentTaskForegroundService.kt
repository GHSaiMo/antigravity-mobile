package com.antigravity.mobile.data.service

import android.app.Notification
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.antigravity.mobile.R
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/**
 * Data-sync Foreground Service that keeps active Agent task status synchronization alive
 * while the app is in the background or screen is locked, preventing OEM/Android process
 * freezing from leaving the "running" notification stuck after a task finishes.
 *
 * Binds directly to the active task's notification ID (zero duplicate notifications) and
 * immediately detaches + stops itself as soon as all active tasks reach a terminal state.
 */
class AgentTaskForegroundService : Service() {

    private val serviceScope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private val mainHandler = Handler(Looper.getMainLooper())
    private val watcherLock = Any()
    @Volatile
    private var watcherJob: Job? = null

    @Volatile
    private var isInForeground: Boolean = false

    @Volatile
    private var isStopping: Boolean = false

    @Volatile
    private var isTimedOut: Boolean = false

    @Volatile
    private var foregroundStartedElapsedMs: Long = 0L

    @Volatile
    private var lastStartId: Int = -1

    override fun onCreate() {
        super.onCreate()
        isStopping = false
        isTimedOut = false
        foregroundStartedElapsedMs = 0L
        instance = this
        NotificationChannelManager.createNotificationChannels(applicationContext)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        lastStartId = startId
        val action = intent?.action ?: ACTION_START_OR_UPDATE
        if (action == ACTION_STOP) {
            stopForegroundAndSelf(removeNotification = false, expectedStartId = startId)
            return START_NOT_STICKY
        }

        // If the OS already invoked onTimeout() on this service instance, stop immediately
        // without re-calling startForeground(..., DATA_SYNC), which would violate Android 15+'s
        // post-timeout shutdown requirement and throw ForegroundServiceDidNotStopInTimeException.
        if (isTimedOut || isProcessTimedOut()) {
            Log.w(TAG, "Ignoring start command after dataSync timeout; stopping unconditionally")
            stopForegroundAndSelf(removeNotification = false, expectedStartId = null)
            LiveActivityNotificationManager.sharedInstanceOrNull()?.onForegroundServiceYielded()
            return START_NOT_STICKY
        }

        // If our proactive 24h budget/cooldown cap tripped while the startForegroundService()
        // intent was in flight, satisfy Android's startForeground() contract transiently if needed
        // and detach/stop immediately, handing monitoring off to the in-process fallback watcher.
        if (!DataSyncForegroundBudget.canStartForeground(applicationContext)) {
            Log.w(TAG, "dataSync FGS budget/cooldown active on start; yielding to fallback watcher")
            val transientNotification = buildTransientNotification()
            val promoted = promoteToForegroundInternal(
                cascadeId = null,
                notifId = TRANSIENT_NOTIF_ID,
                notification = transientNotification,
                allowWhenBudgetBlocked = true
            )
            stopForegroundAndSelf(removeNotification = promoted, expectedStartId = null)
            LiveActivityNotificationManager.sharedInstanceOrNull()?.onForegroundServiceYielded()
            return START_NOT_STICKY
        }

        isStopping = false

        val manager = LiveActivityNotificationManager.getOrCreate(applicationContext)
        val requestedCascadeId = intent?.getStringExtra(EXTRA_CASCADE_ID)
        val binding = manager.resolveForegroundBinding(preferredCascadeId = requestedCascadeId)

        if (binding == null) {
            // Fast-task race condition: task already completed between startForegroundService()
            // and onStartCommand(). Always satisfy Android's startForeground() contract before
            // stopping to prevent ForegroundServiceDidNotStartInTimeException.
            val transientNotification = buildTransientNotification()
            val promoted = promoteToForegroundInternal(
                cascadeId = null,
                notifId = TRANSIENT_NOTIF_ID,
                notification = transientNotification,
                allowWhenBudgetBlocked = true
            )
            stopForegroundAndSelf(removeNotification = promoted, expectedStartId = startId)
            return START_NOT_STICKY
        }

        val promoted = promoteToForegroundInternal(
            cascadeId = binding.cascadeId,
            notifId = binding.notifId,
            notification = binding.notification
        )
        if (!promoted) {
            stopSelfResult(startId)
            LiveActivityNotificationManager.sharedInstanceOrNull()?.onForegroundServiceYielded()
            return START_NOT_STICKY
        }

        ensureWatcherRunning(manager)
        return START_NOT_STICKY
    }

    private fun promoteToForegroundInternal(
        cascadeId: String?,
        notifId: Int,
        notification: Notification,
        allowWhenBudgetBlocked: Boolean = false
    ): Boolean {
        synchronized(watcherLock) {
            if (isTimedOut || isProcessTimedOut()) return false
            if (!allowWhenBudgetBlocked && (isStopping || !DataSyncForegroundBudget.canStartForeground(applicationContext))) {
                return false
            }
        }
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                ServiceCompat.startForeground(
                    this,
                    notifId,
                    notification,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
                )
            } else {
                startForeground(notifId, notification)
            }
            synchronized(watcherLock) {
                if (!isInForeground) {
                    foregroundStartedElapsedMs = SystemClock.elapsedRealtime()
                }
                isInForeground = true
                foregroundNotifId = notifId
                foregroundCascadeId = cascadeId
            }
            true
        } catch (e: Exception) {
            Log.w(TAG, "Failed to promote AgentTaskForegroundService to foreground: ${e.message}")
            false
        }
    }

    private fun flushActiveForegroundDurationLocked(cooldownMs: Long = 0L, isSystemTimeout: Boolean = false) {
        val started = foregroundStartedElapsedMs
        foregroundStartedElapsedMs = 0L
        val elapsedMs = if (started > 0L) {
            (SystemClock.elapsedRealtime() - started).coerceAtLeast(0L)
        } else {
            0L
        }
        if (isSystemTimeout) {
            DataSyncForegroundBudget.recordSystemTimeout(
                context = applicationContext,
                activeSessionDurationMs = elapsedMs
            )
        } else if (elapsedMs > 0L || cooldownMs > 0L) {
            DataSyncForegroundBudget.recordForegroundSession(
                context = applicationContext,
                durationMs = elapsedMs,
                cooldownMs = cooldownMs
            )
        }
    }

    private fun ensureWatcherRunning(manager: LiveActivityNotificationManager) {
        synchronized(watcherLock) {
            if (!isInForeground || isStopping || isTimedOut || watcherJob?.isActive == true) return
            val sessionStartElapsedMs = if (foregroundStartedElapsedMs > 0L) {
                foregroundStartedElapsedMs
            } else {
                SystemClock.elapsedRealtime().also { foregroundStartedElapsedMs = it }
            }
            watcherJob = serviceScope.launch {
                val selfJob = coroutineContext[Job]
                // Brief initial delay so a freshly posted command can reach the gateway first.
                delay(INITIAL_POLL_DELAY_MS)
                while (isActive) {
                    val stopId = lastStartId
                    if (!manager.hasActiveActivities()) {
                        stopForegroundAndSelf(
                            removeNotification = false,
                            expectedStartId = stopId,
                            exitingWatcher = selfJob
                        )
                        break
                    }
                    val sessionElapsedMs = (SystemClock.elapsedRealtime() - sessionStartElapsedMs).coerceAtLeast(0L)
                    if (!DataSyncForegroundBudget.canContinueForeground(applicationContext, sessionElapsedMs)) {
                        Log.w(TAG, "Background task watcher reached dataSync budget/session safety cap (${sessionElapsedMs}ms); yielding to fallback watcher")
                        stopForegroundAndSelf(
                            removeNotification = false,
                            expectedStartId = null,
                            exitingWatcher = selfJob,
                            awaitIfOffMain = true,
                            cooldownMs = DataSyncForegroundBudget.SINGLE_SESSION_COOLDOWN_MS
                        )
                        manager.onForegroundServiceYielded()
                        break
                    }
                    try {
                        manager.pollActiveActivitiesOnce()
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (e: Exception) {
                        Log.w(TAG, "Background task status poll error: ${e.message}")
                    }
                    val afterPollStopId = lastStartId
                    if (!manager.hasActiveActivities()) {
                        stopForegroundAndSelf(
                            removeNotification = false,
                            expectedStartId = afterPollStopId,
                            exitingWatcher = selfJob
                        )
                        break
                    }
                    delay(POLL_INTERVAL_MS)
                }
            }
        }
    }

    internal fun rebindForegroundInternal(
        cascadeId: String,
        notifId: Int,
        notification: Notification
    ): Boolean {
        if (isStopping || isTimedOut || isProcessTimedOut()) return false
        val promoted = promoteToForegroundInternal(cascadeId, notifId, notification)
        if (promoted) {
            LiveActivityNotificationManager.sharedInstanceOrNull()?.let { ensureWatcherRunning(it) }
        }
        return promoted
    }

    internal fun stopForegroundAndSelf(
        removeNotification: Boolean,
        expectedStartId: Int? = null,
        exitingWatcher: Job? = null,
        awaitIfOffMain: Boolean = false,
        cooldownMs: Long = 0L,
        isSystemTimeout: Boolean = false
    ) {
        val latch = if (awaitIfOffMain && Looper.myLooper() != Looper.getMainLooper()) {
            java.util.concurrent.CountDownLatch(1)
        } else {
            null
        }
        val stopBlock: () -> Unit = {
            try {
                if (expectedStartId == null || expectedStartId < 0 || expectedStartId == lastStartId) {
                    val wasInForeground: Boolean
                    val jobToCancel: Job?
                    synchronized(watcherLock) {
                        isStopping = true
                        if (isSystemTimeout) {
                            isTimedOut = true
                        }
                        wasInForeground = isInForeground
                        isInForeground = false
                        jobToCancel = watcherJob
                        watcherJob = null
                        foregroundNotifId = 0
                        foregroundCascadeId = null
                        flushActiveForegroundDurationLocked(
                            cooldownMs = cooldownMs,
                            isSystemTimeout = isSystemTimeout
                        )
                    }
                    jobToCancel?.cancel()
                    if (wasInForeground) {
                        try {
                            val flags = if (removeNotification) {
                                ServiceCompat.STOP_FOREGROUND_REMOVE
                            } else {
                                ServiceCompat.STOP_FOREGROUND_DETACH
                            }
                            ServiceCompat.stopForeground(this, flags)
                        } catch (e: Exception) {
                            Log.w(TAG, "stopForeground failed: ${e.message}")
                        }
                    }
                    try {
                        if (expectedStartId != null && expectedStartId >= 0) {
                            stopSelfResult(expectedStartId)
                        } else {
                            stopSelf()
                        }
                    } catch (_: Exception) {}
                } else {
                    val needsWatcher = synchronized(watcherLock) {
                        if (!isInForeground || isStopping || isTimedOut) {
                            false
                        } else if (watcherJob == null || watcherJob === exitingWatcher || watcherJob?.isActive != true) {
                            // A newer onStartCommand arrived while the previous watcher was exiting;
                            // replace the exiting job reference and re-ensure a live watcher is active.
                            if (watcherJob === exitingWatcher) {
                                watcherJob = null
                            }
                            true
                        } else {
                            false
                        }
                    }
                    if (needsWatcher) {
                        LiveActivityNotificationManager.sharedInstanceOrNull()?.let { ensureWatcherRunning(it) }
                    }
                }
            } finally {
                latch?.countDown()
            }
        }
        if (Looper.myLooper() == Looper.getMainLooper()) {
            stopBlock()
        } else {
            val posted = mainHandler.post(stopBlock)
            if (posted && latch != null) {
                runCatching { latch.await(250L, java.util.concurrent.TimeUnit.MILLISECONDS) }
            }
        }
    }

    private fun buildTransientNotification(): Notification {
        return NotificationCompat.Builder(applicationContext, NotificationChannelManager.liveActivityChannelId())
            .setContentTitle("正在同步任务状态".loc)
            .setContentText("正在检查任务执行结果...".loc)
            .setSubText("Antigravity Agent")
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .setOnlyAlertOnce(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }

    override fun onTimeout(startId: Int) {
        onTimeout(startId, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        // Android 15+ (API 35+) enforces a 6h/24h cumulative runtime limit on dataSync foreground
        // services and throws RemoteServiceException if the service fails to stop promptly or is
        // immediately re-promoted. Trip both process-wide and persisted circuit breakers BEFORE
        // stopping so concurrent IO poll callbacks cannot race to restart the FGS.
        Log.w(
            TAG,
            "Foreground service reached system time limit (startId=$startId, fgsType=$fgsType); arming cooldown, detaching, and stopping"
        )
        synchronized(watcherLock) {
            isTimedOut = true
            isStopping = true
        }
        processTimeoutUntilElapsedMs =
            SystemClock.elapsedRealtime() + DataSyncForegroundBudget.SYSTEM_TIMEOUT_COOLDOWN_MS
        stopForegroundAndSelf(
            removeNotification = false,
            expectedStartId = null,
            isSystemTimeout = true
        )
        LiveActivityNotificationManager.sharedInstanceOrNull()?.onForegroundServiceYielded()
    }

    override fun onDestroy() {
        val jobToCancel: Job?
        synchronized(watcherLock) {
            isStopping = true
            isInForeground = false
            jobToCancel = watcherJob
            watcherJob = null
            foregroundNotifId = 0
            foregroundCascadeId = null
            flushActiveForegroundDurationLocked()
        }
        jobToCancel?.cancel()
        serviceScope.cancel()
        if (instance === this) {
            instance = null
        }
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    companion object {
        private const val TAG = "AgentTaskFGS"
        const val ACTION_START_OR_UPDATE = "com.antigravity.mobile.action.START_OR_UPDATE_TASK_SYNC"
        const val ACTION_STOP = "com.antigravity.mobile.action.STOP_TASK_SYNC"
        const val EXTRA_CASCADE_ID = "extra_cascade_id"

        private const val TRANSIENT_NOTIF_ID = 1099
        private const val INITIAL_POLL_DELAY_MS = 2_000L
        private const val POLL_INTERVAL_MS = 3_000L

        @Volatile
        private var instance: AgentTaskForegroundService? = null

        @Volatile
        private var foregroundNotifId: Int = 0

        @Volatile
        private var foregroundCascadeId: String? = null

        @Volatile
        private var processTimeoutUntilElapsedMs: Long = 0L

        private fun isProcessTimedOut(): Boolean {
            val until = processTimeoutUntilElapsedMs
            return until > 0L && SystemClock.elapsedRealtime() < until
        }

        fun init(context: Context) {
            DataSyncForegroundBudget.init(context)
        }

        val isRunning: Boolean
            get() = instance?.let { it.isInForeground && !it.isStopping && !it.isTimedOut } == true

        fun isForegroundFor(notifId: Int): Boolean {
            return isRunning && foregroundNotifId == notifId
        }

        /**
         * Ensures the foreground service is running and watching active tasks.
         * Returns true if the service is active or successfully requested to start, or false when
         * the dataSync 24h budget/cooldown circuit breaker is active (caller falls back cleanly to
         * the in-process fallback watcher).
         */
        fun startOrEnsure(
            context: Context,
            cascadeId: String,
            notifId: Int,
            notification: Notification
        ): Boolean {
            val appContext = context.applicationContext
            if (isProcessTimedOut() || !DataSyncForegroundBudget.canStartForeground(appContext)) {
                return false
            }

            val runningService = instance
            if (runningService != null) {
                if (runningService.isStopping || runningService.isTimedOut) {
                    // Never race to call startForegroundService() while an existing instance is
                    // stopping or tearing down after onTimeout(); let the fallback watcher handle
                    // polling until the instance finishes onDestroy().
                    return false
                }
                if (!runningService.isInForeground) {
                    return runningService.rebindForegroundInternal(cascadeId, notifId, notification)
                }
                LiveActivityNotificationManager.sharedInstanceOrNull()?.let {
                    runningService.ensureWatcherRunning(it)
                }
                return true
            }

            val intent = Intent(appContext, AgentTaskForegroundService::class.java).apply {
                action = ACTION_START_OR_UPDATE
                putExtra(EXTRA_CASCADE_ID, cascadeId)
            }
            return try {
                ContextCompat.startForegroundService(appContext, intent)
                true
            } catch (e: Exception) {
                // On Android 12+, starting a foreground service strictly from background without
                // an exemption throws ForegroundServiceStartNotAllowedException. Fall back cleanly
                // without crashing.
                Log.w(TAG, "Unable to start foreground service right now: ${e.message}")
                false
            }
        }

        fun rebindForeground(
            cascadeId: String,
            notifId: Int,
            notification: Notification
        ): Boolean {
            val runningService = instance?.takeIf { !it.isStopping && !it.isTimedOut } ?: return false
            if (isProcessTimedOut()) return false
            return runningService.rebindForegroundInternal(cascadeId, notifId, notification)
        }

        fun detachAndStop(context: Context, removeNotification: Boolean = false) {
            val runningService = instance
            if (runningService != null) {
                runningService.stopForegroundAndSelf(
                    removeNotification = removeNotification,
                    awaitIfOffMain = true
                )
                return
            }
            // If service is not currently instantiated, nothing to detach synchronously.
            // (If a startForegroundService intent is still in flight, onStartCommand checks
            // hasActiveActivities() and will transiently promote + immediately stop itself.)
        }
    }
}
