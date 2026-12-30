"""The red 5 mm LED. make renders/led-red"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import parts
import studio

studio.render(lambda: parts.led("red"))
