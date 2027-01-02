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
    static DEFENCE_BLOCK_COLOR = '#ffe2a6';
    static DEFENCE_BREAK_COLOR = '#f0725e';
    static DEFENCE_PARRY_COLOR = '#b9dcff';
    static PARRY_FLASH_TIME_SEC = 0.35;
    static PARRY_FLASH_PX = 46; // the radius that it grows to

    // Sounds (see Sounds.js)
    static SOUND_VOLUME = 0.35;
    static SOUND_OTHERS_VOLUME_RATIO = 0.4; // of a sound another player causes
    static SOUND_REPEAT_MS = 50; // the same sound does not start again within this time

    // Players differ only in hue (see PlayerColor.js). So light, that also a blue one stands out from the dark ground
    static PLAYER_COLOR_SATURATION_PCT = 65;
    static PLAYER_COLOR_LIGHTNESS_PCT = 70;

    static BACKDROP_COLOR = '#3a403f'; // until the room's theme is known
    static OUTSIDE_COLOR = '#0a0b0f'; // past the edges of the map
    static GROUND_CELLS = 20; // along each side of the backdrop of a theme, the ground, which repeats
    static BLOCK_CELL_PX = 20; // side of a block grid cell, BlockSizeUnitPixels on the server

    // The walls (see Walls.js)
    static WALL_HEIGHT_PX = 56;
    static WALL_FADED_ALPHA = 0.35; // of one that covers something
    static WALL_FADE_SEC = 0.15; // from solid to that, and back
    static WALL_FADE_CELLS = 2; // how far beside a covering cell the walls get see-through with it
    static WALL_SHADOW_COLOR = 'rgba(6, 7, 11, 0.42)';
    static WALL_SHADOW_PX = 10; // how far to the east of a wall it reaches
    static WALL_TOP_COLOR = '#5c6675'; // the plain shape, until the tiles load and off the grid
    static WALL_LEFT_COLOR = '#4b5564';
    static WALL_RIGHT_COLOR = '#313945';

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
    static BODY_HEIGHT_PX = 18; // from the ground up to the middle of a body, where weapons, the mouse and bolts without a height of their own are
    static ACTOR_WALK_FRAME_MS = 160; // time each of the two walk frames shows
    static ACTOR_SWING_SEC = 0.12; // from the blow until the weapon has crossed the arc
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
    static HEALTH_BAR_BG_COLOR = '#0c0e13';
    static HERO_HEALTH_COLOR = '#7fae62';
    static HERO_STAMINA_COLOR = '#e0b04a';
    static HERO_MANA_COLOR = '#4f83e0';
    static HERO_XP_COLOR = '#a9bcd8';
    static ENEMY_HEALTH_COLOR = '#c4413f';
    // Of an enemy without sprites, its burst, and its name
    static SKELETON_COLOR = '#e8e0cb';
    static ARCHER_COLOR = '#a3ab98';
    static BRUTE_COLOR = '#c98f7a';
    static MARAUDER_COLOR = '#dd6a55';
    static HUNTER_COLOR = '#a99bca';
    static SHIELDBEARER_COLOR = '#95a8c8';
    static WARDEN_COLOR = '#d9b878';
    static OSK_COLOR = '#9cc4b4';
    static OSK_DRAGGED_RAD = 2.7; // from her direction to where she drags her mace as she charges
    static BOLT_COLOR = '#efe7d4'; // until its sprite loads
    static EXPLOSION_COLORS = ['#d8542e', '#f39a3c', '#ffd36b']; // from its edge to its middle
    static EXPLOSION_GROW_SEC = 0.12; // until it is as wide as it harms
    static EXPLOSION_TIME_SEC = 0.45; // in all
    static EXPLOSION_ALPHA = 0.55; // of what it covers on the ground
    static EXPLOSION_SPARK_COUNT = 16;
    static EXPLOSION_SPARK_SIZE_PX = 4;
    static EXPLOSION_SPARK_RISE_PX = 34; // how high the highest gets over the ground
    static ICE_COLOR = '#8fd0f5'; // of Ice Bolt until its sprite loads, and of the rim of Frost Nova
    static LIGHTNING_COLOR = '#ffe98a'; // of Lightning until its sprite loads
    static NOVA_FILL_COLOR = '#d9f2ff';
    static NOVA_WINDUP_ALPHA = 0.25;
    static NOVA_GROW_SEC = 0.15; // until the ring is as wide as it harms
    static NOVA_TIME_SEC = 0.4; // in all, which is how long the hero recovers
    static NOVA_FILL_ALPHA = 0.4;
    static NOVA_SHARD_COUNT = 24; // that stand on the ring
    static NOVA_SHARD_PX = 12; // how high they stand
    static CHAIN_COLORS = ['#8f7bf0', '#ffe98a', '#ffffff']; // from the edge of the path to its middle
    static CHAIN_WIDTHS_PX = [9, 4, 1.5];
    static CHAIN_TIME_SEC = 0.4;
    static CHAIN_TURN_EVERY_PX = 14; // between two corners of the path
    static CHAIN_JAG_PX = 7; // how far a corner gets to a side
    static CHAIN_FRAME_MS = 70; // until the path takes another shape
    static CHAIN_SPARK_PX = 13; // how far the sparks reach around who is struck
    // Over an actor that is slow
    static ACTOR_SLOW_COLOR = '#3f8cff';
    static ACTOR_SLOW_ALPHA = 0.5;
    // The shadows on the ground of who stands there, and of a bolt straight above it
    static ACTOR_SHADOW_COLOR = 'rgba(6, 7, 11, 0.4)';
    static BOLT_SHADOW_COLOR = 'rgba(6, 7, 11, 0.45)';
    static BOLT_SHADOW_SHARE = 0.4; // how thick it is, of the thickness of the bolt

    // The ring on the ground around the locked target
    static LOCK_RING_GAP_PX = 6; // from its footprint to the ring, on the ground
    static LOCK_RING_LINE_WIDTH = 2;
    static LOCK_RING_OUTLINE_PX = 1.5; // outline on each side of the line
    static LOCK_RING_COLOR = '#ffe2b0';
    static LOCK_RING_OUTLINE_COLOR = '#0c0e13';
    static LOCK_CHANGE_DISTANCE_PX = 48; // how far from the reticle another enemy can be for a lock to change to it

    // What the player of a hero sees of it, at the bottom left of the canvas
    static HUD_FONT = '20px VT323, Arial';
    static HUD_TEXT_COLOR = '#FFFFFF';
    static HUD_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static HUD_BAR_WIDTH_PX = 190;
    static HUD_BAR_HEIGHT_PX = 12;
    static HUD_BAR_GAP_PX = 4; // between the bars of health, stamina and mana
    static HUD_BAR_FLASH_MS = 300; // of the stamina bar when a press finds none, and of that of mana when it finds too little
    static HUD_BAR_FLASH_COLOR = '#e8705c';
    static HUD_XP_BAR_HEIGHT_PX = 6; // of the way to the next level, below the line with the level
    static HUD_LINE_HEIGHT_PX = 20;
    // The bar with the active skills, beside that
    static HUD_SKILL_WIDTH_PX = 80;
    static HUD_SKILL_HEIGHT_PX = 46;
    static HUD_SKILL_PADDING_PX = 5;
    static HUD_SKILL_FONT = '16px VT323, Arial';
    static HUD_SKILL_DIMMED_ALPHA = 0.55; // what is less could not be read
    static HUD_SKILL_COOLDOWN_COLOR = '#e0b04a';
    static HUD_BOSS_WIDTH_PX = 420; // of the health bar of a boss, in the lower middle and higher than that, if there is so much room
    static HUD_BOSS_MIN_WIDTH_PX = 180;
    static HUD_BOSS_STAMINA_HEIGHT_PX = 8; // of the bar of its stamina, below that of its health
    static HUD_DEAD_FONT = '48px VT323, Arial';
    static HUD_DEAD_TEXT = 'You died';

    // What the main quest says (see Story.js)
    static GOAL_COLOR = '#ffe2a6';
    static GOAL_PADDING_PX = 4;
    static NEW_GOAL_TIME_MS = 3000;
    static NEW_GOAL_WIDTH_PX = 560; // at most, if there is so much room
    static LAST_WORDS_TIME_MS = 6000;
    static LAST_WORDS_COLOR = '#f0e8d6';
    static STORY_FONT = '28px VT323, Arial'; // of a new goal and of last words
    static STORY_LINE_HEIGHT_PX = 28;

    // The texts in the world: names over heroes, and those at items and passages (see drawOutlinedText() in GameObject.js)
    static WORLD_TEXT_COLOR = '#f0e8d6';
    static WORLD_TEXT_OUTLINE_COLOR = '#0c0e13';
    static WORLD_TEXT_OUTLINE_PX = 2; // on each side of the letters

    // Items of the quest (see ItemGameObject.js and Inventory.js)
    static PICKUP_PX = 40; // PickupPx in backend/pkg/quest/constants.go
    static ITEM_COLOR = '#d9b878'; // until its sprite loads
    static ITEM_SHADOW_COLOR = 'rgba(6, 7, 11, 0.45)';
    static ITEM_SHADOW_PX = 16;
    static ITEM_HEIGHT_PX = 8; // from the ground up to the middle of its picture
    static ITEM_PROMPT_FONT = '18px VT323, Arial';
    static ITEM_PROMPT_OFFSET_PX = 30; // from the item down to the middle of the text

    // NPCs (see NpcGameObject.js and Talk.js)
    static TALK_PX = 60; // how far a hero can be from one to begin a conversation, TalkPx on the server
    static NPC_COLOR = '#e0a468'; // until its sprite loads
    static NPC_RADIUS_PX = 12;
    static NPC_BELOW_PX = 5; // from its place down to the lower edge of its picture
    static NPC_NAME_ABOVE_PX = 8; // from its picture up to the middle of its name
    static NPC_PROMPT_OFFSET_PX = 18; // from its place down to the middle of the text

    static TRAVEL_PX = 36; // how far a hero can be from a fire to travel, CheckpointTouchPx on the server
    static FIRE_PROMPT_OFFSET_PX = 22; // from its place down to the middle of the text

    static PASSAGE_RADIUS_PX = 24; // how near a hero gets to go through, PassageTouchPx on the server
    static PASSAGE_POST_COLOR = '#6d7685';
    static PASSAGE_POST_TOP_COLOR = '#b4c0d0';
    // A gate and its lever
    static GATE_HEIGHT_PX = 44; // of its bars, lower than the walls
    static GATE_BAR_COLOR = '#858b97';
    static GATE_FRAME_COLOR = '#5a616e';
    static GATE_SHADE_COLOR = 'rgba(6, 7, 11, 0.45)'; // on the ground under it
    static LEVER_CLOSED_COLOR = '#dd5a4c';
    static LEVER_OPEN_COLOR = '#8fc470';
    // How long after a press for the next weapon another press goes on from it, rather than from the weapon
    // that the server says, and how long the prediction attacks with a weapon that the player asked for. The server
    // waits for the end of what the hero does, which takes longer only with a Bash of a greatsword
    // and with a Bash or a Whirl of a mace. The attack of a mace takes as long
    static WEAPON_WANTED_MS = 1200;

    // The zone map (see ZoneMap.js), in pixels of the page. The game shows through its colours
    static ZONE_MAP_PART = 0.75; // of the width and the height of the game's canvas, at most
    static ZONE_MAP_GROUND_COLOR = 'rgba(10, 11, 15, 0.6)';
    static ZONE_MAP_WALL_COLOR = 'rgba(176, 188, 205, 0.75)';
    static ZONE_MAP_MARK_RADIUS_PX = 5;
    static ZONE_MAP_OWN_COLOR = '#ffd36b';
    static ZONE_MAP_OUTLINE_COLOR = '#0a0b0f';
    static ZONE_MAP_OUTLINE_PX = 1.5; // around a mark and a name
    static ZONE_MAP_DEAD_ALPHA = 0.4;
    static ZONE_MAP_FONT = '18px VT323, Arial';
    static ZONE_MAP_NAME_OFFSET_PX = 16; // from the place to the middle of the name

    // Plain reticle, drawn until its sprite is loaded
    static RETICLE_RADIUS_PX = 9;
    static RETICLE_TICK_PX = 4; // how far each tick reaches in and out of the ring
    static RETICLE_LINE_WIDTH = 2;
    static RETICLE_OUTLINE_PX = 1.5; // outline on each side of the line
    static RETICLE_COLOR = '#ffe2b0';
    static RETICLE_OUTLINE_COLOR = '#0c0e13';
}