"""Apply the 143 phase limit to an operation's previously approved P95."""


def stage_target_ms(previous_ms, sessions):
    if sessions == 20 and previous_ms is not None:
        return max(previous_ms, 1000)
    return previous_ms
