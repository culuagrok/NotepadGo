import CommonCrypto
import Foundation
import Security
import UIKit
import UniformTypeIdentifiers

/// Native iOS document provider plugin for MyGo (`DocumentsPlugin`).
///
/// Supports opening text, Markdown, JSON, log, and source-code documents in
/// place via `UIDocumentPickerViewController` (`pick`), opening paths from
/// `mygo.App.OnOpenFile` (`open`), and saving edits back with SHA-256 conflict
/// detection and coordinated atomic writes (`save`).
final class DocumentsPlugin: NSObject, MyGoPlugin, UIDocumentPickerDelegate, UIAdaptivePresentationControllerDelegate {
    private static let maxRawBytes = 4 * 1024 * 1024
    private static let maxBase64Bytes = ((maxRawBytes + 2) / 3) * 4 + 1024
    private static let readChunkSize = 64 * 1024
    private static let maxSessions = 64

    private static let fileResourceKeys: Set<URLResourceKey> = [
        .isRegularFileKey,
        .isDirectoryKey,
        .isPackageKey,
        .fileSizeKey,
        .isWritableKey,
        .volumeIsReadOnlyKey,
    ]

    private struct DocumentSession {
        var url: URL
        var bookmark: Data?
        let wasSecurityScoped: Bool
    }

    private enum DocumentError: Error {
        case tooLarge
        case changed
        case readOnly(String)
        case notRegularFile
        case notFound(String)
    }

    private enum PathPolicyResult {
        case allowed(readOnly: Bool)
        case denied(String)
    }

    private struct DirectoryVariants {
        private let prefixes: [String]

        init(_ url: URL) {
            let lexical = DocumentsPlugin.normalizePath(url, resolveSymlinks: false)
            let resolved = DocumentsPlugin.normalizePath(url, resolveSymlinks: true)
            self.prefixes = [lexical, resolved].reduce(into: []) { acc, path in
                if !path.isEmpty && !acc.contains(path) { acc.append(path) }
            }
        }

        init(rawPath: String) {
            self.init(URL(fileURLWithPath: rawPath, isDirectory: true))
        }

        func contains(_ path: String, strict: Bool, caseInsensitive: Bool) -> Bool {
            let candidate = caseInsensitive ? path.lowercased() : path
            for base in prefixes {
                let target = caseInsensitive ? base.lowercased() : base
                if !strict && candidate == target {
                    return true
                }
                let slash = target.hasSuffix("/") ? target : target + "/"
                if candidate.hasPrefix(slash) && (!strict || candidate.count > slash.count) {
                    return true
                }
            }
            return false
        }
    }

    /// Serial background queue for all filesystem, bookmark, hashing, and
    /// NSFileCoordinator I/O so the UI thread is never blocked and concurrent
    /// saves cannot race.
    private let ioQueue = DispatchQueue(label: "notepad.documents.io", qos: .userInitiated)

    /// Active document picker state; accessed exclusively on the main thread.
    private var pendingPick: PluginReply?
    private weak var activePicker: UIDocumentPickerViewController?

    /// Bounded per-session opaque write tokens (latest 64); protected by `sessionsLock`.
    private let sessionsLock = NSLock()
    private var sessions: [String: DocumentSession] = [:]
    private var sessionOrder: [String] = []

    override init() {
        super.init()
    }

    // MARK: - MyGoPlugin

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "inbox":
            let root = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: "group.com.culuagrok.notepadgo")
            reply(.success(root?.appendingPathComponent("SharedNotes", isDirectory: true).path))
        case "pick":
            handlePick(reply)
        case "open":
            handleOpen(args, reply)
        case "save":
            handleSave(args, reply)
        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    // MARK: - Pick

    private static var supportedContentTypes: [UTType] {
        var types: [UTType] = [.plainText, .sourceCode, .json, .log]
        if let markdown = UTType("net.daringfireball.markdown"), !types.contains(markdown) {
            types.append(markdown)
        }
        for ext in ["md", "markdown", "mkd", "txt", "json", "log"] {
            if let ut = UTType(filenameExtension: ext), !types.contains(ut) {
                types.append(ut)
            }
        }
        return types
    }

    private func handlePick(_ reply: @escaping PluginReply) {
        guard pendingPick == nil else {
            reply(.failure(PluginFailure("Busy", "a document picker is already active")))
            return
        }

        let picker = UIDocumentPickerViewController(forOpeningContentTypes: Self.supportedContentTypes, asCopy: false)
        picker.allowsMultipleSelection = false
        picker.shouldShowFileExtensions = true
        picker.delegate = self
        picker.presentationController?.delegate = self

        pendingPick = reply
        activePicker = picker
        PluginHost.present(picker)
    }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        guard controller === activePicker, let reply = consumePendingPick() else { return }
        guard let url = urls.first else {
            reply(.success(nil))
            return
        }
        runOnIO(reply) { plugin in
            plugin.readDocument(at: url, enforceOpenPathPolicy: false, reply: reply)
        }
    }

    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        guard controller === activePicker, let reply = consumePendingPick() else { return }
        reply(.success(nil))
    }

    func presentationControllerDidDismiss(_ presentationController: UIPresentationController) {
        guard presentationController.presentedViewController === activePicker,
              let reply = consumePendingPick() else { return }
        reply(.success(nil))
    }

    private func consumePendingPick() -> PluginReply? {
        let reply = pendingPick
        pendingPick = nil
        activePicker = nil
        return reply
    }

    // MARK: - Open

    private func handleOpen(_ args: [String: Any], _ reply: @escaping PluginReply) {
        guard let path = args["path"] as? String, !path.isEmpty else {
            reply(.failure(PluginFailure("InvalidArgs", "missing document path")))
            return
        }
        guard path.hasPrefix("/"), !path.contains("\0") else {
            reply(.failure(PluginFailure("InvalidArgs", "document path must be an absolute filesystem path")))
            return
        }

        let url = URL(fileURLWithPath: path)
        runOnIO(reply) { plugin in
            plugin.readDocument(at: url, enforceOpenPathPolicy: true, reply: reply)
        }
    }

    // MARK: - Save

    private func handleSave(_ args: [String: Any], _ reply: @escaping PluginReply) {
        guard let token = args["token"] as? String, !token.isEmpty else {
            reply(.failure(PluginFailure("InvalidArgs", "missing document token")))
            return
        }
        guard let rawSHA256 = args["sha256"] as? String else {
            reply(.failure(PluginFailure("InvalidArgs", "missing expected sha256")))
            return
        }
        let expectedHash = rawSHA256.lowercased()
        guard Self.isValidSHA256Hex(expectedHash) else {
            reply(.failure(PluginFailure("InvalidArgs", "invalid expected sha256")))
            return
        }

        let newData: Data
        if let base64 = args["data"] as? String {
            if base64.utf8.count > Self.maxBase64Bytes {
                reply(.failure(PluginFailure("TooLarge", "file exceeds 4 MiB")))
                return
            }
            if base64.isEmpty {
                newData = Data()
            } else {
                guard let decoded = Data(base64Encoded: base64) else {
                    reply(.failure(PluginFailure("InvalidArgs", "invalid base64 data")))
                    return
                }
                newData = decoded
            }
        } else if args["data"] is NSNull {
            newData = Data()
        } else {
            reply(.failure(PluginFailure("InvalidArgs", "missing base64 data")))
            return
        }

        guard newData.count <= Self.maxRawBytes else {
            reply(.failure(PluginFailure("TooLarge", "file exceeds 4 MiB")))
            return
        }

        runOnIO(reply) { plugin in
            plugin.saveDocument(token: token, expectedHash: expectedHash, newData: newData, reply: reply)
        }
    }

    // MARK: - Coordinated Off-UI I/O

    private func runOnIO(_ reply: @escaping PluginReply, _ work: @escaping (DocumentsPlugin) -> Void) {
        ioQueue.async { [weak self] in
            guard let self else {
                reply(.failure(PluginFailure("Failed", "document plugin unavailable")))
                return
            }
            work(self)
        }
    }

    private func readDocument(at url: URL, enforceOpenPathPolicy: Bool, reply: @escaping PluginReply) {
        var forceReadOnly = false
        if enforceOpenPathPolicy {
            switch Self.classifyOpenPath(url) {
            case .allowed(let readOnly):
                forceReadOnly = readOnly
            case .denied(let reason):
                reply(.failure(PluginFailure("AccessDenied", reason)))
                return
            }
        }

        let didStartScope = url.startAccessingSecurityScopedResource()
        defer {
            if didStartScope { url.stopAccessingSecurityScopedResource() }
        }

        var coordError: NSError?
        var payload: [String: Any]?
        var failure: PluginFailure?
        var accessorRan = false

        let coordinator = NSFileCoordinator(filePresenter: nil)
        coordinator.coordinate(readingItemAt: url, options: [], error: &coordError) { readURL in
            accessorRan = true

            var effectiveReadOnly = forceReadOnly
            if enforceOpenPathPolicy {
                switch Self.classifyOpenPath(readURL) {
                case .allowed(let readOnly):
                    effectiveReadOnly = effectiveReadOnly || readOnly
                case .denied(let reason):
                    failure = PluginFailure("AccessDenied", reason)
                    return
                }
            }

            do {
                let (freshReadURL, values) = try Self.loadRegularFileValues(at: readURL)
                if let fileSize = values.fileSize, fileSize > Self.maxRawBytes {
                    throw DocumentError.tooLarge
                }

                let data = try Self.readBoundedData(from: freshReadURL, maxBytes: Self.maxRawBytes)
                var result: [String: Any] = [
                    "name": Self.displayName(primary: url, fallback: freshReadURL),
                    "data": data.base64EncodedString(),
                    "sha256": Self.sha256Hex(data),
                ]

                if !effectiveReadOnly && Self.isDocumentWritable(primary: url, coordinated: freshReadURL, coordinatedValues: values) {
                    let bookmark = try? url.bookmarkData(
                        options: .minimalBookmark,
                        includingResourceValuesForKeys: nil,
                        relativeTo: nil
                    )
                    result["token"] = self.storeSession(
                        DocumentSession(url: url, bookmark: bookmark, wasSecurityScoped: didStartScope)
                    )
                }
                payload = result
            } catch {
                failure = Self.mapError(error)
            }
        }

        Self.finishCoordinated(
            coordError: coordError,
            failure: failure,
            value: payload,
            accessorRan: accessorRan,
            fallbackCode: "ReadFailed",
            fallbackMessage: "could not read document",
            reply: reply
        )
    }

    private func saveDocument(token: String, expectedHash: String, newData: Data, reply: @escaping PluginReply) {
        guard let session = loadSession(token: token) else {
            reply(.failure(PluginFailure("InvalidToken", "reopen the original file to save changes")))
            return
        }

        var targetURL = session.url
        var didStartScope = targetURL.startAccessingSecurityScopedResource()
        if !didStartScope, session.wasSecurityScoped, let bookmark = session.bookmark {
            var isStale = false
            if let resolved = try? URL(
                resolvingBookmarkData: bookmark,
                options: [],
                relativeTo: nil,
                bookmarkDataIsStale: &isStale
            ) {
                targetURL = resolved
                didStartScope = targetURL.startAccessingSecurityScopedResource()
                if didStartScope {
                    let refreshedBookmark = isStale
                        ? ((try? targetURL.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil)) ?? bookmark)
                        : bookmark
                    updateSession(token: token, url: targetURL, bookmark: refreshedBookmark)
                }
            }
        }

        defer {
            if didStartScope { targetURL.stopAccessingSecurityScopedResource() }
        }

        var coordError: NSError?
        var failure: PluginFailure?
        var savedPayload: [String: Any]?
        var accessorRan = false

        let coordinator = NSFileCoordinator(filePresenter: nil)
        coordinator.coordinate(
            readingItemAt: targetURL,
            options: [],
            writingItemAt: targetURL,
            options: .forReplacing,
            error: &coordError
        ) { readURL, writeURL in
            accessorRan = true
            do {
                guard FileManager.default.fileExists(atPath: readURL.path) else {
                    throw DocumentError.notFound("original file no longer exists")
                }

                let (freshReadURL, values) = try Self.loadRegularFileValues(at: readURL)
                if !Self.isDocumentWritable(primary: targetURL, coordinated: freshReadURL, coordinatedValues: values) {
                    throw DocumentError.readOnly("file is read-only")
                }

                // Growth beyond 4 MiB guarantees the file changed since the <= 4 MiB snapshot.
                if let fileSize = values.fileSize, fileSize > Self.maxRawBytes {
                    throw DocumentError.changed
                }

                let currentData: Data
                do {
                    currentData = try Self.readBoundedData(from: freshReadURL, maxBytes: Self.maxRawBytes)
                } catch DocumentError.tooLarge {
                    throw DocumentError.changed
                }

                guard Self.sha256Hex(currentData) == expectedHash else {
                    throw DocumentError.changed
                }

                try newData.write(to: writeURL, options: [.atomic])
                savedPayload = ["sha256": Self.sha256Hex(newData)]
            } catch {
                failure = Self.mapError(error)
            }
        }

        Self.finishCoordinated(
            coordError: coordError,
            failure: failure,
            value: savedPayload,
            accessorRan: accessorRan,
            fallbackCode: "SaveFailed",
            fallbackMessage: "could not save document",
            reply: reply
        )
    }

    private static func finishCoordinated(
        coordError: NSError?,
        failure: PluginFailure?,
        value: Any?,
        accessorRan: Bool,
        fallbackCode: String,
        fallbackMessage: String,
        reply: @escaping PluginReply
    ) {
        if let coordError {
            reply(.failure(mapError(coordError)))
        } else if let failure {
            reply(.failure(failure))
        } else if let value {
            reply(.success(value))
        } else if !accessorRan {
            reply(.failure(PluginFailure(fallbackCode, "coordinated operation did not complete")))
        } else {
            reply(.failure(PluginFailure(fallbackCode, fallbackMessage)))
        }
    }

    // MARK: - Path Security Policy

    private static func classifyOpenPath(_ url: URL) -> PathPolicyResult {
        let lexical = normalizePath(url, resolveSymlinks: false)
        let resolved = normalizePath(url, resolveSymlinks: true)
        guard !lexical.isEmpty, !resolved.isEmpty, lexical != "/", resolved != "/" else {
            return .denied("invalid document path")
        }

        let fm = FileManager.default
        let homeURL = URL(fileURLWithPath: NSHomeDirectory(), isDirectory: true)
        let documentsURL = fm.urls(for: .documentDirectory, in: .userDomainMask).first
            ?? homeURL.appendingPathComponent("Documents", isDirectory: true)
        let inboxURL = documentsURL.appendingPathComponent("Inbox", isDirectory: true)
        let libraryURL = fm.urls(for: .libraryDirectory, in: .userDomainMask).first
            ?? homeURL.appendingPathComponent("Library", isDirectory: true)

        var forbidden: [DirectoryVariants] = [
            DirectoryVariants(Bundle.main.bundleURL),
            DirectoryVariants(libraryURL),
            DirectoryVariants(URL(fileURLWithPath: NSTemporaryDirectory(), isDirectory: true)),
            DirectoryVariants(documentsURL.appendingPathComponent(".Trash", isDirectory: true)),
        ]
        for optionalURL in [
            Bundle.main.resourceURL,
            fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first,
            fm.urls(for: .cachesDirectory, in: .userDomainMask).first,
        ].compactMap({ $0 }) {
            forbidden.append(DirectoryVariants(optionalURL))
        }
        for systemRoot in ["/System", "/usr", "/bin", "/sbin", "/etc", "/private/etc", "/dev", "/Applications", "/cores", "/Library"] {
            forbidden.append(DirectoryVariants(rawPath: systemRoot))
        }

        if forbidden.contains(where: { $0.contains(lexical, strict: false, caseInsensitive: true) || $0.contains(resolved, strict: false, caseInsensitive: true) }) {
            return .denied("cannot open private app or system file")
        }

        let home = DirectoryVariants(homeURL)
        let documents = DirectoryVariants(documentsURL)
        let inbox = DirectoryVariants(inboxURL)

        let inHome = home.contains(lexical, strict: false, caseInsensitive: true) ||
            home.contains(resolved, strict: false, caseInsensitive: true)

        if inHome {
            // Import-only Inbox files handed off by iOS: never writable, and
            // must not escape Inbox through a symlink.
            if inbox.contains(lexical, strict: true, caseInsensitive: true) {
                return inbox.contains(resolved, strict: true, caseInsensitive: true)
                    ? .allowed(readOnly: true)
                    : .denied("cannot open symlink escaping Inbox")
            }
            if inbox.contains(resolved, strict: true, caseInsensitive: true) {
                return .allowed(readOnly: true)
            }

            // User-visible documents inside the app's Documents directory
            // (outside Inbox and .Trash). Private app data lives in Library/tmp.
            if documents.contains(lexical, strict: true, caseInsensitive: false) &&
                documents.contains(resolved, strict: true, caseInsensitive: false) &&
                !inbox.contains(lexical, strict: false, caseInsensitive: true) &&
                !inbox.contains(resolved, strict: false, caseInsensitive: true) {
                return .allowed(readOnly: false)
            }

            return .denied("cannot open private app file")
        }

        return .allowed(readOnly: false)
    }

    private static func normalizePath(_ url: URL, resolveSymlinks: Bool) -> String {
        let standardized = url.standardizedFileURL
        var path: String
        if resolveSymlinks {
            if let canonical = try? standardized.resourceValues(forKeys: [.canonicalPathKey]).canonicalPath, !canonical.isEmpty {
                path = canonical
            } else {
                path = standardized.resolvingSymlinksInPath().standardizedFileURL.path
            }
        } else {
            path = standardized.path
        }
        while path.count > 1 && path.hasSuffix("/") {
            path.removeLast()
        }
        return path
    }

    // MARK: - Helpers

    private static func loadRegularFileValues(at url: URL) throws -> (URL, URLResourceValues) {
        var freshURL = url
        freshURL.removeAllCachedResourceValues()
        let values = try freshURL.resourceValues(forKeys: fileResourceKeys)
        if values.isDirectory == true || values.isPackage == true || values.isRegularFile == false {
            throw DocumentError.notRegularFile
        }
        return (freshURL, values)
    }

    private static func readBoundedData(from url: URL, maxBytes: Int) throws -> Data {
        let handle = try FileHandle(forReadingFrom: url)
        defer { try? handle.close() }

        var result = Data()
        while true {
            let toRead = min(readChunkSize, (maxBytes - result.count) + 1)
            guard let chunk = try handle.read(upToCount: toRead), !chunk.isEmpty else {
                break
            }
            if result.count + chunk.count > maxBytes {
                throw DocumentError.tooLarge
            }
            result.append(chunk)
        }
        return result
    }

    private static func isDocumentWritable(
        primary: URL,
        coordinated: URL,
        coordinatedValues: URLResourceValues
    ) -> Bool {
        if coordinatedValues.volumeIsReadOnly == true || coordinatedValues.isWritable == false {
            return false
        }
        if primary != coordinated {
            var freshPrimary = primary
            freshPrimary.removeAllCachedResourceValues()
            if let primaryValues = try? freshPrimary.resourceValues(forKeys: [.isWritableKey, .volumeIsReadOnlyKey]),
               primaryValues.volumeIsReadOnly == true || primaryValues.isWritable == false {
                return false
            }
        }
        return coordinatedValues.isWritable ?? FileManager.default.isWritableFile(atPath: coordinated.path)
    }

    private static func displayName(primary: URL, fallback: URL) -> String {
        for candidate in [primary.lastPathComponent, fallback.lastPathComponent] {
            if !candidate.isEmpty && candidate != "/" {
                return candidate
            }
        }
        return "Untitled"
    }

    private static func sha256Hex(_ data: Data) -> String {
        var digest = [UInt8](repeating: 0, count: Int(CC_SHA256_DIGEST_LENGTH))
        data.withUnsafeBytes { rawBuffer in
            if let baseAddress = rawBuffer.baseAddress, rawBuffer.count > 0 {
                _ = CC_SHA256(baseAddress, CC_LONG(rawBuffer.count), &digest)
            } else {
                var empty: UInt8 = 0
                _ = CC_SHA256(&empty, 0, &digest)
            }
        }
        return digest.map { String(format: "%02x", $0) }.joined()
    }

    private static func isValidSHA256Hex(_ value: String) -> Bool {
        guard value.count == 64 else { return false }
        return value.unicodeScalars.allSatisfy { s in
            (s.value >= 48 && s.value <= 57) || (s.value >= 97 && s.value <= 102)
        }
    }

    private static func makeSessionToken() -> String {
        var bytes = [UInt8](repeating: 0, count: 32)
        if SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess {
            return Data(bytes)
                .base64EncodedString()
                .replacingOccurrences(of: "+", with: "-")
                .replacingOccurrences(of: "/", with: "_")
                .replacingOccurrences(of: "=", with: "")
        }
        return UUID().uuidString + "-" + UUID().uuidString
    }

    private func storeSession(_ session: DocumentSession) -> String {
        sessionsLock.lock()
        defer { sessionsLock.unlock() }

        var token = Self.makeSessionToken()
        while sessions[token] != nil {
            token = Self.makeSessionToken()
        }
        sessions[token] = session
        sessionOrder.append(token)
        while sessionOrder.count > Self.maxSessions {
            let evicted = sessionOrder.removeFirst()
            sessions.removeValue(forKey: evicted)
        }
        return token
    }

    private func loadSession(token: String) -> DocumentSession? {
        sessionsLock.lock()
        defer { sessionsLock.unlock() }
        guard let session = sessions[token] else { return nil }
        if let idx = sessionOrder.firstIndex(of: token) {
            sessionOrder.remove(at: idx)
            sessionOrder.append(token)
        }
        return session
    }

    private func updateSession(token: String, url: URL, bookmark: Data?) {
        sessionsLock.lock()
        defer { sessionsLock.unlock() }
        guard var session = sessions[token] else { return }
        session.url = url
        session.bookmark = bookmark
        sessions[token] = session
    }

    private static func mapError(_ error: Error) -> PluginFailure {
        if let failure = error as? PluginFailure {
            return failure
        }
        if let docError = error as? DocumentError {
            switch docError {
            case .tooLarge: return PluginFailure("TooLarge", "file exceeds 4 MiB")
            case .changed: return PluginFailure("Changed", "file changed on disk since it was opened")
            case .readOnly(let msg): return PluginFailure("ReadOnly", msg)
            case .notRegularFile: return PluginFailure("Unsupported", "selected item is not a regular file")
            case .notFound(let msg): return PluginFailure("NotFound", msg)
            }
        }

        let nsError = error as NSError
        if nsError.domain == NSCocoaErrorDomain {
            switch CocoaError.Code(rawValue: nsError.code) {
            case .fileReadNoSuchFile, .fileNoSuchFile: return PluginFailure("NotFound", nsError.localizedDescription)
            case .fileReadNoPermission, .fileWriteNoPermission: return PluginFailure("PermissionDenied", nsError.localizedDescription)
            case .fileWriteVolumeReadOnly: return PluginFailure("ReadOnly", nsError.localizedDescription)
            case .fileWriteOutOfSpace: return PluginFailure("NoSpace", nsError.localizedDescription)
            default: break
            }
        }
        if nsError.domain == NSPOSIXErrorDomain,
           let code = Int32(exactly: nsError.code),
           let posix = POSIXErrorCode(rawValue: code) {
            switch posix {
            case .ENOENT: return PluginFailure("NotFound", nsError.localizedDescription)
            case .EACCES, .EPERM: return PluginFailure("PermissionDenied", nsError.localizedDescription)
            case .EROFS: return PluginFailure("ReadOnly", nsError.localizedDescription)
            case .ENOSPC: return PluginFailure("NoSpace", nsError.localizedDescription)
            case .EISDIR: return PluginFailure("Unsupported", nsError.localizedDescription)
            default: break
            }
        }
        return PluginFailure("IOError", nsError.localizedDescription)
    }
}
