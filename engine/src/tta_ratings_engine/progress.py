"""Progress for a long engine run: done/total, elapsed and ETA, with a heartbeat so a hang shows.

Labels are step names such as model types and formats, never player names.
"""

import threading
import time
from collections.abc import Callable
from typing import Self


def _duration(seconds: float) -> str:
    seconds = round(seconds)
    h, rest = divmod(seconds, 3600)
    m, s = divmod(rest, 60)
    return f"{h}h{m:02d}m{s:02d}s" if h else f"{m}m{s:02d}s"


class Progress:
    """Counts steps towards a known total and logs at most once per `every` seconds.

    The first and last steps are always logged. Steps can carry a relative
    cost, so the ETA weighs what is left by how long it usually takes;
    total_cost defaults to one per step. log takes one line; clock returns
    seconds.
    """

    def __init__(
        self,
        total: int,
        total_cost: float | None = None,
        log: Callable[[str], object] = print,
        clock: Callable[[], float] = time.monotonic,
        every: float = 30.0,
    ) -> None:
        self.total = total
        self.total_cost: float = total if total_cost is None else total_cost
        self.done = 0
        self._done_cost = 0.0
        self._phases: dict[str, tuple[int, float]] = {}
        self._log = log
        self._clock = clock
        self._every = every
        self._start = clock()
        self._last_log: float | None = None
        self._last_step = self._start
        self._current = "starting"
        self._lock = threading.Lock()

    def working_on(self, label: str) -> None:
        """Names the step in progress, for the heartbeat."""
        with self._lock:
            self._current = label

    def advance(
        self,
        label: str,
        cost: float = 1.0,
        phase: str | None = None,
        seconds: float | None = None,
    ) -> None:
        """Marks one step of the given cost done, counting its time to phase, and logs it if due.

        seconds is the step's own time, for a step timed elsewhere (a worker
        process); without it, the time since the last step counts.
        """
        with self._lock:
            self.done += 1
            self._done_cost += cost
            now = self._clock()
            if phase:
                took = now - self._last_step if seconds is None else seconds
                steps, total = self._phases.get(phase, (0, 0.0))
                self._phases[phase] = (steps + 1, total + took)
            self._last_step = now
            due = self._last_log is None or now - self._last_log >= self._every
            if due or self.done >= self.total:
                self._emit(label, now)

    def beat(self) -> None:
        """Logs the step in progress if no step has finished, and nothing has been logged, for `every` seconds."""
        with self._lock:
            now = self._clock()
            since_log = now - (
                self._start if self._last_log is None else self._last_log
            )
            if min(since_log, now - self._last_step) >= self._every:
                self._emit(f"still on {self._current}", now)

    def summary(self) -> None:
        """Logs each phase's steps and time, in the order the phases started."""
        with self._lock:
            for phase, (steps, seconds) in self._phases.items():
                noun = "step" if steps == 1 else "steps"
                self._log(
                    f"{phase}: {steps} {noun} in {_duration(seconds)}, {seconds / steps:.1f}s each"
                )

    def _emit(self, text: str, now: float) -> None:
        elapsed = now - self._start
        if self._done_cost:
            left = max(0.0, self.total_cost - self._done_cost)
            eta = _duration(elapsed / self._done_cost * left)
        else:
            eta = "?"
        self._log(
            f"[{self.done}/{self.total}] {text} | elapsed {_duration(elapsed)} | eta {eta}"
        )
        self._last_log = now


class Heartbeat:
    """A context manager that calls progress.beat() every `every` seconds on a daemon thread."""

    def __init__(self, progress: Progress, every: float = 30.0) -> None:
        self._progress = progress
        self._every = every
        self._stop = threading.Event()
        self.thread = threading.Thread(target=self._run, daemon=True)

    def _run(self) -> None:
        while not self._stop.wait(self._every):
            self._progress.beat()

    def __enter__(self) -> Self:
        self.thread.start()
        return self

    def __exit__(self, *exc: object) -> None:
        self._stop.set()
        self.thread.join()
