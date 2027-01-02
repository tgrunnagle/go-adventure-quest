import { RENDERERS } from './game_objects/registry.js';
import { AnimationsManager } from './AnimationsManager.js';
import { BlockLayer } from './BlockLayer.js';
import { Camera, project } from './Camera.js';
import { Constants } from './Constants.js';
import { createChainAnimation } from './ChainEffects.js';
import { createDefenceAnimation } from './DefenceEffects.js';
import { createExplosionAnimation } from './ExplosionEffects.js';
import { createBurstAnimation, Impact, isReducedMotion } from './KillEffects.js';
import { KillFeed } from './KillFeed.js';
import { Solids } from './Movement.js';
import { Prediction } from './Prediction.js';
import { OWN_ONLY_SOUNDS, SoundPlayer } from './Sounds.js';
import { itemInReach } from './Inventory.js';
import { npcInReach } from './Talk.js';
import { fireToTravelFrom } from './Travel.js';
import { FRAMES, sprites } from './Sprites.js';
import { Story } from './Story.js';
import { Walls } from './Walls.js';
import { worksWith } from './Progression.js';
import { weaponOf } from './Weapons.js';
import { DEFAULT_THEME } from './RoomThemes.js';

export class GameStateManager {
    // renderers has the class of each type of object, by its objectType
    constructor(renderers = RENDERERS) {
        this.renderers = renderers;
        this.gameObjects = {};
        this.trainingInfo = null;
        this.roomState = null;
        this.currentPlayerObjectId = null;
        // The place on the ground that the reticle marks, as {x, y}: under the mouse, or
        // a point along aimAngle. Null until the player aims. See also aimedPlace()
        this.pointer = null;
        // The angle on the ground that a controller aims at in radians, null while the mouse aims
        this.aimAngle = null;
        // The ID of the locked target, the enemy that the aim follows, or null without one (see switchLock())
        this.lockedId = null;
        // Whether the player's hero is in a conversation, in which it begins no other one
        this.isTalking = false;

        this.setCurrentPlayerObjectId = this.setCurrentPlayerObjectId.bind(this);
        this.handleGameStateUpdate = this.handleGameStateUpdate.bind(this);
        this.handleMouseMove = this.handleMouseMove.bind(this);
        this.updateAim = this.updateAim.bind(this);
        this.getAimState = this.getAimState.bind(this);
        this.getCurrentPlayerClientState = this.getCurrentPlayerClientState.bind(this);
        this.reset = this.reset.bind(this);
        this.drawTrainingInfo = this.drawTrainingInfo.bind(this);
        this.animationManager = new AnimationsManager();
        this.blockLayer = new BlockLayer();
        this.walls = new Walls();
        this.sounds = new SoundPlayer();
        this.killFeed = new KillFeed();
        this.story = new Story();
        this.impact = new Impact();
        // The picture of the world shown during a hit-pause, and the start of
        // the hit-pause it was drawn for
        this.heldCanvas = null;
        this.heldPauseStartMs = null;

        // The view, which is the size of the canvas in game pixels, and the world, of which a larger one is seen
        // through the camera
        this.canvasSizeX = 0;
        this.canvasSizeY = 0;
        // How many game pixels a pixel of the overlay is wide, where overlayScaleOf() in View.js says how many CSS pixels
        this.gamePxPerOverlayPx = 1;
        this.worldSizeX = 0;
        this.worldSizeY = 0;
        this.camera = new Camera();
        // The place that the camera last followed, or null before the first one
        this.cameraPlace = null;
        // The walls for the prediction, or null until it needs them (see slide())
        this.solids = null;
        this.prediction = this.newPrediction();

        this.startUpdateOrder();
    }

    setCanvasSize(canvasSizeX, canvasSizeY) {
        this.canvasSizeX = canvasSizeX;
        this.canvasSizeY = canvasSizeY;
    }

    setWorldSize(worldSizeX, worldSizeY) {
        this.worldSizeX = worldSizeX;
        this.worldSizeY = worldSizeY;
    }

    // Drops what belongs to the zone that the player has left. The player goes on aiming, but not at a locked target
    leaveZone() {
        this.setLock(null);
        this.gameObjects = {};
        this.trainingInfo = null;
        this.roomState = null;
        this.blockLayer.reset();
        this.walls.reset();
        this.animationManager.reset();
        this.impact.reset();
        this.story.leaveZone();
        this.heldPauseStartMs = null;
        this.solids = null;
        this.prediction.leave();
    }

    reset() {
        this.leaveZone();
        this.currentPlayerObjectId = null;
        this.pointer = null;
        this.aimAngle = null;
        this.camera = new Camera();
        this.cameraPlace = null;
        this.killFeed.reset();
        this.story.reset();
        sprites.reset();
        this.prediction = this.newPrediction();
        this.startUpdateOrder();
    }

    // That of the hero of this page's player
    newPrediction() {
        return new Prediction((...way) => this.slide(...way), weapon => weaponOf(weapon).attackSet, worksWith);
    }

    // The polygons of all that is a wall now: the blocks and the closed gates
    wallPolygons() {
        return Object.values(this.gameObjects).map(({ wall }) => wall).filter(Boolean);
    }

    // Where a round body ends that moves among the walls, as [x, y]
    slide(x, y, radius, moveX, moveY) {
        this.solids ??= new Solids(this.wallPolygons());
        return this.solids.slide(x, y, radius, moveX, moveY);
    }

    // Forgets which updates were applied, so that the next one applies whatever its seq.
    // Updates can arrive in another order than the server read their states in. Their
    // seq tells which is newer: it grows with each update of a room.
    startUpdateOrder() {
        // seq of the newest full update applied. It says something about every object
        this.fullUpdateSeq = 0;
        // Until the first full update, which can hold what happened while there was no connection
        this.awaitsFullUpdate = true;
        // objectId -> seq of the newest update applied that named the object, where that
        // is newer than the full one. Removed objects stay in it until the next full one
        this.objectSeqs = new Map();
        // seq of the update that trainingInfo came from
        this.trainingInfoSeq = 0;
        // The room's settings from the newest full update, null without any, as in a training
        // room. The next room may have others
        this.settings = null;
    }

    // Whether a newer update than seq has been applied to the object. Never for an
    // update without a seq
    isOutdated(objectId, seq) {
        return seq < Math.max(this.fullUpdateSeq, this.objectSeqs.get(objectId) ?? 0);
    }

    // Remembers the seq of an applied update as the newest one for each object it named.
    // A full update covers every object, so it replaces their older records
    recordUpdateOrder({ seq, fullUpdate, objectStates }) {
        if (seq == null) return;

        for (const objectId of Object.keys(objectStates ?? {})) {
            if (!this.isOutdated(objectId, seq)) this.objectSeqs.set(objectId, seq);
        }
        if (fullUpdate && seq > this.fullUpdateSeq) {
            this.fullUpdateSeq = seq;
            for (const [objectId, objectSeq] of this.objectSeqs) {
                if (objectSeq <= seq) this.objectSeqs.delete(objectId);
            }
        }
    }

    setCurrentPlayerObjectId(id) {
        this.currentPlayerObjectId = id;
        if (this.currentPlayerObjectId in this.gameObjects) {
            this.gameObjects[this.currentPlayerObjectId].setClientState(true, 'isCurrentPlayer');
        }
    }

    // Applies an update, except to the objects a newer one has been applied to
    handleGameStateUpdate(payload) {
        if (payload.objectStates) {
            // Remove objects not in the payload if this is a full update. One that this payload
            // reports as destroyed stays until that event below, which draws its animation
            if (payload.fullUpdate) {
                const destroyedIds = new Set(payload.events
                    ?.filter(({ type }) => type === 'object_destroyed').map(({ data }) => data.objectID));
                Object.keys(this.gameObjects).forEach(function (objectId) {
                    if (!(objectId in payload.objectStates) && !destroyedIds.has(objectId) && !this.isOutdated(objectId, payload.seq)) {
                        delete this.gameObjects[objectId];
                    }
                }, this);
            }

            // Process the payload
            Object.keys(payload.objectStates).forEach(function (objectId) {
                if (this.isOutdated(objectId, payload.seq)) return;

                // Create new objects
                if (!(objectId in this.gameObjects)) {
                    // null values indicate an object was destroyed, so we can skip it here
                    if (!payload.objectStates[objectId]) return;

                    const { objectType } = payload.objectStates[objectId];
                    const Renderer = this.renderers.get(objectType);
                    if (!Renderer) {
                        console.error('Unknown object type: ' + objectType);
                        return;
                    }
                    this.gameObjects[objectId] = new Renderer({ ...payload.objectStates[objectId] });
                }
                // An object that left the part of the world that the player gets updates of. One that
                // is destroyed goes with its event below
                else if (!payload.objectStates[objectId]) {
                    const isDestroyed = payload.events?.some(({ type, data }) => type === 'object_destroyed' && data.objectID === objectId);
                    if (!isDestroyed) delete this.gameObjects[objectId];
                    return;
                }
                // Update existing objects
                else {
                    // update only the server state
                    const gameObject = this.gameObjects[objectId];
                    const prevState = gameObject.serverState;
                    gameObject.setServerState({
                        ...payload.objectStates[objectId],
                    });
                    gameObject.changeSounds(prevState, gameObject.serverState).forEach(sound => {
                        if (sound === 'level' && this.awaitsFullUpdate) return;
                        this.playSoundOf(gameObject.soundPlayerId(), sound);
                    });
                }

                // Check if this object is the current player
                if (objectId === this.currentPlayerObjectId) {
                    this.gameObjects[objectId].setClientState(true, 'isCurrentPlayer');
                }
            }, this);
            this.updatePrediction(payload);
            this.story.setGoal(this.gameObjects[this.currentPlayerObjectId]?.serverState.goal);
        } else {
            // For full updates with no game objects, reset all objects
            if (payload.fullUpdate) {
                Object.keys(this.gameObjects).forEach(objectId => {
                    if (!this.isOutdated(objectId, payload.seq)) delete this.gameObjects[objectId];
                });
            }
            this.animationManager.reset();
        }
        // A full update says which theme its blocks are drawn with. One older than the last full
        // update applied may name one the room no longer has
        if (payload.fullUpdate && payload.mapTheme && !(payload.seq < this.fullUpdateSeq)) {
            this.blockLayer.setTheme(payload.mapTheme);
        }
        // A full update also carries the room's settings, and one older than the last applied
        // may be of settings the room no longer has
        if (payload.fullUpdate && !(payload.seq < this.fullUpdateSeq)) {
            this.settings = payload.settings ?? null;
        }
        if (payload.fullUpdate) this.awaitsFullUpdate = false;
        this.recordUpdateOrder(payload);

        if (payload.events) {
            payload.events.forEach(event => { // An event that names an object the client does not hold is ignored; later events still apply
                switch (event.type) {
                    case "object_created":
                        const createdId = event.data["objectID"];
                        this.animationManager.registerAnimation(this.gameObjects[createdId]?.onCreateAnimation?.(event.data));
                        break;
                    case "object_destroyed":
                        const destroyedId = event.data["objectID"];
                        this.animationManager.registerAnimation(this.gameObjects[destroyedId]?.onDestroyAnimation?.(event.data));
                        if (!this.isOutdated(destroyedId, payload.seq)) delete this.gameObjects[destroyedId];
                        break;
                    case "actor_hit":
                        this.handleActorHit(event.data);
                        break;
                    case "actor_defended":
                        this.handleActorDefended(event.data);
                        break;
                    case "actor_taunted":
                        this.gameObjects[event.data["objectID"]]?.markTaunted?.(performance.now());
                        break;
                    case "exploded":
                        this.handleExploded(event.data);
                        break;
                    case "chained":
                        this.handleChained(event.data);
                        break;
                    case "actor_died":
                        this.handleActorDied(event.data);
                        break;
                    case "actor_spoke":
                        this.story.say(event.data["text"]);
                        break;
                    default:
                        console.error('Unknown event type: ' + event.type);
                        return;
                }
            });
        }

        // Store training info for overlay display
        if (payload.trainingInfo && !(payload.seq < this.trainingInfoSeq)) {
            this.trainingInfo = payload.trainingInfo;
            this.trainingInfoSeq = payload.seq ?? this.trainingInfoSeq;
            this.roomState = payload.roomState ?? null;
        }
        this.checkLock();
    }

    // Tells the prediction of a new state of the player's hero, once the walls of the same update are there
    updatePrediction({ objectStates, fullUpdate, simTimeMs, seq }) {
        // What has points is a wall, or was one, as a gate that has just been opened
        if (fullUpdate || Object.keys(objectStates).some(id => !objectStates[id] || objectStates[id].pts)) this.solids = null;
        const id = this.currentPlayerObjectId;
        const hero = this.gameObjects[id];
        if (!hero) {
            // The first update after a rejoin that does not name the hero says nothing about it
            if (fullUpdate || this.prediction.state) this.prediction.leave();
            return;
        }
        hero.prediction = this.prediction;
        if (objectStates[id] && !this.isOutdated(id, seq)) this.prediction.setState(hero.serverState, simTimeMs, performance.now());
    }

    // A blow that hit an actor
    handleActorHit({ objectID: victimId, attackerID: attackerId }) {
        this.gameObjects[victimId]?.flash?.(performance.now());
        // Loud also for the one who is hit
        this.playSound('hit', this.isCurrentPlayer(attackerId) || this.isCurrentPlayer(victimId));
    }

    // A blow that a guard met: how is 'block', 'parry' or 'break', which are also the names of their sounds
    handleActorDefended({ objectID: guardId, attackerID: attackerId, how, x, y }) {
        const dir = this.gameObjects[guardId]?.serverState.dir ?? 0;
        const animation = createDefenceAnimation(how, ...this.bodyAt(x, y), dir);
        if (!animation) return;
        this.animationManager.registerAnimation(animation);
        this.playSound(how, this.isCurrentPlayer(attackerId) || this.isCurrentPlayer(guardId));
    }

    // A spell that has exploded, with its centre at (x, y) and as far as radius
    handleExploded({ attackerID: attackerId, x, y, radius }) {
        this.animationManager.registerAnimation(createExplosionAnimation(x, y, radius));
        this.playSound('explosion', this.isCurrentPlayer(attackerId));
    }

    // A chain of lightning that has gone over these places, from that of its caster on. Its sound is that of the cast
    handleChained({ points }) {
        this.animationManager.registerAnimation(createChainAnimation(points.map(([x, y]) => {
            const [bodyX, bodyY] = this.bodyAt(x, y);
            return { x: bodyX, y: bodyY };
        })));
    }

    // The death of an actor, by all those who harmed it
    handleActorDied({ objectID: victimId, killerIDs: killerIds, x, y }) {
        const victim = this.describePlayer(victimId);
        const killers = (killerIds ?? []).map(id => this.describePlayer(id)).filter(Boolean);
        if (victim) this.animationManager.registerAnimation(createBurstAnimation(...this.bodyAt(x, y), victim.color));
        this.killFeed.add(killers, victim);

        const isOwn = [victimId, ...(killerIds ?? [])].some(id => this.isCurrentPlayer(id));
        this.playSound('kill', isOwn);
        if (isOwn && !isReducedMotion()) this.impact.start(performance.now(), true);
    }

    // Where the middle of the body of an actor at a place is on the screen (see project()), as [x, y]
    bodyAt(placeX, placeY) {
        const { x, y } = project({ x: placeX, y: placeY });
        return [x, y - Constants.BODY_HEIGHT_PX];
    }

    // A player's name and colour for the kill feed, or null for one not held or another object
    describePlayer(objectId) {
        return this.gameObjects[objectId]?.describe() ?? null;
    }

    // Plays a sound that a player causes
    playSoundOf(playerId, sound) {
        this.playSound(sound, this.isCurrentPlayer(playerId));
    }

    // Plays a sound, quieter if another player caused it, and not at all if another player
    // caused one of OWN_ONLY_SOUNDS
    playSound(sound, isOwn) {
        if (!isOwn && OWN_ONLY_SOUNDS.has(sound)) return;
        this.sounds.play(sound, isOwn);
    }

    isCurrentPlayer(objectId) {
        return objectId != null && objectId === this.currentPlayerObjectId;
    }

    // simMs is the time of the sim clock that the page shows, or null before the first update
    render(canvasCtx, timestamp, simMs = null) {
        // A canvas that is off the page has no size
        this.updateCamera(timestamp, canvasCtx.canvas.width / this.canvasSizeX || 1);
        this.renderWorld(canvasCtx, timestamp);
        this.drawOverlay(canvasCtx, timestamp, simMs);
        this.drawReticle(canvasCtx);
    }

    // Draws what does not move with the world, in pixels of the overlay
    drawOverlay(canvasCtx, timestamp, simMs) {
        const [width, height] = [this.canvasSizeX / this.gamePxPerOverlayPx, this.canvasSizeY / this.gamePxPerOverlayPx];
        canvasCtx.save();
        canvasCtx.scale(this.gamePxPerOverlayPx, this.gamePxPerOverlayPx);
        // The goal is at the lower edge, and all else there above it
        const bottom = this.story.renderGoal(canvasCtx, width, height);
        this.gameObjects[this.currentPlayerObjectId]?.drawHud(canvasCtx, width, height, bottom, timestamp, simMs);
        Object.values(this.gameObjects).forEach(object => object.drawBossBar?.(canvasCtx, width, bottom));
        this.story.render(canvasCtx, timestamp, width, height, bottom);
        const trainingInfoBottom = this.drawTrainingInfo(canvasCtx, width);
        this.killFeed.render(canvasCtx, timestamp, width - Constants.OVERLAY_MARGIN_PX,
            trainingInfoBottom + Constants.OVERLAY_MARGIN_PX);
        canvasCtx.restore();
    }

    // Points the camera at the current player, or for a spectator at the first living actor that a
    // camera can follow, where it is drawn in this frame. Without one it stays, and before the first one it shows the
    // middle of the world
    updateCamera(timestamp, pixelsPerUnit) {
        const followed = this.gameObjects[this.currentPlayerObjectId]
            ?? Object.values(this.gameObjects).find(({ isFollowed, serverState }) => isFollowed && !serverState.dead);
        if (followed) this.cameraPlace = followed.place(timestamp);
        const { x, y } = this.cameraPlace ?? { x: this.worldSizeX / 2, y: this.worldSizeY / 2 };
        this.camera.lookAt(x, y, [this.canvasSizeX, this.canvasSizeY], pixelsPerUnit);
    }

    // Draws the world, or during a hit-pause the picture of it from the first
    // frame of the pause. What render() draws over the world is never held.
    renderWorld(canvasCtx, timestamp) {
        // A canvas that is off the page, as after the browser's Back button, has
        // no size, and drawing a picture without a size throws
        const { width, height } = canvasCtx.canvas;
        if (!width || !height || !this.impact.isPaused(timestamp)) {
            this.drawWorld(canvasCtx, timestamp);
            return;
        }

        if (this.heldPauseStartMs !== this.impact.pauseStartMs) {
            this.heldPauseStartMs = this.impact.pauseStartMs;
            this.heldCanvas ??= document.createElement('canvas');
            this.heldCanvas.width = width;
            this.heldCanvas.height = height;
            const heldCtx = this.heldCanvas.getContext('2d');
            heldCtx.setTransform(canvasCtx.getTransform());
            this.drawWorld(heldCtx, timestamp);
        }
        canvasCtx.imageSmoothingEnabled = false;
        canvasCtx.drawImage(this.heldCanvas, 0, 0, this.canvasSizeX, this.canvasSizeY);
    }

    // Draws everything in the game, moved as one by the shake of a kill
    drawWorld(canvasCtx, timestamp) {
        const shake = this.impact.shakeOffset(timestamp);
        canvasCtx.save();
        // What is past the edges of the map. It also covers the last frame
        canvasCtx.fillStyle = Constants.OUTSIDE_COLOR;
        canvasCtx.fillRect(0, 0, this.canvasSizeX, this.canvasSizeY);
        const [left, top] = [this.camera.x - shake.x, this.camera.y - shake.y];
        canvasCtx.translate(-left, -top);

        const [blocks, objects] = [[], []];
        Object.values(this.gameObjects).forEach(gameObject => (gameObject.isBlock ? blocks : objects).push(gameObject));
        this.blockLayer.render(canvasCtx, blocks, this.worldSizeX, this.worldSizeY);

        // Of two things that stand on the ground, the one that is further south-east covers the other
        const viewer = this.gameObjects[this.currentPlayerObjectId];
        const parts = objects.flatMap(object => object.parts(timestamp));
        this.walls.setBlocks(blocks);
        const walls = this.walls.update(timestamp, parts.filter(({ box }) => box),
            { left, top, right: left + this.canvasSizeX, bottom: top + this.canvasSizeY });

        const { lockedTarget } = this;
        const byDepth = objects.map((object) => {
            const { x, y } = object.place(timestamp);
            return { object, depth: x + y };
        }).sort((a, b) => a.depth - b.depth);
        byDepth.forEach(({ object }) => object.renderGround(canvasCtx, timestamp, viewer, object === lockedTarget));
        [...parts, ...walls].sort((a, b) => a.depth - b.depth).forEach((part) => {
            if (part.render) part.render(canvasCtx, timestamp, viewer);
            else part.draw(canvasCtx, this.blockLayer.theme ?? DEFAULT_THEME);
        });
        byDepth.forEach(({ object }) => object.renderOver(canvasCtx, timestamp, viewer, this.gamePxPerOverlayPx));
        // By the key of the device that the player aims with, which does one thing at a time
        const key = this.isPadUsed ? 'Y' : 'E';
        const item = itemInReach(this.gameObjects, viewer);
        item?.drawPrompt(canvasCtx, key, this.gamePxPerOverlayPx);
        npcInReach(this.gameObjects, viewer)?.drawPrompt(canvasCtx, item || this.isTalking ? null : key, this.gamePxPerOverlayPx);
        fireToTravelFrom(this.gameObjects, viewer)?.drawPrompt(canvasCtx, timestamp, this.gamePxPerOverlayPx);
        this.animationManager.render(canvasCtx, timestamp);
        canvasCtx.restore();
    }

    // Draws the training box, if there is one, at the right of an overlay of a width, and returns where it ends
    drawTrainingInfo(canvasCtx, width) {
        if (!this.trainingInfo) return 0;

        const padding = Constants.TRAINING_TEXT_PADDING;
        const lineHeight = Constants.TRAINING_TEXT_LINE_HEIGHT;

        // Build the text lines
        const lines = [
            `Training Mode - ${this.trainingInfo.tickMultiplier}x Speed`,
            `Episode: ${this.trainingInfo.episode}`,
            `Kills: ${this.roomState?.totalKills ?? 0}`,
            `Time: ${this.trainingInfo.elapsedTime.toFixed(1)}s`
        ];

        // Calculate box dimensions
        canvasCtx.font = Constants.TRAINING_TEXT_FONT;
        const maxWidth = Math.max(...lines.map(line => canvasCtx.measureText(line).width));
        const boxWidth = maxWidth + padding * 2;
        const boxHeight = lines.length * lineHeight + padding * 2;

        // Position in top-right corner
        const boxX = width - boxWidth - Constants.OVERLAY_MARGIN_PX;
        const boxY = Constants.OVERLAY_MARGIN_PX;

        // Draw background
        canvasCtx.fillStyle = Constants.TRAINING_TEXT_BG_COLOR;
        canvasCtx.fillRect(boxX, boxY, boxWidth, boxHeight);

        // Draw text
        canvasCtx.fillStyle = Constants.TRAINING_TEXT_COLOR;
        canvasCtx.textBaseline = 'top';
        canvasCtx.textAlign = 'left';

        lines.forEach((line, index) => {
            canvasCtx.fillText(
                line,
                boxX + padding,
                boxY + padding + index * lineHeight
            );
        });

        return boxY + boxHeight;
    }

    handleMouseMove(x, y) {
        this.pointer = { x, y };
        this.endPadAim();
    }

    hasCurrentPlayer() {
        return this.currentPlayerObjectId in this.gameObjects;
    }

    // Aims at an angle on the ground instead of at the mouse, until endPadAim(). Without an angle
    // the aim stays where it is, which before any aim is the one the server has. An angle ends the lock, and without
    // one a locked target stays and the reticle does too.
    handlePadAim(angle = null) {
        const player = this.gameObjects[this.currentPlayerObjectId];
        if (!player) return;
        if (angle != null) this.setLock(null);
        else if (this.lockedTarget) return;
        this.aimAngle = angle ?? (this.pointer ? player.clientState.dir : player.serverState.dir);
    }

    // Whether the player aims with the controller, and not with the mouse. Under a lock a button does not change that
    get isPadUsed() {
        return this.aimAngle != null;
    }

    // Lets the mouse aim again
    endPadAim() {
        this.aimAngle = null;
    }

    // The enemy that the aim follows wherever the mouse is, or null without a lock
    get lockedTarget() {
        return this.gameObjects[this.lockedId] ?? null;
    }

    // Locks the aim on the enemy with an ID, or on none for null
    setLock(id) {
        if (id === this.lockedId) return;
        this.lockedId = id;
        // The picture of a hit-pause may show the other ring
        this.heldPauseStartMs = null;
    }

    // Ends the lock if the target is dead or not held any more, or if the player has no living hero. It does not begin
    // again by itself
    checkLock() {
        const player = this.gameObjects[this.currentPlayerObjectId];
        if (!this.lockedTarget?.isAimedAt || !player || player.serverState.dead) this.setLock(null);
    }

    // Locks the aim on the living enemy in the view whose figure is nearest to the reticle. With a lock that one has to be
    // another enemy and near to the reticle, or the lock ends. Only for a living hero, and once the player has aimed
    switchLock(timestamp) {
        const player = this.gameObjects[this.currentPlayerObjectId];
        if (!this.pointer || !player || player.serverState.dead) return;

        const nearest = this.nearestEnemy(timestamp);
        const isNext = nearest && (!this.lockedTarget
            || (nearest.id !== this.lockedId && nearest.distance <= Constants.LOCK_CHANGE_DISTANCE_PX));
        this.setLock(isNext ? nearest.id : null);
    }

    // The living enemy of whose figure a part is in the view, with the middle of that nearest to the reticle on the screen,
    // as { id, distance } in game pixels, or null without one
    nearestEnemy(timestamp) {
        const { x, y: groundY } = project(this.pointer);
        const y = groundY - Constants.BODY_HEIGHT_PX;
        const { x: viewLeft, y: viewTop } = this.camera;
        const isInView = ({ left, top, right, bottom }) => right > viewLeft && left < viewLeft + this.canvasSizeX
            && bottom > viewTop && top < viewTop + this.canvasSizeY;
        return Object.entries(this.gameObjects)
            .filter(([, object]) => object.isAimedAt)
            .map(([id, object]) => ({ id, box: object.bodyBox(timestamp) }))
            .filter(({ box }) => isInView(box))
            .map(({ id, box }) => ({ id, distance: Math.hypot((box.left + box.right) / 2 - x, (box.top + box.bottom) / 2 - y) }))
            .reduce((nearest, other) => (nearest && nearest.distance <= other.distance ? nearest : other), null);
    }

    // The place on the ground that the player aims at, as {x, y}: that of the locked target, or that of the living enemy on
    // whose figure the mouse is, if any, and else the pointer. With an enemy under the mouse it has the height too: how far
    // over its feet the mouse is on the screen. Only with a pointer
    aimedPlace(timestamp) {
        if (this.lockedTarget) return this.lockedTarget.place(timestamp);
        const { x, y: groundY } = project(this.pointer);
        const y = groundY - Constants.BODY_HEIGHT_PX;
        const isUnderMouse = (object) => {
            const box = object.isAimedAt ? object.bodyBox(timestamp) : null;
            return box && x >= box.left && x <= box.right && y >= box.top && y <= box.bottom;
        };
        const places = this.aimAngle == null
            ? Object.values(this.gameObjects).filter(isUnderMouse).map(object => object.place(timestamp)) : [];
        if (places.length === 0) return this.pointer;
        // The one that is drawn over the others
        const place = places.reduce((front, other) => (other.x + other.y > front.x + front.y ? other : front));
        return { ...place, height: project(place).y - y };
    }

    // Points the current player at the locked target or at what the mouse aims at, or along the angle a
    // controller aims at, along which it also puts the pointer. Called every frame, since the player and
    // the enemies move under a pointer that is still.
    updateAim(timestamp) {
        const player = this.gameObjects[this.currentPlayerObjectId];
        if (!player || (!this.pointer && this.aimAngle == null)) return;

        // Aim from where the player is drawn this frame
        const { predictedX, predictedY } = player.interpPosition(timestamp);
        if (this.aimAngle != null) {
            this.pointer = {
                x: predictedX + Constants.PAD_RETICLE_DISTANCE_PX * Math.cos(this.aimAngle),
                y: predictedY + Constants.PAD_RETICLE_DISTANCE_PX * Math.sin(this.aimAngle),
            };
        }
        if (this.aimAngle != null && !this.lockedTarget) {
            player.setClientState(this.aimAngle, 'dir');
        } else {
            const { x, y } = this.aimedPlace(timestamp);
            player.setClientState(Math.atan2(y - predictedY, x - predictedX), 'dir');
        }
    }

    // The current player's aim next to the last one the server sent, or null
    // while there is no player or no pointer position
    getAimState() {
        const player = this.gameObjects[this.currentPlayerObjectId];
        if (!this.pointer || !player) return null;

        return {
            aim: player.clientState.dir,
            serverAim: player.serverState.dir,
            alive: !player.serverState.dead,
        };
    }

    getCurrentPlayerClientState() {
        return this.currentPlayerObjectId && this.currentPlayerObjectId in this.gameObjects
            ? { ...this.gameObjects[this.currentPlayerObjectId].clientState }
            : null;
    }

    // Not for a spectator, who has nothing to aim
    isReticleShown() {
        return Boolean(this.pointer && this.gameObjects[this.currentPlayerObjectId]);
    }

    // Marks the pointer, as high over the ground as the middle of a body, which is where the mouse is (see
    // toGameCoordinates() in GameModule.js), also while the player aims at an enemy under it
    drawReticle(canvasCtx) {
        if (!this.isReticleShown()) return;

        const { x, y: groundY } = this.camera.toCanvas(this.pointer);
        const y = groundY - Constants.BODY_HEIGHT_PX;
        if (sprites.isLoaded('quest')) {
            const { w, h } = FRAMES.reticle;
            sprites.draw(canvasCtx, 'reticle', x - w / 2, y - h / 2);
        } else {
            this.drawPlainReticle(canvasCtx, x, y);
        }
    }

    drawPlainReticle(canvasCtx, x, y) {
        const radius = Constants.RETICLE_RADIUS_PX;
        const tick = Constants.RETICLE_TICK_PX;

        canvasCtx.save();
        canvasCtx.beginPath();
        canvasCtx.arc(x, y, radius, 0, Math.PI * 2);
        // A tick across the ring on each side, leaving the centre open
        for (const [dx, dy] of [[1, 0], [0, 1], [-1, 0], [0, -1]]) {
            canvasCtx.moveTo(x + dx * (radius - tick), y + dy * (radius - tick));
            canvasCtx.lineTo(x + dx * (radius + tick), y + dy * (radius + tick));
        }
        // The same path twice, so a dark outline shows it over whatever is light
        canvasCtx.lineWidth = Constants.RETICLE_LINE_WIDTH + 2 * Constants.RETICLE_OUTLINE_PX;
        canvasCtx.strokeStyle = Constants.RETICLE_OUTLINE_COLOR;
        canvasCtx.stroke();
        canvasCtx.lineWidth = Constants.RETICLE_LINE_WIDTH;
        canvasCtx.strokeStyle = Constants.RETICLE_COLOR;
        canvasCtx.stroke();
        canvasCtx.restore();
    }
}

export default GameStateManager;