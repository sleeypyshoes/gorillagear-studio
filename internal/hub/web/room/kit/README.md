# Models of the real kit

A model listed in `joints.json` is drawn in the room and in the rig builder in place of the shape made in code.
Anything not listed keeps its drawing, so models can arrive one at a time.

`joints.json` is keyed by the shop's product id:

    { "3628": { "file": "sony-a7iv.glb", "picture": "sony-a7iv.png", "size": [0.131, 0.096, 0.08], "joints": { "foot": [0, -0.05, -0.04] } } }

- `file`: a .glb in this folder, lower case letters, digits and dashes. Geometry only: the page may not open pictures packed inside a .glb.
- `picture`: optional .png beside it, laid out for the model's UVs. Without one the model keeps its own colours.
- Real size in metres, y up, front towards +z. The room draws kit twice life size and scales models to match (KIT_SCALE in shapes.js).
- Where the origin goes for each kind of thing, and the joints: /mnt/project-files/style-tests/KIT-JOINTS.md.
  Camera body: middle of the front of the lens mount. Lens: middle of the back of its mount, `front` at the front glass.
  Light head: middle of the front mount face.

Today the slot takes camera bodies, lenses and light heads. Stands, sliders and gimbals are still drawn in code.
