export class Constants {
    // Kill effects (see KillEffects.js)
    static KILL_PARTICLE_COUNT = 12;
    static KILL_PARTICLE_SIZE_PX = 6;
    static KILL_PARTICLE_TIME_SEC = 0.6;
    static KILL_PARTICLE_SPEED_PX_SEC = 260; // the fastest; the slowest is half as fast
    static KILL_PARTICLE_GRAVITY_PX_SEC2 = 900;
    static SHAKE_MAX_PX = 6;
    static SHAKE_TIME_SEC = 0.25;
    static SHAKE_X_HZ = 18;
    static SHAKE_Y_HZ = 25;
    static HIT_PAUSE_MS = 60;

    // How a guard meets a blow (see DefenceEffects.js)
    static DEFENCE_SPARK_COUNT = 7;
    static DEFENCE_SPARK_SIZE_PX = 4;
    static DEFENCE_SPARK_TIME_SEC = 0.25;
    static DEFENCE_SPARK_SPEED_PX_SEC = 170; // the fastest; the slowest is half as fast
    static DEFENCE_SPARK_SPREAD_RAD = 1.1; // to each side of where the hero looks
    static DEFENCE_BLOCK_COLOR = '#ffe9a8';
    static DEFENCE_BREAK_COLOR = '#ff6a5c';
    static DEFENCE_PARRY_COLOR = '#8ff4ff';
    static PARRY_FLASH_TIME_SEC = 0.35;
    static PARRY_FLASH_PX = 46; // the radius that it grows to

    // Sounds (see Sounds.js)
    static SOUND_VOLUME = 0.35;
    static SOUND_OTHERS_VOLUME_RATIO = 0.4; // of a sound another player causes
    static SOUND_REPEAT_MS = 50; // the same sound does not start again within this time

    // Players differ only in hue (see PlayerColor.js)
    static PLAYER_COLOR_SATURATION_PCT = 65;
    static PLAYER_COLOR_LIGHTNESS_PCT = 50;

    static BACKDROP_COLOR = '#e9eff5'; // until the room's theme is known
    static OUTSIDE_COLOR = '#120f20'; // past the edges of the map
    static GROUND_CELLS = 20; // along each side of the backdrop of a theme, the ground, which repeats
    static BLOCK_CELL_PX = 20; // side of a block grid cell, BlockSizeUnitPixels on the server

    // The walls (see Walls.js)
    static WALL_HEIGHT_PX = 56;
    static WALL_FADED_ALPHA = 0.35; // of one that covers something
    static WALL_FADE_SEC = 0.15; // from solid to that, and back
    static WALL_FADE_CELLS = 2; // how far beside a covering cell the walls get see-through with it
    static WALL_SHADOW_COLOR = 'rgba(18, 15, 32, 0.28)';
    static WALL_SHADOW_PX = 10; // how far to the east of a wall it reaches
    static WALL_TOP_COLOR = '#958f82'; // the plain shape, until the tiles load and off the grid
    static WALL_LEFT_COLOR = '#6f6a62';
    static WALL_RIGHT_COLOR = '#524e4b';

    // Sending the current player's aim to the server
    static AIM_SEND_INTERVAL_MS = 50; // minimum time between sends
    static AIM_SEND_TOLERANCE_RAD = 0.01; // difference from the server's aim that is not sent

    // Reading a controller (see Gamepad.js). A control counts as pressed from its PRESS
    // level, and as released below its RELEASE level, both of at most 1.
    static PAD_WALK_PRESS = 0.35; // left stick, to the side
    static PAD_WALK_RELEASE = 0.25;
    static PAD_VERTICAL_PRESS = 0.6; // left stick, up and down
    static PAD_VERTICAL_RELEASE = 0.45;
    static PAD_TRIGGER_PRESS = 0.35;
    static PAD_TRIGGER_RELEASE = 0.2;
    static PAD_AIM_PRESS = 0.3; // right stick, the length of both axes; released below the same
    static PAD_RETICLE_DISTANCE_PX = 120; // from the player, while a controller aims

    // Training mode overlay constants
    static TRAINING_TEXT_FONT = '20px VT323, Arial';
    static TRAINING_TEXT_COLOR = '#FFFFFF';
    static TRAINING_TEXT_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static TRAINING_TEXT_PADDING = 10;
    static TRAINING_TEXT_LINE_HEIGHT = 22;

    // The view: at most this much of the world shows at once (see View.js)
    static VIEW_MAX_X_PX = 800;
    static VIEW_MAX_Y_PX = 450;

    // The window in which a pixel of the overlay is a CSS pixel. It grows in a larger one
    static OVERLAY_WINDOW_X_PX = 1280;
    static OVERLAY_WINDOW_Y_PX = 720;
    // Space between the overlay and the edges of the canvas
    static OVERLAY_MARGIN_PX = 10;
    static OVERLAY_NAME_LENGTH = 16; // characters of a player's name shown in the kill feed

    // Kill feed (see KillFeed.js)
    static KILL_FEED_MAX_LINES = 4;
    static KILL_FEED_TIME_MS = 4000;
    static KILL_FEED_FONT = '18px VT323, Arial';
    static KILL_FEED_TEXT_COLOR = '#FFFFFF';
    static KILL_FEED_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static KILL_FEED_PADDING_PX = 8;
    static KILL_FEED_LINE_HEIGHT_PX = 24;
    static KILL_FEED_LINE_GAP_PX = 4;

    // Actors (see ActorGameObject.js)
    static BODY_HEIGHT_PX = 18; // from the ground up to the middle of a body, where weapons, bolts and the mouse are
    static ACTOR_WALK_FRAME_MS = 160; // time each of the two walk frames shows
    static ACTOR_SWING_SEC = 0.12; // from the blow until the weapon has crossed the arc
    static ACTOR_SWING_ARC_RAD = 1.05; // to each side of the direction, as halfArcRad of the melee attack set in backend/pkg/quest/items.json
    static ACTOR_WEAPON_INSET_PX = 2; // from the edge of the actor in to the grip of its weapon
    static ACTOR_BOW_DRAW_SEC = 0.3; // from the start of the wind-up until the bow is fully drawn
    static HERO_BOW_DRAW_SEC = 0.12; // the same for a hero, whose wind-up is shorter
    static ACTOR_HIT_FLASH_MS = 120;
    static HERO_ROLL_FRAME_MS = 100; // time each of the four frames of a roll shows, which is one turn in all
    static ENEMY_TAUNTED_MS = 1000; // time the mark over the head of an enemy shows that a hero has taunted
    static ENEMY_TAUNTED_TEXT = '!';
    static ENEMY_TAUNTED_FONT = '32px VT323, Arial';
    static ENEMY_TAUNTED_COLOR = '#ffd34d';
    static HERO_TAUNT_COLOR = '#ffd34d'; // of the ring around a hero, as far as it taunts
    static HERO_TAUNT_WINDUP_ALPHA = 0.3;
    static HERO_TAUNT_FADE_SEC = 0.3; // as long as its recovery
    static ACTOR_STAGGER_FRAME_MS = 150; // time each of the two frames of the stars over its head shows
    static HERO_GUARD_GAP_PX = 3; // from the edge of the hero to its guard
    static ENEMY_SHIELD_DOWN_RAD = -2; // from the direction of the enemy to the side where it lets its shield down
    static ENEMY_SHIELD_DOWN_PX = 9; // how far from its middle that is to the left or right, and how far below
    static ENEMY_SHIELD_DOWN_Y_PX = 4;
    static HEALTH_BAR_WIDTH_PX = 32;
    static HEALTH_BAR_HEIGHT_PX = 4;
    static HEALTH_BAR_BG_COLOR = '#2b2233';
    static HERO_NAME_COLOR = '#2b2233'; // over its head
    static HERO_NAME_OUTLINE_COLOR = 'rgba(255, 255, 255, 0.7)'; // so that it can be read over a wall too
    static HERO_HEALTH_COLOR = '#4fae4a';
    static HERO_STAMINA_COLOR = '#e8c33c';
    static HERO_XP_COLOR = '#8f7be0';
    static ENEMY_HEALTH_COLOR = '#c8324a';
    // Of an enemy without sprites, its burst, and its name
    static SKELETON_COLOR = '#e6e0cf';
    static ARCHER_COLOR = '#7fc4a8';
    static BRUTE_COLOR = '#d98a6c';
    static MARAUDER_COLOR = '#c65b4a';
    static HUNTER_COLOR = '#9a82d8';
    static SHIELDBEARER_COLOR = '#7f9fdc';
    static WARDEN_COLOR = '#d8a53a';
    static BOLT_COLOR = '#c8324a'; // until its sprite loads

    // What the player of a hero sees of it, at the bottom left of the canvas
    static HUD_FONT = '20px VT323, Arial';
    static HUD_TEXT_COLOR = '#FFFFFF';
    static HUD_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static HUD_BAR_WIDTH_PX = 190;
    static HUD_BAR_HEIGHT_PX = 12;
    static HUD_BAR_GAP_PX = 4; // between the bars of health and stamina
    static HUD_STAMINA_FLASH_MS = 300; // of the stamina bar when a press finds none
    static HUD_STAMINA_FLASH_COLOR = '#ff6a5c';
    static HUD_XP_BAR_HEIGHT_PX = 6; // of the way to the next level, below the line with the level
    static HUD_LINE_HEIGHT_PX = 20;
    // The bar with the active skills, beside that
    static HUD_SKILL_WIDTH_PX = 80;
    static HUD_SKILL_HEIGHT_PX = 46;
    static HUD_SKILL_PADDING_PX = 5;
    static HUD_SKILL_FONT = '16px VT323, Arial';
    static HUD_SKILL_DIMMED_ALPHA = 0.4;
    static HUD_SKILL_COOLDOWN_COLOR = '#e8c33c';
    static HUD_BOSS_WIDTH_PX = 420; // of the health bar of a boss, in the lower middle and higher than that, if there is so much room
    static HUD_BOSS_MIN_WIDTH_PX = 180;
    static HUD_DEAD_FONT = '48px VT323, Arial';
    static HUD_DEAD_TEXT = 'You died';

    // Items of the quest (see ItemGameObject.js and Inventory.js)
    static PICKUP_PX = 40; // PickupPx in backend/pkg/quest/constants.go
    static ITEM_COLOR = '#e0b040'; // until its sprite loads
    static ITEM_SHADOW_COLOR = 'rgba(18, 15, 32, 0.3)';
    static ITEM_SHADOW_PX = 16;
    static ITEM_HEIGHT_PX = 8; // from the ground up to the middle of its picture
    static ITEM_PROMPT_FONT = '18px VT323, Arial';
    static ITEM_PROMPT_OFFSET_PX = 30; // from the item down to the middle of the text

    static PASSAGE_RADIUS_PX = 24; // how near a hero gets to go through, PassageTouchPx on the server
    static PASSAGE_POST_COLOR = '#6f6a80';
    static PASSAGE_POST_TOP_COLOR = '#a7a2b8';
    // A gate and its lever
    static GATE_HEIGHT_PX = 44; // of its bars, lower than the walls
    static GATE_BAR_COLOR = '#4a4652';
    static GATE_FRAME_COLOR = '#2f2b38';
    static GATE_SHADE_COLOR = 'rgba(47, 43, 56, 0.45)'; // on the ground under it
    static LEVER_CLOSED_COLOR = '#c8324a';
    static LEVER_OPEN_COLOR = '#4fae4a';
    // How long after a press for the next weapon another press goes on from it, rather than from the weapon
    // that the server says. Longer than any attack, roll or stagger of a hero, for whose end the server waits
    static WEAPON_WANTED_MS = 1000;

    // The zone map (see ZoneMap.js), in pixels of the page. The game shows through its colours
    static ZONE_MAP_PART = 0.75; // of the width and the height of the game's canvas, at most
    static ZONE_MAP_GROUND_COLOR = 'rgba(18, 15, 32, 0.5)';
    static ZONE_MAP_WALL_COLOR = 'rgba(200, 190, 215, 0.75)';
    static ZONE_MAP_MARK_RADIUS_PX = 5;
    static ZONE_MAP_OWN_COLOR = '#ffd23e';
    static ZONE_MAP_OUTLINE_COLOR = '#120f20';
    static ZONE_MAP_OUTLINE_PX = 1.5; // around a mark and a name
    static ZONE_MAP_DEAD_ALPHA = 0.4;
    static ZONE_MAP_FONT = '18px VT323, Arial';
    static ZONE_MAP_NAME_OFFSET_PX = 16; // from the place to the middle of the name

    // Plain reticle, drawn until its sprite is loaded
    static RETICLE_RADIUS_PX = 9;
    static RETICLE_TICK_PX = 4; // how far each tick reaches in and out of the ring
    static RETICLE_LINE_WIDTH = 2;
    static RETICLE_OUTLINE_PX = 1.5; // outline on each side of the line
    static RETICLE_COLOR = '#d6203a';
    static RETICLE_OUTLINE_COLOR = '#ffffff';
}