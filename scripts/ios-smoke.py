"""Build NotepadGo on macOS and test it in a disposable iPhone simulator."""

import json
import os
from pathlib import Path
import plistlib
import socket
import subprocess
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]
SHOTS = ROOT / "build" / "ios-smoke"
NOTE = "Hội An\nMorning by the river\n朝の散歩"


def sim(*args, env=None):
    return subprocess.check_output(["xcrun", "simctl", *args], text=True, env=env).strip()


def iphone():
    # Derive a compatible device/runtime pair from Xcode without modifying
    # an existing simulator, even if the developer already has one booted.
    devices = json.loads(sim("list", "devices", "available", "--json"))["devices"]
    pairs = [
        (runtime, d["deviceTypeIdentifier"])
        for runtime, entries in devices.items()
        if ".iOS-" in runtime
        for d in entries
        if d["name"].startswith("iPhone") and d.get("deviceTypeIdentifier")
    ]
    if not pairs:
        raise RuntimeError("Install an iOS runtime and an iPhone simulator in Xcode")
    return max(pairs, key=lambda p: tuple(map(int, p[0].split(".iOS-")[1].split("-"))))


def rpc(path, method, **params):
    with socket.socket(socket.AF_UNIX) as client:
        client.settimeout(15)
        client.connect(str(path))
        request = {"id": 1, "method": method, "params": params}
        client.sendall((json.dumps(request) + "\n").encode())
        with client.makefile("rb") as stream:
            reply = json.loads(stream.readline())
    if "error" in reply:
        raise RuntimeError(reply["error"])
    return reply["result"]


def wait(path, label, **expected):
    deadline = time.monotonic() + 60
    while time.monotonic() < deadline:
        try:
            nodes = rpc(path, "tree").get("nodes") or []
            for node in nodes:
                if node.get("label") == label and all(
                    node.get(k) == v for k, v in expected.items()
                ):
                    return node
            last = [n.get("label") for n in nodes]
        except (FileNotFoundError, ConnectionRefusedError, RuntimeError) as err:
            last = str(err)
        time.sleep(0.25)
    raise TimeoutError(f"Expected {label} {expected}, last response {last}")


def tap(path, label):
    rect = wait(path, label, role="button")["bounds"]
    rpc(path, "input", events=[{
        "type": "click", "touch": True,
        "x": rect["x"] + rect["width"] / 2,
        "y": rect["y"] + rect["height"] / 2,
    }])


def screenshot(device, name):
    sim("io", device, "screenshot", str(SHOTS / (name + ".png")))


def exercise(device, bundle, directory):
    def launch(name):
        path = directory / name
        env = dict(os.environ, SIMCTL_CHILD_MYGO_AUTOMATION=str(path))
        print(sim("launch", device, bundle, env=env), flush=True)
        return path

    path = launch("first.sock")
    wait(path, "Start your first note")
    screenshot(device, "01-notes")
    tap(path, "New note")
    wait(path, "Done", role="button")
    rpc(path, "input", events=[{"type": "text", "text": NOTE}])
    wait(path, "Note text", value=NOTE)
    wait(path, "Saved on device")
    tap(path, "Checklist")
    wait(path, "Note text", value=NOTE.replace("朝の散歩", "- [ ] 朝の散歩"))
    screenshot(device, "02-checklist")
    tap(path, "Undo")
    wait(path, "Note text", value=NOTE)
    wait(path, "Saved on device")
    screenshot(device, "02-writing")
    tap(path, "Done")
    wait(path, "Paper", role="button")
    wait(path, "Saved on device")
    tap(path, "Paper")
    wait(path, "Saved on device")
    # Check the actual committed mode before killing the process.
    root = Path(sim("get_app_container", device, bundle, "data"))
    deadline = time.monotonic() + 15
    while True:
        for index in root.rglob("Notes/index.json"):
            state = json.loads(index.read_text())
            if any(n["ID"] == state["Active"] and n["Paper"] for n in state["Notes"] or []):
                break
        else:
            if time.monotonic() > deadline:
                raise TimeoutError("Paper Mode was not saved")
            time.sleep(0.25)
            continue
        break

    sim("terminate", device, bundle)
    path = launch("restored.sock")
    wait(path, "Note text", value=NOTE)
    wait(path, "Paper", role="button")
    screenshot(device, "03-restored")
    tap(path, "Back to Notes")
    wait(path, "Recent")
    screenshot(device, "04-library")
    wait(path, "Open", role="button")
    tap(path, "Backup & Restore")
    wait(path, "Export backup (.zip)", role="button")
    wait(path, "Restore from backup (.zip)…", role="button")
    screenshot(device, "05-backup")
    print("PASS: Unicode input, checklist, undo, autosave, Paper Mode, relaunch, library and backup controls")


def main():
    os.chdir(ROOT)
    SHOTS.mkdir(parents=True, exist_ok=True)
    runtime, model = iphone()
    print("Testing", runtime, model, flush=True)
    subprocess.run(["go", "tool", "mygo", "build", "-platform", "ios/simulator", "-debug"],
                   env=dict(os.environ, GOFLAGS="-tags=e2e"), check=True)
    app = ROOT / "build" / "ios-simulator" / "NotepadGo.app"
    bundle = plistlib.loads((app / "Info.plist").read_bytes())["CFBundleIdentifier"]
    device = sim("create", "NotepadGo smoke test", model, runtime)
    try:
        sim("bootstatus", device, "-b")
        sim("install", device, str(app))
        with tempfile.TemporaryDirectory(dir="/tmp") as tmp:
            exercise(device, bundle, Path(tmp))
    except Exception:
        screenshot(device, "failure")
        raise
    finally:
        subprocess.run(["xcrun", "simctl", "shutdown", device], check=False)
        sim("delete", device)


if __name__ == "__main__":
    main()
