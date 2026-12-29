package io.github.madagaga.edrive

import android.app.Application
import android.content.pm.ApplicationInfo

/**
 * WorkManager's foreground notification (the workmanager plugin) takes its small icon from the application info of the
 * application context, and offers no setting. The launcher icon would show there as a plain shape: answer the
 * monochrome notification icon to code that asks this context. The launcher, the settings and the installer read the
 * manifest, not this.
 */
class EDriveApplication : Application() {
    override fun getApplicationInfo(): ApplicationInfo =
        ApplicationInfo(super.getApplicationInfo()).also { it.icon = R.drawable.ic_notification }
}
