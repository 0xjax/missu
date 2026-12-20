package app.missu.ui.components

import android.view.KeyEvent
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.remember

/**
 * Activity 级物理键盘事件分发器（面向 scrcpy 键鼠与外接键盘场景）。
 *
 * NOTE: 挂在 `MainActivity.dispatchKeyEvent` 之前拦截，避免鼠标点击详情按钮或滚屏后焦点离开
 * 播放器导致按 `Space` 误触按钮；各页面通过 [HardwareKeyHandler] 按 LIFO 栈注册，退出组合自动注销。
 */
class HardwareKeyDispatcher {
    private class Entry(
        val id: Any,
        var handler: (KeyEvent) -> Boolean,
    )

    private val entries = mutableListOf<Entry>()

    fun register(id: Any, handler: (KeyEvent) -> Boolean) {
        entries.removeAll { it.id === id }
        entries.add(Entry(id, handler))
    }

    fun update(id: Any, handler: (KeyEvent) -> Boolean) {
        entries.firstOrNull { it.id === id }?.handler = handler
    }

    fun unregister(id: Any) {
        entries.removeAll { it.id === id }
    }

    fun dispatch(event: KeyEvent): Boolean {
        val snapshot = entries.toList()
        for (index in snapshot.lastIndex downTo 0) {
            if (snapshot[index].handler(event)) return true
        }
        return false
    }
}

val LocalHardwareKeyDispatcher = compositionLocalOf<HardwareKeyDispatcher?> { null }

/** 在当前页面存活期间注册物理键盘处理器；`enabled = false` 时自动注销，不抢占其他界面。 */
@Composable
fun HardwareKeyHandler(
    enabled: Boolean = true,
    onKeyEvent: (KeyEvent) -> Boolean,
) {
    val dispatcher = LocalHardwareKeyDispatcher.current ?: return
    val holder = remember { HandlerHolder(onKeyEvent) }
    // CRITICAL: 不使用 rememberUpdatedState(onKeyEvent)——它底层用 structuralEqualityPolicy()，
    // 而 Kotlin 局部函数引用（FunctionReferenceImpl）的 equals() 不比较捕获变量，会导致切集重建
    // player 或状态变更后旧 handler 永不更新。改用无等值比较的普通引用在每次提交重组后同步。
    SideEffect { holder.handler = onKeyEvent }
    DisposableEffect(dispatcher, enabled) {
        if (!enabled) return@DisposableEffect onDispose {}
        val token = Any()
        dispatcher.register(token) { event -> holder.handler(event) }
        onDispose { dispatcher.unregister(token) }
    }
}

private class HandlerHolder(
    var handler: (KeyEvent) -> Boolean,
)
