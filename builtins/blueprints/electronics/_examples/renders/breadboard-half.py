"""The half-size solderable breadboard. make renders/breadboard-half"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import parts
import studio

studio.render(lambda: parts.breadboard(columns=30))
