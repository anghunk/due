package dev.mygo

import android.content.ComponentName
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build

internal object DueIcons {
    private val names = listOf("Sea", "Lime", "Sunset")

    // PackageManager is the source of truth, including after updates and restarts.
    fun handle(context: Context, command: String): Boolean {
        val name = command.substringAfter(':')
        if (name !in names) return false
        val pm = context.packageManager
        fun component(key: String) = ComponentName(context, context.packageName + ".Launcher" + key)
        fun enabled(key: String) = when (pm.getComponentEnabledSetting(component(key))) {
            PackageManager.COMPONENT_ENABLED_STATE_DEFAULT -> key == "Sea"
            PackageManager.COMPONENT_ENABLED_STATE_ENABLED -> true
            else -> false
        }
        val flags = PackageManager.DONT_KILL_APP
        fun state(key: String) = if (key == name) PackageManager.COMPONENT_ENABLED_STATE_ENABLED
            else PackageManager.COMPONENT_ENABLED_STATE_DISABLED

        return try {
            when (command.substringBefore(':')) {
                "is" -> names.filter { enabled(it) } == listOf(name)
                "set" -> {
                    if (Build.VERSION.SDK_INT >= 33) {
                        pm.setComponentEnabledSettings(names.map {
                            PackageManager.ComponentEnabledSetting(component(it), state(it), flags)
                        })
                    } else {
                        // Keep at least one working entry throughout the transition.
                        pm.setComponentEnabledSetting(component(name), state(name), flags)
                        for (old in names) {
                            if (old != name && enabled(old)) {
                                pm.setComponentEnabledSetting(component(old), state(old), flags)
                            }
                        }
                    }
                    names.filter { enabled(it) } == listOf(name)
                }
                else -> false
            }
        } catch (_: RuntimeException) {
            false
        }
    }
}

// Finish this short-lived launcher before an alias can be disabled. Android
// otherwise closes the foreground activity even with DONT_KILL_APP.
class DueLauncher : android.app.Activity() {
    override fun onCreate(savedInstanceState: android.os.Bundle?) {
        super.onCreate(savedInstanceState)
        startActivity(android.content.Intent(this, MyGoActivity::class.java).apply {
            action = android.content.Intent.ACTION_MAIN
            addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)
        })
        finish()
    }
}
