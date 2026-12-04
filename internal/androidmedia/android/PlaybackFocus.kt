package dev.mygo

/** Audio focus state, independent of the Go player's asynchronous snapshots. */
internal class PlaybackFocus(
    private val pause: () -> Unit,
    private val resume: () -> Unit,
    private val setDucked: (Boolean) -> Unit,
) {
    private enum class State { NONE, HELD, DUCKED, INTERRUPTED }
    private var state = State.NONE

    val held: Boolean get() = state == State.HELD || state == State.DUCKED
    val interrupted: Boolean get() = state == State.INTERRUPTED

    fun acquired() = transition(State.HELD)
    fun released() = transition(State.NONE)

    fun gained() {
        if (state == State.NONE) return // An old callback after abandoning focus.
        val resumeNow = interrupted
        acquired()
        if (resumeNow) resume()
    }

    fun lost(transient: Boolean, playing: Boolean) {
        if (state == State.NONE || (transient && interrupted)) return
        val pauseNow = playing && !interrupted
        transition(if (transient && playing) State.INTERRUPTED else State.NONE)
        if (pauseNow) pause()
    }

    // Android normally handles this without a callback. If the host delegates
    // ducking to us, only change the temporary gain, never pause playback.
    fun duck() {
        if (state == State.HELD) transition(State.DUCKED)
    }

    private fun transition(next: State) {
        val wasDucked = state == State.DUCKED
        state = next
        if (wasDucked != (next == State.DUCKED)) setDucked(!wasDucked)
    }
}
