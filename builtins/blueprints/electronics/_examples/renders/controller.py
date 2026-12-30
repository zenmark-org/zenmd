"""The controller board with its header pins. make renders/controller"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import parts
import studio

studio.render(lambda: parts.board(52.0, 23.0, 16))
