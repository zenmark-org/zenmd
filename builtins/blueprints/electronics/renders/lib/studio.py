"""The photo studio: a clean scene, three soft lights, a three-quarter camera and Cycles on the CPU.

A script builds its model with parts.py and hands it to render():

    studio.render(lambda: parts.led("red"))                     # a part card: square, transparent
    studio.render(build_front, aspect=2.0, transparent=False)   # a cover: 2:1 on a grey backdrop

Run it as `make renders/<name>`, which calls Blender with `-- --out file.png --size 1200 --samples 64`.
Units: 1 Blender unit is 1 mm. Plain bpy, for Blender 4 and later.
"""
import argparse
import math
import sys
from pathlib import Path

import bpy
from mathutils import Vector

import parts

# Where the camera stands, seen from the model: in front, to the right and above.
VIEW = Vector((0.65, -1.0, 0.75)).normalized()
LENS = 70.0  # mm, little distortion


def arguments():
    """The options after `--`."""
    argv = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
    p = argparse.ArgumentParser()
    p.add_argument("--out", required=True, help="the PNG to write")
    p.add_argument("--size", type=int, default=1200, help="width in pixels")
    p.add_argument("--samples", type=int, default=64)
    return p.parse_args(argv)


def clear():
    """An empty scene: --factory-startup still has a cube, a light and a camera."""
    for obj in list(bpy.data.objects):
        bpy.data.objects.remove(obj, do_unlink=True)


def bounds():
    """The centre and radius of everything built so far."""
    bpy.context.view_layer.update()
    corners = [obj.matrix_world @ Vector(c)
               for obj in bpy.context.scene.objects if obj.type == "MESH"
               for c in obj.bound_box]
    low = Vector(min(c[i] for c in corners) for i in range(3))
    high = Vector(max(c[i] for c in corners) for i in range(3))
    return (low + high) / 2, (high - low).length / 2, low.z


def sun(name, direction, strength, softness):
    """A sun lamp shining from direction. Its strength does not depend on the model's size."""
    light = bpy.data.lights.new(name, "SUN")
    light.energy = strength
    light.angle = math.radians(softness)
    obj = bpy.data.objects.new(name, light)
    obj.rotation_euler = Vector(direction).to_track_quat("Z", "Y").to_euler()
    bpy.context.scene.collection.objects.link(obj)


def lights():
    sun("key", (-0.6, -0.5, 0.8), 3.0, 30)
    sun("fill", (1.0, -0.4, 0.4), 1.0, 60)
    sun("rim", (0.2, 1.0, 0.7), 2.0, 20)
    world = bpy.data.worlds.new("studio")
    world.use_nodes = True
    background = world.node_tree.nodes["Background"]
    background.inputs["Color"].default_value = (0.8, 0.8, 0.8, 1.0)
    background.inputs["Strength"].default_value = 0.4
    bpy.context.scene.world = world


def camera(centre, radius, aspect):
    cam = bpy.data.cameras.new("camera")
    cam.lens = LENS
    cam.sensor_width = 36.0
    cam.sensor_fit = "HORIZONTAL"
    # Fit the model in the narrower of the two view angles.
    half_w = math.atan(cam.sensor_width / 2 / cam.lens)
    half_h = math.atan(math.tan(half_w) / aspect)
    distance = radius / math.sin(min(half_w, half_h)) * 1.05
    cam.clip_end = distance * 10
    obj = bpy.data.objects.new("camera", cam)
    obj.location = centre + VIEW * distance
    obj.rotation_euler = (-VIEW).to_track_quat("-Z", "Y").to_euler()
    bpy.context.scene.collection.objects.link(obj)
    bpy.context.scene.camera = obj


def floor(centre, radius, z, transparent):
    """A seamless grey backdrop for covers. Part cards have none: no floor and no shadow,
    so the part stands on the card by itself."""
    if transparent:
        return
    size = radius * 40
    parts.box((size, size, 0.1), (centre.x, centre.y, z - 0.06),
              parts.material("backdrop", (0.75, 0.75, 0.75), roughness=0.9))


def render(build, aspect=1.0, transparent=True):
    """Clear the scene, build the model, set up the studio and write the PNG."""
    args = arguments()
    clear()
    build()
    centre, radius, lowest = bounds()
    floor(centre, radius, lowest, transparent)
    lights()
    camera(centre, radius, aspect)

    scene = bpy.context.scene
    scene.render.engine = "CYCLES"
    scene.cycles.device = "CPU"
    scene.cycles.samples = args.samples
    scene.cycles.seed = 1
    scene.render.resolution_x = args.size
    scene.render.resolution_y = round(args.size / aspect)
    scene.render.resolution_percentage = 100
    scene.render.film_transparent = transparent
    scene.render.image_settings.file_format = "PNG"
    scene.render.image_settings.color_mode = "RGBA" if transparent else "RGB"
    scene.render.image_settings.color_depth = "8"
    scene.render.image_settings.compression = 100  # lossless; about half the size
    for flag in dir(scene.render):  # no dates, times or file names written into the picture
        if flag.startswith("use_stamp"):
            setattr(scene.render, flag, False)
    scene.view_settings.view_transform = "Standard"
    out = Path(args.out).resolve()
    out.parent.mkdir(parents=True, exist_ok=True)
    scene.render.filepath = str(out)
    bpy.ops.render.render(write_still=True)
