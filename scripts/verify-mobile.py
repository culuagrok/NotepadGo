"""Check the actual mobile packages before uploading them to Actions."""

import plistlib
import struct
import sys
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile


def check(condition, message):
    if not condition:
        raise SystemExit(message)


def verify_android(folder):
    apk, = folder.glob("*.apk")
    bundle, = folder.glob("*.aab")
    with ZipFile(apk) as z:
        check(z.testzip() is None, "Corrupt APK")
        libs = [i for i in z.infolist() if i.filename.endswith(".so")]
        check({i.filename.split("/")[1] for i in libs} == {"arm64-v8a"}, "Expected ARM64 APK")
        check(all(i.compress_type == ZIP_DEFLATED for i in libs), "Uncompressed native library")
    with ZipFile(bundle) as z:
        check(z.testzip() is None, "Corrupt AAB")
        abis = {p.split("/")[2] for p in z.namelist() if p.endswith("/libmygoapp.so")}
        check(abis == {"arm64-v8a", "armeabi-v7a", "x86_64"}, "Missing ABI in AAB")
    print(f"Verified three-ABI AAB and compressed ARM64 APK ({apk.stat().st_size / 2**20:.2f} MiB)")


def verify_ios(folder):
    ipa, = folder.glob("*.ipa")
    with ZipFile(ipa) as z:
        check(z.testzip() is None, "Corrupt IPA")
        base = "Payload/NotepadGo.app/"
        info = plistlib.loads(z.read(base + "Info.plist"))
        check(info["CFBundleIdentifier"] == "com.culuagrok.notepadgo", "Wrong app identifier")
        check("iPhoneOS" in info["CFBundleSupportedPlatforms"], "Expected a device IPA")
        check(info.get("LSSupportsOpeningDocumentsInPlace") and info.get("CFBundleDocumentTypes"),
              "Document registration missing")
        with z.open(base + info["CFBundleExecutable"]) as exe:
            check(struct.unpack("<II", exe.read(8)) == (0xfeedfacf, 0x0100000c), "Expected ARM64")
        share = base + "PlugIns/Share.appex/"
        extension = plistlib.loads(z.read(share + "Info.plist"))
        check(extension["CFBundleIdentifier"] == info["CFBundleIdentifier"] + ".share"
              and extension["CFBundleVersion"] == info["CFBundleVersion"]
              and extension["NSExtension"]["NSExtensionPointIdentifier"] == "com.apple.share-services"
              and z.getinfo(share + extension["CFBundleExecutable"]).file_size > 0,
              "Invalid share extension")
    print("Verified iPhoneOS ARM64 IPA with document support and Share Extension")


if __name__ == "__main__":
    root = Path(sys.argv[1])
    if list(root.glob("*.ipa")):
        verify_ios(root)
    else:
        verify_android(root)
