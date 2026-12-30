"""Simple models of parts, at real size. Every length is in millimetres (1 Blender unit is 1 mm).

Each function adds objects to the scene, standing on z = 0 around the origin. Plain bpy, Blender 4+.
"""
import math

import bpy

SILVER = (0.55, 0.55, 0.56)
BLACK = (0.02, 0.02, 0.02)
GOLD = (0.75, 0.55, 0.15)
PCB = (0.02, 0.18, 0.08)
# Resistor colour code, 0 to 9.
BANDS = [BLACK, (0.16, 0.07, 0.02), (0.6, 0.02, 0.02), (0.8, 0.22, 0.01), (0.8, 0.65, 0.02),
         (0.02, 0.3, 0.05), (0.02, 0.08, 0.5), (0.25, 0.03, 0.4), (0.25, 0.25, 0.25), (0.8, 0.8, 0.8)]
LEDS = {"red": (0.8, 0.02, 0.02), "green": (0.02, 0.6, 0.05), "blue": (0.02, 0.1, 0.8),
        "yellow": (0.8, 0.65, 0.02), "white": (0.85, 0.85, 0.85)}


def material(name, colour, roughness=0.4, metallic=0.0):
    mat = bpy.data.materials.get(name)
    if mat is None:
        mat = bpy.data.materials.new(name)
        mat.use_nodes = True
        shader = mat.node_tree.nodes["Principled BSDF"]
        shader.inputs["Base Color"].default_value = (*colour, 1.0)
        shader.inputs["Roughness"].default_value = roughness
        shader.inputs["Metallic"].default_value = metallic
    return mat


def add(name, mesh, mat, location):
    obj = bpy.data.objects.new(name, mesh)
    obj.location = location
    obj.data.materials.append(mat)
    bpy.context.scene.collection.objects.link(obj)
    return obj


def box(size, location, mat):
    """A box of size (x, y, z) with its centre at location."""
    x, y, z = (s / 2 for s in size)
    verts = [(sx * x, sy * y, sz * z) for sx in (-1, 1) for sy in (-1, 1) for sz in (-1, 1)]
    faces = [(0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)]
    mesh = bpy.data.meshes.new("box")
    mesh.from_pydata(verts, [], faces)
    mesh.update()
    return add("box", mesh, mat, location)


def cylinder(radius, length, location, mat, axis="z", sides=32):
    """A cylinder along axis ("x", "y" or "z") with its centre at location."""
    half = length / 2
    ring = [(math.cos(a) * radius, math.sin(a) * radius)
            for a in (2 * math.pi * i / sides for i in range(sides))]
    # The ends have their own vertices, so the round side can be smooth and the ends stay flat.
    verts = [(x, y, z) for z in (-half, half, -half, half) for x, y in ring]
    faces = [(i, (i + 1) % sides, (i + 1) % sides + sides, i + sides) for i in range(sides)]
    faces += [tuple(range(3 * sides - 1, 2 * sides - 1, -1)), tuple(range(3 * sides, 4 * sides))]
    mesh = bpy.data.meshes.new("cylinder")
    mesh.from_pydata(verts, [], faces)
    for face in mesh.polygons[:sides]:
        face.use_smooth = True
    mesh.update()
    obj = add("cylinder", mesh, mat, location)
    obj.rotation_euler = {"x": (0, math.pi / 2, 0), "y": (math.pi / 2, 0, 0), "z": (0, 0, 0)}[axis]
    return obj


def dome(radius, location, mat, sides=32, rings=10):
    """The upper half of a sphere."""
    verts, faces = [], []
    for r in range(rings):
        tilt = math.pi / 2 * r / rings
        for i in range(sides):
            a = 2 * math.pi * i / sides
            verts.append((math.cos(a) * math.cos(tilt) * radius, math.sin(a) * math.cos(tilt) * radius,
                          math.sin(tilt) * radius))
    verts.append((0, 0, radius))
    for r in range(rings - 1):
        for i in range(sides):
            a, b = r * sides + i, r * sides + (i + 1) % sides
            faces.append((a, b, b + sides, a + sides))
    top = len(verts) - 1
    faces += [((rings - 1) * sides + i, (rings - 1) * sides + (i + 1) % sides, top) for i in range(sides)]
    mesh = bpy.data.meshes.new("dome")
    mesh.from_pydata(verts, [], faces)
    for face in mesh.polygons:
        face.use_smooth = True
    mesh.update()
    return add("dome", mesh, mat, location)


def band_colours(ohms):
    """The three bands of a resistor: two digits and a multiplier. The fourth is gold (5 %)."""
    digits, exponent = f"{ohms:.1e}".split("e")
    power = int(exponent) - 1
    multiplier = GOLD if power == -1 else SILVER if power == -2 else BANDS[power]
    return [BANDS[int(digits[0])], BANDS[int(digits[2])], multiplier, GOLD]


def resistor(ohms):
    """A 1/4 W resistor lying along x, on its bent legs."""
    height = 4.0
    body = material("resistor body", (0.55, 0.38, 0.2))
    cylinder(1.15, 6.3, (0, 0, height), body, axis="x")
    for end in (-3.15, 3.15):
        cylinder(1.25, 0.8, (end, 0, height), body, axis="x")
    for i, (at, colour) in enumerate(zip((-2.0, -0.8, 0.4, 2.0), band_colours(ohms))):
        metal = 1.0 if colour in (GOLD, SILVER) else 0.0  # the tolerance band is metallic paint
        cylinder(1.19, 0.55, (at, 0, height), material(f"band {i}", colour, roughness=0.35, metallic=metal), axis="x")
    wire = material("leg", SILVER, roughness=0.3, metallic=1.0)
    for side in (-1, 1):
        cylinder(0.3, 2.8, (side * 4.9, 0, height), wire, axis="x")
        cylinder(0.3, height, (side * 6.3, 0, height / 2), wire)


def led(colour="red"):
    """A 5 mm LED standing up: long leg (+) on the left."""
    rgb = LEDS[colour]
    lens = material(f"led {colour}", rgb, roughness=0.15)
    top = 12.0
    cylinder(2.9, 1.0, (0, 0, top + 0.5), lens)
    cylinder(2.5, 5.3, (0, 0, top + 3.65), lens)
    dome(2.5, (0, 0, top + 6.3), lens)
    wire = material("leg", SILVER, roughness=0.3, metallic=1.0)
    cylinder(0.25, top, (-1.27, 0, top / 2), wire)
    cylinder(0.25, top - 2.0, (1.27, 0, top / 2 + 1.0), wire)


def button():
    """A 6 x 6 mm tactile push button with four legs."""
    wire = material("leg", SILVER, roughness=0.3, metallic=1.0)
    for x in (-3.3, 3.3):
        for y in (-2.25, 2.25):
            box((0.3, 0.7, 3.0), (x, y, 1.5), wire)
            box((0.8, 0.7, 0.3), (x * 0.92, y, 3.0), wire)
    box((6.0, 6.0, 3.5), (0, 0, 4.75), material("button body", BLACK, roughness=0.5))
    box((6.0, 6.0, 0.4), (0, 0, 6.7), material("button plate", SILVER, roughness=0.35, metallic=1.0))
    cylinder(1.75, 1.6, (0, 0, 7.6), material("button cap", (0.05, 0.05, 0.05), roughness=0.3))


def board(length=52.0, width=23.0, pins_per_side=16, pitch=2.54):
    """A controller board with a metal module, a USB connector and a row of pins on each long side."""
    base = 8.5  # the pins below the board
    box((length, width, 1.6), (0, 0, base), material("board", PCB))
    box((18.0, 16.0, 2.6), (length / 2 - 13.0, 0, base + 2.1),
        material("module", SILVER, roughness=0.35, metallic=1.0))
    box((7.5, 9.0, 3.2), (-length / 2 + 3.0, 0, base + 2.4),
        material("usb", SILVER, roughness=0.25, metallic=1.0))
    gold = material("pin", GOLD, roughness=0.3, metallic=1.0)
    plastic = material("header", BLACK, roughness=0.6)
    span = (pins_per_side - 1) * pitch
    for side in (-1, 1):
        y = side * (width / 2 - 1.27)
        box((pins_per_side * pitch, pitch, 2.5), (0, y, base - 2.05), plastic)
        for i in range(pins_per_side):
            x = i * pitch - span / 2
            box((0.64, 0.64, 11.0), (x, y, 5.5), gold)
            cylinder(0.9, 0.2, (x, y, base + 0.85), gold, sides=16)


def breadboard(columns=30, rows=10, pitch=2.54):
    """A solderable half-size breadboard: a green board with plated holes and two power rails a side."""
    length, width = (columns + 2) * pitch, 53.0
    box((length, width, 1.6), (0, 0, 0.8), material("board", PCB))
    ring = material("pad", GOLD, roughness=0.3, metallic=1.0)
    hole = material("hole", BLACK, roughness=0.8)
    half = rows // 2
    ys = [side * (i + 1.5) * pitch for side in (-1, 1) for i in range(half)]
    ys += [side * (half + n) * pitch for side in (-1, 1) for n in (2.5, 3.5)]
    for y in ys:
        for i in range(columns):
            x = (i - (columns - 1) / 2) * pitch
            cylinder(0.95, 0.06, (x, y, 1.63), ring, sides=12)
            cylinder(0.45, 0.04, (x, y, 1.68), hole, sides=8)
    for side in (-1, 1):
        for offset, colour in ((1.2, (0.6, 0.02, 0.02)), (6.0, (0.02, 0.08, 0.5))):
            box((columns * pitch, 0.35, 0.05), (0, side * ((half + 1.6) * pitch + offset), 1.62),
                material(f"rail {offset}", colour))
