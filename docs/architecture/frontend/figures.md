# Figures: poses, clips and layers

> **Covers**: How the pictures of heroes are made: the joints, the poses of each clip, the layers of the body and of what
> a hero holds or wears, the sheets, and how to add a weapon or something worn.
>
> **Code**: in `frontend/scripts/`: [`poses.js`](../../../frontend/scripts/poses.js),
> [`hero.js`](../../../frontend/scripts/hero.js), [`solids.js`](../../../frontend/scripts/solids.js),
> [`generate-actor-art.js`](../../../frontend/scripts/generate-actor-art.js) and
> [`clip-preview.js`](../../../frontend/scripts/clip-preview.js), and in `frontend/public/`:
> [`Clips.js`](../../../frontend/public/Clips.js), [`Equipment.js`](../../../frontend/public/Equipment.js) and
> [`ActorFrames.js`](../../../frontend/public/ActorFrames.js)
>
> **Related**: [Rendering](rendering.md), [Game objects](objects.md), [Items](../backend/items.md)

Heroes are drawn in poses. Enemies and NPCs are not: each has a few pictures of a stiff model in `scripts/figures.js`, and a weapon
that turns around it (see [Lengths and arcs](objects.md#individual-game-objects)).

## From a pose to a picture

1. **Pose** ([poses.js](../../../frontend/scripts/poses.js)). `POSES` has one for each frame of each clip: where the hips, the hands and the
   soles are, and how hips, chest, head and what the hands hold are turned. `jointsOf()` works out the elbows and the knees, with limbs that keep their
   length, and says if a hand or a foot is out of reach (`isStretched`).
2. **Shapes** ([hero.js](../../../frontend/scripts/hero.js)). `bodyShapes()` hangs the balls and limbs of the body on the joints, and each
   entry of `THINGS` its own.
3. **Picture** ([solids.js](../../../frontend/scripts/solids.js)). `look()` sees the shapes from a direction in moonlight from the upper left, as the
   [projection](engine.md#camera-camerajs) of the game shows the ground, and `paint()` gives the pixels their colours and the dark outline. Enemies use the same.
4. **Sheet** ([generate-actor-art.js](../../../frontend/scripts/generate-actor-art.js)). Each picture is cut to what it shows and packed.

Results of `Math.cos()` and the like are rounded before they are used (`settled()`), as they differ in the last digit between systems. So the
script draws the same pixels on all of them, which a unit test checks for a frame of each clip and layer.

A unit of the model is `SCALE` (0.94) pixels. The model stands `FEET_UP_PX` (4.5) over its place, as all actors do, so that a foot in front of it has room.

## Clips

`CLIPS` in [Clips.js](../../../frontend/public/Clips.js) has the number of directions and of frames of each clip. The page picks frames by it, and
`poses.js` fails if the number of its poses differs.

| Clip | Directions | Frames | Shows |
|---|---|---|---|
| `stand`, `standTwo` | 8 | 4, in a loop of `HERO_STAND_FRAME_MS` (300 ms) each | A hero that stands. `Two`: with both hands at a greatsword |
| `walk`, `walkTwo` | 8 | 8, by the way | One step with each foot |
| `guard` | 8 | 8, by the way | The weapon across in front of the chest. It stands in the first one |
| `strike`, `strikeTwo` | 16 | 4 and 6 | A blow, from the right to the left |
| `shot` | 16 | 5 and 3 | The bow is fully drawn in the last frame of the wind-up. Also Heavy Shot and Volley |
| `bash` | 16 | 4 and 6 | A blow with both hands from over the head |
| `whirl` | 8 | 4 and 6 | The hero turns once with the blade |
| `cast`, `raise` | 8 | 4 and 4 | A spell that goes ahead, and what goes out to all sides |
| `roll` | 8 | 8 | A ball that turns once |
| `crouch` | 8 | 2 | After a roll (the part `recover`) |
| `stagger` | 8 | 4, in a loop of `ACTOR_STAGGER_FRAME_MS` (150 ms) each | It reels |

Two numbers of frames are those of the wind-up and of the recovery. A blade crosses its arc in the first 30% of the recovery
(`SWEEP_SHARE`): in three frames, and in Whirl in five. So these frames are shorter than the rest (`frameOfPart()`).

Clips with 16 directions show the one that is the nearest to the aim (`directionOf()`), so what points somewhere is off by 11.25° at most.

**Tips.** In the frames in which a blade crosses, its tip is at the end of its reach, and in the first and the last of them at the edges of its
half arc. `frameOfBlade()` takes both from `WEAPONS` in [Weapons.js](../../../frontend/public/Weapons.js), so a new reach there needs
new sheets. In Bash the body is the same for all weapons, and each blade has its own arc.

## Layers

A **layer** is the body or one thing on it, with a sheet and frames of its own. All layers have the same place on the ground, so the pictures of the
same frame fit together.

| Part | Of | Drawn |
|---|---|---|
| `behind` | What a hand holds | First |
| `body` | The body | Then, in the colour of its player |
| `worn` | Everything else | Over the body |
| `front` | What a hand holds | Last |

The script compares for each pixel how near the thing and the body are (`drawThing()`). What is worn has no pixels where an arm is in front of it. Of a
weapon the pixels behind the body are in `behind`. A layer has only the clips in which it can show (`clips`): no weapon is in `roll` or `crouch`, a
sword is not in `shot`, and a bow not in `bash`.

`EQUIPMENT` in [Equipment.js](../../../frontend/public/Equipment.js) says what a hero is drawn with, from its state.
`HeroGameObject.drawSprites()` draws that, and knows no weapon.

## Sheets and the module

`generate-actor-art.js` writes a sheet for each layer to `public/sprites/actors/`, and
[ActorFrames.js](../../../frontend/public/ActorFrames.js) with the place of each frame in it and its offset from the place of the hero. The sheet of the
body has two halves: what keeps its colour, and below it, in grey, what gets that of the player (see [Player colours](rendering.md#sprites-spritesjs)).
Run it from `frontend/` after a change to the poses, the shapes, `CLIPS`, or the reach, arc or clips of a weapon in `WEAPONS`, and commit all that it writes:

```bash
node scripts/generate-actor-art.js              # all layers, in less than a minute
node scripts/generate-actor-art.js sword        # only one
node scripts/generate-actor-art.js --preview    # also .preview/clips.html
```

`quest.png` has the pictures of the weapons on the ground, from the same shapes. So a change of the shapes or the colours of a weapon also needs
`node scripts/generate-quest-art.js`.

The page in `.preview/` shows each clip with each weapon at the speed of the game. It is not checked in.

## Add a weapon

1. Add it to `WEAPONS` with all fields of an entry (the comment there says what each is): its `layer`, its `sweep` if it is a blade, the `clips` in which a hero stands, walks and strikes with it,
   its `sound`, and as `sprite` the name of the frame of step 3.
2. Add its entry to `THINGS` in hero.js. A blade is `holdsBlade()` with its measures, and shows in its `clips` of `WEAPONS` and those of `CLIPS_OF_BLADES`. Anything else has, as the bow: `hangsOn: 'hand'`, its `clips`, its `materials`,
   `frame(pose, joints)` (the hand that holds it, and its axes), `shapes(pose, joints)` in that frame, and `lying`: how it lies as an item, with its axes, its extent and its shapes.
3. Name the frame of its picture on the ground in `FRAMES` in [Sprites.js](../../../frontend/public/Sprites.js) by the name of its entry in `THINGS`. The script renders it from the same shapes (`drawItem()`), with a shorter blade.
4. Run `generate-actor-art.js` and `generate-quest-art.js`. The unit tests check its grip, its tip and its brightness.

## Add something worn

1. Add its entry to `THINGS`: `hangsOn` a joint other than `hand`, its `materials`, and `shapes(pose, joints)`, each in the frame of its joint (`chest`, `head`, `hips`), or
   between the joints of an arm. Leave `clips` out, so that it gets all of them.
2. Add a function to `EQUIPMENT` that gives its layer for a hero that wears it.
3. Run `generate-actor-art.js`.

The poses, the renderer and ActorGameObject.js do not change. A test in `figures.test.mjs` does this with a suit.
