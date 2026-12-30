"""The 330 ohm resistor. make renders/resistor-330"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import parts
import studio

studio.render(lambda: parts.resistor(330))
