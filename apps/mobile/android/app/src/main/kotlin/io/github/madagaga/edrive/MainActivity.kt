package io.github.madagaga.edrive

import android.app.Activity
import android.content.ContentValues
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.provider.OpenableColumns
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.io.IOException
import java.io.OutputStream
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

/**
 * Saves downloads without any storage permission: into Downloads through MediaStore from Android 10, and into a
 * document the user picks before that. Bytes arrive in pieces and go straight to the output stream.
 *
 * Also receives the files other apps share (ACTION_SEND): they are offered to Dart once, and copied into private storage
 * when the user confirms, while the temporary access to them lasts.
 *
 * A fragment activity because the biometric prompt (local_auth) needs one. What else the app asks the phone is in
 * [DeviceChannel].
 */
class MainActivity : FlutterFragmentActivity() {
    private val device by lazy { DeviceChannel(this) }
    private val io = Executors.newSingleThreadExecutor()
    private val open = HashMap<String, Pair<Uri, OutputStream>>()
    private var pendingPick: MethodChannel.Result? = null

    private var shareChannel: MethodChannel? = null
    private var incoming: Intent? = null

    /** The share the activity was started with is dealt with or superseded: do not read it again after a recreation. */
    private var launchShareDone = false

    // Apart from [io]: copying a large video must not hold up a download.
    private val copies = Executors.newSingleThreadExecutor()

    @Volatile
    private var copyCancelled = false

    override fun onCreate(savedInstanceState: Bundle?) {
        launchShareDone = savedInstanceState?.getBoolean(SHARE_DONE) == true
        // Reopened from the recent apps, the activity gets its old intent again.
        val fromHistory = intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0
        if (!launchShareDone && !fromHistory && isShare(intent)) incoming = intent
        super.onCreate(savedInstanceState)
        device.onCreate()
    }

    override fun onStop() {
        device.onStop()
        super.onStop()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putBoolean(SHARE_DONE, launchShareDone)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (!isShare(intent)) return
        launchShareDone = true
        incoming = intent
        shareChannel?.invokeMethod("received", null)
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "io.github.madagaga.edrive/files")
            .setMethodCallHandler(::onCall)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "io.github.madagaga.edrive/app")
            .setMethodCallHandler(device::onCall)
        shareChannel = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "io.github.madagaga.edrive/share")
            .also { it.setMethodCallHandler(::onShareCall) }
    }

    private fun onShareCall(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "take" -> {
                val share = incoming
                incoming = null
                if (share == null) result.success(null) else background(result, copies) { describe(share) }
            }
            "dir" -> result.success(sharedDir().absolutePath)
            "freeSpace" -> result.success(filesDir.usableSpace)
            "copy" -> {
                copyCancelled = false
                copy(Uri.parse(call.argument("uri")), call.argument("id")!!, result)
            }
            "cancelCopy" -> {
                copyCancelled = true
                result.success(null)
            }
            "finish" -> {
                launchShareDone = true
                if (call.argument<Boolean>("leave") == true) moveTaskToBack(true)
                result.success(null)
            }
            else -> result.notImplemented()
        }
    }

    private fun isShare(intent: Intent) =
        intent.action == Intent.ACTION_SEND || intent.action == Intent.ACTION_SEND_MULTIPLE

    @Suppress("DEPRECATION")
    private fun sharedUris(intent: Intent): List<Uri> = runCatching {
        if (intent.action == Intent.ACTION_SEND_MULTIPLE) {
            intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM).orEmpty().filterNotNull()
        } else {
            listOfNotNull(intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM))
        }
    }.getOrDefault(emptyList())

    /**
     * Only content of other apps. The sender chooses the URI: a file:// path or one of our own providers could make
     * the app upload its own private files.
     */
    private fun allowed(uri: Uri): Boolean {
        if (uri.scheme != "content") return false
        val authority = uri.authority?.substringAfter('@') ?: return false
        if (authority == packageName || authority.startsWith("$packageName.")) return false
        return packageManager.resolveContentProvider(authority, 0)?.packageName != packageName
    }

    private fun describe(intent: Intent): Map<String, Any?> {
        val uris = sharedUris(intent)
        val accepted = uris.filter(::allowed)
        val files = accepted.map { uri ->
            var name: String? = null
            var size: Long? = null
            runCatching {
                val columns = arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE)
                contentResolver.query(uri, columns, null, null, null)?.use { c ->
                    if (c.moveToFirst()) {
                        val n = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                        val s = c.getColumnIndex(OpenableColumns.SIZE)
                        if (n >= 0) name = c.getString(n)
                        if (s >= 0 && !c.isNull(s)) size = c.getLong(s)
                    }
                }
            }
            val mime = runCatching { contentResolver.getType(uri) }.getOrNull() ?: intent.type
            mapOf("uri" to uri.toString(), "name" to name, "size" to size, "mime" to mime)
        }
        return mapOf("files" to files, "refused" to uris.size - accepted.size)
    }

    private fun sharedDir() = File(filesDir, "shared").apply { mkdirs() }

    /** Streams [uri] into the private directory, answering its size. */
    private fun copy(uri: Uri, id: String, result: MethodChannel.Result) {
        if (!allowed(uri) || !id.matches(Regex("[A-Za-z0-9-]+"))) {
            result.error("unreadable", "refused", null)
            return
        }
        copies.execute {
            val dir = sharedDir()
            val part = File(dir, "$id.part")
            var error: String? = null
            var total = 0L
            try {
                contentResolver.openInputStream(uri)!!.use { input ->
                    part.outputStream().use { output ->
                        val buffer = ByteArray(64 * 1024)
                        var unchecked = 0L
                        while (true) {
                            if (copyCancelled) {
                                error = "cancelled"
                                break
                            }
                            val n = input.read(buffer)
                            if (n < 0) break
                            output.write(buffer, 0, n)
                            total += n
                            unchecked += n
                            // The announced size may be missing or wrong: never fill the phone.
                            if (unchecked >= SPACE_CHECK_EVERY) {
                                unchecked = 0
                                if (dir.usableSpace < SPACE_RESERVE) {
                                    error = "no_space"
                                    break
                                }
                            }
                        }
                    }
                }
                if (error == null && !part.renameTo(File(dir, id))) error = "unreadable"
            } catch (e: IOException) {
                error = if (e.message?.contains("ENOSPC") == true) "no_space" else "unreadable"
            } catch (e: Exception) {
                error = "unreadable"
            }
            if (error != null) part.delete()
            val code = error
            runOnUiThread { if (code == null) result.success(total) else result.error(code, null, null) }
        }
    }

    private fun onCall(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "cacheDir" -> result.success(File(cacheDir, "thumbnails").absolutePath)
            "create" -> create(call.argument("name")!!, call.argument("mime")!!, result)
            "write" -> background(result) {
                open.getValue(call.argument("handle")!!).second.write(call.argument<ByteArray>("bytes")!!)
                null
            }
            "finish" -> background(result) {
                val (uri, stream) = open.remove(call.argument<String>("handle"))!!
                stream.close()
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val done = ContentValues().apply { put(MediaStore.Downloads.IS_PENDING, 0) }
                    contentResolver.update(uri, done, null, null)
                }
                uri.toString()
            }
            "abort" -> background(result) {
                open.remove(call.argument<String>("handle"))?.let { (uri, stream) ->
                    runCatching { stream.close() }
                    delete(uri)
                }
                null
            }
            "open" -> result.success(launch(viewIntent(call)))
            "share" -> result.success(launch(Intent.createChooser(sendIntent(call), null)))
            else -> result.notImplemented()
        }
    }

    /** Runs file work off the main thread, one call at a time, and answers on it. */
    private fun background(result: MethodChannel.Result, executor: ExecutorService = io, work: () -> Any?) {
        executor.execute {
            try {
                val value = work()
                runOnUiThread { result.success(value) }
            } catch (e: Exception) {
                runOnUiThread { result.error("io", e.javaClass.simpleName, null) }
            }
        }
    }

    private fun create(name: String, mime: String, result: MethodChannel.Result) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            background(result) {
                val values = ContentValues().apply {
                    put(MediaStore.Downloads.DISPLAY_NAME, name)
                    put(MediaStore.Downloads.MIME_TYPE, mime)
                    put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS)
                    put(MediaStore.Downloads.IS_PENDING, 1)
                }
                val uri = contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)!!
                register(uri)
            }
            return
        }
        if (pendingPick != null) {
            result.error("busy", "a picker is already open", null)
            return
        }
        pendingPick = result
        val pick = Intent(Intent.ACTION_CREATE_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE)
            .setType(mime)
            .putExtra(Intent.EXTRA_TITLE, name)
        if (!launch(pick, PICK)) {
            pendingPick = null
            result.error("io", "no document picker", null)
        }
    }

    private fun register(uri: Uri): String {
        val handle = uri.toString()
        open[handle] = uri to contentResolver.openOutputStream(uri, "w")!!
        return handle
    }

    private fun delete(uri: Uri) {
        runCatching {
            if (DocumentsContract.isDocumentUri(this, uri)) {
                DocumentsContract.deleteDocument(contentResolver, uri)
            } else {
                contentResolver.delete(uri, null, null)
            }
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        if (requestCode == DeviceChannel.INSTALL) {
            device.onInstallerClosed()
            return
        }
        if (requestCode != PICK) {
            @Suppress("DEPRECATION")
            super.onActivityResult(requestCode, resultCode, data)
            return
        }
        val result = pendingPick ?: return
        pendingPick = null
        val uri = data?.data
        if (resultCode != Activity.RESULT_OK || uri == null) {
            result.success(null)
        } else {
            background(result) { register(uri) }
        }
    }

    private fun viewIntent(call: MethodCall) = Intent(Intent.ACTION_VIEW)
        .setDataAndType(Uri.parse(call.argument("uri")), call.argument("mime"))
        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)

    private fun sendIntent(call: MethodCall) = Intent(Intent.ACTION_SEND)
        .setType(call.argument("mime"))
        .putExtra(Intent.EXTRA_STREAM, Uri.parse(call.argument("uri")))
        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)

    private fun launch(intent: Intent, requestCode: Int? = null): Boolean = try {
        if (requestCode == null) startActivity(intent) else startActivityForResult(intent, requestCode)
        true
    } catch (e: Exception) {
        false
    }

    private companion object {
        const val PICK = 4711
        const val SHARE_DONE = "edrive.shareDone"
        const val SPACE_CHECK_EVERY = 8L * 1024 * 1024
        const val SPACE_RESERVE = 50L * 1024 * 1024
    }
}
