"""Game state container models.

This module contains models for game state updates and the overall game state container.
"""

from typing import Any, ClassVar

from pydantic import BaseModel, ConfigDict, Field, field_validator

from bot.models.game_objects import (
    ArrowState,
    BlockState,
    PlayerState,
)


class GameUpdateEvent(BaseModel):
    """Represents an event within a game update."""

    model_config = ConfigDict(populate_by_name=True)

    type: str
    data: dict[str, Any] = Field(default_factory=dict)


class GameUpdate(BaseModel):
    """Represents a game state update from WebSocket.

    Maps to Go `types.GameUpdate`.
    """

    model_config = ConfigDict(populate_by_name=True)

    full_update: bool = Field(alias="fullUpdate")
    # Grows with each update of a room, so that of two updates the newer is known. None
    # for an update that the server did not number, as one built from GET /state
    seq: int | None = None
    object_states: dict[str, dict[str, Any] | None] = Field(alias="objectStates")
    sim_time_ms: int | None = Field(default=None, alias="simTimeMs")
    events: list[GameUpdateEvent] = Field(default_factory=list)
    training_complete: bool = Field(default=False, alias="trainingComplete")

    @field_validator("events", mode="before")
    @classmethod
    def events_null_to_empty(cls, v: list[GameUpdateEvent] | None) -> list:
        """Convert null events to empty list (server may send null)."""
        return v if v is not None else []


class RoomState(BaseModel):
    """What a client knows of a room: the state of each object, as the server wrote it.

    The game gives the objects their meaning (`GameAdapter.parse_state`).

    Attributes:
        objects: The states by object ID
        canvas_size_x: The room's width in pixels
        canvas_size_y: The room's height in pixels
        is_game_over: Whether the training game has ended
        sim_time_ms: The room's sim clock when the server read the states. It can be
            apart from any wall clock. None if the server did not say
    """

    objects: dict[str, dict[str, Any]] = Field(default_factory=dict)
    canvas_size_x: int = 800
    canvas_size_y: int = 800
    is_game_over: bool = False
    sim_time_ms: int | None = None

    @classmethod
    def from_update(
        cls,
        update: GameUpdate,
        existing_state: "RoomState | None" = None,
        canvas_size_x: int = 800,
        canvas_size_y: int = 800,
    ) -> "RoomState":
        """The state after an update.

        Args:
            update: The GameUpdate message from the server.
            existing_state: The state before, which an update that is not full adds to.
            canvas_size_x: The room's width in pixels.
            canvas_size_y: The room's height in pixels.
        """
        known = (
            {}
            if existing_state is None or update.full_update
            else (existing_state.objects)
        )
        # None in place of a state means that the object was destroyed
        states = {**known, **update.object_states}
        return cls(
            objects={i: state for i, state in states.items() if state is not None},
            canvas_size_x=canvas_size_x,
            canvas_size_y=canvas_size_y,
            is_game_over=update.training_complete,
            sim_time_ms=update.sim_time_ms,
        )

    def require_sim_time_ms(self) -> int:
        """The sim time of a state that must have one.

        Raises:
            ValueError: If the state has no sim time
        """
        if self.sim_time_ms is None:
            raise ValueError("The game state has no sim time (simTimeMs)")
        return self.sim_time_ms


class GameState(BaseModel):
    """High-level container for parsed game state.

    This model provides typed access to all game objects organized by type.
    Use the `from_update` class method to parse a GameUpdate into this typed structure.

    `sim_time_ms` is the room's sim clock when the server read the state, the time
    base of the players' shot and cooldown times. It can be apart from any wall
    clock. It is None for a state built without it, as the stepped training
    environment's are.
    """

    model_config = ConfigDict(populate_by_name=True)

    players: dict[str, PlayerState] = Field(default_factory=dict)
    arrows: dict[str, ArrowState] = Field(default_factory=dict)
    blocks: dict[str, BlockState] = Field(default_factory=dict)
    canvas_size_x: int = Field(default=800)
    canvas_size_y: int = Field(default=800)
    is_game_over: bool = Field(default=False)
    sim_time_ms: int | None = Field(default=None)

    # Object type constants matching Go server
    OBJECT_TYPE_PLAYER: ClassVar[str] = "player"
    OBJECT_TYPE_ARROW: ClassVar[str] = "arrow"
    OBJECT_TYPE_BLOCK: ClassVar[str] = "block"

    @classmethod
    def from_update(
        cls,
        update: GameUpdate,
        existing_state: "GameState | None" = None,
        canvas_size_x: int = 800,
        canvas_size_y: int = 800,
    ) -> "GameState":
        """Parse a GameUpdate into a typed GameState.

        Args:
            update: The GameUpdate message from the server.
            existing_state: Optional existing state to merge with (for incremental updates).
            canvas_size_x: Canvas width in pixels.
            canvas_size_y: Canvas height in pixels.

        Returns:
            A new GameState with parsed and typed objects.
        """
        # Start with existing state or empty collections
        if existing_state and not update.full_update:
            players = dict(existing_state.players)
            arrows = dict(existing_state.arrows)
            blocks = dict(existing_state.blocks)
            canvas_size_x = existing_state.canvas_size_x
            canvas_size_y = existing_state.canvas_size_y
        else:
            players = {}
            arrows = {}
            blocks = {}
        collections: tuple[dict[str, Any], ...] = (players, arrows, blocks)

        # Process object states
        for object_id, state in update.object_states.items():
            # None value means object was destroyed
            if state is None:
                for collection in collections:
                    collection.pop(object_id, None)
                continue

            object_type = state.get("objectType")
            if object_type == cls.OBJECT_TYPE_PLAYER:
                players[object_id] = PlayerState.model_validate(state)
            elif object_type == cls.OBJECT_TYPE_ARROW:
                arrows[object_id] = ArrowState.model_validate(state)
            elif object_type == cls.OBJECT_TYPE_BLOCK:
                blocks[object_id] = BlockState.model_validate(state)

        return cls(
            players=players,
            arrows=arrows,
            blocks=blocks,
            canvas_size_x=canvas_size_x,
            canvas_size_y=canvas_size_y,
            is_game_over=update.training_complete,
            sim_time_ms=update.sim_time_ms,
        )

    def require_sim_time_ms(self) -> int:
        """The sim time of a state that must have one.

        Raises:
            ValueError: If the state has no sim time
        """
        if self.sim_time_ms is None:
            raise ValueError("The game state has no sim time (simTimeMs)")
        return self.sim_time_ms

    def get_player_by_name(self, name: str) -> PlayerState | None:
        """Find a player by their name."""
        for player in self.players.values():
            if player.name == name:
                return player
        return None

    def get_living_players(self) -> list[PlayerState]:
        """Get all players that are not dead."""
        return [p for p in self.players.values() if not p.dead]

    def get_active_arrows(self) -> list[ArrowState]:
        """Get all arrows that are not destroyed."""
        return [a for a in self.arrows.values() if not a.destroyed]
