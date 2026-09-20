"""Create a Grafana-installable unsigned ZIP from the completed dist directory."""
import hashlib
import json
from pathlib import Path
import zipfile

root = Path(__file__).resolve().parent.parent
dist = root / "dist"
metadata = json.loads((dist / "plugin.json").read_text())
plugin_id = metadata["id"]
version = metadata["info"]["version"]
assert "%" not in version, "Build the frontend before packaging"
for required in ["module.js", "plugin.json", "README.md", "LICENSE", "img/logo.svg"]:
    assert (dist / required).is_file(), f"Missing {required}; run make build"
binaries = list(dist.glob("gpx_signoz_*"))
assert binaries, "Build at least one backend binary before packaging"
output = root / "release"
output.mkdir(exist_ok=True)
archive = output / f"{plugin_id}-{version}.zip"
with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as package:
    for path in sorted(dist.rglob("*")):
        if path.is_file():
            package.write(path, str(Path(plugin_id) / path.relative_to(dist)))
checksum = hashlib.sha256(archive.read_bytes()).hexdigest()
archive.with_suffix(".zip.sha256").write_text(f"{checksum}  {archive.name}\n")
print(f"Packaged {archive.relative_to(root)} ({len(binaries)} backend platform(s))")
