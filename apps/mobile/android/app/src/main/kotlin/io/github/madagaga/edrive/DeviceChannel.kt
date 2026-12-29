package io.github.madagaga.edrive

import android.app.Activity
import android.app.KeyguardManager
import android.app.UiModeManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.content.pm.Signature
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.BatteryManager
import android.os.Build
import android.provider.Settings
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import androidx.core.content.FileProvider
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.util.concurrent.Executors

/**
 * What the app asks the phone for: its own version, installing an update, the screen lock and the privacy of its
 * window, the network and charger state, and two system settings pages.
 */
class DeviceChannel(private val activity: Activity) {
    private val io = Executors.newSingleThreadExecutor()
    private var cover: View? = null
    private var installing: File? = null

    private val prefs
        get() = activity.getSharedPreferences("edrive.window", Context.MODE_PRIVATE)

    fun onCreate() {
        if (prefs.getBoolean(SECURE, false)) secureWindow(true)
    }

    /** Covers the content while the app is away: nothing protected shows before Dart has decided about the lock. */
    fun onStop() {
        if (!prefs.getBoolean(SECURE, false) || cover != null) return
        val decor = activity.window.decorView as ViewGroup
        cover = View(activity).also {
            it.setBackgroundColor(activity.getColor(R.color.edrive_bg))
            it.isClickable = true
            decor.addView(it, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        }
    }

    private fun reveal() {
        val view = cover ?: return
        cover = null
        (view.parent as? ViewGroup)?.removeView(view)
    }

    private fun secureWindow(on: Boolean) {
        if (on) {
            activity.window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        } else {
            activity.window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
            reveal()
        }
    }

    fun onCall(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "versionName" -> result.success(installed(0).versionName)
            "updatesDir" -> result.success(updatesDir().absolutePath)
            "freeSpace" -> result.success(activity.cacheDir.usableSpace)
            "canInstall" -> result.success(activity.packageManager.canRequestPackageInstalls())
            "openInstallSettings" -> result.success(
                start(
                    Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES)
                        .setData(Uri.parse("package:${activity.packageName}")),
                ),
            )
            "install" -> {
                val file = File(call.argument<String>("path")!!)
                io.execute {
                    val problem = runCatching { inspect(file) }.getOrDefault("unreadable")
                    activity.runOnUiThread { result.success(problem ?: launchInstaller(file)) }
                }
            }
            "screenLockSet" ->
                result.success(activity.getSystemService(KeyguardManager::class.java).isDeviceSecure)
            "setSecure" -> {
                val on = call.argument<Boolean>("on") == true
                prefs.edit().putBoolean(SECURE, on).apply()
                secureWindow(on)
                result.success(null)
            }
            "reveal" -> {
                reveal()
                result.success(null)
            }
            "setNightMode" -> {
                setNightMode(call.argument<String>("mode"))
                result.success(null)
            }
            "openNotificationSettings" -> result.success(
                start(
                    Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                        .putExtra(Settings.EXTRA_APP_PACKAGE, activity.packageName),
                ),
            )
            "conditions" -> result.success(conditions())
            else -> result.notImplemented()
        }
    }

    /** So that the launch window of the next start already has the chosen theme (Android 12 and later). */
    private fun setNightMode(mode: String?) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return
        activity.getSystemService(UiModeManager::class.java).setApplicationNightMode(
            when (mode) {
                "light" -> UiModeManager.MODE_NIGHT_NO
                "dark" -> UiModeManager.MODE_NIGHT_YES
                // Anything else removes the override: follow the system.
                else -> UiModeManager.MODE_NIGHT_AUTO
            },
        )
    }

    private fun conditions(): Map<String, Boolean> {
        val network = activity.getSystemService(ConnectivityManager::class.java)
        val caps = network.activeNetwork?.let { network.getNetworkCapabilities(it) }
        return mapOf(
            "connected" to (caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true),
            "unmetered" to (caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED) == true),
            "charging" to activity.getSystemService(BatteryManager::class.java).isCharging,
        )
    }

    private fun updatesDir() = File(activity.cacheDir, "updates").apply { mkdirs() }

    /** Why [file] cannot replace this app, or null when it can. */
    private fun inspect(file: File): String? {
        if (file.canonicalFile.parentFile != updatesDir().canonicalFile) return "unreadable"
        @Suppress("DEPRECATION")
        var flags = PackageManager.GET_SIGNATURES
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) flags = flags or PackageManager.GET_SIGNING_CERTIFICATES
        val update = activity.packageManager.getPackageArchiveInfo(file.path, flags) ?: return "unreadable"
        if (update.packageName != activity.packageName) return "package"
        val current = installed(flags)
        val mine = signers(current, history = false)
        val theirs = signers(update, history = true)
        if (mine.isEmpty() || theirs.isEmpty()) return "unreadable"
        if (!theirs.containsAll(mine)) return "signature"
        return if (versionCode(update) > versionCode(current)) null else "version"
    }

    private fun installed(flags: Int): PackageInfo =
        activity.packageManager.getPackageInfo(activity.packageName, flags)

    /** The certificates that sign [info] now; with [history], also the ones its key was rotated from. */
    @Suppress("DEPRECATION")
    private fun signers(info: PackageInfo, history: Boolean): Set<Signature> {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            val signing = info.signingInfo
            if (signing != null) {
                if (signing.hasMultipleSigners()) return signing.apkContentsSigners.toSet()
                val past = signing.signingCertificateHistory.orEmpty()
                return if (history) past.toSet() else setOfNotNull(past.lastOrNull())
            }
        }
        return info.signatures.orEmpty().toSet()
    }

    @Suppress("DEPRECATION")
    private fun versionCode(info: PackageInfo): Long =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) info.longVersionCode else info.versionCode.toLong()

    private fun launchInstaller(file: File): String = try {
        val uri = FileProvider.getUriForFile(activity, "${activity.packageName}.updates", file)
        installing = file
        activity.startActivityForResult(
            Intent(Intent.ACTION_VIEW)
                .setDataAndType(uri, "application/vnd.android.package-archive")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION),
            INSTALL,
        )
        "launched"
    } catch (e: Exception) {
        "unreadable"
    }

    /** The installer is closed (an installed update kills the app before that: the file then goes at the next start). */
    fun onInstallerClosed() {
        installing?.delete()
        installing = null
    }

    private fun start(intent: Intent): Boolean = try {
        activity.startActivity(intent)
        true
    } catch (e: Exception) {
        false
    }

    companion object {
        const val INSTALL = 4712
        private const val SECURE = "secure"
    }
}
