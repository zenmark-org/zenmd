"""The push button. make renders/push-button"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import parts
import studio

studio.render(lambda: parts.button())
