package app.missu.ui.reminder

import android.os.SystemClock
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

data class ContinuousReminderUiState(
    val visible: Boolean = false,
    val usedMinutes: Int = 0,
)

class ContinuousUsageReminderViewModel : ViewModel() {
    private val _state = MutableStateFlow(ContinuousReminderUiState())
    val state: StateFlow<ContinuousReminderUiState> = _state.asStateFlow()

    private var enabled = false
    private var intervalMinutes = 25
    private var intervalMs = intervalMinutes * MINUTE_MS
    private var active = false
    private var accumulatedMs = 0L
    private var resumedAt = 0L
    private var inactiveSince = 0L
    private var nextThresholdMs = intervalMs
    private var sessionMuted = false
    private var lastInVideo = false
    private var lastForeground = true
    private var ticker: Job? = null

    fun configure(enabled: Boolean, minutes: Int) {
        val changed = this.enabled != enabled || intervalMinutes != minutes
        this.enabled = enabled
        if (intervalMinutes != minutes) {
            intervalMinutes = minutes
            intervalMs = minutes * MINUTE_MS
        }
        if (!enabled || changed) resetSession()
        update(lastInVideo, lastForeground)
    }

    fun update(inVideo: Boolean, foreground: Boolean) {
        lastInVideo = inVideo
        lastForeground = foreground
        val now = SystemClock.elapsedRealtime()
        val shouldRun = enabled && inVideo && foreground && !_state.value.visible
        if (shouldRun && !active) {
            if (inactiveSince > 0 && now - inactiveSince >= RESET_AFTER_MS) resetSession()
            active = true
            resumedAt = now
            inactiveSince = 0L
            startTicker()
        } else if (!shouldRun && active) {
            accumulatedMs = elapsed(now)
            active = false
            resumedAt = 0L
            inactiveSince = now
            ticker?.cancel()
        }
    }

    fun continueLater() {
        _state.value = ContinuousReminderUiState()
        nextThresholdMs = accumulatedMs + intervalMs
        sessionMuted = false
        update(lastInVideo, lastForeground)
    }

    fun dismissSession() {
        _state.value = ContinuousReminderUiState()
        sessionMuted = true
        nextThresholdMs = Long.MAX_VALUE
        update(lastInVideo, lastForeground)
    }

    fun leaveAndReset() {
        resetSession()
    }

    private fun startTicker() {
        ticker?.cancel()
        ticker = viewModelScope.launch {
            while (true) {
                delay(1_000L)
                val now = SystemClock.elapsedRealtime()
                val elapsed = elapsed(now)
                if (!sessionMuted && elapsed >= nextThresholdMs) {
                    accumulatedMs = elapsed
                    active = false
                    resumedAt = 0L
                    inactiveSince = now
                    _state.value = ContinuousReminderUiState(
                        visible = true,
                        usedMinutes = (elapsed / MINUTE_MS).toInt(),
                    )
                    break
                }
            }
        }
    }

    private fun elapsed(now: Long): Long = accumulatedMs + if (active) now - resumedAt else 0L

    private fun resetSession() {
        ticker?.cancel()
        active = false
        accumulatedMs = 0L
        resumedAt = 0L
        inactiveSince = 0L
        nextThresholdMs = intervalMs
        sessionMuted = false
        _state.value = ContinuousReminderUiState()
    }

    private companion object {
        const val MINUTE_MS = 60_000L
        const val RESET_AFTER_MS = 15 * MINUTE_MS
    }
}
