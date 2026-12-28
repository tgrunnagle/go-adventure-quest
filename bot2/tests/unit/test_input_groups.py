"""Unit tests for the input groups the hiding test hides (#503)."""

from typing import Any

import numpy as np
import pytest

from bot.models import BlockState, TileState
from bot.observation import EgocentricObservationBuilder, EgocentricObservationConfig
from bot.observation.input_groups import (
    ALWAYS_VISIBLE,
    INPUT_GROUPS,
    feature_mask,
)
from tests.unit.bot_states import bot_state
from tests.unit.fake_training_server import block_state, tile_state

EXPECTED: dict[str, set[str]] = {
    "nothing": set(),
    "hazards": {"hazard"},
    "lava": {"own.lava_active", "own.lava_rel_y"},
    "mechanics": {"hazard", "own.lava_active", "own.lava_rel_y"},
    "arrows": {
        "arrow.present",
        "arrow.rel_x",
        "arrow.rel_y",
        "arrow.vx",
        "arrow.vy",
        "arrow.dir_sin",
        "arrow.dir_cos",
        "arrow.grounded",
        "arrow.own",
        "arrow.distance",
        "arrow.enemy",
    },
    "terrain": {"occupancy"},
}
"""Every group's features, written out by name."""


class TestInputGroups:
    def test_groups_cover_the_layout(self) -> None:
        """AC1.2: each group holds exactly its features, and every feature of the
        layout is in a group or on the list of always-visible ones, never both."""
        assert {name: set(names) for name, names in INPUT_GROUPS.items()} == EXPECTED
        assert next(iter(INPUT_GROUPS)) == "nothing"

        layout = set(EgocentricObservationConfig().feature_names)
        grouped = frozenset().union(*INPUT_GROUPS.values())
        unplaced = layout - grouped - ALWAYS_VISIBLE
        assert not unplaced, f"place {sorted(unplaced)} in a group or ALWAYS_VISIBLE"
        assert grouped | ALWAYS_VISIBLE == layout
        assert not grouped & ALWAYS_VISIBLE

    @pytest.mark.parametrize(
        "config",
        [
            EgocentricObservationConfig(),
            EgocentricObservationConfig(
                max_other_players=1,
                max_tracked_arrows=2,
                patch_cells=5,
            ),
        ],
    )
    def test_a_mask_marks_every_slot_and_cell(
        self, config: EgocentricObservationConfig
    ) -> None:
        """A mask has one value per observation value, and a name is marked in each
        slot of its section and each cell of its patch."""
        assert len(config.feature_names) == config.total_size
        assert feature_mask(INPUT_GROUPS["terrain"], config).sum() == config.map_size
        assert (
            feature_mask(INPUT_GROUPS["arrows"], config).sum()
            == config.max_tracked_arrows * config.per_arrow_size
        )

        present = feature_mask(frozenset({"arrow.present"}), config)
        first = config.own_size + config.max_other_players * config.per_player_size
        assert np.flatnonzero(present).tolist() == [
            first + slot * config.per_arrow_size
            for slot in range(config.max_tracked_arrows)
        ]

    def test_names_are_in_the_order_the_builder_writes(self) -> None:
        """Each section's names mark that section's values in a built observation: a
        block shows only under `occupancy`, spikes only under `hazard`, and each kind
        of object only in its own slots."""
        builder = EgocentricObservationBuilder()

        def named(name: str, **objects: Any) -> list[float]:
            """The values of a name with an enemy and these objects in the room."""
            state = bot_state(arrows=({},)).model_copy(update=objects)
            observation = builder.build(state, "bot", now_ms=0.0)
            return observation[feature_mask(frozenset({name}))].tolist()

        # The cell the player, at (200, 300), stands in: the middle of the patch
        block = {"b": BlockState.model_validate(block_state("b", 200.0, 280.0, 40.0))}
        spikes = {
            "s": TileState.model_validate(tile_state("s", "spikes", 200.0, 280.0))
        }
        middle = builder.config.map_size // 2

        assert named("player.present") == [1.0, 0.0, 0.0]
        assert named("arrow.present") == [1.0] + [0.0] * 7
        assert named("arrow.enemy") == [1.0] + [0.0] * 7

        occupancy = named("occupancy", blocks=block)
        assert [i for i, v in enumerate(occupancy) if v == 1.0] == [middle]
        assert named("occupancy", spikes=spikes) == named("occupancy")
        assert named("hazard", blocks=block) == [0.0] * builder.config.map_size
        hazard = named("hazard", spikes=spikes)
        assert [i for i, v in enumerate(hazard) if v != 0.0] == [middle]
