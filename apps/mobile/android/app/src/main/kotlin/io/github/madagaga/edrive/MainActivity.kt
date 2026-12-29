package io.github.madagaga.edrive

import android.app.Activity
import android.content.ContentValues
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.DocumentsContract
import android.provider.MediaStore
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.io.OutputStream
import java.util.concurrent.Executors

/**
 * Saves downloads without any storage permission: into Downloads through MediaStore from Android 10, and into a
 * document the user picks before that. Bytes arrive in pieces and go straight to the output stream.
 */
class MainActivity : FlutterActivity() {
    private val io = Executors.newSingleThreadExecutor()
    private val open = HashMap<String, Pair<Uri, OutputStream>>()
    private var pendingPick: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "io.github.madagaga.edrive/files")
            .setMethodCallHandler(::onCall)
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
    private fun background(result: MethodChannel.Result, work: () -> Any?) {
        io.execute {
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
    }
}
