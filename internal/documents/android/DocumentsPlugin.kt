package dev.mygo

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.Process
import android.provider.DocumentsContract
import android.provider.OpenableColumns
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.FileNotFoundException
import java.io.FileOutputStream
import java.io.FilterOutputStream
import java.io.IOException
import java.io.InputStream
import java.io.OutputStream
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import java.util.Locale
import java.util.WeakHashMap
import java.util.concurrent.Executors

/**
 * Android native documents plugin for NotepadGo (`notepadDocuments`).
 * Handles ACTION_OPEN_DOCUMENT picking, incoming ACTION_SEND/VIEW/EDIT intents,
 * and conflict-checked verified saves via ContentResolver only.
 */
class DocumentsPlugin : MyGoPlugin {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val ioExecutor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "mygo-documents-io").apply { isDaemon = true }
    }
    private val random = SecureRandom()

    private val queueLock = Any()
    private val pendingQueue = ArrayDeque<PendingItem>()
    private val handledIntents = WeakHashMap<Intent, Boolean>()

    private val sessionsLock = Any()
    private val sessions = object : LinkedHashMap<String, SessionEntry>(16, 0.75f, false) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, SessionEntry>?): Boolean {
            return size > MAX_SESSION_TOKENS
        }
    }

    init {
        val previous = PluginHost.onIntent
        PluginHost.onIntent = { intent ->
            previous?.invoke(intent)
            handleIntent(intent, emit = true)
        }

        val initialIntent = PluginHost.activity?.intent
        if (HostImpl.restoring) {
            if (initialIntent != null) {
                markIntentHandled(initialIntent)
            }
        } else {
            mainHandler.post {
                PluginHost.activity?.intent?.let { handleIntent(it, emit = true) }
            }
        }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            METHOD_NEXT -> handleNext(reply)
            METHOD_PICK -> handlePick(reply)
            METHOD_SAVE -> handleSave(args, reply)
            else -> reply.failure(PluginFailure(ERR_NO_METHOD, "Unsupported documents method: $method"))
        }
    }

    private fun handleNext(reply: PluginReply) {
        var item = synchronized(queueLock) { pendingQueue.removeFirstOrNull() }
        if (item == null && !HostImpl.restoring) {
            PluginHost.activity?.intent?.let { current ->
                handleIntent(current, emit = false)
                item = synchronized(queueLock) { pendingQueue.removeFirstOrNull() }
            }
        }
        val selected = item
        if (selected == null) {
            reply.success(null)
            return
        }
        ioExecutor.execute {
            try {
                when (selected) {
                    is PendingItem.Text -> {
                        if (!isWithinUtf8Limit(selected.text, MAX_FILE_BYTES)) {
                            reply.failure(PluginFailure(ERR_TOO_LARGE, "Shared text exceeds the 4 MiB limit."))
                            return@execute
                        }
                        reply.success(JSONObject().put("text", selected.text))
                    }

                    is PendingItem.Document -> {
                        val payload = readDocumentPayload(
                            uri = selected.uri,
                            intentFlags = selected.intentFlags,
                            requireIntentReadFlag = true,
                            allowWrite = selected.allowWrite,
                            requireIntentWriteFlag = true,
                        )
                        reply.success(payload)
                    }
                }
            } catch (e: PluginFailure) {
                reply.failure(e)
            } catch (_: SecurityException) {
                reply.failure(PluginFailure(ERR_PERMISSION_DENIED, "Access to the document was denied by its provider."))
            } catch (_: FileNotFoundException) {
                reply.failure(PluginFailure(ERR_NOT_FOUND, "The document could not be found."))
            } catch (e: IOException) {
                reply.failure(PluginFailure(ERR_READ_FAILED, "Could not read the document: ${e.message ?: "I/O error"}."))
            } catch (_: Exception) {
                reply.failure(PluginFailure(ERR_READ_FAILED, "Could not open the document."))
            }
        }
    }

    private fun handlePick(reply: PluginReply) {
        val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = "*/*"
            putExtra(Intent.EXTRA_MIME_TYPES, PICK_MIME_TYPES)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION)
        }
        try {
            PluginHost.startForResult(intent) { resultCode, data ->
                if (resultCode != Activity.RESULT_OK || data == null) {
                    reply.success(null)
                    return@startForResult
                }
                val uri = extractPrimaryUri(data)
                if (uri == null) {
                    reply.success(null)
                    return@startForResult
                }
                val resultFlags = data.flags
                ioExecutor.execute {
                    try {
                        val payload = readDocumentPayload(
                            uri = uri,
                            intentFlags = resultFlags,
                            requireIntentReadFlag = false,
                            allowWrite = true,
                            requireIntentWriteFlag = false,
                        )
                        reply.success(payload)
                    } catch (e: PluginFailure) {
                        reply.failure(e)
                    } catch (_: SecurityException) {
                        reply.failure(PluginFailure(ERR_PERMISSION_DENIED, "Read access to the selected document was denied."))
                    } catch (_: FileNotFoundException) {
                        reply.failure(PluginFailure(ERR_NOT_FOUND, "The selected document is no longer available."))
                    } catch (e: IOException) {
                        reply.failure(PluginFailure(ERR_READ_FAILED, "Could not read the selected document: ${e.message ?: "I/O error"}."))
                    } catch (_: Exception) {
                        reply.failure(PluginFailure(ERR_READ_FAILED, "Could not open the selected document."))
                    }
                }
            }
        } catch (_: ActivityNotFoundException) {
            reply.failure(PluginFailure(ERR_NO_PICKER, "No document picker is available on this device."))
        }
    }

    private fun handleSave(args: JSONObject, reply: PluginReply) {
        val token = optStringField(args, "token")?.trim().orEmpty()
        if (token.isEmpty()) {
            reply.failure(PluginFailure(ERR_INVALID_ARGS, "Missing document token. Save a copy instead."))
            return
        }
        val expectedSha256 = optStringField(args, "sha256")?.trim()?.lowercase(Locale.ROOT).orEmpty()
        if (!isValidSha256Hex(expectedSha256)) {
            reply.failure(PluginFailure(ERR_INVALID_ARGS, "Missing or invalid expected SHA-256 digest."))
            return
        }
        val encodedData = optStringField(args, "data")
        if (encodedData == null) {
            reply.failure(PluginFailure(ERR_INVALID_ARGS, "Missing base64 document data."))
            return
        }
        if (encodedData.length > MAX_BASE64_CHARS) {
            reply.failure(PluginFailure(ERR_TOO_LARGE, "Document exceeds the 4 MiB save limit."))
            return
        }

        ioExecutor.execute {
            try {
                val newBytes = decodeSaveBase64(encodedData)
                val session = synchronized(sessionsLock) { sessions[token] }
                    ?: throw PluginFailure(
                        ERR_INVALID_TOKEN,
                        "This document session is no longer active. Reopen the file or save a copy.",
                    )

                synchronized(session.lock) {
                    saveSessionDocument(session.uri, expectedSha256, newBytes)
                }
                reply.success(null)
            } catch (e: PluginFailure) {
                reply.failure(e)
            } catch (_: SecurityException) {
                reply.failure(PluginFailure(ERR_READ_ONLY, "Write permission was denied for this document. Save a copy instead."))
            } catch (_: UnsupportedOperationException) {
                reply.failure(PluginFailure(ERR_READ_ONLY, "This document provider does not support writing in place. Save a copy instead."))
            } catch (_: FileNotFoundException) {
                reply.failure(PluginFailure(ERR_NOT_FOUND, "The original document is no longer available. Save a copy instead."))
            } catch (e: IOException) {
                reply.failure(
                    PluginFailure(
                        ERR_WRITE_FAILED,
                        "Could not save the document: ${e.message ?: "I/O error"}. Save a copy to keep your changes.",
                    ),
                )
            } catch (_: Exception) {
                reply.failure(PluginFailure(ERR_WRITE_FAILED, "Could not save the document. Save a copy to keep your changes."))
            }
        }
    }

    private fun readDocumentPayload(
        uri: Uri,
        intentFlags: Int,
        requireIntentReadFlag: Boolean,
        allowWrite: Boolean,
        requireIntentWriteFlag: Boolean,
    ): JSONObject {
        val ctx = PluginHost.context
        validateReadableUri(ctx, uri, intentFlags, requireIntentReadFlag)

        val meta = queryMetadata(ctx, uri)
        if (meta.size != null && meta.size > MAX_FILE_BYTES.toLong()) {
            throw PluginFailure(ERR_TOO_LARGE, "This document exceeds the 4 MiB size limit.")
        }

        val readResult = readBoundedDocument(ctx.contentResolver, uri)
        val displayName = sanitizeDisplayName(meta.displayName ?: fallbackNameFromUri(uri))
        val encoded = Base64.getEncoder().encodeToString(readResult.bytes)

        val writable = allowWrite && isWritableUri(ctx, uri, intentFlags, requireIntentWriteFlag, meta.documentFlags)
        val out = JSONObject()
            .put("name", displayName)
            .put("data", encoded)
            .put("sha256", readResult.sha256)

        if (writable) {
            out.put("token", registerSession(uri))
        }
        return out
    }

    private fun saveSessionDocument(uri: Uri, expectedSha256: String, newBytes: ByteArray) {
        val ctx = PluginHost.context
        val resolver = ctx.contentResolver
        validateContentUriIdentity(ctx, uri)

        if (!hasUriGrant(ctx, uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)) {
            throw PluginFailure(
                ERR_PERMISSION_DENIED,
                "Read access to the original document was revoked. Reopen the file or save a copy.",
            )
        }
        val meta = queryMetadata(ctx, uri)
        if (!hasUriGrant(ctx, uri, Intent.FLAG_GRANT_WRITE_URI_PERMISSION) || !documentFlagsAllowWrite(meta.documentFlags)) {
            throw PluginFailure(
                ERR_READ_ONLY,
                "This document is read-only or write access was revoked. Save a copy instead.",
            )
        }

        if (meta.size != null && meta.size > MAX_FILE_BYTES.toLong()) {
            throw PluginFailure(
                ERR_CONFLICT,
                "The original document changed externally and now exceeds 4 MiB. Save a copy instead.",
            )
        }
        val current = try {
            readBoundedDocument(resolver, uri)
        } catch (e: PluginFailure) {
            if (e.code == ERR_TOO_LARGE) {
                throw PluginFailure(
                    ERR_CONFLICT,
                    "The original document changed externally and now exceeds 4 MiB. Save a copy instead.",
                )
            }
            throw e
        }
        if (current.sha256 != expectedSha256) {
            throw PluginFailure(
                ERR_CONFLICT,
                "The original document changed since it was opened. Reload it or save a copy to avoid overwriting changes.",
            )
        }

        writeBytesTruncating(resolver, uri, newBytes)

        val targetSha256 = sha256Hex(newBytes)
        val verified = try {
            readBoundedDocument(resolver, uri)
        } catch (_: Exception) {
            throw PluginFailure(
                ERR_VERIFY_FAILED,
                "Could not verify the saved document after writing. Save a copy to keep your changes.",
            )
        }
        if (verified.sha256 != targetSha256) {
            throw PluginFailure(
                ERR_VERIFY_FAILED,
                "Saved content did not match after write verification. Save a copy to keep your changes.",
            )
        }
    }

    private fun validateReadableUri(ctx: Context, uri: Uri, intentFlags: Int, requireIntentReadFlag: Boolean) {
        validateContentUriIdentity(ctx, uri)
        if (requireIntentReadFlag && (intentFlags and Intent.FLAG_GRANT_READ_URI_PERMISSION) == 0) {
            throw PluginFailure(ERR_PERMISSION_DENIED, "Read permission was not granted for this document.")
        }
        if (!hasUriGrant(ctx, uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)) {
            throw PluginFailure(ERR_PERMISSION_DENIED, "Read permission is not granted for this document.")
        }
    }

    private fun validateContentUriIdentity(ctx: Context, uri: Uri) {
        val scheme = uri.scheme
        if (scheme == null || !scheme.equals("content", ignoreCase = true)) {
            throw PluginFailure(
                ERR_UNSUPPORTED_URI,
                "Only granted content URIs are supported; private or file path URLs are rejected.",
            )
        }
        val authority = uri.authority
        if (authority.isNullOrBlank()) {
            throw PluginFailure(ERR_UNSUPPORTED_URI, "Invalid document URI: missing content authority.")
        }
        val bareAuthority = stripAuthorityUserInfo(authority)
        if (bareAuthority.isEmpty() || isOwnProviderAuthority(ctx, bareAuthority)) {
            throw PluginFailure(ERR_OWN_PROVIDER, "Refusing to open or write a document from this app's own provider.")
        }
    }

    private fun isOwnProviderAuthority(ctx: Context, bareAuthority: String): Boolean {
        val pkg = ctx.packageName
        val pm = ctx.packageManager

        val resolvedPkg = runCatching {
            val info = if (Build.VERSION.SDK_INT >= 33) {
                pm.resolveContentProvider(bareAuthority, PackageManager.ComponentInfoFlags.of(0))
            } else {
                @Suppress("DEPRECATION")
                pm.resolveContentProvider(bareAuthority, 0)
            }
            info?.packageName
        }.getOrNull()

        val declaredAuthorities = runCatching {
            val pkgInfo = if (Build.VERSION.SDK_INT >= 33) {
                pm.getPackageInfo(pkg, PackageManager.PackageInfoFlags.of(PackageManager.GET_PROVIDERS.toLong()))
            } else {
                @Suppress("DEPRECATION")
                pm.getPackageInfo(pkg, PackageManager.GET_PROVIDERS)
            }
            pkgInfo.providers
                ?.flatMap { provider -> provider.authority.orEmpty().split(';') }
                ?.filter { it.isNotBlank() }
                ?: emptyList()
        }.getOrDefault(emptyList())

        return isOwnAuthorityMatch(bareAuthority, pkg, declaredAuthorities, resolvedPkg)
    }

    private fun isWritableUri(
        ctx: Context,
        uri: Uri,
        intentFlags: Int,
        requireIntentWriteFlag: Boolean,
        documentFlags: Int?,
    ): Boolean {
        if (requireIntentWriteFlag && (intentFlags and Intent.FLAG_GRANT_WRITE_URI_PERMISSION) == 0) {
            return false
        }
        if (!hasUriGrant(ctx, uri, Intent.FLAG_GRANT_WRITE_URI_PERMISSION)) {
            return false
        }
        return documentFlagsAllowWrite(documentFlags)
    }

    private fun hasUriGrant(ctx: Context, uri: Uri, modeFlag: Int): Boolean {
        return ctx.checkUriPermission(uri, Process.myPid(), Process.myUid(), modeFlag) ==
            PackageManager.PERMISSION_GRANTED
    }

    private fun queryMetadata(ctx: Context, uri: Uri): DocumentMetadata {
        val resolver = ctx.contentResolver
        var displayName: String? = null
        var size: Long? = null
        runCatching {
            resolver.query(
                uri,
                arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE),
                null,
                null,
                null,
            )?.use { cursor ->
                if (cursor.moveToFirst()) {
                    val nameIdx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                    if (nameIdx >= 0 && !cursor.isNull(nameIdx)) {
                        displayName = cursor.getString(nameIdx)
                    }
                    val sizeIdx = cursor.getColumnIndex(OpenableColumns.SIZE)
                    if (sizeIdx >= 0 && !cursor.isNull(sizeIdx)) {
                        val rawSize = cursor.getLong(sizeIdx)
                        if (rawSize >= 0L) size = rawSize
                    }
                }
            }
        }

        var docFlags: Int? = null
        if (runCatching { DocumentsContract.isDocumentUri(ctx, uri) }.getOrDefault(false)) {
            runCatching {
                resolver.query(
                    uri,
                    arrayOf(DocumentsContract.Document.COLUMN_FLAGS),
                    null,
                    null,
                    null,
                )?.use { cursor ->
                    if (cursor.moveToFirst()) {
                        val flagsIdx = cursor.getColumnIndex(DocumentsContract.Document.COLUMN_FLAGS)
                        if (flagsIdx >= 0 && !cursor.isNull(flagsIdx)) {
                            docFlags = cursor.getInt(flagsIdx)
                        }
                    }
                }
            }
        }

        return DocumentMetadata(displayName = displayName, size = size, documentFlags = docFlags)
    }

    private fun readBoundedDocument(resolver: ContentResolver, uri: Uri): BoundedReadResult {
        val stream = resolver.openInputStream(uri)
            ?: throw PluginFailure(ERR_READ_FAILED, "Document provider could not open the document for reading.")
        return try {
            stream.use { readBoundedWithSha256(it, MAX_FILE_BYTES) }
        } catch (_: DocumentTooLargeException) {
            throw PluginFailure(ERR_TOO_LARGE, "This document exceeds the 4 MiB size limit.")
        }
    }

    private fun writeBytesTruncating(resolver: ContentResolver, uri: Uri, bytes: ByteArray) {
        val stream = openTruncatingOutputStream(resolver, uri)
            ?: throw IOException("Document provider returned a null output stream.")
        stream.use { out ->
            out.write(bytes)
            out.flush()
            if (out is FileOutputStream) {
                runCatching { out.fd.sync() }
            }
        }
    }

    private fun openTruncatingOutputStream(resolver: ContentResolver, uri: Uri): OutputStream? {
        return try {
            resolver.openOutputStream(uri, "wt")
        } catch (wtError: RuntimeException) {
            if (wtError !is IllegalArgumentException && wtError !is UnsupportedOperationException) {
                throw wtError
            }
            try {
                resolver.openOutputStream(uri, "rwt")
            } catch (rwtError: RuntimeException) {
                if (rwtError !is IllegalArgumentException && rwtError !is UnsupportedOperationException) {
                    throw rwtError
                }
                val pfd = resolver.openFileDescriptor(uri, "rw")
                    ?: throw IOException("Document provider returned a null file descriptor.")
                val fos = FileOutputStream(pfd.fileDescriptor)
                try {
                    fos.channel.truncate(0L)
                } catch (e: Exception) {
                    runCatching { fos.close() }
                    runCatching { pfd.close() }
                    throw e
                }
                object : FilterOutputStream(fos) {
                    override fun write(b: ByteArray, off: Int, len: Int) {
                        out.write(b, off, len)
                    }

                    override fun close() {
                        var firstError: Throwable? = null
                        try {
                            out.flush()
                            runCatching { pfd.fileDescriptor.sync() }
                            out.close()
                        } catch (t: Throwable) {
                            firstError = t
                        }
                        try {
                            pfd.close()
                        } catch (t: Throwable) {
                            if (firstError == null) firstError = t
                        }
                        if (firstError != null) {
                            if (firstError is IOException) throw firstError
                            throw IOException(firstError.message, firstError)
                        }
                    }
                }
            }
        }
    }

    private fun registerSession(uri: Uri): String {
        synchronized(sessionsLock) {
            var token: String
            do {
                token = generateSessionToken(random)
            } while (sessions.containsKey(token))
            sessions[token] = SessionEntry(uri)
            return token
        }
    }

    private fun handleIntent(intent: Intent, emit: Boolean) {
        if ((intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) {
            return
        }
        if (isIntentHandled(intent)) {
            return
        }
        val item = parseIncomingIntent(intent) ?: return
        val queued = synchronized(queueLock) {
            if (handledIntents.containsKey(intent) || hasHandledExtra(intent)) {
                false
            } else {
                handledIntents[intent] = true
                runCatching { intent.putExtra(EXTRA_HANDLED, true) }
                if (pendingQueue.size >= MAX_PENDING_INTENTS) {
                    pendingQueue.removeFirst()
                }
                pendingQueue.addLast(item)
                true
            }
        }
        if (queued && emit) {
            PluginHost.emit(PLUGIN_ID, EVENT_PENDING, null)
        }
    }

    private fun markIntentHandled(intent: Intent) {
        synchronized(queueLock) {
            handledIntents[intent] = true
        }
        if (parseIncomingIntent(intent) != null) {
            runCatching { intent.putExtra(EXTRA_HANDLED, true) }
        }
    }

    private fun isIntentHandled(intent: Intent): Boolean {
        val inMap = synchronized(queueLock) { handledIntents.containsKey(intent) }
        return inMap || hasHandledExtra(intent)
    }

    private fun hasHandledExtra(intent: Intent): Boolean {
        return runCatching { intent.getBooleanExtra(EXTRA_HANDLED, false) }.getOrDefault(false)
    }

    private fun parseIncomingIntent(intent: Intent): PendingItem? {
        return when (intent.action) {
            Intent.ACTION_SEND -> {
                val text = extractSharedText(intent)
                if (!text.isNullOrEmpty()) {
                    PendingItem.Text(text)
                } else {
                    val streamUri = extractStreamUri(intent)
                    if (streamUri != null) {
                        PendingItem.Document(
                            uri = streamUri,
                            intentFlags = intent.flags,
                            allowWrite = false,
                        )
                    } else {
                        val subject = runCatching {
                            intent.getCharSequenceExtra(Intent.EXTRA_SUBJECT)?.toString()
                        }.getOrNull()
                        if (!subject.isNullOrEmpty()) PendingItem.Text(subject) else null
                    }
                }
            }

            Intent.ACTION_VIEW, Intent.ACTION_EDIT -> {
                val uri = extractPrimaryUri(intent) ?: return null
                PendingItem.Document(
                    uri = uri,
                    intentFlags = intent.flags,
                    allowWrite = true,
                )
            }

            else -> null
        }
    }

    private sealed class PendingItem {
        data class Text(val text: String) : PendingItem()
        data class Document(val uri: Uri, val intentFlags: Int, val allowWrite: Boolean) : PendingItem()
    }

    private class SessionEntry(val uri: Uri) {
        val lock = Any()
    }

    private data class DocumentMetadata(
        val displayName: String?,
        val size: Long?,
        val documentFlags: Int?,
    )

    internal data class BoundedReadResult(
        val bytes: ByteArray,
        val sha256: String,
    )

    internal class DocumentTooLargeException : IOException("Document exceeds maximum size")

    companion object {
        const val PLUGIN_ID = "notepadDocuments"
        const val EVENT_PENDING = "pending"

        const val METHOD_NEXT = "next"
        const val METHOD_PICK = "pick"
        const val METHOD_SAVE = "save"

        const val MAX_FILE_BYTES = 4 * 1024 * 1024 // 4 MiB
        private const val MAX_BASE64_CHARS = 6 * 1024 * 1024
        private const val MAX_PENDING_INTENTS = 32
        private const val MAX_SESSION_TOKENS = 256
        private const val IO_BUFFER_BYTES = 16 * 1024
        private const val EXTRA_HANDLED = "dev.mygo.documents.HANDLED"

        private const val ERR_NO_METHOD = "NoMethod"
        private const val ERR_NO_PICKER = "NoPicker"
        private const val ERR_INVALID_ARGS = "InvalidArgs"
        private const val ERR_INVALID_TOKEN = "InvalidToken"
        private const val ERR_UNSUPPORTED_URI = "UnsupportedUri"
        private const val ERR_OWN_PROVIDER = "OwnProvider"
        private const val ERR_PERMISSION_DENIED = "PermissionDenied"
        private const val ERR_READ_ONLY = "ReadOnly"
        private const val ERR_TOO_LARGE = "TooLarge"
        private const val ERR_NOT_FOUND = "NotFound"
        private const val ERR_CONFLICT = "Conflict"
        private const val ERR_READ_FAILED = "ReadFailed"
        private const val ERR_WRITE_FAILED = "WriteFailed"
        private const val ERR_VERIFY_FAILED = "VerifyFailed"

        private val HEX_CHARS = "0123456789abcdef".toCharArray()

        // Covers text and code files including .txt, .md, .json, .log, and source/config files
        // (ExternalStorageProvider reports .log, older .md, and many code files as octet-stream).
        internal val PICK_MIME_TYPES = arrayOf(
            "text/*",
            "application/json",
            "application/xml",
            "application/javascript",
            "application/x-javascript",
            "application/typescript",
            "application/x-yaml",
            "application/yaml",
            "application/toml",
            "application/x-sh",
            "application/sql",
            "application/xhtml+xml",
            "application/octet-stream",
        )

        internal fun decodeSaveBase64(encodedData: String): ByteArray {
            val decoded = try {
                if (encodedData.isEmpty()) ByteArray(0)
                else Base64.getDecoder().decode(encodedData.trim())
            } catch (_: IllegalArgumentException) {
                throw PluginFailure(ERR_INVALID_ARGS, "Document data is not valid base64.")
            }
            if (decoded.size > MAX_FILE_BYTES) {
                throw PluginFailure(ERR_TOO_LARGE, "Document exceeds the 4 MiB save limit.")
            }
            return decoded
        }

        internal fun stripAuthorityUserInfo(authority: String): String {
            return authority.substringAfterLast('@').trim()
        }

        internal fun isOwnAuthorityMatch(
            bareAuthority: String,
            packageName: String,
            declaredProviderAuthorities: Collection<String>,
            resolvedProviderPackage: String?,
        ): Boolean {
            if (bareAuthority.isBlank()) return true
            if (resolvedProviderPackage != null && resolvedProviderPackage.equals(packageName, ignoreCase = true)) {
                return true
            }
            if (bareAuthority.equals(packageName, ignoreCase = true) ||
                bareAuthority.startsWith("$packageName.", ignoreCase = true)
            ) {
                return true
            }
            for (declared in declaredProviderAuthorities) {
                if (declared.trim().equals(bareAuthority, ignoreCase = true)) {
                    return true
                }
            }
            return false
        }

        internal fun documentFlagsAllowWrite(documentFlags: Int?): Boolean {
            if (documentFlags == null) return true
            val supportsWrite = (documentFlags and DocumentsContract.Document.FLAG_SUPPORTS_WRITE) != 0
            val isVirtual = (documentFlags and DocumentsContract.Document.FLAG_VIRTUAL_DOCUMENT) != 0
            return supportsWrite && !isVirtual
        }

        internal fun readBoundedWithSha256(stream: InputStream, maxBytes: Int): BoundedReadResult {
            val digest = MessageDigest.getInstance("SHA-256")
            val out = ByteArrayOutputStream()
            val buffer = ByteArray(IO_BUFFER_BYTES)
            var total = 0
            while (true) {
                val read = stream.read(buffer)
                if (read < 0) break
                if (read == 0) continue
                if (total + read > maxBytes) {
                    throw DocumentTooLargeException()
                }
                out.write(buffer, 0, read)
                digest.update(buffer, 0, read)
                total += read
            }
            return BoundedReadResult(
                bytes = out.toByteArray(),
                sha256 = toLowerHex(digest.digest()),
            )
        }

        internal fun sha256Hex(bytes: ByteArray): String {
            return toLowerHex(MessageDigest.getInstance("SHA-256").digest(bytes))
        }

        internal fun toLowerHex(bytes: ByteArray): String {
            val chars = CharArray(bytes.size * 2)
            for (i in bytes.indices) {
                val v = bytes[i].toInt() and 0xFF
                chars[i * 2] = HEX_CHARS[v ushr 4]
                chars[i * 2 + 1] = HEX_CHARS[v and 0x0F]
            }
            return String(chars)
        }

        internal fun isValidSha256Hex(value: String): Boolean {
            if (value.length != 64) return false
            for (c in value) {
                if (c !in '0'..'9' && c !in 'a'..'f') return false
            }
            return true
        }

        internal fun isWithinUtf8Limit(text: String, maxBytes: Int): Boolean {
            if (text.length <= maxBytes / 3) return true
            if (text.length > maxBytes) return false
            return text.toByteArray(Charsets.UTF_8).size <= maxBytes
        }

        internal fun sanitizeDisplayName(name: String?, fallback: String = "Untitled"): String {
            if (name.isNullOrBlank()) return fallback
            val sb = StringBuilder(name.length)
            for (c in name) {
                if (c < ' ' || c == '/' || c == '\\' || c == '\u007F') {
                    sb.append('_')
                } else {
                    sb.append(c)
                }
            }
            val cleaned = sb.toString().trim()
            return if (cleaned.isEmpty() || cleaned == "." || cleaned == "..") fallback else cleaned
        }

        internal fun fallbackNameFromUri(uri: Uri): String? {
            val segment = uri.lastPathSegment ?: return null
            val afterSlash = segment.substringAfterLast('/')
            val afterColon = afterSlash.substringAfterLast(':')
            return afterColon.ifBlank { null }
        }

        internal fun generateSessionToken(random: SecureRandom): String {
            val raw = ByteArray(32)
            random.nextBytes(raw)
            return Base64.getUrlEncoder().withoutPadding().encodeToString(raw)
        }

        private fun optStringField(obj: JSONObject, key: String): String? {
            if (!obj.has(key) || obj.isNull(key)) return null
            return obj.opt(key) as? String
        }

        private fun extractPrimaryUri(intent: Intent): Uri? {
            intent.data?.let { return it }
            return firstClipUri(intent)
        }

        private fun extractSharedText(intent: Intent): String? {
            val extra = runCatching {
                intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()
            }.getOrNull()
            if (!extra.isNullOrEmpty()) return extra
            val clip = intent.clipData ?: return null
            if (clip.itemCount <= 0) return null
            return clip.getItemAt(0).text?.toString()?.takeIf { it.isNotEmpty() }
        }

        private fun extractStreamUri(intent: Intent): Uri? {
            val stream = runCatching {
                if (Build.VERSION.SDK_INT >= 33) {
                    intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    @Suppress("DEPRECATION")
                    intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM)
                }
            }.getOrNull()
            return stream ?: firstClipUri(intent)
        }

        private fun firstClipUri(intent: Intent): Uri? {
            val clip = intent.clipData ?: return null
            if (clip.itemCount <= 0) return null
            return clip.getItemAt(0).uri
        }
    }
}
