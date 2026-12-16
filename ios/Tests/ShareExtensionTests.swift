import Darwin
import Foundation
import UniformTypeIdentifiers

// Standalone regression test suite for ShareExtension's UIKit-free extraction engine
// (`SharePayloadExtractor` + `ShareExtensionHandoff` + `ShareExtension-Info.plist`).
// Run via `scripts/test-ios-share-extension.sh`.

private var passedTests = 0
private var failedTests = 0

private func expect(_ condition: @autoclosure () throws -> Bool, _ message: String, file: StaticString = #file, line: UInt = #line) {
    do {
        if try !condition() {
            fputs("  FAIL [\(file):\(line)]: \(message)\n", stderr)
            failedTests += 1
        }
    } catch {
        fputs("  FAIL [\(file):\(line)]: \(message) (threw: \(error))\n", stderr)
        failedTests += 1
    }
}

private func runTest(_ name: String, _ body: () async throws -> Void) async {
    let beforeFailures = failedTests
    do {
        try await body()
    } catch {
        fputs("  FAIL [\(name)]: unexpected throw: \(error)\n", stderr)
        failedTests += 1
    }
    if failedTests == beforeFailures {
        passedTests += 1
        print("PASS: \(name)")
    } else {
        print("FAIL: \(name)")
    }
    fflush(stdout)
}

private func makeSampleZipData(tag: String = "wechat") -> Data {
    // Minimal ZIP local file header magic (`PK\x03\x04`) + identifiable payload bytes.
    var data = Data([0x50, 0x4B, 0x03, 0x04, 0x14, 0x00, 0x00, 0x00, 0x00, 0x00])
    data.append(Data("mock-zip-payload-\(tag)".utf8))
    return data
}

private func makeTempSandbox() throws -> (root: URL, filesDir: URL, stagingDir: URL, forbiddenDir: URL) {
    let fm = FileManager.default
    let root = fm.temporaryDirectory.appendingPathComponent("mgy-share-ext-test-\(UUID().uuidString)", isDirectory: true)
    let filesDir = root.appendingPathComponent("inbox/files", isDirectory: true)
    let stagingDir = root.appendingPathComponent("wechat_staging", isDirectory: true)
    let forbiddenDir = root.appendingPathComponent("forbidden_app_group", isDirectory: true)
    try fm.createDirectory(at: filesDir, withIntermediateDirectories: true)
    try fm.createDirectory(at: stagingDir, withIntermediateDirectories: true)
    try fm.createDirectory(at: forbiddenDir, withIntermediateDirectories: true)
    return (root, filesDir, stagingDir, forbiddenDir)
}

private func makeConfig(forbiddenDir: URL, maxCopyBytes: Int64 = ShareExtensionHandoff.maxCopyBytes) -> SharePayloadExtractor.ExtractionConfig {
    var prefixes = SharePayloadExtractor.defaultForbiddenSymlinkPrefixes()
    prefixes.append(forbiddenDir.resolvingSymlinksInPath().standardizedFileURL.path)
    return SharePayloadExtractor.ExtractionConfig(
        maxCopyBytes: maxCopyBytes,
        forbiddenSymlinkPrefixes: prefixes
    )
}

private func readStoredBytes(_ entry: ShareExtensionHandoff.FileEntry, in filesDir: URL) throws -> Data {
    try Data(contentsOf: filesDir.appendingPathComponent(entry.storedName))
}

@main
struct ShareExtensionTestRunner {
    static func main() async {
        // 1. Standard WeChat zip via NSItemProvider(contentsOf:)
        await runTest("1. Standard WeChat zip via NSItemProvider(contentsOf:)") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "standard")
            let src = env.stagingDir.appendingPathComponent("聊天记录_20261215_060900.zip")
            try zipBytes.write(to: src)

            let provider = NSItemProvider(contentsOf: src)!
            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file, got \(result)")
                return
            }
            expect(entry.originalName == "聊天记录_20261215_060900.zip", "filename preserved: \(entry.originalName)")
            expect(!entry.isImage, "zip must not be image")
            expect(idx == 1, "fileIndex incremented")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "zip bytes match verbatim")
        }

        // 2. WeChat cross-app staging symlink -> dereferenced safely into a regular file
        await runTest("2. Safe cross-app staging symlink dereferenced to regular file") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "symlink")
            let realZip = env.stagingDir.appendingPathComponent("real_wechat_export.zip")
            try zipBytes.write(to: realZip)
            let linkZip = env.stagingDir.appendingPathComponent("转发压缩包.zip")
            try FileManager.default.createSymbolicLink(at: linkZip, withDestinationURL: realZip)

            let provider = NSItemProvider(item: linkZip as NSURL, typeIdentifier: UTType.fileURL.identifier)
            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file for safe symlink, got \(result)")
                return
            }
            let copiedURL = env.filesDir.appendingPathComponent(entry.storedName)
            let attrs = try FileManager.default.attributesOfItem(atPath: copiedURL.path)
            expect((attrs[.type] as? FileAttributeType) == .typeRegular, "destination must be regular file, not symlink")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "bytes match")
        }

        // 3. Unreadable direct fileURL falls back to public.zip-archive representation & preserves filename
        await runTest("3. Unreadable fileURL falls back to public.zip-archive preserving filename") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "sandbox-fallback")
            let unreachableURL = env.stagingDir.appendingPathComponent("nonexistent_container/微信转发资料.zip")
            let stagedTemp = env.stagingDir.appendingPathComponent("temp_materialized.zip")
            try zipBytes.write(to: stagedTemp)

            let provider = NSItemProvider()
            provider.registerDataRepresentation(forTypeIdentifier: UTType.fileURL.identifier, visibility: .all) { completion in
                completion(unreachableURL.dataRepresentation, nil)
                return nil
            }
            provider.registerFileRepresentation(forTypeIdentifier: "public.zip-archive", fileOptions: [], visibility: .all) { completion in
                completion(stagedTemp, false, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file fallback, got \(result)")
                return
            }
            expect(entry.originalName == "微信转发资料.zip", "original filename preserved from unreachable fileURL, got \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "zip payload bytes intact")
        }

        // 4. com.pkware.zip-archive ONLY (no fileURL, no suggestedName) -> still gets .zip extension
        await runTest("4. com.pkware.zip-archive without suggestedName still appends .zip") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "pkware")
            let provider = NSItemProvider()
            provider.registerDataRepresentation(forTypeIdentifier: "com.pkware.zip-archive", visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file for com.pkware.zip-archive, got \(result)")
                return
            }
            expect(entry.originalName.lowercased().hasSuffix(".zip"), "must have .zip extension, got \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "zip bytes match")
        }

        // 5. public.plain-text registered BEFORE public.zip-archive alongside unreadable fileURL
        await runTest("5. Archive UTI prioritized over earlier public.plain-text in fileURL fallback") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "priority-over-text")
            let unreachableURL = env.stagingDir.appendingPathComponent("missing/report.zip")
            let provider = NSItemProvider()
            provider.registerDataRepresentation(forTypeIdentifier: UTType.plainText.identifier, visibility: .all) { completion in
                completion(Data("report.zip".utf8), nil)
                return nil
            }
            provider.registerDataRepresentation(forTypeIdentifier: "public.zip-archive", visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }
            provider.registerDataRepresentation(forTypeIdentifier: UTType.fileURL.identifier, visibility: .all) { completion in
                completion(unreachableURL.dataRepresentation, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file, got \(result)")
                return
            }
            expect(entry.originalName == "report.zip", "filename preserved: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "must extract zip bytes, not plain-text stub")
        }

        // 6. public.zip-archive + public.plain-text WITHOUT fileURL -> Step 5a extracts zip before Step 7 plainText
        await runTest("6. Archive without fileURL takes precedence over accompanying plain-text") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "archive-before-text")
            let provider = NSItemProvider()
            provider.suggestedName = "群聊记录.zip"
            provider.registerDataRepresentation(forTypeIdentifier: UTType.plainText.identifier, visibility: .all) { completion in
                completion(Data("群聊记录.zip".utf8), nil)
                return nil
            }
            provider.registerDataRepresentation(forTypeIdentifier: "public.zip-archive", visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file instead of .text, got \(result)")
                return
            }
            expect(entry.originalName == "群聊记录.zip", "suggestedName preserved: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "zip bytes match")
        }

        // 7. public.archive ONLY (does NOT conform to public.data!)
        await runTest("7. Generic public.archive (non-public.data) succeeds") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "generic-archive")
            let src = env.stagingDir.appendingPathComponent("wechat_bundle.zip")
            try zipBytes.write(to: src)

            let provider = NSItemProvider()
            provider.registerFileRepresentation(forTypeIdentifier: UTType.archive.identifier, fileOptions: [], visibility: .all) { completion in
                completion(src, false, nil)
                return nil
            }
            expect(!provider.hasItemConformingToTypeIdentifier(UTType.data.identifier), "precondition: public.archive does not conform to public.data")

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file for public.archive, got \(result)")
                return
            }
            expect(entry.originalName == "wechat_bundle.zip", "filename: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "bytes match")
        }

        // 8. Custom undeclared third-party UTI (e.g. com.tencent.xin.zip-file) where UTType(id) == nil
        await runTest("8. Undeclared custom third-party UTI succeeds via Step 8") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "custom-uti")
            let customUTI = "com.tencent.xin.zip-file"
            expect(UTType(customUTI) == nil, "precondition: custom UTI is unknown to UniformTypeIdentifiers")

            let provider = NSItemProvider()
            provider.suggestedName = "转发附件.zip"
            provider.registerDataRepresentation(forTypeIdentifier: customUTI, visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file for custom UTI, got \(result)")
                return
            }
            expect(entry.originalName == "转发附件.zip", "filename preserved: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "bytes match")
        }

        // 9. Multi-UTI iteration: first candidate fails, second candidate (com.pkware.zip-archive) succeeds
        await runTest("9. Failing first UTI falls through to working second UTI") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "second-candidate")
            let provider = NSItemProvider()
            provider.suggestedName = "second_try.zip"
            provider.registerDataRepresentation(forTypeIdentifier: "com.example.broken-archive", visibility: .all) { completion in
                completion(nil, NSError(domain: "TestErr", code: -42))
                return nil
            }
            provider.registerDataRepresentation(forTypeIdentifier: "com.pkware.zip-archive", visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file from second UTI, got \(result)")
                return
            }
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "bytes match")
        }

        // 10. Legacy loadItem provider for com.pkware.zip-archive
        await runTest("10. Legacy registerItem(URL) on com.pkware.zip-archive succeeds") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "legacy-item")
            let src = env.stagingDir.appendingPathComponent("legacy_wechat.zip")
            try zipBytes.write(to: src)

            let provider = NSItemProvider()
            provider.registerItem(forTypeIdentifier: "com.pkware.zip-archive") { completion, _, _ in
                completion?(src as NSURL, nil)
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file from legacy registerItem, got \(result)")
                return
            }
            expect(entry.originalName == "legacy_wechat.zip", "filename preserved: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "bytes match")
        }

        // 11. URL-text stub guard prevents corrupt 33-byte fake .zip when public.file-url is unreadable
        await runTest("11. URL-text stub guard rejects 'file:///...' text pretending to be zip bytes") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let unreachableURL = env.stagingDir.appendingPathComponent("missing/secret.zip")
            let provider = NSItemProvider(item: unreachableURL as NSURL, typeIdentifier: UTType.fileURL.identifier)
            let diagnostics = SharePayloadExtractor.DiagnosticRecorder()

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir),
                diagnostics: diagnostics
            )
            expect(result == .none, "must reject URL-text stub instead of saving fake 33-byte zip, got \(result)")
            let writtenFiles = (try? FileManager.default.contentsOfDirectory(atPath: env.filesDir.path)) ?? []
            expect(writtenFiles.isEmpty, "no corrupt stub file left on disk, found \(writtenFiles)")
            expect(diagnostics.events.contains(where: { $0.contains("stub") }), "diagnostic records stub rejection: \(diagnostics.events)")
        }

        // 12. URL-text stub pointing to a DIFFERENT readable file recovers the real zip
        await runTest("12. URL-text stub pointing to readable target recovers real zip bytes") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "stub-redirect")
            let realZip = env.stagingDir.appendingPathComponent("actual_payload.zip")
            try zipBytes.write(to: realZip)

            let provider = NSItemProvider()
            provider.registerDataRepresentation(forTypeIdentifier: UTType.data.identifier, visibility: .all) { completion in
                completion(realZip.dataRepresentation, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file recovered via stub URL, got \(result)")
                return
            }
            expect(entry.originalName == "actual_payload.zip", "filename recovered: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "real zip bytes copied")
        }

        // 13. file:// URL delivered under public.url (without public.file-url) + plain-text
        await runTest("13. file:// URL under public.url extracts file before plain-text") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "public-url-file")
            let src = env.stagingDir.appendingPathComponent("url_wrapped.zip")
            try zipBytes.write(to: src)

            let provider = NSItemProvider()
            provider.registerItem(forTypeIdentifier: UTType.url.identifier) { completion, _, _ in
                completion?(src as NSURL, nil)
            }
            provider.registerDataRepresentation(forTypeIdentifier: UTType.plainText.identifier, visibility: .all) { completion in
                completion(Data("url_wrapped.zip".utf8), nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file from public.url fileURL, got \(result)")
                return
            }
            expect(entry.originalName == "url_wrapped.zip", "filename preserved: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "bytes match")
        }

        // 14. Long Chinese .zip filename stays <= 255 UTF-8 bytes and preserves .zip extension
        await runTest("14. Long Chinese zip filename respects UTF-8 byte cap and preserves .zip") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let longName = String(repeating: "微信聊天记录归档", count: 14) + ".zip" // 112 chars, 340 bytes
            let sanitized = SharePayloadExtractor.sanitizeFileName(longName, defaultStem: "file", fallbackExtension: "zip")
            expect(sanitized.hasSuffix(".zip"), "extension preserved: \(sanitized)")
            expect(sanitized.count <= 100, "char count <= 100, got \(sanitized.count)")
            expect(sanitized.utf8.count <= 220, "UTF-8 byte count <= 220, got \(sanitized.utf8.count)")
            expect("19-\(sanitized)".utf8.count <= 255, "storedName fits POSIX NAME_MAX")

            let zipBytes = makeSampleZipData(tag: "long-cjk")
            let provider = NSItemProvider()
            provider.suggestedName = longName
            provider.registerDataRepresentation(forTypeIdentifier: "public.zip-archive", visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }
            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file for long CJK zip, got \(result)")
                return
            }
            expect(entry.storedName.utf8.count <= 255, "storedName UTF-8 bytes <= 255")
            expect(entry.originalName.hasSuffix(".zip"), "originalName keeps .zip")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "bytes match")
        }

        // 15. Security: unsafe symlinks to /etc or forbidden App Group dir are blocked
        await runTest("15. Security: unsafe symlinks to /etc and App Group are strictly blocked") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let secretFile = env.forbiddenDir.appendingPathComponent("tokens.json")
            try Data("{\"secret\":true}".utf8).write(to: secretFile)
            let evilLink1 = env.stagingDir.appendingPathComponent("evil_group.zip")
            try FileManager.default.createSymbolicLink(at: evilLink1, withDestinationURL: secretFile)

            let evilLink2 = env.stagingDir.appendingPathComponent("evil_etc.zip")
            try FileManager.default.createSymbolicLink(at: evilLink2, withDestinationURL: URL(fileURLWithPath: "/etc/hosts"))

            let cfg = makeConfig(forbiddenDir: env.forbiddenDir)
            expect(!SharePayloadExtractor.isSafeSymlinkTarget(secretFile, forbiddenPrefixes: cfg.forbiddenSymlinkPrefixes), "App Group target blocked")
            expect(!SharePayloadExtractor.isSafeSymlinkTarget(URL(fileURLWithPath: "/etc/hosts"), forbiddenPrefixes: cfg.forbiddenSymlinkPrefixes), "/etc/hosts blocked")

            let res1 = SharePayloadExtractor.streamCopyValidatedRegularFile(
                from: evilLink1, destDir: env.filesDir, index: 0, displayName: "evil_group.zip", isImage: false, config: cfg
            )
            let res2 = SharePayloadExtractor.streamCopyValidatedRegularFile(
                from: evilLink2, destDir: env.filesDir, index: 1, displayName: "evil_etc.zip", isImage: false, config: cfg
            )
            expect(res1 == nil, "evil App Group symlink rejected")
            expect(res2 == nil, "evil /etc/hosts symlink rejected")
            let writtenFiles = (try? FileManager.default.contentsOfDirectory(atPath: env.filesDir.path)) ?? []
            expect(writtenFiles.isEmpty, "zero files written for blocked symlinks")
        }

        // 16. Security & Limits: directories and 0-byte files rejected; oversized files return placeholder
        await runTest("16. Directories & empty files rejected; oversized files return oversizedBytes") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let dirURL = env.stagingDir.appendingPathComponent("folder.zip", isDirectory: true)
            try FileManager.default.createDirectory(at: dirURL, withIntermediateDirectories: true)
            let emptyURL = env.stagingDir.appendingPathComponent("empty.zip")
            try Data().write(to: emptyURL)
            let bigURL = env.stagingDir.appendingPathComponent("big.zip")
            try Data(repeating: 0x41, count: 2048).write(to: bigURL)

            let cfg = makeConfig(forbiddenDir: env.forbiddenDir, maxCopyBytes: 1024)
            let dirEntry = SharePayloadExtractor.streamCopyValidatedRegularFile(
                from: dirURL, destDir: env.filesDir, index: 0, displayName: "folder.zip", isImage: false, config: cfg
            )
            expect(dirEntry == nil, "directory must be rejected")

            let emptyEntry = SharePayloadExtractor.streamCopyValidatedRegularFile(
                from: emptyURL, destDir: env.filesDir, index: 1, displayName: "empty.zip", isImage: false, config: cfg
            )
            expect(emptyEntry == nil, "0-byte file must be rejected")

            let bigEntry = SharePayloadExtractor.streamCopyValidatedRegularFile(
                from: bigURL, destDir: env.filesDir, index: 2, displayName: "big.zip", isImage: false, config: cfg
            )
            expect(bigEntry?.storedName == "", "oversized entry has empty storedName")
            expect(bigEntry?.oversizedBytes == 2048, "oversizedBytes reported accurately")
            let writtenFiles = (try? FileManager.default.contentsOfDirectory(atPath: env.filesDir.path)) ?? []
            expect(writtenFiles.isEmpty, "no file copied for directory/empty/oversized")
        }

        // 17. Non-regression: web URL, plain text, HTML stripping, and mergeTextSegments
        await runTest("17. Non-regression: web URL, plain text, and offline HTML extraction") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let webProvider = NSItemProvider(item: URL(string: "https://example.com/article?id=1")! as NSURL, typeIdentifier: UTType.url.identifier)
            var idx = 0
            let webRes = await SharePayloadExtractor.extractProvider(
                webProvider, filesDir: env.filesDir, fileIndex: &idx, canAddFile: true
            )
            expect(webRes == .text(text: nil, url: "https://example.com/article?id=1"), "web URL extracted cleanly: \(webRes)")

            let textProvider = NSItemProvider(object: "Hello Multigravity" as NSString)
            let textRes = await SharePayloadExtractor.extractProvider(
                textProvider, filesDir: env.filesDir, fileIndex: &idx, canAddFile: true
            )
            expect(textRes == .text(text: "Hello Multigravity", url: nil), "plain text extracted cleanly: \(textRes)")

            let stripped = SharePayloadExtractor.stripHTMLToPlainText("<script>alert(1)</script><p>Line &amp; 1</p><br><div>Line &#65;</div>")
            expect(stripped == "Line & 1\n\nLine A", "offline HTML stripping works: \(stripped)")
        }

        // 18. File representation registered directly under public.file-url with real zip bytes succeeds
        await runTest("18. Real zip bytes provided via public.file-url fileRepresentation succeed") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "direct-fileurl-rep")
            let src = env.stagingDir.appendingPathComponent("直接载荷.zip")
            try zipBytes.write(to: src)

            let provider = NSItemProvider()
            provider.suggestedName = "直接载荷.zip"
            provider.registerFileRepresentation(forTypeIdentifier: UTType.fileURL.identifier, fileOptions: [], visibility: .all) { completion in
                completion(src, false, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file from public.file-url fileRepresentation, got \(result)")
                return
            }
            expect(entry.originalName == "直接载荷.zip", "filename preserved: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "zip bytes match")
        }

        // 19. ShareExtension-Info.plist activation rule parses and matches archive/zip UTIs
        await runTest("19. ShareExtension-Info.plist activation rule validates archive & zip UTIs") {
            let cwd = URL(fileURLWithPath: FileManager.default.currentDirectoryPath)
            let plistURL = cwd.appendingPathComponent("ios/ShareExtension-Info.plist")
            let data = try Data(contentsOf: plistURL)
            let raw = try PropertyListSerialization.propertyList(from: data, format: nil) as? [String: Any]
            let nsExt = raw?["NSExtension"] as? [String: Any]
            let attrs = nsExt?["NSExtensionAttributes"] as? [String: Any]
            guard let rule = attrs?["NSExtensionActivationRule"] as? String else {
                expect(false, "NSExtensionActivationRule missing from ShareExtension-Info.plist")
                return
            }
            expect(rule.contains("\"public.archive\""), "rule contains public.archive")
            expect(rule.contains("\"public.zip-archive\""), "rule contains public.zip-archive")
            expect(rule.contains("\"com.pkware.zip-archive\""), "rule contains com.pkware.zip-archive")
            expect(rule.contains("\"public.file-url\""), "rule contains public.file-url")
            expect(rule.contains("\"public.data\""), "rule contains public.data")
        }

        // 20. Redacted diagnostic report write & clear
        await runTest("20. Diagnostic report writes redacted JSON and clears cleanly") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let diagURL = env.root.appendingPathComponent(ShareExtensionHandoff.diagnosticFileName)
            let rec = SharePayloadExtractor.DiagnosticRecorder()
            rec.record("provider types=[public.zip-archive,public.file-url] suggestedExt=zip")
            rec.record("step4.fell_through")

            SharePayloadExtractor.writeDiagnosticReport(to: diagURL, itemCount: 1, attachmentCount: 1, recorder: rec)
            let data = try Data(contentsOf: diagURL)
            let decoder = JSONDecoder()
            decoder.dateDecodingStrategy = .iso8601
            let decoded = try decoder.decode(SharePayloadExtractor.DiagnosticReport.self, from: data)
            expect(decoded.itemCount == 1 && decoded.attachmentCount == 1, "counts preserved")
            expect(decoded.events.count == 2, "events preserved")

            SharePayloadExtractor.clearDiagnosticReport(at: diagURL)
            expect(!FileManager.default.fileExists(atPath: diagURL.path), "clear removes diagnostic file")
        }

        // 21. REGRESSION: Darwin /private prefix (mirrors real iOS App Group /private/var/mobile/...)
        // `URL.standardizedFileURL` strips `/private` on existing directories while keeping `/private`
        // on not-yet-created child files, which previously caused every ShareExtension & ShareInbox
        // file copy on real iOS devices to fail containment checks!
        await runTest("21. Darwin /private prefix destDir (real iOS App Group path) extracts zip cleanly & blocks escapes") {
            let fm = FileManager.default
            let privateRoot = URL(fileURLWithPath: "/private/tmp/mgy-private-test-\(UUID().uuidString)", isDirectory: true)
            let privateFilesDir = privateRoot.appendingPathComponent("ShareExtensionInbox/batch/files", isDirectory: true)
            let privateStagingDir = privateRoot.appendingPathComponent("wechat", isDirectory: true)
            try fm.createDirectory(at: privateFilesDir, withIntermediateDirectories: true)
            try fm.createDirectory(at: privateStagingDir, withIntermediateDirectories: true)
            defer { try? fm.removeItem(at: privateRoot) }

            // Verify precondition: Foundation's raw standardizedFileURL exhibits the Darwin /private mismatch here.
            let uncreatedTarget = privateFilesDir.appendingPathComponent("0-wechat.zip")
            expect(
                privateFilesDir.standardizedFileURL.path != uncreatedTarget.deletingLastPathComponent().standardizedFileURL.path
                    || privateFilesDir.path.hasPrefix("/private/tmp/"),
                "test root lives under /private/tmp"
            )
            expect(ShareExtensionHandoff.isPathContained(uncreatedTarget, inside: privateFilesDir, resolveSymlinks: false), "uncreated file under /private/tmp is contained (lexical)")
            expect(ShareExtensionHandoff.isPathContained(uncreatedTarget, inside: privateFilesDir, resolveSymlinks: true), "uncreated file under /private/tmp is contained (resolved)")

            // Traversal, sibling prefix, and dangling symlink escapes must all be rejected.
            let traversalURL = privateFilesDir.appendingPathComponent("../escape.zip")
            let siblingDir = privateRoot.appendingPathComponent("ShareExtensionInbox/batch/files2", isDirectory: true)
            let siblingURL = siblingDir.appendingPathComponent("escape.zip")
            let danglingLink = privateFilesDir.appendingPathComponent("dangling.zip")
            try fm.createSymbolicLink(at: danglingLink, withDestinationURL: URL(fileURLWithPath: "/private/etc/nonexistent_secret"))
            expect(!ShareExtensionHandoff.isPathContained(traversalURL, inside: privateFilesDir, resolveSymlinks: false), "traversal blocked")
            expect(!ShareExtensionHandoff.isPathContained(siblingURL, inside: privateFilesDir, resolveSymlinks: false), "sibling prefix blocked")
            expect(!ShareExtensionHandoff.isPathContained(danglingLink, inside: privateFilesDir, resolveSymlinks: true), "dangling symlink escape blocked")
            try? fm.removeItem(at: danglingLink)

            // End-to-end stream copy AND data-representation copy into /private/tmp destDir
            let zipBytes = makeSampleZipData(tag: "ios-private-var")
            let srcZip = privateStagingDir.appendingPathComponent("微信转发压缩包.zip")
            try zipBytes.write(to: srcZip)

            let provider1 = NSItemProvider(contentsOf: srcZip)!
            var idx = 0
            let res1 = await SharePayloadExtractor.extractProvider(
                provider1,
                filesDir: privateFilesDir,
                fileIndex: &idx,
                canAddFile: true
            )
            guard case .file(let entry1) = res1 else {
                expect(false, "expected .file via streamCopy under /private/tmp, got \(res1)")
                return
            }
            expect(entry1.originalName == "微信转发压缩包.zip", "filename preserved: \(entry1.originalName)")
            expect(try readStoredBytes(entry1, in: privateFilesDir) == zipBytes, "streamCopy bytes match under /private/tmp")

            let provider2 = NSItemProvider()
            provider2.suggestedName = "data_only.zip"
            provider2.registerDataRepresentation(forTypeIdentifier: "public.zip-archive", visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }
            let res2 = await SharePayloadExtractor.extractProvider(
                provider2,
                filesDir: privateFilesDir,
                fileIndex: &idx,
                canAddFile: true
            )
            guard case .file(let entry2) = res2 else {
                expect(false, "expected .file via writeData under /private/tmp, got \(res2)")
                return
            }
            expect(try readStoredBytes(entry2, in: privateFilesDir) == zipBytes, "writeData bytes match under /private/tmp")
        }

        // 22. Security: isSafeSymlinkTarget blocks /private/var <-> /var consistently
        await runTest("22. isSafeSymlinkTarget normalizes /private/var and /var consistently") {
            let forbidden = ["/private/var/mobile/Containers/Shared/AppGroup/TEST-GROUP"]
            expect(
                !SharePayloadExtractor.isSafeSymlinkTarget(
                    URL(fileURLWithPath: "/var/mobile/Containers/Shared/AppGroup/TEST-GROUP/secret.json"),
                    forbiddenPrefixes: forbidden
                ),
                "/var target matches /private/var forbidden prefix"
            )
            expect(
                !SharePayloadExtractor.isSafeSymlinkTarget(
                    URL(fileURLWithPath: "/private/var/mobile/Containers/Shared/AppGroup/TEST-GROUP/secret.json"),
                    forbiddenPrefixes: ["/var/mobile/Containers/Shared/AppGroup/TEST-GROUP"]
                ),
                "/private/var target matches /var forbidden prefix"
            )
        }

        // 23. Security: direct regular file inside forbidden directory is blocked (cannot bypass symlink check)
        await runTest("23. Direct regular file inside forbidden directory is blocked") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let secretFile = env.forbiddenDir.appendingPathComponent("quota_widget_config.json")
            try Data("{\"deviceToken\":\"secret\"}".utf8).write(to: secretFile)

            let provider = NSItemProvider(item: secretFile as NSURL, typeIdentifier: UTType.fileURL.identifier)
            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            expect(result == .none, "direct forbidden regular file must be blocked, got \(result)")
            let writtenFiles = (try? FileManager.default.contentsOfDirectory(atPath: env.filesDir.path)) ?? []
            expect(writtenFiles.isEmpty, "no secret file copied to handoff dir")
        }

        // 24. Security: parent-directory symlink pointing into forbidden directory is blocked
        await runTest("24. Parent-directory symlink pointing into forbidden directory is blocked") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let secretFile = env.forbiddenDir.appendingPathComponent("credentials.json")
            try Data("{\"e2eeKeyB64\":\"topsecret\"}".utf8).write(to: secretFile)

            let parentLink = env.stagingDir.appendingPathComponent("linked_dir")
            try FileManager.default.createSymbolicLink(at: parentLink, withDestinationURL: env.forbiddenDir)
            let nestedRegularFile = parentLink.appendingPathComponent("credentials.json")

            let provider = NSItemProvider(item: nestedRegularFile as NSURL, typeIdentifier: UTType.fileURL.identifier)
            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            expect(result == .none, "parent-directory symlink into forbidden dir must be blocked, got \(result)")
            let writtenFiles = (try? FileManager.default.contentsOfDirectory(atPath: env.filesDir.path)) ?? []
            expect(writtenFiles.isEmpty, "no secret file copied via parent symlink")
        }

        // 25. REGRESSION: raw binary zip bytes registered under public.url must be classified as
        // non-URL binary data (never passed to loadObject(ofClass: URL.self) — which crashes on
        // macOS 26 / iOS 26 with `object was not initialized` — and never misparsed as a web URL).
        await runTest("25. Raw binary zip under public.url is rejected without loadObject crash or fake web URL") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "binary-public-url")
            let provider = NSItemProvider()
            provider.registerDataRepresentation(forTypeIdentifier: UTType.url.identifier, visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }

            let loaded = await SharePayloadExtractor.loadURL(
                provider: provider,
                typeIdentifier: UTType.url.identifier
            )
            expect(loaded == nil, "binary zip bytes under public.url must not parse as a URL, got \(String(describing: loaded))")

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            if case .text(_, let url) = result, url != nil {
                expect(false, "binary zip bytes must not be misclassified as a web URL: \(result)")
            }

            let goodNSURL = NSURL(fileURLWithPath: "/tmp/valid_archive.zip")
            let bridged = SharePayloadExtractor.safeURL(from: goodNSURL)
            expect(bridged?.isFileURL == true && bridged?.lastPathComponent == "valid_archive.zip", "valid NSURL bridges cleanly: \(String(describing: bridged))")
            expect(SharePayloadExtractor.safeURL(from: "not-a-url" as NSString) == nil, "non-NSURL object returns nil")
        }

        // 26. REGRESSION: raw binary zip registered via registerDataRepresentation under public.file-url
        // must bypass loadObject(ofClass: URL.self) and extract the zip bytes directly.
        await runTest("26. Raw binary zip via public.file-url dataRepresentation succeeds without loadObject crash") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let zipBytes = makeSampleZipData(tag: "direct-fileurl-data-rep")
            let provider = NSItemProvider()
            provider.suggestedName = "二进制载荷.zip"
            provider.registerDataRepresentation(forTypeIdentifier: UTType.fileURL.identifier, visibility: .all) { completion in
                completion(zipBytes, nil)
                return nil
            }

            let diagnostics = SharePayloadExtractor.DiagnosticRecorder()
            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir),
                diagnostics: diagnostics
            )
            guard case .file(let entry) = result else {
                expect(false, "expected .file from public.file-url dataRepresentation, got \(result)")
                return
            }
            expect(entry.originalName == "二进制载荷.zip", "filename preserved: \(entry.originalName)")
            expect(try readStoredBytes(entry, in: env.filesDir) == zipBytes, "zip bytes match")
            expect(diagnostics.events.contains("step4.itemURL=binary_data"), "recorded binary_data guard: \(diagnostics.events)")
            expect(!diagnostics.events.contains(where: { $0.hasPrefix("step4.objURL") }), "must skip loadObject on binary_data: \(diagnostics.events)")
        }

        // 27. REGRESSION: 0-byte public.file-url fileRepresentation falling through Step 4 to Step 6 (public.url)
        // must not crash in loadObject(ofClass: URL.self) and must return .none cleanly.
        await runTest("27. Empty public.file-url fileRepresentation fallthrough to Step 6 returns .none safely") {
            let env = try makeTempSandbox()
            defer { try? FileManager.default.removeItem(at: env.root) }

            let emptyFile = env.stagingDir.appendingPathComponent("empty_payload.zip")
            try Data().write(to: emptyFile)

            let provider = NSItemProvider()
            provider.suggestedName = "empty_payload.zip"
            provider.registerFileRepresentation(forTypeIdentifier: UTType.fileURL.identifier, fileOptions: [], visibility: .all) { completion in
                completion(emptyFile, false, nil)
                return nil
            }

            var idx = 0
            let result = await SharePayloadExtractor.extractProvider(
                provider,
                filesDir: env.filesDir,
                fileIndex: &idx,
                canAddFile: true,
                config: makeConfig(forbiddenDir: env.forbiddenDir)
            )
            expect(result == .none, "0-byte fileRepresentation should fall through cleanly to .none, got \(result)")
        }

        print("\nSummary: \(passedTests) passed, \(failedTests) failed")
        if failedTests > 0 {
            exit(1)
        }
    }
}
