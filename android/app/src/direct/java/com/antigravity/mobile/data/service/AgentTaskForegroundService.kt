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
    private var lastStartId: Int = -1

    override fun onCreate() {
        super.onCreate()
        isStopping = false
        instance = this
        NotificationChannelManager.createNotificationChannels(applicationContext)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        isStopping = false
        lastStartId = startId
        val action = intent?.action ?: ACTION_START_OR_UPDATE
        if (action == ACTION_STOP) {
            stopForegroundAndSelf(removeNotification = false, expectedStartId = startId)
            return START_NOT_STICKY
        }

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
                notification = transientNotification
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
            return START_NOT_STICKY
        }

        ensureWatcherRunning(manager)
        return START_NOT_STICKY
    }

    private fun promoteToForegroundInternal(
        cascadeId: String?,
        notifId: Int,
        notification: Notification
    ): Boolean {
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

    private fun ensureWatcherRunning(manager: LiveActivityNotificationManager) {
        synchronized(watcherLock) {
            if (!isInForeground || watcherJob?.isActive == true) return
            watcherJob = serviceScope.launch {
                val selfJob = coroutineContext[Job]
                val startedAtMs = System.currentTimeMillis()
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
                    if (System.currentTimeMillis() - startedAtMs >= MAX_WATCHER_DURATION_MS) {
                        Log.w(TAG, "Background task watcher reached max safety duration; detaching foreground service")
                        stopForegroundAndSelf(
                            removeNotification = false,
                            expectedStartId = stopId,
                            exitingWatcher = selfJob
                        )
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
        awaitIfOffMain: Boolean = false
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
                        wasInForeground = isInForeground
                        isInForeground = false
                        jobToCancel = watcherJob
                        watcherJob = null
                        foregroundNotifId = 0
                        foregroundCascadeId = null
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
                        if (!isInForeground) {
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

    override fun onTimeout(startId: Int, fgsType: Int) {
        // Android 15+ (API 35+) enforces a 6h/24h cumulative runtime limit on dataSync foreground
        // services and throws RemoteServiceException if the service fails to stop promptly.
        // Always stop unconditionally (expectedStartId = null) even if lastStartId has advanced.
        Log.w(
            TAG,
            "Foreground service reached system time limit (startId=$startId, fgsType=$fgsType); detaching and stopping"
        )
        stopForegroundAndSelf(removeNotification = false, expectedStartId = null)
    }

    override fun onDestroy() {
        val jobToCancel: Job?
        synchronized(watcherLock) {
            isInForeground = false
            jobToCancel = watcherJob
            watcherJob = null
            foregroundNotifId = 0
            foregroundCascadeId = null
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
        // Guard well below Android 15's 6h/24h dataSync FGS cumulative limit.
        private const val MAX_WATCHER_DURATION_MS = 2L * 60L * 60L * 1000L

        @Volatile
        private var instance: AgentTaskForegroundService? = null

        @Volatile
        private var foregroundNotifId: Int = 0

        @Volatile
        private var foregroundCascadeId: String? = null

        val isRunning: Boolean
            get() = instance?.isInForeground == true

        fun isForegroundFor(notifId: Int): Boolean {
            return instance?.isInForeground == true && foregroundNotifId == notifId
        }

        /**
         * Ensures the foreground service is running and watching active tasks.
         * Returns true if the service is active or successfully requested to start.
         */
        fun startOrEnsure(
            context: Context,
            cascadeId: String,
            notifId: Int,
            notification: Notification
        ): Boolean {
            val runningService = instance
            if (runningService != null && !runningService.isStopping) {
                if (!runningService.isInForeground) {
                    return runningService.rebindForegroundInternal(cascadeId, notifId, notification)
                }
                LiveActivityNotificationManager.sharedInstanceOrNull()?.let {
                    runningService.ensureWatcherRunning(it)
                }
                return true
            }

            val appContext = context.applicationContext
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
            val runningService = instance?.takeIf { !it.isStopping } ?: return false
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
