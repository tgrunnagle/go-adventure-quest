export class Constants {
    static ARROW_DESTROY_ANIMATION_TIME = 0.2; // seconds

    static PLAYER_DIED_ANIMATION_TIME_SEC = 3.0;
    static PLAYER_DIED_ANIMATION_BLINK_RATE_SEC = 0.2;

    static COLLISION_ANIMATION_TIME_SEC = 0.5;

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

    // Sounds (see Sounds.js)
    static SOUND_VOLUME = 0.35;
    static SOUND_OTHERS_VOLUME_RATIO = 0.4; // of a sound another player causes
    static SOUND_REPEAT_MS = 50; // the same sound does not start again within this time
    // A cue the client times itself is heard only this soon after it is due: later, as when
    // the page was hidden, it is skipped
    static CUE_SOUND_LATE_MS = 250;

    // Quiver of an arrow that lands, around its tip
    static ARROW_QUIVER_MAX_RAD = 8 * Math.PI / 180;
    static ARROW_QUIVER_TIME_SEC = 0.25;
    static ARROW_QUIVER_HZ = 12;

    // Player sprites: the pose rules (see PlayerPose.js)
    static PLAYER_AIRBORNE_SPEED_PX_SEC = 30; // a larger |dy| means rising or falling
    static PLAYER_LANDED_AFTER_MS = 200; // |dy| below that for this long ends a jump
    static PLAYER_RUN_FRAME_MS = 90; // time each of the four run frames shows
    static PLAYER_SIDE_MIN_COS = 0.1; // an aim closer to vertical keeps the last side
    static PLAYER_BOW_ANGLES = 32; // directions the bow is drawn at

    // Radius of a player, the server's PlayerRadius, which its sprites are drawn for
    static PLAYER_RADIUS_PX = 20;

    // Air moves (jumps and dashes) a player can make before it lands or kicks off a wall.
    // Mirrors the server's PlayerMaxJumps. One that used them all is committed: it cannot steer.
    static PLAYER_MAX_AIR_MOVES = 2;

    // Fading copies a dashing player leaves behind
    static DASH_TRAIL_COPIES = 3;
    static DASH_TRAIL_INTERVAL_MS = 40; // minimum time between copies
    static DASH_TRAIL_FADE_MS = 200; // time until a copy is gone
    static DASH_TRAIL_ALPHA = 0.5; // opacity of a new copy

    // Players differ only in hue. A committed one also loses most of its saturation.
    static PLAYER_COLOR_SATURATION_PCT = 65;
    static PLAYER_COLOR_LIGHTNESS_PCT = 50;
    static PLAYER_COMMITTED_SATURATION_PCT = 12;
    // In a match with teams the players of a team share its hue: team 1 is orange, team 2 blue
    static TEAM_HUES = { 1: 28, 2: 212 };
    static TEAM_NAMES = { 1: 'Orange', 2: 'Blue' };
    static TEAM_NAMES_PER_LINE = 4; // of a team in the score, before its names go on in the next line
    // Shown at the bottom while the current player may switch teams (see TeamSwitch.js)
    static TEAM_SWITCH_HINT = 'Press T or View to switch teams';
    // The font of the hints at the bottom (see Hint.js)
    static HINT_FONT = '20px VT323, Arial';
    // Shown at the bottom to the game master at the end of a match (see Pause.js)
    static PAUSE_HINT = 'Press O to change the settings';
    // The line of the match score while the game master changes the settings
    static PAUSED_STATUS = 'The game master is changing the settings';

    // Dotted line at the current player's exact aim, in pixels from its position
    static AIM_LINE_START_PX = 26;
    static AIM_LINE_END_PX = 66;
    static AIM_LINE_DOT_PX = 3;
    static AIM_LINE_SPACING_PX = 8;
    static AIM_LINE_COLOR = '#2b2233';

    static BACKDROP_COLOR = '#e9eff5'; // until the room's theme is known
    static BLOCK_CELL_PX = 20; // side of a block grid cell, BlockSizeUnitPixels on the server

    // Shot timing, mirroring ArrowMaxPowerTimeSec, ArrowOverchargeBreakSec,
    // ArrowBreakCooldownSec and ArrowShotCooldownSec in
    // backend/pkg/server/constants/constants.go. The server decides when a shot
    // breaks; the client uses these only to show the charge and the cues and to
    // time their sounds.
    static SHOT_FULL_CHARGE_SEC = 0.8;
    static SHOT_OVERCHARGE_BREAK_SEC = 1.0;
    static SHOT_BREAK_COOLDOWN_SEC = 1.0;
    static SHOT_COOLDOWN_SEC = 0.5; // after a release that fires

    // Cues at the tip of the bow: a glint as a shot is fully charged, a puff as it breaks,
    // and a pip as a cooldown ends and it can shoot again
    static CUE_FRAME_SEC = 0.08; // how long each frame of a shot or catch cue shows
    static SHOT_CUE_OFFSET_PX = 6; // from the edge of the player's circle along the aim
    static SHOT_CUE_PLAIN_FULL_COLOR = '#ffe07a'; // until the cue sheet loads
    static SHOT_CUE_PLAIN_BROKEN_COLOR = '#b93a45';
    static SHOT_CUE_PLAIN_READY_COLOR = '#a9d8f0';

    // The bow shakes over the last of the time a fully charged shot can be held before it
    // breaks, a step of an art pixel up or down at a time
    static SHOT_SHAKE_SEC = 0.3;
    static SHOT_SHAKE_STEP_MS = 40;

    // Catch timing, mirroring PlayerCatchCooldownSec in
    // backend/pkg/server/constants/constants.go. Only to show the cooldown.
    static CATCH_COOLDOWN_SEC = 0.75; // from the right click

    // Cues around a catching player (see CATCH_CUES in Sprites.js), each frame CUE_FRAME_SEC.
    // Until the cue sheet loads, an outline of the player's circle
    static CATCH_CUE_PLAIN_COLOR = '#1abc9c';
    static CATCH_CUE_PLAIN_MISSED_COLOR = '#9a95b0';
    static CATCH_CUE_PLAIN_LINE_WIDTH = 2;

    // Dash timing, mirroring PlayerDashCooldownSec in
    // backend/pkg/server/constants/constants.go. Only to sound when the player can dash again.
    static DASH_COOLDOWN_SEC = 0.5; // from the start of the dash

    // Flash where an arrow is caught
    static CATCH_FLASH_TIME_SEC = 0.25;
    static CATCH_FLASH_MIN_RADIUS_PX = 8;
    static CATCH_FLASH_MAX_RADIUS_PX = 32;
    static CATCH_FLASH_COLOR = '#f1c40f';

    // Sending the current player's aim to the server
    static AIM_SEND_INTERVAL_MS = 50; // minimum time between sends
    static AIM_SEND_TOLERANCE_RAD = 0.01; // difference from the server's aim that is not sent

    // Reading a controller (see Gamepad.js). A control counts as pressed from its PRESS
    // level, and as released below its RELEASE level, both of at most 1.
    static PAD_WALK_PRESS = 0.35; // left stick, to the side
    static PAD_WALK_RELEASE = 0.25;
    static PAD_VERTICAL_PRESS = 0.6; // left stick, up to jump and down to fall fast
    static PAD_VERTICAL_RELEASE = 0.45;
    static PAD_TRIGGER_PRESS = 0.35;
    static PAD_TRIGGER_RELEASE = 0.2;
    static PAD_AIM_PRESS = 0.3; // right stick, the length of both axes; released below the same
    static PAD_RETICLE_DISTANCE_PX = 120; // from the player, while a controller aims
    // From the player to the point a controller shoots at. Far, because the server shoots from
    // its own position of the player, which can be across the room just after a wrap.
    static PAD_SHOT_DISTANCE_PX = 100000;

    static SPECTATOR_TEXT_FONT = '24px VT323, Arial';
    static SPECTATOR_TEXT_COLOR = '#000000';
    static SPECTATOR_TEXT_OFFSET_X = 20;
    static SPECTATOR_TEXT_OFFSET_Y = 20;
    static SPECTATOR_TEXT_LINE_HEIGHT = 30;

    // Training mode overlay constants
    static TRAINING_TEXT_FONT = '20px VT323, Arial';
    static TRAINING_TEXT_COLOR = '#FFFFFF';
    static TRAINING_TEXT_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static TRAINING_TEXT_PADDING = 10;
    static TRAINING_TEXT_LINE_HEIGHT = 22;

    // Space between the overlays at the top and the edges of the canvas
    static OVERLAY_MARGIN_PX = 10;
    static OVERLAY_NAME_LENGTH = 16; // characters of a player's name shown in the kill feed and the score

    // Score of a match (see MatchScore.js)
    static MATCH_SCORE_FONT = '20px VT323, Arial';
    static MATCH_SCORE_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static MATCH_STATUS_COLOR = '#FFFFFF';
    static MATCH_SCORE_PADDING_PX = 6;
    static MATCH_SCORE_LINE_HEIGHT_PX = 22;

    // Crown of the leader of a match, over its head and next to its name in the score (see Crown.js)
    static CROWN_GAP_PX = 4; // between the crown and what it is next to
    static CROWN_PLAIN_COLOR = '#e5a536'; // until its sprite is loaded
    static CROWN_OUTLINE_COLOR = '#2a1a1c';

    // Countdown of a round (see Countdown.js). The steps mirror roundCountdown, 1.8 s, in
    // backend/pkg/server/match.go
    static COUNTDOWN_STEPS = 3;
    static COUNTDOWN_STEP_MS = 600;
    static COUNTDOWN_GO_MS = 500;
    static COUNTDOWN_FONT = '160px VT323, Arial';
    static COUNTDOWN_COLOR = '#FFFFFF';
    static COUNTDOWN_OUTLINE_COLOR = '#2b2233';
    static COUNTDOWN_OUTLINE_WIDTH = 12;

    // Jump pads and spikes, cells of a map (see game_objects/TileGameObject.js)
    static JUMP_PAD_OPEN_MS = 250; // how long a pad that threw somebody stays open
    static JUMP_PAD_PLAIN_COLOR = '#f6a13a'; // of the plate, drawn without the tiles
    static JUMP_PAD_PLAIN_FOOT_COLOR = '#4c525c';
    static SPIKES_PLAIN_COLOR = '#8e99a6'; // drawn without the tiles
    static SPIKES_COLOR = '#c9d1da'; // of the spikes in the kill feed

    // Crumbling platforms (see game_objects/CrumbleGameObject.js)
    static CRUMBLE_PLAIN_COLOR = '#8a6a4a'; // of its cells, drawn without the tiles
    static CRUMBLE_CRACK_COLOR = 'rgba(20, 12, 6, 0.75)';
    static CRUMBLE_CRACK_WIDTH = 2;
    static CRUMBLE_OUTLINE_COLOR = 'rgba(255, 255, 255, 0.35)'; // of where it was, while it is gone
    static CRUMBLE_SHAKE_PX = 1.5; // how far it moves to each side while it shakes
    static CRUMBLE_SHAKE_STEP_MS = 50; // how long it stays on one side

    // Lava of a match with sudden death (see Lava.js)
    static LAVA_COLOR = '#ff8a3d'; // of the notice, and of the lava in the kill feed
    static LAVA_FILL_COLOR = 'rgba(214, 52, 18, 0.8)'; // what is below the surface shows faintly
    static LAVA_SURFACE_COLOR = '#ffd23e';
    static LAVA_SURFACE_LINE_WIDTH = 3;
    static LAVA_WAVE_HEIGHT_PX = 1.5; // up and down from the surface that kills, so that its edge stays true
    static LAVA_WAVE_LENGTH_PX = 80;
    static LAVA_WAVE_HZ = 0.5; // waves that pass a place per second
    static LAVA_WAVE_STEP_PX = 10; // between two points of the drawn surface
    static LAVA_WARNING_MS = 3000; // how long before the lava rises the notice shows
    static LAVA_WARNING_TEXT = 'Sudden death';
    static LAVA_WARNING_FONT = '48px VT323, Arial';
    static LAVA_WARNING_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static LAVA_WARNING_PADDING_PX = 16;
    static LAVA_WARNING_HEIGHT_PX = 56;

    // Kill feed (see KillFeed.js)
    static KILL_FEED_MAX_LINES = 4;
    static KILL_FEED_TIME_MS = 4000;
    static KILL_FEED_FONT = '18px VT323, Arial';
    static KILL_FEED_TEXT_COLOR = '#FFFFFF';
    static KILL_FEED_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static KILL_FEED_PADDING_PX = 8;
    static KILL_FEED_LINE_HEIGHT_PX = 24;
    static KILL_FEED_LINE_GAP_PX = 4;
    static KILL_FEED_CALL_COLOR = '#ffd23e'; // of a call such as "Revenge!"
    static DOUBLE_KILL_MS = 2000; // longest gap between two kills by a player in one round that still counts as a double kill (see KillCalls.js)

    // Plain reticle, drawn until its sprite is loaded
    static RETICLE_RADIUS_PX = 9;
    static RETICLE_TICK_PX = 4; // how far each tick reaches in and out of the ring
    static RETICLE_LINE_WIDTH = 2;
    static RETICLE_OUTLINE_PX = 1.5; // outline on each side of the line
    static RETICLE_COLOR = '#d6203a';
    static RETICLE_OUTLINE_COLOR = '#ffffff';

    // Replay of the kill that wins a round (see Replay.js)
    static REPLAY_BEFORE_MS = 1000; // what it shows from before the kill
    static REPLAY_AFTER_MS = 200; // and from after it
    static REPLAY_DELAY_MS = 400; // from the kill to its replay
    static REPLAY_SPEED = 0.5;
    static REPLAY_MIN_MS = 500; // without pictures of this long before the kill there is no replay
    static REPLAY_PICTURES_PER_SEC = 60; // at most, also on a faster display
    static REPLAY_LABEL = 'Replay';
    static REPLAY_FONT = '32px VT323, Arial';
    static REPLAY_TEXT_COLOR = '#FFFFFF';
    static REPLAY_BG_COLOR = 'rgba(0, 0, 0, 0.7)';
    static REPLAY_PADDING_PX = 10;
    static REPLAY_HEIGHT_PX = 36; // of the label
}