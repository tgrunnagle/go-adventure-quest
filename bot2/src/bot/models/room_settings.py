"""The room settings of a training run: what its stepped rooms are created with.

A run's rooms share one `RoomSettings`: its maps. Room i of an
env plays `maps[i % len(maps)]` for the whole run, so 16 rooms on two maps have 8
on each.

`map_type` names one map and means `map_types: [map_type]`; setting both is
refused. With neither, the rooms play the `arena`.
"""

from __future__ import annotations

from pydantic import BaseModel, ConfigDict, Field, model_validator

DEFAULT_MAP_TYPE: str = "arena"
"""The map of a run that names none: the quest's for training, one room with one enemy of
each kind that can learn."""

ROOM_SETTING_FIELDS: tuple[str, ...] = ("map_type", "map_types")
"""The fields of `RoomSettings`, which configs that embed them carry flat."""


class RoomSettings(BaseModel):
    """What a run's stepped rooms are created with.

    Attributes:
        map_type: The map of every room; means `map_types: [map_type]`
        map_types: The maps, spread round-robin over each env's rooms
    """

    model_config = ConfigDict(frozen=True, extra="forbid")

    map_type: str | None = Field(None, min_length=1)
    map_types: list[str] | None = Field(None, min_length=1)

    @model_validator(mode="after")
    def _check_settings(self) -> RoomSettings:
        self.check_rules()
        return self

    def check_rules(self) -> None:
        """Check the rules between the settings, naming the field of the first
        problem found.

        Raises:
            ValueError: Naming the field
        """
        if self.map_type is not None and self.map_types is not None:
            raise ValueError(
                "map_type and map_types: set one of them (map_type means "
                "map_types: [map_type])"
            )

    @property
    def maps(self) -> tuple[str, ...]:
        """The maps, in order: map_types, or map_type alone, or the default map."""
        if self.map_types is not None:
            return tuple(self.map_types)
        return (self.map_type or DEFAULT_MAP_TYPE,)

    def map_for(self, env_index: int) -> str:
        """The map of an env's room: maps round-robin over the env indices."""
        maps = self.maps
        return maps[env_index % len(maps)]

    def describe(self) -> str:
        """The settings in one line, for logs and the CLI."""
        return f"maps {', '.join(self.maps)}"


def check_names(
    field: str, names: list[str], known: tuple[str, ...], what: str
) -> None:
    """Refuse a name not in `known`, or one listed twice, naming the field."""
    for name in names:
        if name not in known:
            raise ValueError(
                f"{field}: {name!r} is not {what}; known: {', '.join(known)}"
            )
    repeated = sorted({name for name in names if names.count(name) > 1})
    if repeated:
        raise ValueError(f"{field}: {', '.join(repeated)} listed more than once")
