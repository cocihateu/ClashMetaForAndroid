package com.github.kr328.clash.design.component

import android.content.Context
import android.view.MenuItem
import android.view.View
import androidx.appcompat.widget.PopupMenu
import com.github.kr328.clash.core.model.LogMessage
import com.github.kr328.clash.design.LogcatDesign
import com.github.kr328.clash.design.R
import com.github.kr328.clash.design.store.UiStore
import kotlinx.coroutines.channels.Channel

class LogcatMenu(
    context: Context,
    menuView: View,
    private val uiStore: UiStore,
    private val requests: Channel<LogcatDesign.Request>,
) : PopupMenu.OnMenuItemClickListener {
    private val menu = PopupMenu(context, menuView)

    fun show() {
        menu.show()
    }

    override fun onMenuItemClick(item: MenuItem): Boolean {
        val level = when (item.itemId) {
            R.id.log_level_debug -> LogMessage.Level.Debug
            R.id.log_level_info -> LogMessage.Level.Info
            R.id.log_level_warning -> LogMessage.Level.Warning
            R.id.log_level_error -> LogMessage.Level.Error
            R.id.log_level_silent -> LogMessage.Level.Silent
            else -> return false
        }

        item.isChecked = true
        uiStore.logcatLevel = level
        requests.trySend(LogcatDesign.Request.ChangeLogLevel(level))

        return true
    }

    init {
        menu.menuInflater.inflate(R.menu.menu_logcat, menu.menu)

        menu.menu.apply {
            when (uiStore.logcatLevel) {
                LogMessage.Level.Debug -> findItem(R.id.log_level_debug).isChecked = true
                LogMessage.Level.Info -> findItem(R.id.log_level_info).isChecked = true
                LogMessage.Level.Warning -> findItem(R.id.log_level_warning).isChecked = true
                LogMessage.Level.Error -> findItem(R.id.log_level_error).isChecked = true
                LogMessage.Level.Silent -> findItem(R.id.log_level_silent).isChecked = true
                LogMessage.Level.Unknown -> findItem(R.id.log_level_warning).isChecked = true
            }
        }

        menu.setOnMenuItemClickListener(this)
    }
}
