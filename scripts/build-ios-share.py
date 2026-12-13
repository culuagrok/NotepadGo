"""Build the device Share Extension before MyGo packages the host."""

import plistlib
import subprocess
import sys
from pathlib import Path

version, build = sys.argv[1:]
bundle = Path("build/Share.appex")
bundle.mkdir(exist_ok=True, parents=True)
sdk = subprocess.check_output(["xcrun", "--sdk", "iphoneos", "--show-sdk-path"], text=True).strip()
subprocess.run([
    "xcrun", "--sdk", "iphoneos", "swiftc", "-parse-as-library", "-O",
    "-target", "arm64-apple-ios17.0", "-sdk", sdk, "-application-extension",
    "-Xlinker", "-e", "-Xlinker", "_NSExtensionMain",
    "mobile/ios/ShareViewController.swift", "-o", str(bundle / "Share"),
], check=True)
(bundle / "Info.plist").write_bytes(plistlib.dumps({
    "CFBundleIdentifier": "com.culuagrok.notepadgo.share",
    "CFBundleDisplayName": "NotepadGo",
    "CFBundleName": "Share",
    "CFBundleExecutable": "Share",
    "CFBundleInfoDictionaryVersion": "6.0",
    "CFBundlePackageType": "XPC!",
    "CFBundleShortVersionString": version,
    "CFBundleVersion": build,
    "CFBundleSupportedPlatforms": ["iPhoneOS"],
    "MinimumOSVersion": "17.0",
    "UIDeviceFamily": [1, 2],
    "NSExtension": {
        "NSExtensionPointIdentifier": "com.apple.share-services",
        "NSExtensionPrincipalClass": "ShareViewController",
        "NSExtensionAttributes": {"NSExtensionActivationRule": {
            "NSExtensionActivationSupportsText": True,
            "NSExtensionActivationSupportsWebURLWithMaxCount": 1,
        }},
    },
}))
