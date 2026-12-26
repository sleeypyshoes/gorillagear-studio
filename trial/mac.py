import os, sys, subprocess, tempfile, plistlib, shutil
from pathlib import Path
sys.path.insert(0, "packaging")
os.environ["MAC_SIGNING"] = subprocess.run(["pbpaste"], capture_output=True, text=True).stdout
import sign_mac
with tempfile.TemporaryDirectory() as t:
    t = Path(t)
    s = sign_mac.Signer(t)
    print("ids", s.app_id, s.installer_id)
    app = t / "T.app"; (app / "Contents/MacOS").mkdir(parents=True)
    shutil.copy("/bin/echo", app / "Contents/MacOS/T")
    plistlib.dump({"CFBundleExecutable": "T", "CFBundleIdentifier": "x.t", "CFBundlePackageType": "APPL"}, (app / "Contents/Info.plist").open("wb"))
    s.app(app)
    subprocess.run(["codesign", "-dvv", app])
    subprocess.run(["pkgbuild", "--component", app, "--install-location", "/Applications", t / "a.pkg"], check=True)
    try:
        s.installer(t / "a.pkg", t / "b.pkg")
    except SystemExit as e:
        print("Refused, as it should be:", e)
    subprocess.run(["pkgutil", "--check-signature", t / "b.pkg"])
    s.close()
