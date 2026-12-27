"""Usage: startup.py FILLED MEASURED. From the start of the build of measure.patch to its first frame, and its memory. The middle of 8 starts."""
import os
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

folder = tempfile.mkdtemp()
shutil.copytree(sys.argv[1], folder, dirs_exist_ok=True)
os.environ["DISPLAY"] = ":588"
screen = subprocess.Popen(["Xvfb", ":588", "-screen", "0", "2400x1350x24"], stderr=subprocess.DEVNULL)
time.sleep(1)
subprocess.run(["xrdb", "-merge"], input=b"Xft.dpi: 192\n", check=True)
starts, sizes = [], []
for _ in range(8):
    began = time.monotonic()
    app = subprocess.Popen(["dbus-run-session", "--", sys.argv[2], "--profile", f"{folder}/profile", "--key-file", f"{folder}/key", "--size", "1200,675"], stderr=subprocess.PIPE, text=True)
    next(line for line in app.stderr if line.startswith("T "))  # It prints this after its first frame.
    starts.append(time.monotonic() - began)
    time.sleep(1.5)
    process = subprocess.run(["pgrep", "-f", f"^{sys.argv[2]} --profile {folder}"], capture_output=True, text=True, check=True).stdout.split()[0]
    sizes.append(int(re.search(r"VmRSS:\s+(\d+)", open(f"/proc/{process}/status").read())[1]) / 1000)
    os.kill(int(process), 15)
    app.wait()
screen.kill()
shutil.rmtree(folder)
print(f"First frame after {statistics.median(starts):.2f} s. Memory {statistics.median(sizes):.0f} MB, with the software Vulkan driver.")
