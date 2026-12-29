"""Models of the updates of a room's state, and of the state they add up to."""

from typing import Any

from pydantic import BaseModel, ConfigDict, Field, field_validator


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
