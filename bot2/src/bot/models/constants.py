"""The timing that training and live bots share with the server."""

TICK_MS: int = 20
"""Sim time one server tick advances, in milliseconds."""

DEFAULT_TICKS_PER_STEP: int = 4
"""Ticks each training step advances: 80 ms of sim time per decision. This is a training
default rather than a value of the server."""

MAX_TICKS_PER_STEP: int = 50
"""Most ticks one step may advance (the server's MaxTicksPerStep), 1 s; also the
longest decision interval a model's metadata can record."""
